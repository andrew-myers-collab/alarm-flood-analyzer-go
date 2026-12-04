# alarm-flood-analyzer-go

[![ci](https://github.com/andrew-myers-collab/alarm-flood-analyzer-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/alarm-flood-analyzer-go/actions/workflows/ci.yml)

Operators miss the important alarm when a console shows hundreds of alarms an hour, when one tag chatters, or when alarms stand for days. Few sites measure this. This tool reads HMI alarm event logs (CSV) and computes alarm rates, floods, chattering, stale and standing alarms, priority mix, and the top bad actors. It compares each metric with a configurable threshold. The default thresholds are in the style of public alarm management guidance.

This is a Go port of the Python project `alarm-flood-analyzer`. The rules, metric IDs (AFM01 to AFM11), finding codes (ALG001 to ALG004), rounding, output formats, and exit codes are the same. Golden files made with the original check the port.

## Quick start

Go 1.22 or later. Standard library only.

```
go run . demo
go run . report samples/week.csv
go run . floods samples/week.csv --format json
go run . badactors samples/week.csv --top 10
go run . check samples/defects.csv
go test ./...
```

Common options: `LOG.csv [LOG2.csv ...] [--console NAME] [--from TS] [--to TS] [--thresholds FILE.json] [--format text|json|csv]`. Options can come before or after the log files.

| Command | Output | Exit code |
|---|---|---|
| `report` | Each metric per console with value, threshold, and status | 0 all within, 1 any `exceeds` or any data error, 2 usage or file error |
| `floods` | Each flood episode: console, start, end, minutes, annunciations, peak, top 3 tags | 0 |
| `badactors [--top 10]` | Tag, annunciations, % of all, cumulative %, chatter episodes | 0 |
| `check` | Data findings only | 0, or 1 on any data error |
| `demo` | `report` and `floods` on the built-in synthetic week | 0 |

## Metrics

All metrics are per console. A period is a fixed 10-minute span aligned to the clock.

| ID | Formula | Default threshold |
|---|---|---|
| AFM01 | annunciations / window hours | <= 6 per hour; `exceeds` above 12 |
| AFM02 | annunciations / periods | shown only |
| AFM03 | peak annunciations in one period | <= 10 |
| AFM04 | periods with >= 10 annunciations / periods x 100 | <= 1.0% |
| AFM05 | flood episodes (start at 10 in a period, end after a period under 5) | listed only |
| AFM06 | annunciations of the 10 most frequent tags / all x 100 | <= 5.0% |
| AFM07 | tags with >= 3 annunciations inside 60 s | none |
| AFM08 | tags active more than 24 h, counted per calendar day | <= 5 per day |
| AFM09 | tags active at each whole hour (max and mean) | max <= 10 |
| AFM10 | % of annunciations per priority | 80 / 15 / 5, +-10 points |
| AFM11 | tags with an ACT and no later ACK at window end | shown only |

The defaults are in the style of ANSI/ISA-18.2-2016, IEC 62682:2022 (Edition 2.0), and EEMUA Publication 191 (Third Edition). The tool makes no conformance claim. Every threshold can be changed in a thresholds JSON file. Keys: `period_minutes`, `flood_start`, `flood_end`, `rate_per_hour_acceptable`, `rate_per_hour_max`, `max_per_period`, `pct_periods_in_flood`, `top10_share_pct`, `chatter_count`, `chatter_window_s`, `stale_hours`, `stale_max`, `standing_max`, `priority_targets`, `priority_tolerance_pct`. All keys are optional.

## Event log format

Header: `timestamp,console,tag,priority,event,message`.

```
2026-11-03T10:02:11.250-06:00,AREA-1,DEMO-PT-101.HI,HIGH,ACT,Reactor pressure high
```

- `timestamp`: ISO 8601 with an offset. Milliseconds are allowed.
- `priority`: `HIGH`, `MEDIUM`, or `LOW`.
- `event`: `ACT` (annunciated), `RTN` (returns to normal), or `ACK` (acknowledged).

| Code | Level | Meaning |
|---|---|---|
| ALG001 | error | Bad timestamp, priority, or event. The row is skipped. |
| ALG002 | warning | ACT while the tag is already active. Not counted. |
| ALG003 | warning | RTN while the tag is inactive. Ignored. |
| ALG004 | info | Tag state at log start is unknown. The tool assumes inactive. |

## Sample output

From `go run . report samples/week.csv` (exit code 1):

```
console AREA-1   window 7.0 days   annunciations 575
AFM01  rate per hour             3.4            guidance <= 6 (max 12)            within guidance
AFM02  average per 10 min        0.6
AFM03  peak per 10 min           25             guidance <= 10                    exceeds guidance
AFM04  periods in flood          0.2%           guidance <= 1.0%                  within guidance
AFM05  flood episodes            1              2026-11-04 10:00-10:40, 54 alarms
AFM06  top-10 share              22.3%          guidance <= 5.0%                  exceeds guidance
AFM07  chattering tags           1              DEMO-PT-101.HI (3 episodes)       exceeds guidance
AFM08  stale alarms (max/day)    1              guidance <= 5                     within guidance
AFM09  standing alarms (max)     4              guidance <= 10  mean 1.5          within guidance
AFM10  priority mix % L/M/H      77.9/13.9/8.2  targets 80/15/5 +-10              within guidance
AFM11  unacknowledged at end     58

console AREA-2   window 7.0 days   annunciations 774
AFM01  rate per hour             4.6            guidance <= 6 (max 12)            within guidance
AFM02  average per 10 min        0.8
AFM03  peak per 10 min           6              guidance <= 10                    within guidance
AFM04  periods in flood          0.0%           guidance <= 1.0%                  within guidance
AFM05  flood episodes            0
AFM06  top-10 share              51.0%          guidance <= 5.0%                  exceeds guidance
AFM07  chattering tags           0                                                within guidance
AFM08  stale alarms (max/day)    0              guidance <= 5                     within guidance
AFM09  standing alarms (max)     12             guidance <= 10  mean 0.6          exceeds guidance
AFM10  priority mix % L/M/H      46.6/11.4/42.0 targets 80/15/5 +-10              exceeds guidance
AFM11  unacknowledged at end     16

data findings: 0 errors, 0 warnings, 1 info (run check for detail)
Metrics follow the style of public alarm management guidance. This is not a conformance assessment.
```

## Design notes

- Layout. `main.go` holds the command line and the demo. `internal/alarm` holds the logic: `events.go` (CSV and timestamps), `state.go` (per-tag state machine), `periods.go` (window and fixed periods), `episodes.go` (floods, chatter, stale, standing), `metrics.go` (AFM01 to AFM11), `render.go` (text, JSON, CSV).
- Time. All times move to the offset of the first valid row, as in the original. Times keep microsecond precision. Period, day, and hour boundaries use the clock of that offset, not UTC.
- Integer division. Period and snapshot indexes use explicit floor and ceiling division of durations, so negative spans give the same result as in the original.
- Fixed periods. AFM03 and AFM04 use fixed periods aligned to the clock. Empty periods count. The window is `[start, end)`.
- Episode rule. A flood episode starts at the first period with 10 or more annunciations. It ends at the end of the first later period with fewer than 5. The closing period is part of the episode.
- Only RTN ends the active state. ACK does not.
- CSV numbers. Float values in CSV output use the same text as Python `repr`, so CSV output matches the original in the golden cases.
- Golden tests. `golden/cases.json` lists 22 command lines. Each output file in `golden/` came from the original on the same input. `TestGolden` runs each command line and compares the result: JSON after the numbers are rounded to 9 decimal places, text and CSV line for line. The tests are table-driven.

## Differences from the original

- No sample generator. The original has `tools/gen_samples.py` (seeded Python random numbers). The port uses copies of its synthetic output in `samples/` and `golden/`.
- JSON key order. Go writes map keys in sorted order. Values and structure are the same. Numbers that Python writes as `1.0` appear as `1`.
- New `demo` command, because a Go program needs one command for the demo. It prints `report` and `floods` for the built-in sample and exits 0.
- Error text for usage and file errors is different. The exit code (2) is the same.
- Option names must be complete. The original also accepts a short prefix such as `--form`.
- Timestamps: the port reads the ISO 8601 forms that the logs use (date, `T` or space, `HH`, `HH:MM`, or `HH:MM:SS` with a fraction, offset `Z`, `+HH`, `+HHMM`, or `+HH:MM`). Python accepts some other rare forms.

## Limits

- No shelving, suppression, or out-of-service states.
- The tool assumes every tag is inactive at the first timestamp of the log.
- Use one offset per file. All timestamps move to the offset of the first valid row.
- Acknowledgement time is not measured. AFM11 is a count only.
- The tool does not give root cause, setpoint advice, or priority advice.
- No live HMI or historian connection. CSV files only.
- Statuses compare numbers with thresholds. They are not a conformance assessment.

All data is synthetic.

## License

MIT. See [LICENSE](LICENSE).
