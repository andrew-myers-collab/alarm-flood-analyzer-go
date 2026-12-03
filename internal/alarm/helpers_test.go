package alarm

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var tz = time.FixedZone("", -6*3600)

// at returns a time on 2026-11-03 in the test zone. clock is HH:MM or HH:MM:SS.
func at(t *testing.T, clock string) time.Time {
	t.Helper()
	if strings.Count(clock, ":") == 1 {
		clock += ":00"
	}
	v, err := time.ParseInLocation("2006-01-02T15:04:05", "2026-11-03T"+clock, tz)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// spread returns count times spread evenly inside [start, start+minutes).
func spread(t *testing.T, count int, start string, minutes int) []time.Time {
	base := at(t, start)
	step := time.Duration(minutes) * time.Minute / time.Duration(count)
	out := make([]time.Time, count)
	for i := range out {
		out[i] = base.Add(time.Duration(i) * step)
	}
	return out
}

// annsAt makes one annunciation per time, each with its own tag.
func annsAt(times []time.Time, prio string) []Annun {
	out := make([]Annun, len(times))
	for i, ts := range times {
		out[i] = Annun{ts, fmt.Sprintf("DEMO-T-%03d.HI", i), prio}
	}
	return out
}

// metricsOf computes one console over [start, end) and returns the metrics by ID.
func metricsOf(t *testing.T, cs *ConsoleState, start, end string, th Thresholds) (map[string]Metric, Result) {
	t.Helper()
	w := NewWindow(at(t, start), at(t, end), th.PeriodMinutes)
	r := computeConsole("C1", cs, w, th)
	out := map[string]Metric{}
	for _, m := range r.Metrics {
		out[m.ID] = m
	}
	return out, r
}

func csvText(rows ...string) []byte {
	return []byte(strings.Join(append([]string{strings.Join(Header, ",")}, rows...), "\n") + "\n")
}
