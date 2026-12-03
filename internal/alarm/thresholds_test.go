package alarm

import (
	"encoding/json"
	"reflect"
	"testing"
)

func decode(t *testing.T, text string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMergeAccepts(t *testing.T) {
	cases := []struct {
		text  string
		check func(Thresholds) bool
	}{
		{`{}`, func(th Thresholds) bool { return reflect.DeepEqual(th, Defaults()) }},
		{`{"max_per_period": 30}`, func(th Thresholds) bool { return th.MaxPerPeriod == 30 }},
		{`{"flood_start": 12.0}`, func(th Thresholds) bool { return th.FloodStart == 12 }},
		{`{"rate_per_hour_acceptable": 2.5}`, func(th Thresholds) bool { return th.RatePerHourAcceptable == 2.5 }},
		{`{"priority_targets": {"HIGH": 20}}`, func(th Thresholds) bool {
			return th.PriorityTargets["HIGH"] == 20 && th.PriorityTargets["LOW"] == 80
		}},
	}
	for _, c := range cases {
		th, err := Merge(Defaults(), decode(t, c.text))
		if err != nil || !c.check(th) {
			t.Errorf("Merge(%s): %+v, %v", c.text, th, err)
		}
	}
}

func TestMergeRejects(t *testing.T) {
	cases := []string{
		`{"nope": 1}`,
		`{"flood_start": "ten"}`,
		`{"flood_start": 1.5}`,
		`{"flood_start": true}`,
		`{"max_per_period": -1}`,
		`{"priority_targets": {"URGENT": 1}}`,
		`{"priority_targets": 5}`,
		`{"chatter_count": 1}`,
		`{"period_minutes": 0}`,
		`{"period_minutes": 1441}`,
		`[1]`,
	}
	for _, text := range cases {
		if _, err := Merge(Defaults(), decode(t, text)); err == nil {
			t.Errorf("Merge(%s) gave no error", text)
		}
	}
}

func TestEveryDefaultKeyCanBeSet(t *testing.T) {
	raw, _ := json.Marshal(Defaults())
	var defaults map[string]any
	_ = json.Unmarshal(raw, &defaults)
	for key, value := range defaults {
		var changed any
		if m, ok := value.(map[string]any); ok {
			next := map[string]any{}
			for k, v := range m {
				next[k] = v.(float64) + 1
			}
			changed = next
		} else {
			changed = value.(float64) + 1
		}
		th, err := Merge(Defaults(), map[string]any{key: changed})
		if err != nil || reflect.DeepEqual(th, Defaults()) {
			t.Errorf("key %s: %v", key, err)
		}
	}
	if len(defaults) != 15 {
		t.Errorf("got %d keys, want 15", len(defaults))
	}
}

func TestMergeKeepsBase(t *testing.T) {
	base := Defaults()
	if _, err := Merge(base, decode(t, `{"priority_targets": {"LOW": 1}}`)); err != nil {
		t.Fatal(err)
	}
	if base.PriorityTargets["LOW"] != 80 {
		t.Errorf("Merge changed the base map")
	}
}
