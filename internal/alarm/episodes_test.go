package alarm

import (
	"reflect"
	"testing"
	"time"
)

func TestChatterSpans(t *testing.T) {
	cases := []struct {
		name   string
		clocks []string
		want   int
	}{
		{"two only", []string{"10:00:00", "10:00:10"}, 0},
		{"three inside 60 s", []string{"10:00:00", "10:00:30", "10:01:00"}, 1},
		{"three over 60 s", []string{"10:00:00", "10:00:30", "10:01:01"}, 0},
		{"overlapping windows merge", []string{"10:00:00", "10:00:20", "10:00:40", "10:01:10", "10:01:30"}, 1},
		{"two separate bursts", []string{"10:00:00", "10:00:01", "10:00:02", "11:00:00", "11:00:01", "11:00:02"}, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var times []time.Time
			for _, s := range c.clocks {
				times = append(times, at(t, s))
			}
			if got := chatterSpans(times, 3, time.Minute); len(got) != c.want {
				t.Errorf("got %d spans, want %d", len(got), c.want)
			}
		})
	}
}

func TestChatterSpanEnd(t *testing.T) {
	times := []time.Time{at(t, "10:00:00"), at(t, "10:00:20"), at(t, "10:00:40"), at(t, "10:00:50")}
	got := chatterSpans(times, 3, time.Minute)
	want := []Span{{at(t, "10:00:00"), at(t, "10:01:20")}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFindFloods(t *testing.T) {
	cases := []struct {
		name    string
		counts  []int
		minutes []int // minutes of each episode
		peaks   []int
	}{
		{"none", []int{9, 9, 0}, nil, nil},
		{"closing period is part of the episode", []int{0, 12, 3, 0}, []int{20}, []int{12}},
		{"5 to 9 extends", []int{10, 7, 5, 4, 0}, []int{40}, []int{10}},
		{"runs to window end", []int{0, 10, 9}, []int{20}, []int{10}},
		{"two episodes", []int{11, 0, 0, 25, 1}, []int{20, 20}, []int{11, 25}},
	}
	th := Defaults()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start := at(t, "10:00")
			w := NewWindow(start, start.Add(time.Duration(len(c.counts))*10*time.Minute), 10)
			eps := findFloods(c.counts, w, th, nil, "C1")
			var minutes, peaks []int
			for _, e := range eps {
				minutes = append(minutes, e.Minutes)
				peaks = append(peaks, e.Peak)
			}
			if !reflect.DeepEqual(minutes, c.minutes) || !reflect.DeepEqual(peaks, c.peaks) {
				t.Errorf("minutes %v peaks %v, want %v %v", minutes, peaks, c.minutes, c.peaks)
			}
		})
	}
}

func TestFloodTopTags(t *testing.T) {
	var anns []Annun
	var times []time.Time
	for i, tag := range []string{"B", "A", "B", "C", "D", "C", "B", "E", "F", "G"} {
		ts := at(t, "10:00").Add(time.Duration(i) * time.Second)
		anns = append(anns, Annun{ts, tag, "LOW"})
		times = append(times, ts)
	}
	w := NewWindow(at(t, "10:00"), at(t, "10:30"), 10)
	eps := findFloods(w.periodCounts(times), w, Defaults(), anns, "C1")
	if len(eps) != 1 {
		t.Fatalf("got %d episodes, want 1", len(eps))
	}
	want := []TagCount{{"B", 3}, {"C", 2}, {"A", 1}}
	if !reflect.DeepEqual(eps[0].TopTags, want) || eps[0].Annunciations != 10 {
		t.Errorf("top %v count %d", eps[0].TopTags, eps[0].Annunciations)
	}
}

func TestHourlyStanding(t *testing.T) {
	cases := []struct {
		name string
		iv   Interval
		want []int
	}{
		{"RTN at the snapshot second is inactive", Interval{Tag: "A", Start: at(t, "10:30"), End: at(t, "11:00")}, []int{0, 0, 0}},
		{"ACT at the snapshot second is active", Interval{Tag: "A", Start: at(t, "11:00"), End: at(t, "11:00:01")}, []int{0, 1, 0}},
		{"open interval stays to the end", Interval{Tag: "A", Start: at(t, "10:30"), Open: true}, []int{0, 1, 1}},
		{"before the window", Interval{Tag: "A", Start: at(t, "08:00"), End: at(t, "09:00")}, []int{0, 0, 0}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := NewWindow(at(t, "10:00"), at(t, "12:30"), 10)
			if got := hourlyStanding([]Interval{c.iv}, w); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestStaleByDay(t *testing.T) {
	day := func(d int, clock string) time.Time {
		return time.Date(2026, 11, d, 0, 0, 0, 0, tz).Add(at(t, clock).Sub(at(t, "00:00")))
	}
	w := NewWindow(day(2, "00:00"), day(5, "00:00"), 10)
	ivs := []Interval{
		{Tag: "OPEN", Start: day(2, "06:00"), Open: true},            // stale from day 3 06:00
		{Tag: "SHORT", Start: day(2, "06:00"), End: day(3, "05:00")}, // 23 h: not stale
		{Tag: "LONG", Start: day(2, "01:00"), End: day(3, "02:00")},  // stale for 1 h on day 3
		{Tag: "EXACT", Start: day(3, "00:00"), End: day(4, "00:00")}, // exactly 24 h: not stale
	}
	perDay, tags := staleByDay(ivs, w, Defaults())
	want := map[string]int{"2026-11-02": 0, "2026-11-03": 2, "2026-11-04": 1}
	if !reflect.DeepEqual(perDay, want) || !reflect.DeepEqual(tags, []string{"LONG", "OPEN"}) {
		t.Errorf("perDay %v tags %v", perDay, tags)
	}
}
