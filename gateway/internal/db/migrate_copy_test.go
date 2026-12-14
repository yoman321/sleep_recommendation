package db_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// migrationsUpTo copies the migration files with a version up to and
// including last into a temporary folder, and returns that folder.
//
// MigrateDown undoes the newest migration it finds applied, so a round-trip
// gate for one migration must not see later ones (plans/oura-nights.md,
// "Migration round trips").
func migrationsUpTo(t *testing.T, last string) string {
	t.Helper()
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		t.Fatalf("read %s: %v", migrationsDir, err)
	}
	dir := t.TempDir()
	copied := 0
	for _, e := range entries {
		name := e.Name()
		version, _, ok := strings.Cut(name, "_")
		if e.IsDir() || !ok || version > last || !strings.HasSuffix(name, ".sql") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(migrationsDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
		copied++
	}
	if copied == 0 {
		t.Fatalf("no migrations up to %s in %s", last, migrationsDir)
	}
	return dir
}
