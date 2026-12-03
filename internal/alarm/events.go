// Package alarm computes alarm load metrics (AFM01 to AFM11) from HMI alarm event logs.
package alarm

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Header is the required first row of each log file.
var Header = []string{"timestamp", "console", "tag", "priority", "event", "message"}

// Event is one valid row of an alarm event log.
type Event struct {
	TS       time.Time
	Console  string
	Tag      string
	Priority string // HIGH, MEDIUM, or LOW
	Kind     string // ACT, RTN, or ACK
	Message  string
	File     string
	Line     int
}

// Finding is a data finding (ALG001 to ALG004). File is empty and Line is 0
// when the finding does not belong to one row.
type Finding struct {
	Code     string
	Severity string
	File     string
	Line     int
	Message  string
}

// Input is one log file: a display name and its bytes.
type Input struct {
	Name string
	Data []byte
}

var priorities = map[string]bool{"HIGH": true, "MEDIUM": true, "LOW": true}
var kinds = map[string]bool{"ACT": true, "RTN": true, "ACK": true}

var clockLayouts = []string{"15:04:05", "15:04", "15"}
var zoneLayouts = []string{"Z07:00", "Z0700", "Z07"}

// ParseTime reads an ISO 8601 timestamp. It reports whether the text has an
// offset. Fractional seconds are kept to the microsecond.
func ParseTime(text string) (t time.Time, zoned bool, err error) {
	s := strings.TrimSpace(text)
	if len(s) > 10 && s[10] == ' ' {
		s = s[:10] + "T" + s[11:]
	}
	for _, c := range clockLayouts {
		for _, z := range zoneLayouts {
			if t, err := time.Parse("2006-01-02T"+c+z, s); err == nil {
				return t.Truncate(time.Microsecond), true, nil
			}
		}
	}
	for _, c := range clockLayouts {
		if t, err := time.Parse("2006-01-02T"+c, s); err == nil {
			return t.Truncate(time.Microsecond), false, nil
		}
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, false, nil
	}
	return time.Time{}, false, fmt.Errorf("bad timestamp '%s'", text)
}

type rawRow struct {
	ev        Event
	fileIndex int
}

func headerOK(row []string) bool {
	if len(row) != len(Header) {
		return false
	}
	for i, h := range row {
		if strings.ToLower(strings.TrimSpace(h)) != Header[i] {
			return false
		}
	}
	return true
}

// checkRow returns the event of a row, or the reason the row is skipped.
func checkRow(row []string) (Event, string) {
	if len(row) < 5 {
		return Event{}, "row has fewer than 5 fields"
	}
	problem := ""
	ts, zoned, err := ParseTime(row[0])
	if err != nil || !zoned {
		problem = fmt.Sprintf("bad timestamp '%s'", row[0])
	}
	prio := strings.ToUpper(strings.TrimSpace(row[3]))
	kind := strings.ToUpper(strings.TrimSpace(row[4]))
	console, tag := strings.TrimSpace(row[1]), strings.TrimSpace(row[2])
	switch {
	case problem != "":
	case !priorities[prio]:
		problem = fmt.Sprintf("bad priority '%s'", row[3])
	case !kinds[kind]:
		problem = fmt.Sprintf("bad event '%s'", row[4])
	case console == "" || tag == "":
		problem = "empty console or tag"
	}
	if problem != "" {
		return Event{}, problem
	}
	return Event{TS: ts, Console: console, Tag: tag, Priority: prio, Kind: kind,
		Message: strings.Join(row[5:], ",")}, ""
}

func readFile(in Input, fileIndex int, rows *[]rawRow, findings *[]Finding) error {
	name := filepath.Base(in.Name)
	data := bytes.TrimPrefix(in.Data, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(data) {
		return fmt.Errorf("%s: file is not valid UTF-8", name)
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	head, err := r.Read()
	if errors.Is(err, io.EOF) || (err == nil && !headerOK(head)) {
		return fmt.Errorf("%s: header must be %s", name, strings.Join(Header, ","))
	}
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		line, _ := r.FieldPos(len(row) - 1)
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		ev, problem := checkRow(row)
		if problem != "" {
			*findings = append(*findings, Finding{"ALG001", "error", name, line, problem + "; row skipped"})
			continue
		}
		ev.File, ev.Line = name, line
		*rows = append(*rows, rawRow{ev, fileIndex})
	}
}

// ReadLogs reads all inputs. It returns the events sorted by time, then file
// order, then line, and the ALG001 findings. All times move to the offset of
// the first valid row.
func ReadLogs(inputs []Input) ([]Event, []Finding, error) {
	var rows []rawRow
	var findings []Finding
	for i, in := range inputs {
		if err := readFile(in, i, &rows, &findings); err != nil {
			return nil, nil, err
		}
	}
	if len(rows) == 0 {
		return nil, findings, nil
	}
	_, offset := rows[0].ev.TS.Zone()
	zone := time.FixedZone("", offset)
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if !a.ev.TS.Equal(b.ev.TS) {
			return a.ev.TS.Before(b.ev.TS)
		}
		if a.fileIndex != b.fileIndex {
			return a.fileIndex < b.fileIndex
		}
		return a.ev.Line < b.ev.Line
	})
	events := make([]Event, len(rows))
	for i, r := range rows {
		events[i] = r.ev
		events[i].TS = r.ev.TS.In(zone)
	}
	return events, findings, nil
}
