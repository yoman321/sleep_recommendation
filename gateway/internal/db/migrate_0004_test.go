package db_test

import (
	"context"
	"slices"
	"testing"

	"sleepplanner/gateway/internal/db"
)

// G1 (plans/oura-nights.md): migration 0004_label_runs goes up, down and up
// again through the gateway's runner, on a scratch database, with only the
// migrations up to 0004. After down, label_runs does not exist.

var wantLabelRunsCols = map[string]string{
	"id":             "bigint",
	"user_id":        "uuid",
	"kind":           "text",
	"label_version":  "text",
	"from_day":       "date",
	"to_day":         "date",
	"outcome":        "text",
	"nights_written": "integer",
	"started_at":     "timestamp with time zone",
	"finished_at":    "timestamp with time zone",
}

func checkLabelRuns(t *testing.T, got map[string]string, step string) {
	t.Helper()
	if len(got) != len(wantLabelRunsCols) {
		t.Errorf("%s: label_runs has %d columns %v, want %d", step, len(got), got, len(wantLabelRunsCols))
	}
	for name, typ := range wantLabelRunsCols {
		if got[name] != typ {
			t.Errorf("%s: label_runs.%s is %q, want %q", step, name, got[name], typ)
		}
	}
}

func TestMigration0004RoundTrip(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	dir := migrationsUpTo(t, "0004")

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("first up: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, []string{"0001", "0002", "0003", "0004"}) {
		t.Fatalf("after first up: schema_migrations = %v, want [0001 0002 0003 0004]", v)
	}
	checkLabelRuns(t, columns(t, pool, "label_runs"), "after first up")

	if err := db.MigrateDown(ctx, pool, dir); err != nil {
		t.Fatalf("down: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, []string{"0001", "0002", "0003"}) {
		t.Errorf("after down: schema_migrations = %v, want [0001 0002 0003]", v)
	}
	if got := columns(t, pool, "label_runs"); len(got) != 0 {
		t.Errorf("after down: label_runs still has %d columns", len(got))
	}
	if got := columns(t, pool, "sync_runs"); len(got) == 0 {
		t.Errorf("after down: sync_runs is gone, so down undid more than 0004")
	}

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("second up: %v", err)
	}
	checkLabelRuns(t, columns(t, pool, "label_runs"), "after second up")
}
