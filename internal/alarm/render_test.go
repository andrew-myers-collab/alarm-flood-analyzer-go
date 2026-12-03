package alarm

import (
	"testing"
	"time"
)

func TestPyRepr(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{100, "100.0"},
		{0, "0.0"},
		{2.782608695652174, "2.782608695652174"},
		{0.1984126984126984, "0.1984126984126984"},
		{0.00012, "0.00012"},
		{0.00001, "1e-05"},
	}
	for _, c := range cases {
		if got := pyRepr(c.in); got != c.want {
			t.Errorf("pyRepr(%v) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestPyG(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{6, "6"}, {12, "12"}, {2.5, "2.5"}, {7.5, "7.5"}, {1234567, "1.23457e+06"}, {0.1, "0.1"},
	}
	for _, c := range cases {
		if got := pyG(c.in); got != c.want {
			t.Errorf("pyG(%v) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestCSVLine(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{[]string{"a", "b"}, "a,b"},
		{[]string{"a,b", "c"}, `"a,b",c`},
		{[]string{`say "hi"`}, `"say ""hi"""`},
		{[]string{"", " x"}, ", x"},
	}
	for _, c := range cases {
		if got := csvLine(c.in...); got != c.want {
			t.Errorf("csvLine(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestStatusText(t *testing.T) {
	cases := []struct {
		m    Metric
		want string
	}{
		{Metric{Status: "within"}, "within guidance"},
		{Metric{Status: "within", Band: "manageable"}, "within guidance (manageable)"},
		{Metric{Status: "exceeds"}, "exceeds guidance"},
		{Metric{Status: "info"}, ""},
		{Metric{Status: "n/a"}, "n/a"},
	}
	for _, c := range cases {
		if got := statusText(c.m); got != c.want {
			t.Errorf("statusText(%+v) = %q, want %q", c.m, got, c.want)
		}
	}
}

func TestSpanText(t *testing.T) {
	cases := []struct {
		start, end time.Time
		want       string
	}{
		{at(t, "10:00"), at(t, "10:40"), "2026-11-03 10:00-10:40"},
		{at(t, "23:50"), at(t, "23:50").Add(20 * time.Minute), "2026-11-03 23:50-2026-11-04 00:10"},
	}
	for _, c := range cases {
		if got := spanText(Episode{Start: Stamp{c.start}, End: Stamp{c.end}}); got != c.want {
			t.Errorf("spanText = %s, want %s", got, c.want)
		}
	}
}

func TestStampJSON(t *testing.T) {
	b, err := Stamp{at(t, "10:00")}.MarshalJSON()
	if err != nil || string(b) != `"2026-11-03T10:00:00.000-06:00"` {
		t.Errorf("got %s %v", b, err)
	}
}
