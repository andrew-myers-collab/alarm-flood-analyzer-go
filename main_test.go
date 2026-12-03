package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

type goldenCase struct {
	Name string   `json:"name"`
	Args []string `json:"args"`
	Exit int      `json:"exit"`
}

// roundNumbers rounds every number to 9 decimal places, so the comparison
// does not depend on the last bit of a float.
func roundNumbers(v any) any {
	switch x := v.(type) {
	case float64:
		return math.Round(x*1e9) / 1e9
	case []any:
		for i := range x {
			x[i] = roundNumbers(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = roundNumbers(x[k])
		}
	}
	return v
}

func decodeJSON(t *testing.T, text string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("bad JSON: %v\n%s", err, text)
	}
	return roundNumbers(v)
}

func normalize(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

// TestGolden compares the port with the output of the original on the same input.
func TestGolden(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("golden", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []goldenCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 3 {
		t.Fatalf("only %d golden cases", len(cases))
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			matches, _ := filepath.Glob(filepath.Join("golden", c.Name+".*"))
			if len(matches) != 1 {
				t.Fatalf("expected one output file, found %v", matches)
			}
			want, err := os.ReadFile(matches[0])
			if err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			if code := run(c.Args, &out, &errOut); code != c.Exit {
				t.Errorf("exit code %d, want %d (stderr %s)", code, c.Exit, errOut.String())
			}
			if strings.HasSuffix(matches[0], ".json") {
				got, exp := decodeJSON(t, out.String()), decodeJSON(t, string(want))
				if !reflect.DeepEqual(got, exp) {
					t.Errorf("JSON differs from the original\n got: %v\nwant: %v", got, exp)
				}
				return
			}
			if got, exp := normalize(out.String()), normalize(string(want)); got != exp {
				t.Errorf("output differs from the original\n--- got\n%s\n--- want\n%s", got, exp)
			}
		})
	}
}

func TestExitCodes(t *testing.T) {
	week := filepath.Join("golden", "week.csv")
	cases := []struct {
		name string
		args []string
		code int
	}{
		{"no arguments", nil, 2},
		{"no log", []string{"report"}, 2},
		{"unknown command", []string{"nothing", week}, 2},
		{"missing file", []string{"report", "missing.csv"}, 2},
		{"unknown console", []string{"report", week, "--console", "NOPE"}, 2},
		{"missing thresholds file", []string{"report", week, "--thresholds", "missing.json"}, 2},
		{"top 0", []string{"badactors", week, "--top", "0"}, 2},
		{"top not a number", []string{"badactors", week, "--top", "ten"}, 2},
		{"top on report", []string{"report", week, "--top", "3"}, 2},
		{"bad format", []string{"report", week, "--format", "xml"}, 2},
		{"bad from", []string{"report", week, "--from", "yesterday"}, 2},
		{"option without value", []string{"report", week, "--console"}, 2},
		{"end before start", []string{"report", week, "--from", "2026-11-05T00:00:00-06:00", "--to", "2026-11-04T00:00:00-06:00"}, 2},
		{"help", []string{"--help"}, 0},
		{"floods", []string{"floods", week}, 0},
		{"check clean file", []string{"check", week}, 0},
		{"check defects", []string{"check", filepath.Join("golden", "defects.csv")}, 1},
		{"report exceeds", []string{"report", week}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if got := run(c.args, &out, &errOut); got != c.code {
				t.Errorf("exit %d, want %d; stderr %s", got, c.code, errOut.String())
			}
		})
	}
}

func TestParseArgs(t *testing.T) {
	cases := []struct {
		args    []string
		format  string
		top     int
		logs    int
		console string
	}{
		{[]string{"report", "a.csv"}, "text", 10, 1, ""},
		{[]string{"report", "--format", "json", "a.csv", "b.csv"}, "json", 10, 2, ""},
		{[]string{"badactors", "a.csv", "--top=3", "--format=csv"}, "csv", 3, 1, ""},
		{[]string{"floods", "a.csv", "--console", "AREA-1"}, "text", 10, 1, "AREA-1"},
	}
	for _, c := range cases {
		a, err := parseArgs(c.args)
		if err != nil {
			t.Errorf("%v: %v", c.args, err)
			continue
		}
		console := ""
		if a.console != nil {
			console = *a.console
		}
		if a.format != c.format || a.top != c.top || len(a.logs) != c.logs || console != c.console {
			t.Errorf("%v: got %+v", c.args, a)
		}
	}
}

func TestDemo(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"demo"}, &out, &errOut); code != 0 {
		t.Fatalf("demo exit %d", code)
	}
	text := out.String()
	for _, want := range []string{"(exit code 1)", "AFM03  peak per 10 min", "54 alarms",
		"This is not a conformance assessment."} {
		if !strings.Contains(text, want) {
			t.Errorf("demo output has no %q", want)
		}
	}
	if !regexp.MustCompile(`AFM09  standing alarms \(max\)\s+12 `).MatchString(text) {
		t.Errorf("demo output has no AFM09 line with 12")
	}
}

// TestNoStandardClaims keeps claim words out of the repository text.
func TestNoStandardClaims(t *testing.T) {
	words := []string{"compl" + "iant", "conf" + "orms", "pa" + "ss"}
	pattern := regexp.MustCompile(`(?i)\b(` + strings.Join(words, "|") + `)\b`)
	exts := map[string]bool{".go": true, ".md": true, ".yml": true, ".json": true}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && path != "." && d.Name() != ".github" {
			return filepath.SkipDir
		}
		if d.IsDir() || !exts[filepath.Ext(path)] {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if m := pattern.Find(data); m != nil {
			t.Errorf("%s holds the word %q", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
