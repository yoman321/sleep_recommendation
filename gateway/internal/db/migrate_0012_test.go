package db_test

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"sleepplanner/gateway/internal/db"
)

// G13 (plans/public-api.md, D7): migration 0012_invite_codes adds the
// invite_codes table and a nullable auth_emails.invite_id, changing no row;
// down removes both and keeps auth_emails and its rows. On its own database,
// since a down on the shared one would drop invite_codes under other tests.
func TestMigration0012RoundTrip(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()

	if err := db.MigrateUp(ctx, pool, migrationsUpTo(t, "0011")); err != nil {
		t.Fatalf("up to 0011: %v", err)
	}
	var rowID string
	if err := pool.QueryRow(ctx, `INSERT INTO auth_emails (email, kind) VALUES ('m0012@example.com', 'notice') RETURNING id`).Scan(&rowID); err != nil {
		t.Fatal(err)
	}
	before := columns(t, pool, "auth_emails")

	dir := migrationsUpTo(t, "0012")
	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("up: %v", err)
	}
	checkUp0012(t, pool, rowID, "up")

	if err := db.MigrateDown(ctx, pool, dir); err != nil {
		t.Fatalf("down: %v", err)
	}
	if v := appliedVersions(t, pool); slices.Contains(v, "0012") {
		t.Errorf("after down: schema_migrations = %v, still holds 0012", v)
	}
	var reg *string
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.invite_codes')::text`).Scan(&reg); err != nil {
		t.Fatal(err)
	}
	if reg != nil {
		t.Error("after down: invite_codes is still there")
	}
	if after := columns(t, pool, "auth_emails"); !maps.Equal(after, before) {
		t.Errorf("after down: auth_emails columns %v, want those before 0012, %v", after, before)
	}
	if n := countRow(t, pool, rowID); n != 1 {
		t.Errorf("after down: %d auth_emails rows with the id, want 1", n)
	}

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("up again: %v", err)
	}
	checkUp0012(t, pool, rowID, "up again")
}

func countRow(t *testing.T, pool *pgxpool.Pool, id string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM auth_emails WHERE id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// checkUp0012 asserts the state after 0012: the table with its 7 columns, and
// the old auth_emails row with a null invite_id.
func checkUp0012(t *testing.T, pool *pgxpool.Pool, rowID, step string) {
	t.Helper()
	if v := appliedVersions(t, pool); !slices.Contains(v, "0012") {
		t.Errorf("%s: schema_migrations = %v, want it to hold 0012", step, v)
	}
	want := map[string]string{
		"id":         "uuid",
		"code_hash":  "bytea",
		"expires_at": "timestamp with time zone",
		"used_at":    "timestamp with time zone",
		"used_by":    "uuid",
		"created_at": "timestamp with time zone",
		"updated_at": "timestamp with time zone",
	}
	if got := columns(t, pool, "invite_codes"); !maps.Equal(got, want) {
		t.Errorf("%s: invite_codes columns %v, want %v", step, got, want)
	}
	if got := columns(t, pool, "auth_emails")["invite_id"]; got != "uuid" {
		t.Errorf("%s: auth_emails.invite_id is %q, want uuid", step, got)
		return
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM auth_emails WHERE id = $1 AND invite_id IS NULL`, rowID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%s: the auth_emails row made before 0012: %d with a null invite_id, want 1", step, n)
	}
}
