package db_test

import (
	"context"
	"slices"
	"testing"

	"sleepplanner/gateway/internal/db"
)

// P15 (plans/sleep-plan.md): migration 0005_plan_runs goes up, down and up
// again on a scratch database, with only the migrations up to 0005. After
// down, plan_runs does not exist and label_runs (0004) is still there.

var wantPlanRunsCols = map[string]string{
	"id":             "bigint",
	"user_id":        "uuid",
	"night":          "date",
	"outcome":        "text",
	"reason":         "text",
	"engine_version": "text",
	"started_at":     "timestamp with time zone",
	"finished_at":    "timestamp with time zone",
}

func checkPlanRuns(t *testing.T, got map[string]string, step string) {
	t.Helper()
	if len(got) != len(wantPlanRunsCols) {
		t.Errorf("%s: plan_runs has %d columns %v, want %d", step, len(got), got, len(wantPlanRunsCols))
	}
	for name, typ := range wantPlanRunsCols {
		if got[name] != typ {
			t.Errorf("%s: plan_runs.%s is %q, want %q", step, name, got[name], typ)
		}
	}
}

func TestMigration0005RoundTrip(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	dir := migrationsUpTo(t, "0005")

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("first up: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, []string{"0001", "0002", "0003", "0004", "0005"}) {
		t.Fatalf("after first up: schema_migrations = %v, want 0001 to 0005", v)
	}
	checkPlanRuns(t, columns(t, pool, "plan_runs"), "after first up")

	if err := db.MigrateDown(ctx, pool, dir); err != nil {
		t.Fatalf("down: %v", err)
	}
	if got := columns(t, pool, "plan_runs"); len(got) != 0 {
		t.Errorf("after down: plan_runs still has %d columns", len(got))
	}
	if got := columns(t, pool, "label_runs"); len(got) == 0 {
		t.Errorf("after down: label_runs is gone, so down undid more than 0005")
	}

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("second up: %v", err)
	}
	checkPlanRuns(t, columns(t, pool, "plan_runs"), "after second up")
}
