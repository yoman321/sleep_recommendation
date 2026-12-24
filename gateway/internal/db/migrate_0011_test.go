package db_test

import (
	"context"
	"testing"

	"sleepplanner/gateway/internal/db"
)

// G8 (plans/demo-account.md), a guard: migration 0011_demo_users adds
// users.is_demo boolean NOT NULL DEFAULT false, and a user made before it
// reads false; down removes the column and keeps the user.
func TestMigration0011RoundTrip(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()

	if err := db.MigrateUp(ctx, pool, migrationsUpTo(t, "0010")); err != nil {
		t.Fatalf("up to 0010: %v", err)
	}
	var uid string
	if err := pool.QueryRow(ctx, `INSERT INTO users (display_name) VALUES ('m0011') RETURNING id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	dir := migrationsUpTo(t, "0011")
	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("up: %v", err)
	}

	var typ, nullable string
	var def *string
	err := pool.QueryRow(ctx, `SELECT data_type, is_nullable, column_default FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'users' AND column_name = 'is_demo'`).Scan(&typ, &nullable, &def)
	if err != nil {
		t.Fatalf("read users.is_demo: %v", err)
	}
	if typ != "boolean" || nullable != "NO" || def == nil || *def != "false" {
		t.Errorf("users.is_demo: type %q, nullable %q, default %v; want boolean, NO, false", typ, nullable, def)
	}
	var isDemo bool
	if err := pool.QueryRow(ctx, `SELECT is_demo FROM users WHERE id = $1`, uid).Scan(&isDemo); err != nil {
		t.Fatal(err)
	}
	if isDemo {
		t.Error("a user made before 0011 reads is_demo true, want false")
	}

	if err := db.MigrateDown(ctx, pool, dir); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, ok := columns(t, pool, "users")["is_demo"]; ok {
		t.Error("after down: users.is_demo is still there")
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = $1`, uid).Scan(&n); err != nil || n != 1 {
		t.Errorf("after down: the user count is %d (%v), want 1", n, err)
	}
}
