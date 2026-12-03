package alarm

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseTime(t *testing.T) {
	cases := []struct {
		in    string
		zoned bool
		ok    bool
		want  string // UTC, empty to skip
	}{
		{"2026-11-03T10:02:11.250-06:00", true, true, "2026-11-03T16:02:11.25Z"},
		{"2026-11-03T16:02:11Z", true, true, "2026-11-03T16:02:11Z"},
		{" 2026-11-03 10:02:11-06:00 ", true, true, "2026-11-03T16:02:11Z"},
		{"2026-11-03T10:02-0600", true, true, "2026-11-03T16:02:00Z"},
		{"2026-11-03T10:02:11.1234567-06:00", true, true, "2026-11-03T16:02:11.123456Z"},
		{"2026-11-03T10:02:11", false, true, ""},
		{"2026-11-03", false, true, ""},
		{"not-a-time", false, false, ""},
		{"2026-13-03T10:00:00-06:00", false, false, ""},
	}
	for _, c := range cases {
		got, zoned, err := ParseTime(c.in)
		if (err == nil) != c.ok || (c.ok && zoned != c.zoned) {
			t.Errorf("ParseTime(%q): zoned %v err %v", c.in, zoned, err)
			continue
		}
		if c.want != "" && got.UTC().Format(time.RFC3339Nano) != c.want {
			t.Errorf("ParseTime(%q) = %s, want %s", c.in, got.UTC().Format(time.RFC3339Nano), c.want)
		}
	}
}

func TestCheckRow(t *testing.T) {
	ok := "2026-11-03T10:00:00-06:00"
	cases := []struct {
		row     []string
		problem string
	}{
		{[]string{ok, "A", "T", "low", " act ", "m"}, ""},
		{[]string{ok, "A", "T", "LOW"}, "row has fewer than 5 fields"},
		{[]string{"2026-11-03T10:00:00", "A", "T", "LOW", "ACT"}, "bad timestamp '2026-11-03T10:00:00'"},
		{[]string{ok, "A", "T", "URGENT", "ACT"}, "bad priority 'URGENT'"},
		{[]string{ok, "A", "T", "LOW", "CLEAR"}, "bad event 'CLEAR'"},
		{[]string{ok, " ", "T", "LOW", "ACT"}, "empty console or tag"},
		{[]string{ok, "A", "", "LOW", "ACT"}, "empty console or tag"},
	}
	for _, c := range cases {
		if _, got := checkRow(c.row); got != c.problem {
			t.Errorf("checkRow(%v) = %q, want %q", c.row, got, c.problem)
		}
	}
	ev, _ := checkRow([]string{ok, "A", "T", "low", "act", "one", "two"})
	if ev.Priority != "LOW" || ev.Kind != "ACT" || ev.Message != "one,two" {
		t.Errorf("event %+v", ev)
	}
}

func TestReadLogsSortsAndMovesOffsets(t *testing.T) {
	a := csvText("2026-11-03T10:00:00-06:00,C1,T2,LOW,ACT,m", "2026-11-03T09:00:00-06:00,C1,T1,LOW,ACT,m")
	b := csvText("2026-11-03T15:00:00Z,C1,T3,LOW,ACT,m", "2026-11-03T16:00:00Z,C1,T4,LOW,ACT,m")
	events, findings, err := ReadLogs([]Input{{"dir/a.csv", a}, {"b.csv", b}})
	if err != nil || len(findings) != 0 {
		t.Fatal(err, findings)
	}
	var tags []string
	for _, e := range events {
		tags = append(tags, e.Tag+"@"+e.TS.Format("15:04-07:00"))
	}
	want := []string{"T1@09:00-06:00", "T3@09:00-06:00", "T2@10:00-06:00", "T4@10:00-06:00"}
	if !reflect.DeepEqual(tags, want) {
		t.Errorf("got %v, want %v", tags, want)
	}
	if events[0].File != "a.csv" || events[0].Line != 3 {
		t.Errorf("file %s line %d", events[0].File, events[0].Line)
	}
}

func TestReadLogsFileErrors(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"empty", nil, "header must be"},
		{"wrong header", []byte("time,console\n"), "header must be"},
		{"not UTF-8", []byte("timestamp,console,tag,priority,event,message\n\xff\n"), "UTF-8"},
	}
	for _, c := range cases {
		_, _, err := ReadLogs([]Input{{"x.csv", c.data}})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v", c.name, err)
		}
	}
}

func TestBOMAndCRLFGiveTheSameEvents(t *testing.T) {
	plain := csvText("2026-11-03T10:00:00-06:00,C1,T1,LOW,ACT,m", "", " , , , , ,",
		"2026-11-03T10:05:00-06:00,C1,T1,LOW,RTN,m")
	crlf := append([]byte{0xEF, 0xBB, 0xBF}, bytes.ReplaceAll(plain, []byte("\n"), []byte("\r\n"))...)
	e1, f1, err1 := ReadLogs([]Input{{"x.csv", plain}})
	e2, f2, err2 := ReadLogs([]Input{{"x.csv", crlf}})
	if err1 != nil || err2 != nil || len(f1)+len(f2) != 0 || len(e1) != 2 {
		t.Fatal(err1, err2, f1, f2, len(e1))
	}
	show := func(es []Event) []string {
		var out []string
		for _, e := range es {
			out = append(out, fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%d", e.TS.Format(isoMillis),
				e.Console, e.Tag, e.Priority, e.Kind, e.Message, e.File, e.Line))
		}
		return out
	}
	if !reflect.DeepEqual(show(e1), show(e2)) {
		t.Errorf("LF %v\nCRLF %v", show(e1), show(e2))
	}
	if e1[1].Line != 5 {
		t.Errorf("line %d, want 5", e1[1].Line)
	}
}

func TestRunState(t *testing.T) {
	ev := func(clock, tag, kind string) Event {
		return Event{TS: at(t, clock), Console: "C1", Tag: tag, Priority: "LOW", Kind: kind, File: "x.csv"}
	}
	events := []Event{
		ev("10:00", "A", "ACT"),
		ev("10:01", "A", "ACK"),
		ev("10:02", "A", "ACT"), // ALG002
		ev("10:03", "A", "RTN"),
		ev("10:04", "B", "RTN"), // ALG003
		ev("10:05", "B", "ACT"),
	}
	consoles, findings := RunState(events)
	cs := consoles["C1"]
	var codes []string
	for _, f := range findings {
		codes = append(codes, f.Code)
	}
	if !reflect.DeepEqual(codes, []string{"ALG002", "ALG003"}) {
		t.Errorf("codes %v", codes)
	}
	if len(cs.Annuns) != 2 || len(cs.Intervals) != 2 {
		t.Fatalf("annuns %d intervals %d", len(cs.Annuns), len(cs.Intervals))
	}
	if iv := cs.Intervals[0]; iv.Tag != "A" || !iv.End.Equal(at(t, "10:03")) || iv.Open {
		t.Errorf("first interval %+v", iv)
	}
	if iv := cs.Intervals[1]; iv.Tag != "B" || !iv.Open {
		t.Errorf("second interval %+v", iv)
	}
}
