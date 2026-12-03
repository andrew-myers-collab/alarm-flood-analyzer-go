// Command alarm-flood-analyzer-go reads HMI alarm event logs (CSV) and reports
// alarm rates, floods, chattering, stale and standing alarms, priority mix,
// and bad actors.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"example.com/alarm-flood-analyzer-go/internal/alarm"
)

//go:embed samples/week.csv
var sampleWeek []byte

const usage = `usage: alarm-flood-analyzer-go COMMAND LOG.csv [LOG2.csv ...] [options]

commands:
  report      metrics per console        (exit 0 all within, 1 any exceeds or data error)
  floods      list flood episodes        (exit 0)
  badactors   top tags to fix first      (exit 0; option --top N, default 10)
  check       data findings only         (exit 0, or 1 on any data error)
  demo        run report and floods on the built-in synthetic sample

options:
  --console NAME   --from TS   --to TS   --thresholds FILE.json   --format text|json|csv
Usage and file errors exit 2.`

type cliArgs struct {
	command    string
	logs       []string
	console    *string
	from, to   *alarm.TimeArg
	thresholds string
	format     string
	top        int
	help       bool
}

var commands = map[string]bool{"report": true, "floods": true, "badactors": true, "check": true}

func parseTimeArg(text string) (*alarm.TimeArg, error) {
	t, zoned, err := alarm.ParseTime(text)
	if err != nil {
		return nil, err
	}
	return &alarm.TimeArg{Time: t, Zoned: zoned}, nil
}

// parseArgs reads the command line. Options can come before or after the logs.
func parseArgs(args []string) (cliArgs, error) {
	a := cliArgs{format: "text", top: 10}
	if len(args) == 0 {
		return a, errors.New("a command is required")
	}
	if args[0] == "-h" || args[0] == "--help" {
		a.help = true
		return a, nil
	}
	a.command = args[0]
	if !commands[a.command] {
		return a, fmt.Errorf("unknown command '%s'", a.command)
	}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			if arg == "-h" {
				a.help = true
				return a, nil
			}
			a.logs = append(a.logs, arg)
			continue
		}
		name, value, inline := strings.Cut(arg, "=")
		if name == "--help" {
			a.help = true
			return a, nil
		}
		if !inline {
			if i+1 >= len(args) {
				return a, fmt.Errorf("option %s needs a value", name)
			}
			i++
			value = args[i]
		}
		var err error
		switch name {
		case "--console":
			a.console = &value
		case "--from":
			a.from, err = parseTimeArg(value)
		case "--to":
			a.to, err = parseTimeArg(value)
		case "--thresholds":
			a.thresholds = value
		case "--format":
			if value != "text" && value != "json" && value != "csv" {
				err = fmt.Errorf("--format must be text, json, or csv")
			}
			a.format = value
		case "--top":
			if a.command != "badactors" {
				err = fmt.Errorf("unrecognized option %s", name)
			} else if a.top, err = strconv.Atoi(value); err != nil {
				err = fmt.Errorf("--top needs a whole number, not '%s'", value)
			}
		default:
			err = fmt.Errorf("unrecognized option %s", name)
		}
		if err != nil {
			return a, err
		}
	}
	if len(a.logs) == 0 {
		return a, errors.New("at least one LOG.csv is required")
	}
	return a, nil
}

// render returns the text of a command and its exit code.
func render(command, format string, top int, an *alarm.Analysis) (string, int) {
	failed := 0
	if an.HasError() {
		failed = 1
	}
	switch command {
	case "report":
		if an.Exceeds() {
			failed = 1
		}
		return alarm.Report(an, format), failed
	case "floods":
		return alarm.Floods(an, format), 0
	case "badactors":
		return alarm.BadActors(an, format, top), 0
	}
	return alarm.Check(an, format), failed
}

// run executes one command and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "demo" {
		return demo(stdout)
	}
	a, err := parseArgs(args)
	if a.help {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s\nerror: %v\n", usage, err)
		return 2
	}
	if a.command == "badactors" && a.top < 1 {
		fmt.Fprintln(stderr, "error: --top must be 1 or more")
		return 2
	}
	th := alarm.Defaults()
	if a.thresholds != "" {
		if th, err = alarm.LoadThresholds(a.thresholds); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
	}
	inputs := make([]alarm.Input, len(a.logs))
	for i, path := range a.logs {
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		inputs[i] = alarm.Input{Name: path, Data: data}
	}
	an, err := alarm.Analyze(inputs, alarm.Options{Console: a.console, From: a.from, To: a.to, Thresholds: th})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	text, code := render(a.command, a.format, a.top, an)
	fmt.Fprintln(stdout, text)
	return code
}

// demo runs report and floods on the built-in synthetic week of alarms.
func demo(stdout io.Writer) int {
	an, err := alarm.Analyze([]alarm.Input{{Name: "samples/week.csv", Data: sampleWeek}},
		alarm.Options{Thresholds: alarm.Defaults()})
	if err != nil {
		fmt.Fprintf(stdout, "error: %v\n", err)
		return 2
	}
	text, code := render("report", "text", 10, an)
	fmt.Fprintf(stdout, "$ alarm-flood-analyzer-go report samples/week.csv   (exit code %d)\n%s\n\n", code, text)
	text, _ = render("floods", "text", 10, an)
	fmt.Fprintf(stdout, "$ alarm-flood-analyzer-go floods samples/week.csv   (exit code 0)\n%s\n", text)
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
