package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/demo"
	"sleepplanner/gateway/internal/demo/demotest"
	"sleepplanner/gateway/internal/store"
)

// Helpers for the demo-users gates (plans/demo-account.md, G9 to G14).

var toronto = mustZone("America/Toronto")

func mustZone(name string) *time.Location {
	z, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return z
}

// testPool is a pool on the migrated test database; it skips without one.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateUp(ctx, pool, "../../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	return pool
}

// newDemoServer serves the API on pool with cfg, with the per-IP limits off:
// the demo tests start more than the demo burst (plans/public-api.md, D2).
func newDemoServer(t *testing.T, pool *pgxpool.Pool, cfg api.Config) *httptest.Server {
	t.Helper()
	cfg.RateLimitOff = true
	srv := httptest.NewServer(api.NewServerWithConfig(store.New(pool), cfg))
	t.Cleanup(srv.Close)
	return srv
}

var (
	snapMu   sync.Mutex
	snapDone bool
	snapVal  *demo.Snapshot
)

// fixtureSnapshot is fixture F's snapshot, written by WriteSnapshot and read
// by Load, once per test binary. The source database goes with the first
// test that asks; the snapshot is kept in memory.
func fixtureSnapshot(t *testing.T) *demo.Snapshot {
	t.Helper()
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	snapMu.Lock()
	defer snapMu.Unlock()
	if snapDone {
		return snapVal
	}
	f := demotest.Seed(t, demotest.F)
	path := filepath.Join(t.TempDir(), "snapshot.jsonl")
	if _, err := demo.WriteSnapshot(context.Background(), f.Pool, f.S, path, false); err != nil {
		t.Fatalf("WriteSnapshot: %v", err)
	}
	s, err := demo.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	snapVal, snapDone = s, true
	return s
}

// demoStart is POST /v1/demo/start with no Authorization header and no
// body. A user it makes is deleted when the test ends.
func demoStart(t *testing.T, pool *pgxpool.Pool, base string) (int, map[string]any) {
	t.Helper()
	status, _, body := send(t, "POST", base+"/v1/demo/start", "", "")
	var out map[string]any
	_ = json.Unmarshal(body, &out)
	if uid, _ := out["user_id"].(string); uid != "" {
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, uid)
		})
	}
	return status, out
}

// mustStart is demoStart that wants a 200, and returns the user id and token.
func mustStart(t *testing.T, pool *pgxpool.Pool, base string) (uid, token string, out map[string]any) {
	t.Helper()
	status, out := demoStart(t, pool, base)
	uid, _ = out["user_id"].(string)
	token, _ = out["token"].(string)
	if status != 200 || uid == "" || token == "" {
		t.Fatalf("POST /v1/demo/start: status %d, body %v; want 200 with a token and user id", status, out)
	}
	return uid, token, out
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// userRowHashes is the md5 of the user's row and of their rows in every
// table with a user_id column, by table.
func userRowHashes(t *testing.T, pool *pgxpool.Pool, uid string) map[string]string {
	t.Helper()
	ctx := context.Background()
	rows, err := pool.Query(ctx, `SELECT c.table_name FROM information_schema.columns c
		JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		WHERE c.table_schema = 'public' AND c.column_name = 'user_id' AND t.table_type = 'BASE TABLE'
		ORDER BY c.table_name`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	rows.Close()
	out := map[string]string{}
	hash := func(key, sql string) {
		var h *string
		if err := pool.QueryRow(ctx, sql, uid).Scan(&h); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		out[key] = fmt.Sprint(h)
		if h != nil {
			out[key] = *h
		}
	}
	hash("users", `SELECT md5(t::text) FROM users t WHERE id = $1`)
	for _, n := range tables {
		// Table names come from the catalog, not from input.
		hash(n, `SELECT md5(string_agg(t::text, '|' ORDER BY t::text)) FROM `+n+` t WHERE user_id = $1`)
	}
	return out
}

// shiftOf is the user's N: the Toronto day of created_at minus 2026-12-19,
// fixture F's newest night.
func shiftOf(t *testing.T, pool *pgxpool.Pool, uid string) int {
	t.Helper()
	var created time.Time
	if err := pool.QueryRow(context.Background(), `SELECT created_at FROM users WHERE id = $1`, uid).Scan(&created); err != nil {
		t.Fatal(err)
	}
	l := created.In(toronto)
	day := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
	return int(day.Sub(time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

// wall is the Toronto wall clock y-m-d h:mi moved n days, as an instant.
func wall(y int, m time.Month, d, h, mi, n int) time.Time {
	return time.Date(y, m, d+n, h, mi, 0, 0, toronto)
}

func dayPlus(d string, n int) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		panic(err)
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}
