package db_test

import (
	"context"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sleepplanner/gateway/internal/db"
)

// G21 (plans/oura-scheduled-sync.md): migration 0003_sync_schedule goes up,
// down and up again through the gateway's runner. After down, connections has
// no imported_at and sync_runs does not exist; after up, both exist.
//
// The round trip runs in a scratch database on the test server, made and
// dropped by this test. Doing it in sleep_planner_test itself would drop
// sync_runs and imported_at while other packages' tests run against that
// database at the same time (go test runs packages in parallel).

const migrationsDir = "../../../db/migrations"

// The columns of sync_runs as the plan's migration writes them: name → data_type.
var wantSyncRunsCols = map[string]string{
	"id":           "bigint",
	"user_id":      "uuid",
	"provider":     "text",
	"kind":         "text",
	"from_day":     "date",
	"to_day":       "date",
	"outcome":      "text",
	"failed_types": "ARRAY",
	"started_at":   "timestamp with time zone",
	"finished_at":  "timestamp with time zone",
}

// scratchDB makes an empty database next to the one TEST_DATABASE_URL names,
// opens it with db.Open, and drops it when the test ends.
func scratchDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	testURL := os.Getenv("TEST_DATABASE_URL")
	if testURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	ctx := context.Background()
	admin, err := db.Open(ctx, testURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	// Only hex digits and underscores, so the name is safe to put in the SQL.
	name := "g21_scratch_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create scratch database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop scratch database %s: %v", name, err)
		}
	})

	u, err := url.Parse(testURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	pool, err := db.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	// Registered after the drop, so it runs first: the pool closes before the drop.
	t.Cleanup(pool.Close)
	return pool
}

func appliedVersions(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	v, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	return v
}

// columns returns name → data_type for every column of table in the public schema.
func columns(t *testing.T, pool *pgxpool.Pool, table string) map[string]string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT column_name, data_type FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = $1`, table)
	if err != nil {
		t.Fatalf("read columns of %s: %v", table, err)
	}
	out := map[string]string{}
	var name, typ string
	_, err = pgx.ForEachRow(rows, []any{&name, &typ}, func() error {
		out[name] = typ
		return nil
	})
	if err != nil {
		t.Fatalf("read columns of %s: %v", table, err)
	}
	return out
}

// checkUp asserts the state after 0003 is applied.
func checkUp(t *testing.T, pool *pgxpool.Pool, step string) {
	t.Helper()
	if v := appliedVersions(t, pool); !slices.Contains(v, "0003") {
		t.Errorf("%s: schema_migrations = %v, want it to hold 0003", step, v)
	}
	conn := columns(t, pool, "connections")
	if got, ok := conn["imported_at"]; !ok {
		t.Errorf("%s: connections has no imported_at column (%d columns)", step, len(conn))
	} else if got != "timestamp with time zone" {
		t.Errorf("%s: connections.imported_at is %q, want timestamp with time zone", step, got)
	}
	got := columns(t, pool, "sync_runs")
	if len(got) == 0 {
		t.Errorf("%s: table sync_runs does not exist (0 columns)", step)
		return
	}
	if len(got) != len(wantSyncRunsCols) {
		t.Errorf("%s: sync_runs has %d columns %v, want %d %v", step, len(got), got, len(wantSyncRunsCols), wantSyncRunsCols)
	}
	for name, typ := range wantSyncRunsCols {
		if got[name] != typ {
			t.Errorf("%s: sync_runs.%s is %q, want %q", step, name, got[name], typ)
		}
	}
}

func TestMigration0003RoundTrip(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	// Only 0001 to 0003: with later migrations present, down would undo the newest.
	migrationsDir := migrationsUpTo(t, "0003")

	if err := db.MigrateUp(ctx, pool, migrationsDir); err != nil {
		t.Fatalf("first up: %v", err)
	}
	checkUp(t, pool, "after first up")
	if t.Failed() {
		// MigrateDown undoes the newest applied migration. Without 0003 that is
		// 0002, which this gate is not about.
		t.FailNow()
	}

	if err := db.MigrateDown(ctx, pool, migrationsDir); err != nil {
		t.Fatalf("down: %v", err)
	}
	if v := appliedVersions(t, pool); !slices.Equal(v, []string{"0001", "0002"}) {
		t.Errorf("after down: schema_migrations = %v, want [0001 0002]", v)
	}
	conn := columns(t, pool, "connections")
	if _, ok := conn["imported_at"]; ok {
		t.Errorf("after down: connections still has imported_at")
	}
	if _, ok := conn["missing_scopes"]; !ok {
		t.Errorf("after down: connections lost missing_scopes, so down undid more than 0003")
	}
	var syncRuns *string
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.sync_runs')::text`).Scan(&syncRuns); err != nil {
		t.Fatal(err)
	}
	if syncRuns != nil {
		t.Errorf("after down: table %s still exists", *syncRuns)
	}

	if err := db.MigrateUp(ctx, pool, migrationsDir); err != nil {
		t.Fatalf("second up: %v", err)
	}
	checkUp(t, pool, "after second up")
}
