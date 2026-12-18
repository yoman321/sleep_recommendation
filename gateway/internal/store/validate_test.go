package store

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestValidTZ(t *testing.T) {
	for _, ok := range []string{"UTC", "America/Toronto", "Europe/Paris", "+02:00", "-05:00", "+14:00"} {
		if err := validTZ("tz", ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "Local", "Mars/Base", "+2:00", "+15:00", "EST5EDT!"} {
		if err := validTZ("tz", bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestUTCRange(t *testing.T) {
	toronto, _ := time.LoadLocation("America/Toronto")
	start := time.Date(2026, 12, 10, 23, 0, 0, 0, toronto)
	end := start.Add(7 * time.Hour)
	if err := utcRange("start_at", &start, "end_at", &end); err != nil {
		t.Fatal(err)
	}
	if start.Location() != time.UTC || end.Location() != time.UTC {
		t.Errorf("times not converted to UTC: %v %v", start, end)
	}
	if start.Hour() != 4 {
		t.Errorf("23:00 Toronto should be 04:00 UTC, got %v", start)
	}
	if err := utcRange("start_at", &end, "end_at", &start); err == nil {
		t.Error("end before start accepted")
	}
}

func TestManualLogRules(t *testing.T) {
	base := func(kind string, v *float64) ManualLogInput {
		return ManualLogInput{Kind: kind, OccurredAt: time.Now(), TZ: "UTC", Value: v}
	}
	f := func(x float64) *float64 { return &x }

	in := base("rested_rating", f(4))
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	if in.Source != "api" || in.SourceID == "" {
		t.Errorf("defaults not applied: source=%q source_id=%q", in.Source, in.SourceID)
	}
	for _, bad := range []ManualLogInput{
		base("rested_rating", f(6)), base("rested_rating", f(3.5)), base("rested_rating", nil),
		base("alcohol", nil), base("note", nil), base("coffee", nil),
	} {
		if err := bad.Normalize(); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestJSONObject(t *testing.T) {
	for raw, wantNil := range map[string]bool{"": true, "null": true, " {} ": false, `{"a":1}`: false} {
		r := json.RawMessage(raw)
		if err := jsonObject("x", &r); err != nil {
			t.Errorf("%q rejected: %v", raw, err)
		}
		if (r == nil) != wantNil {
			t.Errorf("%q: nil=%v, want %v", raw, r == nil, wantNil)
		}
	}
	r := json.RawMessage(`[1]`)
	if err := jsonObject("x", &r); err == nil {
		t.Error("array accepted as object")
	}
}

// G8 (plans/recap-advice.md): settings.ai_advice is true or false when present.
// The ok cases pass before the check exists (jsonObject takes any object); the
// bad cases are the gate.
func TestUserSettingsAIAdvice(t *testing.T) {
	user := func(settings string) UserInput {
		return UserInput{Timezone: "UTC", Settings: json.RawMessage(settings)}
	}
	for _, ok := range []string{`{"ai_advice": true}`, `{"ai_advice": false}`, `{}`, `{"onboarding_step": "done"}`} {
		in := user(ok)
		if err := in.Normalize(); err != nil {
			t.Errorf("%s rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{`{"ai_advice": "no"}`, `{"ai_advice": 1}`, `{"ai_advice": null}`} {
		in := user(bad)
		err := in.Normalize()
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != "settings.ai_advice" {
			t.Errorf("%s: got %v, want a ValidationError on settings.ai_advice", bad, err)
		}
	}
}
