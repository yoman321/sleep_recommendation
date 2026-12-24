package demo

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"

	"sleepplanner/gateway/internal/demo/demotest"
)

// G7 (plans/demo-account.md): git ignores the snapshot folder, and only it:
// the snapshot is health data next to a public repo.
func TestSnapshotIgnored(t *testing.T) {
	root := demotest.RepoRoot()
	check := func(dir, path string, want int) {
		t.Helper()
		cmd := exec.Command("git", "check-ignore", "-q", path)
		cmd.Dir = dir
		err := cmd.Run()
		code := 0
		var exit *exec.ExitError
		switch {
		case err == nil:
		case errors.As(err, &exit):
			code = exit.ExitCode()
		default:
			t.Fatalf("git check-ignore %s: %v", path, err)
		}
		if code != want {
			t.Errorf("git check-ignore %q from %s: exit %d, want %d", path, dir, code, want)
		}
	}
	check(root, "demo/x", 0)
	check(root, "demo/snapshot.jsonl", 0)
	check(filepath.Join(root, "gateway"), DefaultPath, 0)
	check(root, "README.md", 1)
	check(root, "gateway/internal/demo/shift.go", 1)
	check(root, "web/src/lib/demo.ts", 1)
}
