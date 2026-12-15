package db_test

import (
	"context"
	"slices"
	"testing"

	"sleepplanner/gateway/internal/db"
)

// G13 (plans/api-auth.md): migration 0006_api_tokens goes up, down and up
// again on a scratch database, with only the migrations up to 0006. After
// down, api_tokens does not exist and plan_runs (0005) is still there.

var wantAPITokensCols = map[string]string{
	"id":         "uuid",
	"user_id":    "uuid",
	"name":       "text",
	"token_hash": "bytea",
	"revoked_at": "timestamp with time zone",
	"created_at": "timestamp with time zone",
	"updated_at": "timestamp with time zone",
}

func checkAPITokens(t *testing.T, got map[string]string, step string) {
	t.Helper()
	if len(got) != len(wantAPITokensCols) {
		t.Errorf("%s: api_tokens has %d columns %v, want %d", step, len(got), got, len(wantAPITokensCols))
	}
	for name, typ := range wantAPITokensCols {
		if got[name] != typ {
			t.Errorf("%s: api_tokens.%s is %q, want %q", step, name, got[name], typ)
		}
	}
}

func TestMigration0006RoundTrip(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	dir := migrationsUpTo(t, "0006")

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("first up: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, []string{"0001", "0002", "0003", "0004", "0005", "0006"}) {
		t.Fatalf("after first up: schema_migrations = %v, want 0001 to 0006", v)
	}
	checkAPITokens(t, columns(t, pool, "api_tokens"), "after first up")

	if err := db.MigrateDown(ctx, pool, dir); err != nil {
		t.Fatalf("down: %v", err)
	}
	if got := columns(t, pool, "api_tokens"); len(got) != 0 {
		t.Errorf("after down: api_tokens still has %d columns", len(got))
	}
	if got := columns(t, pool, "plan_runs"); len(got) == 0 {
		t.Errorf("after down: plan_runs is gone, so down undid more than 0006")
	}

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("second up: %v", err)
	}
	checkAPITokens(t, columns(t, pool, "api_tokens"), "after second up")
}
