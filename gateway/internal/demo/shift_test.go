package demo

import (
	"testing"
	"time"
)

// G1 (plans/demo-account.md): Shift moves dates by whole days and times by
// days of wall clock in the zone; anything else stays.
func TestShift(t *testing.T) {
	zone, err := time.LoadLocation("America/Toronto")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		n       int
		in, out any
	}{
		{8, "2026-12-19", "2026-12-27"},
		{8, "2026-12-18T23:10:00-05:00", "2026-12-26T23:10:00-05:00"},
		{8, "2026-12-20T04:10:00Z", "2026-12-28T04:10:00Z"},
		// Wall clock across the end of daylight saving (2026-11-01).
		{7, "2026-10-30T23:00:00-04:00", "2026-11-06T23:00:00-05:00"},
		{8, "abc", "abc"},
		{8, "2026-13-40", "2026-13-40"},
		{8, "3f2a1c9e-5d4b-4c1a-9e7f-2b6d8a0c1e3f", "3f2a1c9e-5d4b-4c1a-9e7f-2b6d8a0c1e3f"},
		{8, 52.0, 52.0},
		{8, int64(25000), int64(25000)},
	} {
		if got := Shift(c.in, zone, c.n); got != c.out {
			t.Errorf("Shift(%v, %d) = %v, want %v", c.in, c.n, got, c.out)
		}
	}
	// Inside a document, as the snapshot's lines hold them.
	doc := map[string]any{"day": "2026-12-19", "id": "sleep-2026-12-19", "score": 80.0,
		"heart_rate": map[string]any{"timestamp": "2026-12-18T23:10:00-05:00", "items": []any{55.0, nil}}}
	got, ok := Shift(doc, zone, 8).(map[string]any)
	if !ok {
		t.Fatalf("Shift(doc) is %T, want map[string]any", Shift(doc, zone, 8))
	}
	if got["day"] != "2026-12-27" || got["id"] != "sleep-2026-12-19" || got["score"] != 80.0 {
		t.Errorf("Shift(doc) = %v", got)
	}
	hr, _ := got["heart_rate"].(map[string]any)
	if hr == nil || hr["timestamp"] != "2026-12-26T23:10:00-05:00" {
		t.Errorf("Shift(doc).heart_rate = %v", got["heart_rate"])
	}
}
