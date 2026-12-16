package db_test

import (
	"context"
	"slices"
	"testing"

	"sleepplanner/gateway/internal/db"
)

// D6 (plans/day-plan.md): migration 0009_plan_inputs goes up, down and up
// again. Up: plan_runs has a nullable text inputs_hash. Down: the column is
// gone and plan_runs keeps its rows. Deleting a user still deletes their runs.
func TestMigration0009RoundTrip(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	dir := migrationsUpTo(t, "0009")
	all := []string{"0001", "0002", "0003", "0004", "0005", "0006", "0007", "0008", "0009"}

	hashCol := func(step string, want bool) {
		t.Helper()
		typ, ok := columns(t, pool, "plan_runs")["inputs_hash"]
		if want && typ != "text" {
			t.Errorf("%s: plan_runs.inputs_hash = %q, want text", step, typ)
		}
		if !want && ok {
			t.Errorf("%s: plan_runs.inputs_hash still there", step)
		}
	}
	count := func(uid string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM plan_runs WHERE user_id = $1`, uid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("first up: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, all) {
		t.Fatalf("after first up: schema_migrations = %v, want 0001 to 0009", v)
	}
	hashCol("after first up", true)
	var uid string
	if err := pool.QueryRow(ctx, `INSERT INTO users (display_name) VALUES ('m0009') RETURNING id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	for _, h := range []any{nil, "abc"} {
		if _, err := pool.Exec(ctx, `INSERT INTO plan_runs (user_id, night, outcome, started_at, finished_at, inputs_hash)
			VALUES ($1, '2026-12-16', 'ok', now(), now(), $2)`, uid, h); err != nil {
			t.Fatalf("after first up: insert a run with hash %v: %v", h, err)
		}
	}

	if err := db.MigrateDown(ctx, pool, dir); err != nil {
		t.Fatalf("down: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, all[:8]) {
		t.Fatalf("after down: schema_migrations = %v, want 0001 to 0008", v)
	}
	hashCol("after down", false)
	if n := count(uid); n != 2 {
		t.Errorf("after down: %d plan_runs rows, want 2 kept", n)
	}

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("second up: %v", err)
	}
	hashCol("after second up", true)
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	if n := count(uid); n != 0 {
		t.Errorf("after deleting the user: %d plan_runs rows, want 0", n)
	}
}
