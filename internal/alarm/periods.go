package alarm

import (
	"sort"
	"time"
)

// ceilDiv returns ceil(a / b) for b > 0.
func ceilDiv(a, b time.Duration) int {
	q := a / b
	if a%b > 0 {
		q++
	}
	return int(q)
}

// floorDiv returns floor(a / b) for b > 0.
func floorDiv(a, b time.Duration) int {
	q := a / b
	if a%b < 0 {
		q--
	}
	return int(q)
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// floorPeriod rounds a time down to the clock-aligned period start of its day.
func floorPeriod(t time.Time, minutes int) time.Time {
	m := t.Hour()*60 + t.Minute()
	m -= m % minutes
	return time.Date(t.Year(), t.Month(), t.Day(), m/60, m%60, 0, 0, t.Location())
}

// Window is the analysis window [Start, End) split into fixed clock-aligned periods.
type Window struct {
	Start, End    time.Time
	PeriodMinutes int
	Step          time.Duration
	Hours         float64
	P0            time.Time // start of the first period
	Periods       int
	Short         bool // the window is shorter than one period
}

// NewWindow makes a window with periods of the given length in minutes.
func NewWindow(start, end time.Time, minutes int) Window {
	step := time.Duration(minutes) * time.Minute
	p0 := floorPeriod(start, minutes)
	micros := end.Sub(start) / time.Microsecond
	return Window{
		Start: start, End: end, PeriodMinutes: minutes, Step: step,
		Hours:   float64(micros) / 1e6 / 3600,
		P0:      p0,
		Periods: max(1, ceilDiv(end.Sub(p0), step)),
		Short:   end.Sub(start) < step,
	}
}

func (w Window) contains(t time.Time) bool {
	return !t.Before(w.Start) && t.Before(w.End)
}

// periodCounts counts the times that fall in each period of the window.
func (w Window) periodCounts(times []time.Time) []int {
	counts := make([]int, w.Periods)
	for _, t := range times {
		if w.contains(t) {
			counts[floorDiv(t.Sub(w.P0), w.Step)]++
		}
	}
	return counts
}

// TagCount is a tag and its number of annunciations.
type TagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// rankTags orders tags by count, high to low, then by tag name.
func rankTags(anns []Annun) []TagCount {
	counts := map[string]int{}
	for _, a := range anns {
		counts[a.Tag]++
	}
	out := make([]TagCount, 0, len(counts))
	for tag, n := range counts {
		out = append(out, TagCount{tag, n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Tag < out[j].Tag
	})
	return out
}

// secondsDuration converts a number of seconds to a duration, rounded to the microsecond.
func secondsDuration(s float64) time.Duration {
	us := s * 1e6
	if us >= 0 {
		us += 0.5
	} else {
		us -= 0.5
	}
	return time.Duration(int64(us)) * time.Microsecond
}
