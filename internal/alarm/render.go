package alarm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Note is the last line of the text report.
const Note = "Metrics follow the style of public alarm management guidance. " +
	"This is not a conformance assessment."

// pyG formats a number like the Python "g" format: 6 significant digits, no trailing zeros.
func pyG(f float64) string { return strconv.FormatFloat(f, 'g', 6, 64) }

// pyRepr formats a float like Python repr, so CSV values match the original.
func pyRepr(f float64) string {
	a := math.Abs(f)
	switch {
	case f == math.Trunc(f) && a < 1e16:
		return strconv.FormatFloat(f, 'f', 1, 64)
	case a >= 1e-4 && a < 1e16:
		return strconv.FormatFloat(f, 'f', -1, 64)
	default:
		return strconv.FormatFloat(f, 'e', -1, 64)
	}
}

// csvLine joins fields with commas. It quotes a field only when it must.
func csvLine(fields ...string) string {
	out := make([]string, len(fields))
	for i, f := range fields {
		if strings.ContainsAny(f, ",\"\r\n") {
			f = `"` + strings.ReplaceAll(f, `"`, `""`) + `"`
		}
		out[i] = f
	}
	return strings.Join(out, ",")
}

func toJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		panic(err) // only plain data goes in, so this cannot occur
	}
	return strings.TrimRight(b.String(), "\n")
}

type findingJSON struct {
	Code     string  `json:"code"`
	Severity string  `json:"severity"`
	File     *string `json:"file"`
	Line     *int    `json:"line"`
	Message  string  `json:"message"`
}

func findingsJSON(fs []Finding) []findingJSON {
	out := []findingJSON{}
	for _, f := range fs {
		j := findingJSON{Code: f.Code, Severity: f.Severity, Message: f.Message}
		if f.File != "" {
			file, line := f.File, f.Line
			j.File, j.Line = &file, &line
		}
		out = append(out, j)
	}
	return out
}

func countsText(fs []Finding) string {
	n := map[string]int{}
	for _, f := range fs {
		n[f.Severity]++
	}
	return fmt.Sprintf("%d errors, %d warnings, %d info", n["error"], n["warning"], n["info"])
}

func statusText(m Metric) string {
	switch m.Status {
	case "within":
		if m.Band == "manageable" {
			return "within guidance (manageable)"
		}
		return "within guidance"
	case "exceeds":
		return "exceeds guidance"
	case "info":
		return ""
	}
	return m.Status
}

func spanText(e Episode) string {
	s, t := e.Start.Time, e.End.Time
	endLayout := "2006-01-02 15:04"
	if s.Year() == t.Year() && s.YearDay() == t.YearDay() {
		endLayout = "15:04"
	}
	return s.Format("2006-01-02 15:04") + "-" + t.Format(endLayout)
}

func windowText(r Result) string {
	if r.WindowHours >= 24 {
		return fmt.Sprintf("%.1f days", r.WindowHours/24)
	}
	return fmt.Sprintf("%.1f hours", r.WindowHours)
}

func valueCSV(v any) string {
	switch x := v.(type) {
	case int:
		return strconv.Itoa(x)
	case float64:
		return pyRepr(x)
	}
	return ""
}

// Report renders the metrics of each console as text, json, or csv.
func Report(a *Analysis, format string) string {
	switch format {
	case "json":
		type metricJSON struct {
			Name      string         `json:"name"`
			Value     any            `json:"value"`
			Threshold any            `json:"threshold"`
			Status    string         `json:"status"`
			Band      *string        `json:"band"`
			Detail    string         `json:"detail"`
			Data      map[string]any `json:"data"`
		}
		type consoleJSON struct {
			Console       string                `json:"console"`
			WindowHours   float64               `json:"window_hours"`
			Periods       int                   `json:"periods"`
			Annunciations int                   `json:"annunciations"`
			Metrics       map[string]metricJSON `json:"metrics"`
		}
		consoles := []consoleJSON{}
		for _, r := range a.Results {
			ms := map[string]metricJSON{}
			for _, m := range r.Metrics {
				j := metricJSON{Name: m.Name, Value: m.Value, Threshold: m.Threshold,
					Status: m.Status, Detail: m.Detail, Data: m.Data}
				if m.Band != "" {
					band := m.Band
					j.Band = &band
				}
				if j.Data == nil {
					j.Data = map[string]any{}
				}
				ms[m.ID] = j
			}
			consoles = append(consoles, consoleJSON{r.Console, r.WindowHours, r.Periods,
				r.Annunciations, ms})
		}
		var window any
		if a.Window != nil {
			window = map[string]Stamp{"start": {a.Window.Start}, "end": {a.Window.End}}
		}
		return toJSON(struct {
			Note       string        `json:"note"`
			Thresholds Thresholds    `json:"thresholds"`
			Window     any           `json:"window"`
			Consoles   []consoleJSON `json:"consoles"`
			Findings   []findingJSON `json:"findings"`
		}{Note, a.Thresholds, window, consoles, findingsJSON(a.Findings)})
	case "csv":
		lines := []string{csvLine("console", "metric", "name", "value", "display", "guidance",
			"status", "band", "detail")}
		for _, r := range a.Results {
			for _, m := range r.Metrics {
				lines = append(lines, csvLine(r.Console, m.ID, m.Name, valueCSV(m.Value),
					m.Display, m.Guidance, m.Status, m.Band, m.Detail))
			}
		}
		return strings.Join(lines, "\n")
	}
	var lines []string
	if len(a.Results) == 0 {
		lines = append(lines, "no valid alarm events")
	}
	for _, r := range a.Results {
		lines = append(lines, fmt.Sprintf("console %s   window %s   annunciations %d",
			r.Console, windowText(r), r.Annunciations))
		for _, m := range r.Metrics {
			head := fmt.Sprintf("%s  %-26s%-15s", m.ID, m.Name, m.Display)
			if m.ID == "AFM05" {
				eps := r.Episodes
				first := ""
				if len(eps) > 0 {
					first = fmt.Sprintf("%s, %d alarms", spanText(eps[0]), eps[0].Annunciations)
				}
				lines = append(lines, strings.TrimRight(head+first, " "))
				pad := strings.Repeat(" ", 48)
				for _, e := range eps[min(1, len(eps)):] {
					lines = append(lines, fmt.Sprintf("%s%s, %d alarms", pad, spanText(e), e.Annunciations))
				}
				if len(eps) > 1 {
					lines = append(lines, fmt.Sprintf("%stotal %d min", pad, m.Data["total_minutes"]))
				}
				continue
			}
			var parts []string
			for _, x := range []string{m.Guidance, m.Detail} {
				if x != "" {
					parts = append(parts, x)
				}
			}
			text := strings.Join(parts, "  ")
			if st := statusText(m); st != "" {
				head += fmt.Sprintf("%-34s%s", text, st)
			} else {
				head += text
			}
			lines = append(lines, strings.TrimRight(head, " "))
		}
		lines = append(lines, "")
	}
	lines = append(lines, fmt.Sprintf("data findings: %s (run check for detail)", countsText(a.Findings)), Note)
	return strings.Join(lines, "\n")
}

func allEpisodes(a *Analysis) []Episode {
	eps := []Episode{}
	for _, r := range a.Results {
		eps = append(eps, r.Episodes...)
	}
	return eps
}

// Floods renders every flood episode of every console.
func Floods(a *Analysis, format string) string {
	eps := allEpisodes(a)
	switch format {
	case "json":
		return toJSON(map[string][]Episode{"episodes": eps})
	case "csv":
		const iso = "2006-01-02T15:04:05-07:00"
		lines := []string{csvLine("console", "start", "end", "minutes", "annunciations", "peak", "top_tags")}
		for _, e := range eps {
			tags := make([]string, len(e.TopTags))
			for i, t := range e.TopTags {
				tags[i] = fmt.Sprintf("%s=%d", t.Tag, t.Count)
			}
			lines = append(lines, csvLine(e.Console, e.Start.Format(iso), e.End.Format(iso),
				strconv.Itoa(e.Minutes), strconv.Itoa(e.Annunciations), strconv.Itoa(e.Peak),
				strings.Join(tags, ";")))
		}
		return strings.Join(lines, "\n")
	}
	if len(eps) == 0 {
		return "no flood episodes"
	}
	const layout = "2006-01-02 15:04"
	lines := make([]string, len(eps))
	for i, e := range eps {
		tags := make([]string, len(e.TopTags))
		for j, t := range e.TopTags {
			tags[j] = fmt.Sprintf("%s (%d)", t.Tag, t.Count)
		}
		lines[i] = fmt.Sprintf("%s  %s to %s  %d min  %d alarms  peak %d per period  top: %s",
			e.Console, e.Start.Format(layout), e.End.Format(layout), e.Minutes,
			e.Annunciations, e.Peak, strings.Join(tags, ", "))
	}
	return strings.Join(lines, "\n")
}

// BadActors renders the top tags of each console.
func BadActors(a *Analysis, format string, top int) string {
	head := func(r Result) []BadActor { return r.BadActors[:min(top, len(r.BadActors))] }
	switch format {
	case "json":
		type consoleJSON struct {
			Console       string     `json:"console"`
			Annunciations int        `json:"annunciations"`
			Tags          []BadActor `json:"tags"`
		}
		consoles := []consoleJSON{}
		for _, r := range a.Results {
			consoles = append(consoles, consoleJSON{r.Console, r.Annunciations, head(r)})
		}
		return toJSON(map[string]any{"consoles": consoles})
	case "csv":
		lines := []string{csvLine("console", "rank", "tag", "annunciations", "pct", "cum_pct",
			"chatter_episodes")}
		for _, r := range a.Results {
			for _, x := range head(r) {
				lines = append(lines, csvLine(r.Console, strconv.Itoa(x.Rank), x.Tag,
					strconv.Itoa(x.Annunciations), pyRepr(x.Pct), pyRepr(x.CumPct),
					strconv.Itoa(x.ChatterEpisodes)))
			}
		}
		return strings.Join(lines, "\n")
	}
	var lines []string
	for _, r := range a.Results {
		lines = append(lines, fmt.Sprintf("console %s   annunciations %d", r.Console, r.Annunciations),
			fmt.Sprintf("%3s  %-22s%6s%8s%8s  chatter episodes", "#", "tag", "count", "%", "cum %"))
		for _, x := range head(r) {
			lines = append(lines, fmt.Sprintf("%3d  %-22s%6d%7.1f%%%7.1f%%  %d",
				x.Rank, x.Tag, x.Annunciations, x.Pct, x.CumPct, x.ChatterEpisodes))
		}
		lines = append(lines, "")
	}
	text := strings.TrimRight(strings.Join(lines, "\n"), " \n")
	if text == "" {
		return "no valid alarm events"
	}
	return text
}

// Check renders the data findings only.
func Check(a *Analysis, format string) string {
	switch format {
	case "json":
		return toJSON(map[string]any{"findings": findingsJSON(a.Findings)})
	case "csv":
		lines := []string{csvLine("code", "severity", "file", "line", "message")}
		for _, f := range a.Findings {
			line := ""
			if f.Line != 0 {
				line = strconv.Itoa(f.Line)
			}
			lines = append(lines, csvLine(f.Code, f.Severity, f.File, line, f.Message))
		}
		return strings.Join(lines, "\n")
	}
	var lines []string
	for _, f := range a.Findings {
		where := ""
		if f.File != "" {
			where = fmt.Sprintf("%s:%d ", f.File, f.Line)
		}
		lines = append(lines, fmt.Sprintf("%s %-7s %s%s", f.Code, f.Severity, where, f.Message))
	}
	lines = append(lines, "data findings: "+countsText(a.Findings))
	return strings.Join(lines, "\n")
}
