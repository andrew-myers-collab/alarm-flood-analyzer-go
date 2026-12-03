package alarm

import (
	"encoding/json"
	"time"
)

// Stamp is a time that encodes to JSON as ISO 8601 with milliseconds.
type Stamp struct{ time.Time }

const isoMillis = "2006-01-02T15:04:05.000-07:00"

// MarshalJSON writes the time as "2026-11-04T10:00:00.000-06:00".
func (s Stamp) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.Format(isoMillis))
}

// Span is one chatter window.
type Span struct{ Start, End time.Time }

// chatterSpans returns the merged chatter windows of one tag. The times are
// sorted. A window starts at an annunciation and holds at least count
// annunciations inside the window length. Overlapping windows merge.
func chatterSpans(times []time.Time, count int, window time.Duration) []Span {
	var spans []Span
	for i := 0; i+count-1 < len(times); i++ {
		if times[i+count-1].Sub(times[i]) > window {
			continue
		}
		start, end := times[i], times[i].Add(window)
		if n := len(spans); n > 0 && !start.After(spans[n-1].End) {
			if end.After(spans[n-1].End) {
				spans[n-1].End = end
			}
			continue
		}
		spans = append(spans, Span{start, end})
	}
	return spans
}

// Episode is one flood episode.
type Episode struct {
	Start         Stamp      `json:"start"`
	End           Stamp      `json:"end"`
	Minutes       int        `json:"minutes"`
	Annunciations int        `json:"annunciations"`
	Peak          int        `json:"peak"`
	TopTags       []TagCount `json:"top_tags"`
	Console       string     `json:"console"`
}

// findFloods returns the flood episodes. An episode starts at a period with
// FloodStart or more annunciations. It ends at the end of the first later
// period with fewer than FloodEnd. That closing period is part of the episode.
func findFloods(counts []int, w Window, th Thresholds, anns []Annun, console string) []Episode {
	episodes := []Episode{}
	n := len(counts)
	for i := 0; i < n; {
		if counts[i] < th.FloodStart {
			i++
			continue
		}
		j := i + 1
		for j < n && counts[j] >= th.FloodEnd {
			j++
		}
		last := min(j, n-1)
		start := w.P0.Add(time.Duration(i) * w.Step)
		end := w.P0.Add(time.Duration(last+1) * w.Step)
		var inside []Annun
		for _, a := range anns {
			if !a.TS.Before(start) && a.TS.Before(end) {
				inside = append(inside, a)
			}
		}
		peak := 0
		for _, c := range counts[i : last+1] {
			peak = max(peak, c)
		}
		top := rankTags(inside)
		if len(top) > 3 {
			top = top[:3]
		}
		episodes = append(episodes, Episode{
			Start: Stamp{start}, End: Stamp{end},
			Minutes:       (last - i + 1) * w.PeriodMinutes,
			Annunciations: len(inside), Peak: peak, TopTags: top, Console: console,
		})
		i = last + 1
	}
	return episodes
}

// staleByDay returns the number of stale tags per calendar day of the window
// and the sorted stale tags. A tag is stale after it stays active for more
// than StaleHours. The stale span ends at the RTN or at the window end.
func staleByDay(intervals []Interval, w Window, th Thresholds) (map[string]int, []string) {
	limit := secondsDuration(th.StaleHours * 3600)
	type span struct{ from, to time.Time }
	var spans []span
	seen := map[string]bool{}
	for _, iv := range intervals {
		end := iv.End
		if iv.Open || iv.End.After(w.End) {
			end = w.End
		}
		from := iv.Start.Add(limit)
		if end.After(from) {
			spans = append(spans, span{from, end})
			seen[iv.Tag] = true
		}
	}
	perDay := map[string]int{}
	for day := midnight(w.Start); day.Before(w.End); day = day.Add(24 * time.Hour) {
		next := day.Add(24 * time.Hour)
		n := 0
		for _, s := range spans {
			if s.from.Before(next) && s.to.After(day) {
				n++
			}
		}
		perDay[day.Format("2006-01-02")] = n
	}
	tags := sortedKeys(seen)
	return perDay, tags
}

// hourlyStanding returns the number of active tags at each whole hour in the
// window. A tag is active from its ACT up to, not including, its RTN.
func hourlyStanding(intervals []Interval, w Window) []int {
	s := w.Start
	first := time.Date(s.Year(), s.Month(), s.Day(), s.Hour(), 0, 0, 0, s.Location())
	if first.Before(s) {
		first = first.Add(time.Hour)
	}
	k := ceilDiv(w.End.Sub(first), time.Hour)
	if k <= 0 {
		return nil
	}
	diff := make([]int, k+1)
	for _, iv := range intervals {
		lo := max(0, ceilDiv(iv.Start.Sub(first), time.Hour))
		hi := k
		if !iv.Open {
			hi = min(k, ceilDiv(iv.End.Sub(first), time.Hour))
		}
		if hi > lo {
			diff[lo]++
			diff[hi]--
		}
	}
	out := make([]int, k)
	run := 0
	for i := range out {
		run += diff[i]
		out[i] = run
	}
	return out
}
