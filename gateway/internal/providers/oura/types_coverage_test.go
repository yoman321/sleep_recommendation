package oura_test

import (
	"slices"
	"testing"

	"sleepplanner/gateway/internal/providers/oura"
)

// planTypes are the 19 Oura data types of plans/oura-ingest.md ("Data types"),
// copied from the plan, not read from types.go.
var planTypes = []string{
	// shape 1
	"sleep", "workout", "daily_sleep", "daily_readiness", "daily_activity",
	// shape 2
	"daily_spo2", "daily_stress", "daily_resilience", "daily_cardiovascular_age", "vO2_max",
	"session", "tag", "enhanced_tag", "rest_mode_period", "sleep_time", "ring_configuration", "personal_info",
	// shape 3
	"heartrate", "ring_battery_level",
}

// G8, first half: every type in types.go is one of the plan's 19, each once,
// and all 19 are there. The plan's "Sync" order: personal_info and
// ring_configuration first, the time series last.
func TestOuraTypesCoverPlan(t *testing.T) {
	if len(planTypes) != 19 {
		t.Fatalf("the test's own list has %d types, want 19", len(planTypes))
	}
	var names []string
	for _, dt := range oura.DataTypes {
		names = append(names, dt.Name)
		if !slices.Contains(planTypes, dt.Name) {
			t.Errorf("types.go has %q, which is not one of the plan's 19 types", dt.Name)
		}
		if got, ok := oura.LookupType(dt.Name); !ok || got.Name != dt.Name {
			t.Errorf("LookupType(%q) = %q, %v; want the type itself", dt.Name, got.Name, ok)
		}
	}
	for _, want := range planTypes {
		if n := countOf(names, want); n != 1 {
			t.Errorf("types.go has %q %d times, want once", want, n)
		}
	}
	if len(names) != 19 {
		t.Errorf("types.go has %d types, want 19: %v", len(names), names)
	}
	if len(names) >= 4 {
		if first := names[:2]; !slices.Equal(first, []string{"personal_info", "ring_configuration"}) {
			t.Errorf("first two types %v, want [personal_info ring_configuration]", first)
		}
		if last := sortedOf(names[len(names)-2:]); !slices.Equal(last, []string{"heartrate", "ring_battery_level"}) {
			t.Errorf("last two types %v, want heartrate and ring_battery_level", names[len(names)-2:])
		}
	}
}

func countOf(s []string, v string) int {
	n := 0
	for _, x := range s {
		if x == v {
			n++
		}
	}
	return n
}

func sortedOf(s []string) []string {
	c := slices.Clone(s)
	slices.Sort(c)
	return c
}
