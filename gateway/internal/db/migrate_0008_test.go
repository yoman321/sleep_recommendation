package db_test

import (
	"context"
	"slices"
	"testing"

	"sleepplanner/gateway/internal/db"
)

// C7 (plans/day-plan.md): migration 0008_gcal_sync goes up, down and up
// again. Up: sync_runs takes kind 'window'. Down: it refuses it again, and
// 0007's tables are kept.
func TestMigration0008RoundTrip(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	dir := migrationsUpTo(t, "0008")

	var uid string
	window := func(step string, wantOK bool) {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO sync_runs (user_id, provider, kind, from_day, to_day, outcome, started_at, finished_at)
			VALUES ($1, 'gcal', 'window', '2026-12-14', '2026-12-16', 'ok', now(), now())`, uid)
		if wantOK && err != nil {
			t.Errorf("%s: a 'window' run is refused: %v", step, err)
		}
		if !wantOK && err == nil {
			t.Errorf("%s: a 'window' run is accepted, want the CHECK to refuse it", step)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM sync_runs WHERE user_id = $1`, uid); err != nil {
			t.Fatal(err)
		}
	}

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("first up: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, []string{"0001", "0002", "0003", "0004", "0005", "0006", "0007", "0008"}) {
		t.Fatalf("after first up: schema_migrations = %v, want 0001 to 0008", v)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (display_name) VALUES ('m0008') RETURNING id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	window("after first up", true)

	if err := db.MigrateDown(ctx, pool, dir); err != nil {
		t.Fatalf("down: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, []string{"0001", "0002", "0003", "0004", "0005", "0006", "0007"}) {
		t.Fatalf("after down: schema_migrations = %v, want 0001 to 0007", v)
	}
	if got := columns(t, pool, "user_logins"); len(got) == 0 {
		t.Errorf("after down: user_logins is gone, so down undid more than 0008")
	}
	window("after down", false)

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("second up: %v", err)
	}
	window("after second up", true)
}
