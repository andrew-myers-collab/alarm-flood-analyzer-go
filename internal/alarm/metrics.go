package alarm

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// PriorityOrder is the order of the priority mix (AFM10).
var PriorityOrder = []string{"LOW", "MEDIUM", "HIGH"}

// Metric is one computed metric for one console.
type Metric struct {
	ID        string
	Name      string
	Value     any // nil, int, float64, or map[string]float64
	Display   string
	Guidance  string
	Status    string // within, exceeds, info, or n/a
	Band      string // "manageable" or empty
	Detail    string
	Threshold any
	Data      map[string]any
}

// BadActor is one ranked tag.
type BadActor struct {
	Rank            int     `json:"rank"`
	Tag             string  `json:"tag"`
	Annunciations   int     `json:"annunciations"`
	Pct             float64 `json:"pct"`
	CumPct          float64 `json:"cum_pct"`
	ChatterEpisodes int     `json:"chatter_episodes"`
}

// Result holds the metrics of one console.
type Result struct {
	Console       string
	WindowHours   float64
	Periods       int
	Annunciations int
	Metrics       []Metric
	Episodes      []Episode
	BadActors     []BadActor
}

// Analysis is the full output of one run.
type Analysis struct {
	Findings   []Finding
	Window     *Window
	Results    []Result
	Thresholds Thresholds
}

// TimeArg is a window limit from the command line. A time without an offset
// uses the offset of the log.
type TimeArg struct {
	Time  time.Time
	Zoned bool
}

// Options select the console and the window of an analysis.
type Options struct {
	Console    *string
	From, To   *TimeArg
	Thresholds Thresholds
}

func pctText(v float64) string { return fmt.Sprintf("%.1f%%", v) }

func notAvailable(id, name string) Metric {
	return Metric{ID: id, Name: name, Display: "n/a", Status: "n/a"}
}

func status(exceeds bool) string {
	if exceeds {
		return "exceeds"
	}
	return "within"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// computeConsole returns the metrics AFM01 to AFM11 for one console.
func computeConsole(name string, cs *ConsoleState, w Window, th Thresholds) Result {
	var anns []Annun
	var times []time.Time
	for _, a := range cs.Annuns {
		if w.contains(a.TS) {
			anns = append(anns, a)
			times = append(times, a.TS)
		}
	}
	n := len(anns)
	counts := w.periodCounts(times)
	var ms []Metric

	// AFM01 average rate per hour
	acc, mx := th.RatePerHourAcceptable, th.RatePerHourMax
	if w.Short {
		ms = append(ms, notAvailable("AFM01", "rate per hour"))
	} else {
		rate := float64(n) / w.Hours
		band := ""
		if acc < rate && rate <= mx {
			band = "manageable"
		}
		ms = append(ms, Metric{ID: "AFM01", Name: "rate per hour", Value: rate,
			Display:  fmt.Sprintf("%.1f", rate),
			Guidance: fmt.Sprintf("guidance <= %s (max %s)", pyG(acc), pyG(mx)),
			Status:   status(rate > mx), Band: band,
			Threshold: map[string]any{"acceptable": acc, "max": mx}})
	}

	// AFM02 average per period
	label := fmt.Sprintf("average per %d min", th.PeriodMinutes)
	if w.Short {
		ms = append(ms, notAvailable("AFM02", label))
	} else {
		avg := float64(n) / float64(w.Periods)
		ms = append(ms, Metric{ID: "AFM02", Name: label, Value: avg,
			Display: fmt.Sprintf("%.1f", avg), Status: "info"})
	}

	// AFM03 peak in one period
	label = fmt.Sprintf("peak per %d min", th.PeriodMinutes)
	peak := 0
	for _, c := range counts {
		peak = max(peak, c)
	}
	if w.Short {
		ms = append(ms, notAvailable("AFM03", label))
	} else {
		ms = append(ms, Metric{ID: "AFM03", Name: label, Value: peak,
			Display:  fmt.Sprint(peak),
			Guidance: "guidance <= " + pyG(th.MaxPerPeriod),
			Status:   status(float64(peak) > th.MaxPerPeriod), Threshold: th.MaxPerPeriod})
	}

	// AFM04 percent of periods in flood
	floodPeriods := 0
	for _, c := range counts {
		if c >= th.FloodStart {
			floodPeriods++
		}
	}
	if w.Short {
		ms = append(ms, notAvailable("AFM04", "periods in flood"))
	} else {
		pct := float64(floodPeriods*100) / float64(w.Periods)
		ms = append(ms, Metric{ID: "AFM04", Name: "periods in flood", Value: pct,
			Display:  pctText(pct),
			Guidance: "guidance <= " + pctText(th.PctPeriodsInFlood),
			Status:   status(pct > th.PctPeriodsInFlood), Threshold: th.PctPeriodsInFlood,
			Data: map[string]any{"flood_periods": floodPeriods, "periods": w.Periods}})
	}

	// AFM05 flood episodes
	episodes := findFloods(counts, w, th, anns, name)
	total := 0
	for _, e := range episodes {
		total += e.Minutes
	}
	ms = append(ms, Metric{ID: "AFM05", Name: "flood episodes", Value: len(episodes),
		Display: fmt.Sprint(len(episodes)), Status: "info",
		Data: map[string]any{"total_minutes": total, "episodes": episodes}})

	// AFM06 top-10 share, with the bad actor list
	ranked := rankTags(anns)
	timesByTag := map[string][]time.Time{}
	for _, a := range anns {
		timesByTag[a.Tag] = append(timesByTag[a.Tag], a.TS)
	}
	chatter := map[string]int{}
	window := secondsDuration(th.ChatterWindowS)
	for tag, ts := range timesByTag {
		if spans := chatterSpans(ts, th.ChatterCount, window); len(spans) > 0 {
			chatter[tag] = len(spans)
		}
	}
	actors := []BadActor{}
	running := 0
	for i, tc := range ranked {
		running += tc.Count
		actors = append(actors, BadActor{Rank: i + 1, Tag: tc.Tag, Annunciations: tc.Count,
			Pct:    float64(tc.Count*100) / float64(n),
			CumPct: float64(running*100) / float64(n), ChatterEpisodes: chatter[tc.Tag]})
	}
	if n == 0 {
		ms = append(ms, notAvailable("AFM06", "top-10 share"))
	} else {
		top := 0
		for _, tc := range ranked[:min(10, len(ranked))] {
			top += tc.Count
		}
		share := float64(top*100) / float64(n)
		ms = append(ms, Metric{ID: "AFM06", Name: "top-10 share", Value: share,
			Display:  pctText(share),
			Guidance: "guidance <= " + pctText(th.Top10SharePct),
			Status:   status(share > th.Top10SharePct), Threshold: th.Top10SharePct})
	}

	// AFM07 chattering tags
	tags := sortedKeys(chatter)
	parts := make([]string, len(tags))
	for i, t := range tags {
		parts[i] = fmt.Sprintf("%s (%d episodes)", t, chatter[t])
	}
	ms = append(ms, Metric{ID: "AFM07", Name: "chattering tags", Value: len(tags),
		Display: fmt.Sprint(len(tags)), Status: status(len(tags) > 0),
		Detail: strings.Join(parts, ", "), Threshold: 0,
		Data: map[string]any{"tags": chatter}})

	// AFM08 stale alarms
	perDay, staleTags := staleByDay(cs.Intervals, w, th)
	worst := 0
	for _, v := range perDay {
		worst = max(worst, v)
	}
	ms = append(ms, Metric{ID: "AFM08", Name: "stale alarms (max/day)", Value: worst,
		Display:  fmt.Sprint(worst),
		Guidance: fmt.Sprintf("guidance <= %d", th.StaleMax),
		Status:   status(worst > th.StaleMax), Threshold: th.StaleMax,
		Data: map[string]any{"per_day": perDay, "tags": staleTags}})

	// AFM09 standing alarms
	snaps := hourlyStanding(cs.Intervals, w)
	if len(snaps) == 0 {
		ms = append(ms, notAvailable("AFM09", "standing alarms (max)"))
	} else {
		top, sum := 0, 0
		for _, s := range snaps {
			top = max(top, s)
			sum += s
		}
		mean := float64(sum) / float64(len(snaps))
		ms = append(ms, Metric{ID: "AFM09", Name: "standing alarms (max)", Value: top,
			Display:  fmt.Sprint(top),
			Guidance: fmt.Sprintf("guidance <= %d", th.StandingMax),
			Status:   status(top > th.StandingMax),
			Detail:   fmt.Sprintf("mean %.1f", mean), Threshold: th.StandingMax,
			Data: map[string]any{"max": top, "mean": mean, "snapshots": len(snaps)}})
	}

	// AFM10 priority mix
	targets, tol := th.PriorityTargets, th.PriorityTolerancePct
	if n == 0 {
		ms = append(ms, notAvailable("AFM10", "priority mix % L/M/H"))
	} else {
		mix := map[string]float64{}
		off := false
		shown, goal := make([]string, 3), make([]string, 3)
		for i, p := range PriorityOrder {
			c := 0
			for _, a := range anns {
				if a.Priority == p {
					c++
				}
			}
			mix[p] = float64(c*100) / float64(n)
			off = off || math.Abs(mix[p]-targets[p]) > tol
			shown[i] = fmt.Sprintf("%.1f", mix[p])
			goal[i] = pyG(targets[p])
		}
		ms = append(ms, Metric{ID: "AFM10", Name: "priority mix % L/M/H", Value: mix,
			Display:   strings.Join(shown, "/"),
			Guidance:  "targets " + strings.Join(goal, "/") + " +-" + pyG(tol),
			Status:    status(off),
			Threshold: map[string]any{"targets": targets, "tolerance": tol}})
	}

	// AFM11 unacknowledged at window end
	unacked := cs.unacknowledged(w.End)
	ms = append(ms, Metric{ID: "AFM11", Name: "unacknowledged at end", Value: unacked,
		Display: fmt.Sprint(unacked), Status: "info"})

	return Result{Console: name, WindowHours: w.Hours, Periods: w.Periods, Annunciations: n,
		Metrics: ms, Episodes: episodes, BadActors: actors}
}

// Analyze reads the logs and computes the results for each console.
func Analyze(inputs []Input, opt Options) (*Analysis, error) {
	events, findings, err := ReadLogs(inputs)
	if err != nil {
		return nil, err
	}
	out := &Analysis{Findings: findings, Thresholds: opt.Thresholds}
	if len(events) == 0 {
		return out, nil
	}
	zone := events[0].TS.Location()
	fix := func(a *TimeArg) time.Time {
		t := a.Time
		if !a.Zoned {
			return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), zone)
		}
		return t.In(zone)
	}
	start := midnight(events[0].TS)
	if opt.From != nil {
		start = fix(opt.From)
	}
	end := midnight(events[len(events)-1].TS).Add(24 * time.Hour)
	if opt.To != nil {
		end = fix(opt.To)
	}
	if !end.After(start) {
		return nil, errors.New("window end must be after window start")
	}
	w := NewWindow(start, end, opt.Thresholds.PeriodMinutes)
	consoles, stateFindings := RunState(events)
	first := Finding{Code: "ALG004", Severity: "info",
		Message: "tag state at log start is unknown; assumed inactive at " + events[0].TS.Format(isoMillis)}
	out.Findings = append(append([]Finding{first}, out.Findings...), stateFindings...)
	names := sortedKeys(consoles)
	if opt.Console != nil {
		if consoles[*opt.Console] == nil {
			return nil, fmt.Errorf("console '%s' not found in the logs", *opt.Console)
		}
		names = []string{*opt.Console}
	}
	out.Window = &w
	for _, name := range names {
		out.Results = append(out.Results, computeConsole(name, consoles[name], w, opt.Thresholds))
	}
	return out, nil
}

// HasError reports whether any finding is an error.
func (a *Analysis) HasError() bool {
	for _, f := range a.Findings {
		if f.Severity == "error" {
			return true
		}
	}
	return false
}

// Exceeds reports whether any metric of any console exceeds its threshold.
func (a *Analysis) Exceeds() bool {
	for _, r := range a.Results {
		for _, m := range r.Metrics {
			if m.Status == "exceeds" {
				return true
			}
		}
	}
	return false
}
