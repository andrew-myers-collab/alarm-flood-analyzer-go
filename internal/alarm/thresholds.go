package alarm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
)

// Thresholds are the limits that each metric is compared with.
// The defaults follow the style of public alarm management guidance.
type Thresholds struct {
	PeriodMinutes         int                `json:"period_minutes"`
	FloodStart            int                `json:"flood_start"`
	FloodEnd              int                `json:"flood_end"`
	RatePerHourAcceptable float64            `json:"rate_per_hour_acceptable"`
	RatePerHourMax        float64            `json:"rate_per_hour_max"`
	MaxPerPeriod          float64            `json:"max_per_period"`
	PctPeriodsInFlood     float64            `json:"pct_periods_in_flood"`
	Top10SharePct         float64            `json:"top10_share_pct"`
	ChatterCount          int                `json:"chatter_count"`
	ChatterWindowS        float64            `json:"chatter_window_s"`
	StaleHours            float64            `json:"stale_hours"`
	StaleMax              int                `json:"stale_max"`
	StandingMax           int                `json:"standing_max"`
	PriorityTargets       map[string]float64 `json:"priority_targets"`
	PriorityTolerancePct  float64            `json:"priority_tolerance_pct"`
}

// Defaults returns a new copy of the default thresholds.
func Defaults() Thresholds {
	return Thresholds{
		PeriodMinutes: 10, FloodStart: 10, FloodEnd: 5,
		RatePerHourAcceptable: 6, RatePerHourMax: 12, MaxPerPeriod: 10,
		PctPeriodsInFlood: 1.0, Top10SharePct: 5.0,
		ChatterCount: 3, ChatterWindowS: 60,
		StaleHours: 24, StaleMax: 5, StandingMax: 10,
		PriorityTargets:      map[string]float64{"LOW": 80, "MEDIUM": 15, "HIGH": 5},
		PriorityTolerancePct: 10,
	}
}

func (th Thresholds) clone() Thresholds {
	out := th
	out.PriorityTargets = map[string]float64{}
	for k, v := range th.PriorityTargets {
		out.PriorityTargets[k] = v
	}
	return out
}

func number(key string, value any, whole bool) (float64, error) {
	f, ok := value.(float64)
	if !ok || f < 0 {
		return 0, fmt.Errorf("threshold '%s' must be a number >= 0", key)
	}
	if whole && f != math.Trunc(f) {
		return 0, fmt.Errorf("threshold '%s' must be a whole number", key)
	}
	return f, nil
}

// Merge returns a copy of base with the values of a decoded JSON object applied.
func Merge(base Thresholds, data any) (Thresholds, error) {
	obj, ok := data.(map[string]any)
	if !ok {
		return base, fmt.Errorf("thresholds file must hold a JSON object")
	}
	th := base.clone()
	ints := map[string]*int{
		"period_minutes": &th.PeriodMinutes, "flood_start": &th.FloodStart,
		"flood_end": &th.FloodEnd, "chatter_count": &th.ChatterCount,
		"stale_max": &th.StaleMax, "standing_max": &th.StandingMax,
	}
	floats := map[string]*float64{
		"rate_per_hour_acceptable": &th.RatePerHourAcceptable, "rate_per_hour_max": &th.RatePerHourMax,
		"max_per_period": &th.MaxPerPeriod, "pct_periods_in_flood": &th.PctPeriodsInFlood,
		"top10_share_pct": &th.Top10SharePct, "chatter_window_s": &th.ChatterWindowS,
		"stale_hours": &th.StaleHours, "priority_tolerance_pct": &th.PriorityTolerancePct,
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := obj[key]
		if p, ok := ints[key]; ok {
			f, err := number(key, value, true)
			if err != nil {
				return base, err
			}
			*p = int(f)
			continue
		}
		if p, ok := floats[key]; ok {
			f, err := number(key, value, false)
			if err != nil {
				return base, err
			}
			*p = f
			continue
		}
		if key != "priority_targets" {
			return base, fmt.Errorf("unknown threshold '%s'", key)
		}
		targets, ok := value.(map[string]any)
		if !ok {
			return base, fmt.Errorf("'priority_targets' must be an object")
		}
		for prio, target := range targets {
			if _, known := th.PriorityTargets[prio]; !known {
				return base, fmt.Errorf("unknown priority '%s' in 'priority_targets'", prio)
			}
			f, err := number(prio, target, false)
			if err != nil {
				return base, err
			}
			th.PriorityTargets[prio] = f
		}
	}
	if th.PeriodMinutes < 1 || th.PeriodMinutes > 1440 {
		return base, fmt.Errorf("'period_minutes' must be from 1 to 1440")
	}
	if th.ChatterCount < 2 {
		return base, fmt.Errorf("'chatter_count' must be 2 or more")
	}
	return th, nil
}

// LoadThresholds reads a thresholds JSON file. Missing keys keep their defaults.
func LoadThresholds(path string) (Thresholds, error) {
	raw, err := os.ReadFile(path)
	var data any
	if err == nil {
		err = json.Unmarshal(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}), &data)
	}
	if err != nil {
		return Thresholds{}, fmt.Errorf("cannot read thresholds file %s: %v", path, err)
	}
	return Merge(Defaults(), data)
}
