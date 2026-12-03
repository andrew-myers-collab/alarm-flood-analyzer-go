package alarm

import (
	"reflect"
	"testing"
	"time"
)

func TestCeilAndFloorDiv(t *testing.T) {
	cases := []struct {
		a, b        time.Duration
		ceil, floor int
	}{
		{0, time.Hour, 0, 0},
		{time.Hour, time.Hour, 1, 1},
		{90 * time.Minute, time.Hour, 2, 1},
		{-30 * time.Minute, time.Hour, 0, -1},
		{-2 * time.Hour, time.Hour, -2, -2},
		{time.Microsecond, time.Hour, 1, 0},
	}
	for _, c := range cases {
		if got := ceilDiv(c.a, c.b); got != c.ceil {
			t.Errorf("ceilDiv(%v, %v) = %d, want %d", c.a, c.b, got, c.ceil)
		}
		if got := floorDiv(c.a, c.b); got != c.floor {
			t.Errorf("floorDiv(%v, %v) = %d, want %d", c.a, c.b, got, c.floor)
		}
	}
}

func TestFloorPeriod(t *testing.T) {
	cases := []struct {
		in      string
		minutes int
		want    string
	}{
		{"10:07:31", 10, "10:00"},
		{"10:10:00", 10, "10:10"},
		{"23:59:59", 10, "23:50"},
		{"10:44:00", 15, "10:30"},
		{"10:44:00", 60, "10:00"},
	}
	for _, c := range cases {
		if got := floorPeriod(at(t, c.in), c.minutes); !got.Equal(at(t, c.want)) {
			t.Errorf("floorPeriod(%s, %d) = %v, want %s", c.in, c.minutes, got, c.want)
		}
	}
}

func TestNewWindow(t *testing.T) {
	cases := []struct {
		start, end string
		periods    int
		hours      float64
		short      bool
	}{
		{"10:00", "11:00", 6, 1, false},
		{"10:05", "11:00", 6, 55.0 / 60, false},
		{"10:00", "10:05", 1, 5.0 / 60, true},
		{"10:00", "10:50", 5, 50.0 / 60, false},
		{"10:03", "10:13", 2, 10.0 / 60, false},
	}
	for _, c := range cases {
		w := NewWindow(at(t, c.start), at(t, c.end), 10)
		if w.Periods != c.periods || w.Short != c.short || w.Hours != c.hours {
			t.Errorf("%s-%s: periods %d short %v hours %v; want %d %v %v",
				c.start, c.end, w.Periods, w.Short, w.Hours, c.periods, c.short, c.hours)
		}
	}
}

func TestPeriodCounts(t *testing.T) {
	w := NewWindow(at(t, "10:00"), at(t, "10:30"), 10)
	times := []time.Time{at(t, "09:59:59"), at(t, "10:00"), at(t, "10:09:59"),
		at(t, "10:10"), at(t, "10:29:59"), at(t, "10:30")}
	if got, want := w.periodCounts(times), []int{2, 1, 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("periodCounts = %v, want %v", got, want)
	}
}

func TestRankTags(t *testing.T) {
	anns := []Annun{{Tag: "B"}, {Tag: "A"}, {Tag: "C"}, {Tag: "B"}, {Tag: "C"}}
	want := []TagCount{{"B", 2}, {"C", 2}, {"A", 1}}
	if got := rankTags(anns); !reflect.DeepEqual(got, want) {
		t.Errorf("rankTags = %v, want %v", got, want)
	}
}

func TestSecondsDuration(t *testing.T) {
	cases := []struct {
		s    float64
		want time.Duration
	}{
		{60, time.Minute},
		{0.5, 500 * time.Millisecond},
		{1e-7, 0},
		{24 * 3600, 24 * time.Hour},
	}
	for _, c := range cases {
		if got := secondsDuration(c.s); got != c.want {
			t.Errorf("secondsDuration(%v) = %v, want %v", c.s, got, c.want)
		}
	}
}
