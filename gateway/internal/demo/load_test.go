package demo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	goodMeta    = `{"kind":"meta","version":1,"made_at":"2026-12-21T12:00:00Z","timezone":"America/Toronto","newest_night":"2026-12-19"}`
	goodProfile = `{"kind":"profile","display_name":"Sam","timezone":"America/Toronto","prep_minutes":45,"default_sleep_need_minutes":450,"ai_advice":true}`
	nightLine   = `{"kind":"night","day":"%s","label_version":"v1","labels":{"total_sleep_minutes":420},"flags":{"usable_for_baseline":true},"main_sleep_source_id":null}`
)

func writeLines(t *testing.T, lines ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func night(day string) string { return strings.Replace(nightLine, "%s", day, 1) }

// G19 (plans/demo-account.md): Load gives nil and no error for a missing
// file; refuses a bad line (naming its number, never its text), an extra key,
// an unknown kind and another version; and loads a good file.
func TestLoad(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "none.jsonl"))
	if s != nil || err != nil {
		t.Errorf("missing file: %v, %v; want nil, nil", s, err)
	}

	s, err = Load(writeLines(t, goodMeta, goodProfile, night("2026-12-18"), night("2026-12-19")))
	if err != nil || s == nil {
		t.Fatalf("good file: %v, %v; want a snapshot", s, err)
	}
	if len(s.Nights) != 2 || s.Profile.DisplayName != "Sam" || s.Meta.NewestNight != "2026-12-19" {
		t.Errorf("good file: %d nights, name %q, newest %q; want 2, Sam, 2026-12-19",
			len(s.Nights), s.Profile.DisplayName, s.Meta.NewestNight)
	}

	secret := `{"kind":"night","day":"2026-12-19" secret-value-xyz`
	_, err = Load(writeLines(t, goodMeta, goodProfile, secret))
	if err == nil || !strings.Contains(err.Error(), "line 3") || strings.Contains(err.Error(), "secret-value-xyz") {
		t.Errorf("bad line 3: error %v; want one naming line 3 and not holding its text", err)
	}

	for name, lines := range map[string][]string{
		"extra key":    {goodMeta, goodProfile, strings.Replace(night("2026-12-19"), `"kind":"night"`, `"kind":"night","x":1`, 1)},
		"unknown kind": {goodMeta, goodProfile, `{"kind":"tag","doc":{}}`},
		"version 2":    {strings.Replace(goodMeta, `"version":1`, `"version":2`, 1), goodProfile},
	} {
		if s, err := Load(writeLines(t, lines...)); err == nil || s != nil {
			t.Errorf("%s: %v, %v; want an error", name, s, err)
		}
	}
}
