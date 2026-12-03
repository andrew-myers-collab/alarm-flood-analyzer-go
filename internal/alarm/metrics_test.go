package alarm

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestRateStatusAndBand(t *testing.T) {
	cases := []struct {
		count  int
		th     string
		status string
		band   string
	}{
		{5, `{}`, "within", ""},
		{6, `{}`, "within", ""},
		{7, `{}`, "within", "manageable"},
		{12, `{}`, "within", "manageable"},
		{13, `{}`, "exceeds", ""},
		{13, `{"rate_per_hour_max": 20}`, "within", "manageable"},
	}
	for _, c := range cases {
		th, err := Merge(Defaults(), decode(t, c.th))
		if err != nil {
			t.Fatal(err)
		}
		cs := &ConsoleState{Annuns: annsAt(spread(t, c.count, "10:00", 60), "LOW")}
		m, _ := metricsOf(t, cs, "10:00", "11:00", th)
		if got := m["AFM01"]; got.Status != c.status || got.Band != c.band {
			t.Errorf("%d per hour %s: %s %q, want %s %q", c.count, c.th, got.Status, got.Band, c.status, c.band)
		}
	}
}

func TestPeakAndPeriodsInFlood(t *testing.T) {
	times := append(spread(t, 11, "10:00", 10), spread(t, 3, "10:20", 10)...)
	cs := &ConsoleState{Annuns: annsAt(times, "LOW")}
	m, r := metricsOf(t, cs, "10:00", "11:00", Defaults())
	if m["AFM03"].Value != 11 || m["AFM03"].Status != "exceeds" {
		t.Errorf("AFM03 %+v", m["AFM03"])
	}
	if pct := m["AFM04"].Value.(float64); math.Abs(pct-100.0/6) > 1e-12 || m["AFM04"].Status != "exceeds" {
		t.Errorf("AFM04 %v", pct)
	}
	if m["AFM05"].Value != 1 || r.Episodes[0].Minutes != 20 {
		t.Errorf("AFM05 %+v", m["AFM05"])
	}
}

func TestTopTenShareAndPriorityMix(t *testing.T) {
	var anns []Annun
	base := at(t, "10:00")
	for i := 0; i < 20; i++ {
		prio := "LOW"
		if i < 4 {
			prio = "HIGH"
		}
		anns = append(anns, Annun{base.Add(time.Duration(i) * time.Minute), "T" + string(rune('A'+i)), prio})
	}
	m, r := metricsOf(t, &ConsoleState{Annuns: anns}, "10:00", "11:00", Defaults())
	if m["AFM06"].Value != 50.0 || m["AFM06"].Status != "exceeds" {
		t.Errorf("AFM06 %+v", m["AFM06"])
	}
	if m["AFM10"].Display != "80.0/0.0/20.0" || m["AFM10"].Status != "exceeds" {
		t.Errorf("AFM10 %+v", m["AFM10"])
	}
	if m["AFM10"].Guidance != "targets 80/15/5 +-10" {
		t.Errorf("AFM10 guidance %q", m["AFM10"].Guidance)
	}
	if last := r.BadActors[len(r.BadActors)-1]; last.CumPct != 100 || last.Rank != 20 {
		t.Errorf("last bad actor %+v", last)
	}
}

func TestChatterMetric(t *testing.T) {
	var anns []Annun
	for _, s := range []string{"10:00:00", "10:00:10", "10:00:20", "10:30:00"} {
		anns = append(anns, Annun{at(t, s), "DEMO-PT-1.HI", "LOW"})
	}
	m, r := metricsOf(t, &ConsoleState{Annuns: anns}, "10:00", "11:00", Defaults())
	if m["AFM07"].Value != 1 || m["AFM07"].Detail != "DEMO-PT-1.HI (1 episodes)" || m["AFM07"].Status != "exceeds" {
		t.Errorf("AFM07 %+v", m["AFM07"])
	}
	if r.BadActors[0].ChatterEpisodes != 1 {
		t.Errorf("bad actor %+v", r.BadActors[0])
	}
}

func TestUnacknowledged(t *testing.T) {
	cs := &ConsoleState{acks: []ackMark{
		{at(t, "10:00"), "A", true}, {at(t, "10:01"), "A", false}, // acknowledged
		{at(t, "10:02"), "B", true},                               // not acknowledged
		{at(t, "10:03"), "C", true}, {at(t, "11:30"), "C", false}, // ACK after the window end
	}}
	if got := cs.unacknowledged(at(t, "11:00")); got != 2 {
		t.Errorf("got %d, want 2", got)
	}
}

func TestShortWindowAndEmptyConsole(t *testing.T) {
	m, _ := metricsOf(t, &ConsoleState{}, "10:00", "10:05", Defaults())
	for _, id := range []string{"AFM01", "AFM02", "AFM03", "AFM04", "AFM06", "AFM10"} {
		if m[id].Status != "n/a" || m[id].Value != nil {
			t.Errorf("%s %+v", id, m[id])
		}
	}
	if m["AFM05"].Status != "info" || m["AFM09"].Value != 0 {
		t.Errorf("AFM05 %+v AFM09 %+v", m["AFM05"], m["AFM09"])
	}
}

func TestAnalyzeOptions(t *testing.T) {
	data := csvText("2026-11-03T10:00:00-06:00,C1,T1,LOW,ACT,m", "2026-11-03T10:01:00-06:00,C2,T1,HIGH,ACT,m")
	in := []Input{{"x.csv", data}}
	cases := []struct {
		name    string
		opt     Options
		results int
		err     string
	}{
		{"all consoles", Options{}, 2, ""},
		{"one console", Options{Console: ptr("C2")}, 1, ""},
		{"unknown console", Options{Console: ptr("NOPE")}, 0, "not found"},
		{"end before start", Options{From: &TimeArg{at(t, "12:00"), true}, To: &TimeArg{at(t, "11:00"), true}}, 0, "must be after"},
	}
	for _, c := range cases {
		c.opt.Thresholds = Defaults()
		a, err := Analyze(in, c.opt)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: err %v", c.name, err)
			}
			continue
		}
		if err != nil || len(a.Results) != c.results {
			t.Errorf("%s: %v %d", c.name, err, len(a.Results))
			continue
		}
		if a.Window.Hours != 24 || a.Findings[0].Code != "ALG004" {
			t.Errorf("%s: window %v findings %v", c.name, a.Window.Hours, a.Findings)
		}
	}
}

func TestAnalyzeNaiveLimitUsesLogOffset(t *testing.T) {
	data := csvText("2026-11-03T10:00:00-06:00,C1,T1,LOW,ACT,m")
	naive, _, _ := ParseTime("2026-11-03T10:30:00")
	a, err := Analyze([]Input{{"x.csv", data}}, Options{Thresholds: Defaults(), To: &TimeArg{naive, false}})
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Window.End.Format(isoMillis); got != "2026-11-03T10:30:00.000-06:00" {
		t.Errorf("window end %s", got)
	}
}

func TestAnalyzeNoValidEvents(t *testing.T) {
	a, err := Analyze([]Input{{"x.csv", csvText("bad,C1,T1,LOW,ACT,m")}}, Options{Thresholds: Defaults()})
	if err != nil || a.Window != nil || len(a.Results) != 0 || !a.HasError() {
		t.Fatalf("%v %+v", err, a)
	}
	if got := Report(a, "text"); !strings.HasPrefix(got, "no valid alarm events") {
		t.Errorf("report %q", got)
	}
}

func ptr(s string) *string { return &s }
