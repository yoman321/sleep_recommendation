package db_test

import (
	"context"
	"slices"
	"testing"

	"sleepplanner/gateway/internal/db"
)

// G5 (plans/email-auth.md): migration 0007_email_auth goes up, down and up
// again on a scratch database, with only the migrations up to 0007. After
// down, user_logins and auth_emails are gone and api_tokens (0006) is kept.

const tstz = "timestamp with time zone"

var wantUserLoginsCols = map[string]string{
	"user_id": "uuid", "email": "text",
	"password_hash": "bytea", "password_salt": "bytea", "password_iter": "integer",
	"failed_logins": "integer", "locked_until": tstz,
	"created_at": tstz, "updated_at": tstz,
}

var wantAuthEmailsCols = map[string]string{
	"id": "uuid", "email": "text", "kind": "text", "user_id": "uuid",
	"display_name": "text", "timezone": "text",
	"code_hash": "bytea", "code_salt": "bytea", "tries": "integer",
	"expires_at": tstz, "used_at": tstz, "created_at": tstz, "updated_at": tstz,
}

func checkCols(t *testing.T, table string, got, want map[string]string, step string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: %s has %d columns %v, want %d", step, table, len(got), got, len(want))
	}
	for name, typ := range want {
		if got[name] != typ {
			t.Errorf("%s: %s.%s is %q, want %q", step, table, name, got[name], typ)
		}
	}
}

func TestMigration0007RoundTrip(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	dir := migrationsUpTo(t, "0007")

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("first up: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, []string{"0001", "0002", "0003", "0004", "0005", "0006", "0007"}) {
		t.Fatalf("after first up: schema_migrations = %v, want 0001 to 0007", v)
	}
	checkCols(t, "user_logins", columns(t, pool, "user_logins"), wantUserLoginsCols, "after first up")
	checkCols(t, "auth_emails", columns(t, pool, "auth_emails"), wantAuthEmailsCols, "after first up")

	if err := db.MigrateDown(ctx, pool, dir); err != nil {
		t.Fatalf("down: %v", err)
	}
	for _, tb := range []string{"user_logins", "auth_emails"} {
		if got := columns(t, pool, tb); len(got) != 0 {
			t.Errorf("after down: %s still has %d columns", tb, len(got))
		}
	}
	if got := columns(t, pool, "api_tokens"); len(got) == 0 {
		t.Errorf("after down: api_tokens is gone, so down undid more than 0007")
	}

	if err := db.MigrateUp(ctx, pool, dir); err != nil {
		t.Fatalf("second up: %v", err)
	}
	checkCols(t, "user_logins", columns(t, pool, "user_logins"), wantUserLoginsCols, "after second up")
	checkCols(t, "auth_emails", columns(t, pool, "auth_emails"), wantAuthEmailsCols, "after second up")
}
