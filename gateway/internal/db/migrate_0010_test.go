package db_test

import (
	"context"
	"slices"
	"testing"

	"sleepplanner/gateway/internal/db"
)

// G1 (plans/worker-scale.md): migration 0010_worker_scale goes up, down and up
// again. Up: a token made before it has a non-null last_used_at, plan_runs has
// a text replan_hash, plan_batch_requests exists and goes with its user. Down:
// all three are gone and api_tokens keeps its rows.
func TestMigration0010RoundTrip(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	dir := migrationsUpTo(t, "0010")
	all := []string{"0001", "0002", "0003", "0004", "0005", "0006", "0007", "0008", "0009", "0010"}

	newUser := func(name string) string {
		t.Helper()
		var uid string
		if err := pool.QueryRow(ctx, `INSERT INTO users (display_name) VALUES ($1) RETURNING id`, name).Scan(&uid); err != nil {
			t.Fatal(err)
		}
		return uid
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	check := func(step string, up bool) {
		t.Helper()
		tok := columns(t, pool, "api_tokens")["last_used_at"]
		hash := columns(t, pool, "plan_runs")["replan_hash"]
		batch := len(columns(t, pool, "plan_batch_requests"))
		if up && (tok != "timestamp with time zone" || hash != "text" || batch == 0) {
			t.Errorf("%s: api_tokens.last_used_at %q, plan_runs.replan_hash %q, plan_batch_requests %d columns; "+
				"want timestamptz, text, a table", step, tok, hash, batch)
		}
		if !up && (tok != "" || hash != "" || batch != 0) {
			t.Errorf("%s: last_used_at %q, replan_hash %q, plan_batch_requests %d columns still there", step, tok, hash, batch)
		}
	}

	// Up to 0009 first, so a token exists before 0010.
	if err := db.MigrateUp(ctx, pool, migrationsUpTo(t, "0009")); err != nil {
		t.Fatalf("up to 0009: %v", err)
	}
	uid := newUser("m0010")
	if _, err := pool.Exec(ctx, `INSERT INTO api_tokens (user_id, token_hash) VALUES ($1, decode(repeat('ab', 32), 'hex'))`, uid); err != nil {
		t.Fatal(err)
	}
	tokens := count(`SELECT count(*) FROM api_tokens`)

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("first up: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, all) {
		t.Fatalf("after first up: schema_migrations = %v, want 0001 to 0010", v)
	}
	check("after first up", true)
	if n := count(`SELECT count(*) FROM api_tokens WHERE user_id = $1 AND last_used_at IS NOT NULL`, uid); n != 1 {
		t.Errorf("after first up: %d tokens of the old user with a last_used_at, want 1", n)
	}

	// Deleting a user deletes their batch rows.
	gone := newUser("m0010-gone")
	if _, err := pool.Exec(ctx, `INSERT INTO plan_batch_requests (user_id, night, custom_id, plan_time, inputs_hash, state)
		VALUES ($1, '2026-12-16', 'c0ffee', now(), 'h', 'pending')`, gone); err != nil {
		t.Fatalf("insert a batch row: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT count(*) FROM plan_batch_requests WHERE user_id = $1`, gone); n != 0 {
		t.Errorf("after deleting the user: %d plan_batch_requests rows, want 0", n)
	}

	if err := db.MigrateDown(ctx, pool, dir); err != nil {
		t.Fatalf("down: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, all[:9]) {
		t.Fatalf("after down: schema_migrations = %v, want 0001 to 0009", v)
	}
	check("after down", false)
	if n := count(`SELECT count(*) FROM api_tokens`); n != tokens {
		t.Errorf("after down: %d api_tokens rows, want %d kept", n, tokens)
	}

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("second up: %v", err)
	}
	check("after second up", true)
}
