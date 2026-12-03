package alarm

import (
	"fmt"
	"sort"
	"time"
)

// Annun is one counted annunciation (an ACT that starts an active state).
type Annun struct {
	TS       time.Time
	Tag      string
	Priority string
}

// Interval is one active span of a tag. Open is true when no RTN came.
type Interval struct {
	Tag   string
	Start time.Time
	End   time.Time
	Open  bool
}

type ackMark struct {
	TS  time.Time
	Tag string
	Act bool // true for ACT, false for ACK
}

// ConsoleState holds the state machine output for one console.
type ConsoleState struct {
	Annuns    []Annun
	Intervals []Interval
	acks      []ackMark
}

type tagKey struct{ console, tag string }

// RunState runs the per-tag state machine: inactive -> ACT -> active -> RTN -> inactive.
// ACK does not change the active state.
func RunState(events []Event) (map[string]*ConsoleState, []Finding) {
	consoles := map[string]*ConsoleState{}
	open := map[tagKey]time.Time{}
	var findings []Finding
	for _, e := range events {
		cs := consoles[e.Console]
		if cs == nil {
			cs = &ConsoleState{}
			consoles[e.Console] = cs
		}
		key := tagKey{e.Console, e.Tag}
		switch e.Kind {
		case "ACT":
			if _, active := open[key]; active {
				findings = append(findings, Finding{"ALG002", "warning", e.File, e.Line,
					fmt.Sprintf("ACT while active: %s %s; not counted", e.Console, e.Tag)})
				continue
			}
			open[key] = e.TS
			cs.Annuns = append(cs.Annuns, Annun{e.TS, e.Tag, e.Priority})
			cs.acks = append(cs.acks, ackMark{e.TS, e.Tag, true})
		case "RTN":
			start, active := open[key]
			if !active {
				findings = append(findings, Finding{"ALG003", "warning", e.File, e.Line,
					fmt.Sprintf("RTN while inactive: %s %s; ignored", e.Console, e.Tag)})
				continue
			}
			delete(open, key)
			cs.Intervals = append(cs.Intervals, Interval{Tag: e.Tag, Start: start, End: e.TS})
		default:
			cs.acks = append(cs.acks, ackMark{e.TS, e.Tag, false})
		}
	}
	keys := make([]tagKey, 0, len(open))
	for k := range open {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].console != keys[j].console {
			return keys[i].console < keys[j].console
		}
		return keys[i].tag < keys[j].tag
	})
	for _, k := range keys {
		cs := consoles[k.console]
		cs.Intervals = append(cs.Intervals, Interval{Tag: k.tag, Start: open[k], Open: true})
	}
	return consoles, findings
}

// unacknowledged counts tags whose last ACT or ACK before end is an ACT.
func (cs *ConsoleState) unacknowledged(end time.Time) int {
	last := map[string]bool{}
	for _, m := range cs.acks {
		if m.TS.Before(end) {
			last[m.Tag] = m.Act
		}
	}
	n := 0
	for _, act := range last {
		if act {
			n++
		}
	}
	return n
}
