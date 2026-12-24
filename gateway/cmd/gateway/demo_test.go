package main

import (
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
