package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sleepplanner/gateway/internal/demo/demotest"
)

// G6 (plans/demo-account.md): `gateway demo snapshot` writes the snapshot
// and prints only its line count; without a user id on 2 users, or without
// DATABASE_URL, it fails and prints nothing to stdout.
func TestDemoSnapshotCommand(t *testing.T) {
	f := demotest.Seed(t, demotest.F)
	out := filepath.Join(t.TempDir(), "s.jsonl")

	code, stdout, stderr := runGateway(t, []string{"DATABASE_URL=" + f.URL},
		"demo", "snapshot", "--from-user", f.S, "--out", out)
	if code != 0 || string(stdout) != "wrote 53 lines\n" {
		t.Errorf("demo snapshot: exit %d, stdout %q, stderr %q; want 0 and \"wrote 53 lines\\n\"", code, stdout, stderr)
	}

	code, stdout, stderr = runGateway(t, []string{"DATABASE_URL=" + f.URL},
		"demo", "snapshot", "--out", filepath.Join(t.TempDir(), "x.jsonl"))
	if code == 0 || len(stdout) != 0 || !strings.Contains(string(stderr), "2 users") {
		t.Errorf("no --from-user: exit %d, stdout %q, stderr %q; want an error naming 2 users", code, stdout, stderr)
	}

	code, stdout, _ = runGateway(t, []string{"DATABASE_URL="},
		"demo", "snapshot", "--from-user", f.S, "--out", filepath.Join(t.TempDir(), "y.jsonl"))
	if code == 0 || len(stdout) != 0 {
		t.Errorf("no DATABASE_URL: exit %d, stdout %q; want an error", code, stdout)
	}
}

// G19 (plans/demo-account.md): loadDemo on a bad file gives nil and exactly
// one warning line, naming the line and holding no value; on a good file it
// gives the snapshot and logs nothing.
func TestLoadDemo(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.jsonl")
	meta := `{"kind":"meta","version":1,"made_at":"2026-12-21T12:00:00Z","timezone":"America/Toronto","newest_night":"2026-12-19"}`
	profile := `{"kind":"profile","display_name":"Sam","timezone":"America/Toronto","prep_minutes":45,"default_sleep_need_minutes":450}`
	if err := os.WriteFile(bad, []byte(meta+"\n"+profile+"\n{\"kind\":\"night\" secret-value-xyz\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	if s := loadDemo(bad, log); s != nil {
		t.Errorf("bad file: loadDemo = %v, want nil", s)
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], `"level":"WARN"`) || !strings.Contains(lines[0], "line 3") ||
		strings.Contains(lines[0], "secret-value-xyz") || strings.Contains(lines[0], "Sam") {
		t.Errorf("bad file: log %q; want one warning naming line 3 and no value", logs.String())
	}

	good := filepath.Join(dir, "good.jsonl")
	if err := os.WriteFile(good, []byte(meta+"\n"+profile+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	logs.Reset()
	if s := loadDemo(good, log); s == nil || logs.Len() != 0 {
		t.Errorf("good file: loadDemo = %v, log %q; want a snapshot and no log", s, logs.String())
	}
}
