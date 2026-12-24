// Package demotest builds the demo-account fixtures F, F2 and F3 in scratch
// databases (plans/demo-account.md, Gates). Only tests import it: the
// fixture is shared by internal/demo and cmd/gateway, so it is not copied.
package demotest

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"sleepplanner/gateway/internal/db"
)

// Variant picks a fixture.
type Variant int

const (
	// F is the full fixture.
	F Variant = iota
	// F2 is F with both recommendations on night 2026-12-19.
	F2
	// F3 is F with the personal_info raw row's id and external_id removed.
	F3
)

// Fixture is a seeded scratch database.
type Fixture struct {
	Pool *pgxpool.Pool // a plain pool on the scratch database
	URL  string        // its URL
	S, C string        // the source user and the control user
	// Secrets must never reach a snapshot: C's id, the login email, the hex
	// of every *_enc and token_hash, the oauth state, the custom_id, and the
	// two free-text notes.
	Secrets []string
}

// RepoRoot is the repository's root folder.
func RepoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "../../../.."))
}

// ScratchDB makes a migrated database named sleep_planner_test_<hex>_<suffix>
// next to TEST_DATABASE_URL's, dropped when the test ends. It skips when
// TEST_DATABASE_URL is unset.
func ScratchDB(t *testing.T, suffix string) (*pgxpool.Pool, string) {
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
	// Only hex digits and underscores, so the name is safe in the SQL text.
	name := "sleep_planner_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12] + "_" + suffix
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
	t.Cleanup(pool.Close) // registered after the drop, so it runs first
	if err := db.MigrateUp(ctx, pool, filepath.Join(RepoRoot(), "db/migrations")); err != nil {
		t.Fatal(err)
	}
	return pool, u.String()
}

// Seed makes a scratch source database holding the fixture.
func Seed(t *testing.T, v Variant) *Fixture {
	t.Helper()
	pool, u := ScratchDB(t, "src")
	f := &Fixture{Pool: pool, URL: u}
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	secret := func(n int) []byte {
		b := make([]byte, n)
		if _, err := rand.Read(b); err != nil {
			t.Fatal(err)
		}
		f.Secrets = append(f.Secrets, hex.EncodeToString(b))
		return b
	}

	if err := pool.QueryRow(ctx,
		`INSERT INTO users (display_name, timezone, prep_minutes, default_sleep_need_minutes, settings)
		 VALUES ('Sam', 'America/Toronto', 45, 450, '{"onboarding_step":"done","ai_advice":true,"x":1}') RETURNING id`,
	).Scan(&f.S); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO users (display_name, timezone) VALUES ('Cat', 'America/Toronto') RETURNING id`,
	).Scan(&f.C); err != nil {
		t.Fatal(err)
	}
	f.Secrets = append(f.Secrets, f.C, "s-real@example.com", "secret-note", "secret-tag-note")

	fetched := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	raw := func(user, typ string, doc map[string]any, at time.Time) {
		t.Helper()
		body, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		var ext any
		if id, ok := doc["id"]; ok {
			ext = id
		}
		sum := md5.Sum(body)
		exec(`INSERT INTO raw_payloads (user_id, provider, resource_type, external_id, fetched_at, body, content_hash)
		      VALUES ($1, 'oura', $2, $3, $4, $5, $6)`, user, typ, ext, at, body, hex.EncodeToString(sum[:]))
	}
	session := func(user, id, day, start, end string, total int) {
		t.Helper()
		exec(`INSERT INTO sleep_sessions (user_id, source, source_id, day, start_at, end_at, tz, sleep_type,
		        total_sleep_seconds, deep_seconds, rem_seconds, efficiency, lowest_heart_rate)
		      VALUES ($1, 'oura', $2, $3, $4, $5, '-05:00', 'long_sleep', $6, 5400, 6300, 88, 52)`,
			user, id, day, start, end, total)
	}

	// Oura documents: sleep, daily_sleep, daily_readiness, daily_activity
	// 2026-12-12..19, the 19th's sleep in 2 versions; 2 workouts;
	// personal_info; a tag.
	for i := 0; i < 8; i++ {
		d := time.Date(2026, 12, 12+i, 0, 0, 0, 0, time.UTC)
		day, prev := d.Format(time.DateOnly), d.AddDate(0, 0, -1).Format(time.DateOnly)
		start, end := prev+"T23:10:00-05:00", day+"T07:00:00-05:00"
		total := 25000 + 60*i
		items := make([]any, 94)
		for k := range items {
			items[k] = 55
		}
		sleep := map[string]any{
			"id": "sleep-" + day, "day": day, "type": "long_sleep",
			"bedtime_start": start, "bedtime_end": end,
			"total_sleep_duration": total, "deep_sleep_duration": 5400, "rem_sleep_duration": 6300,
			"light_sleep_duration": total - 11700, "awake_time": 3000, "latency": 600,
			"efficiency": 88, "average_hrv": 45.5, "lowest_heart_rate": 52, "average_heart_rate": 58.5,
			"heart_rate": map[string]any{"interval": 300, "items": items, "timestamp": start},
		}
		if i == 7 {
			old := map[string]any{}
			for k, v := range sleep {
				old[k] = v
			}
			old["total_sleep_duration"] = 20000
			raw(f.S, "sleep", old, fetched.Add(-time.Hour))
		}
		raw(f.S, "sleep", sleep, fetched)
		session(f.S, "sleep-"+day, day, start, end, total)
		raw(f.S, "daily_sleep", map[string]any{"id": "ds-" + day, "day": day, "score": 80 + i, "contributors": map[string]any{"deep_sleep": 90}}, fetched)
		raw(f.S, "daily_readiness", map[string]any{"id": "dr-" + day, "day": day, "score": 70 + i, "contributors": map[string]any{"hrv_balance": 80}}, fetched)
		raw(f.S, "daily_activity", map[string]any{"id": "da-" + day, "day": day, "score": 60 + i, "contributors": map[string]any{"move_every_hour": 100}}, fetched)
	}
	raw(f.S, "workout", map[string]any{"id": "wo-1", "activity": "running", "day": "2026-12-17",
		"start_datetime": "2026-12-17T18:00:00-05:00", "end_datetime": "2026-12-17T18:45:00-05:00", "intensity": "moderate", "calories": 420.5}, fetched)
	raw(f.S, "workout", map[string]any{"id": "wo-2", "activity": "walking", "day": "2026-12-19",
		"start_datetime": "2026-12-19T12:00:00-05:00", "end_datetime": "2026-12-19T12:30:00-05:00", "intensity": "easy", "calories": 120}, fetched)
	pi := map[string]any{"id": "pi-1", "email": "s-real@example.com", "age": 41, "weight": 70, "height": 1.8, "biological_sex": "male"}
	if v == F3 {
		delete(pi, "id")
	}
	raw(f.S, "personal_info", pi, fetched)
	raw(f.S, "tag", map[string]any{"id": "tag-1", "day": "2026-12-18", "comment": "secret-tag-note", "tags": []any{"coffee"}}, fetched)

	// Samples: 10 heart rate, 4 ring battery.
	for k := 0; k < 10; k++ {
		exec(`INSERT INTO time_series (user_id, source, metric, ts, value, attrs) VALUES ($1, 'oura', 'heart_rate', $2, 61, '{"source":"awake"}')`,
			f.S, time.Date(2026, 12, 19, 15, 5*k, 0, 0, time.UTC))
	}
	for k := 0; k < 4; k++ {
		exec(`INSERT INTO time_series (user_id, source, metric, ts, value, attrs) VALUES ($1, 'oura', 'ring_battery', $2, $3, '{"in_charger":false}')`,
			f.S, time.Date(2026, 12, 18, 12+k, 0, 0, 0, time.UTC), 90-k)
	}

	// Busy blocks: 3 gcal, 1 manual.
	for _, b := range [][2]string{
		{"2026-12-18T09:30:00-05:00", "2026-12-18T10:30:00-05:00"},
		{"2026-12-19T14:00:00-05:00", "2026-12-19T15:00:00-05:00"},
		{"2026-12-20T08:30:00-05:00", "2026-12-20T09:00:00-05:00"},
	} {
		exec(`INSERT INTO busy_blocks (user_id, source, source_id, start_at, end_at, tz) VALUES ($1, 'gcal', $2, $3, $4, 'America/Toronto')`,
			f.S, uuid.NewString(), b[0], b[1])
	}
	exec(`INSERT INTO busy_blocks (user_id, source, source_id, start_at, end_at, tz)
	      VALUES ($1, 'manual', 'm-1', '2026-12-19T19:00:00-05:00', '2026-12-19T20:00:00-05:00', 'America/Toronto')`, f.S)

	// Nights 2026-12-12..19; the 12th has no main sleep. labels hold refs.
	for i := 0; i < 8; i++ {
		day := time.Date(2026, 12, 12+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		labels := fmt.Sprintf(`{"total_sleep_minutes": %d, "oura_sleep_score": %d, "refs": {"nap_sleep_ids": [], "oura_sleep_score_id": "%s"}}`,
			416+i, 80+i, uuid.NewString())
		if i == 0 {
			exec(`INSERT INTO nights (user_id, day, main_sleep_id, label_version, labels, flags)
			      VALUES ($1, $2, NULL, 'v1', $3, '{"usable_for_baseline": false, "no_main_sleep": true}')`, f.S, day, labels)
			continue
		}
		exec(`INSERT INTO nights (user_id, day, main_sleep_id, label_version, labels, flags)
		      VALUES ($1, $2, (SELECT id FROM sleep_sessions WHERE user_id = $1 AND source_id = $4), 'v1', $3, '{"usable_for_baseline": true}')`,
			f.S, day, labels, "sleep-"+day)
	}

	// Two plans for night 2026-12-20; the newest has 2 advice items.
	night := "2026-12-20"
	if v == F2 {
		night = "2026-12-19"
	}
	exec(`INSERT INTO recommendations (user_id, night, engine_version, plan, confidence, explanation, explanation_source, created_at)
	      VALUES ($1, $2, 'rules-1', '{"engine": {"kind": "rules"}, "advice": []}', 'low', 'older', 'template', now() - interval '2 hours')`, f.S, night)
	exec(`INSERT INTO recommendations (user_id, night, engine_version, plan, confidence, explanation, explanation_source, created_at)
	      VALUES ($1, $2, 'llm-1', $3, 'moderate', 'newer', 'llm', now() - interval '1 hour')`, f.S, night,
		`{"engine": {"kind": "llm"}, "bedtime_target_utc": "2026-12-21T03:30:00Z",
		  "advice": [{"category": "light", "text": "Get daylight"}, {"category": "caffeine", "text": "Coffee by noon"}]}`)

	// Secrets, none of which may reach the snapshot.
	for _, p := range []string{"oura", "gcal"} {
		exec(`INSERT INTO connections (user_id, provider, status, access_token_enc, refresh_token_enc) VALUES ($1, $2, 'active', $3, $4)`,
			f.S, p, secret(48), secret(48))
	}
	exec(`INSERT INTO api_tokens (user_id, name, token_hash) VALUES ($1, 'laptop', $2)`, f.S, secret(32))
	exec(`INSERT INTO user_logins (user_id, email) VALUES ($1, 's-real@example.com')`, f.S)
	exec(`INSERT INTO auth_emails (email, kind, user_id) VALUES ('s-real@example.com', 'notice', $1)`, f.S)
	state := "state-" + uuid.NewString()
	f.Secrets = append(f.Secrets, state)
	exec(`INSERT INTO oauth_states (state, user_id, provider, code_verifier, expires_at) VALUES ($1, $2, 'oura', 'verifier', now() + interval '1 hour')`, state, f.S)
	custom := "custom-" + uuid.NewString()
	f.Secrets = append(f.Secrets, custom)
	exec(`INSERT INTO plan_batch_requests (user_id, night, custom_id, plan_time, inputs_hash, state)
	      VALUES ($1, '2026-12-20', $2, now(), 'h', 'used')`, f.S, custom)
	exec(`INSERT INTO manual_logs (user_id, source, source_id, kind, occurred_at, tz, note)
	      VALUES ($1, 'api', 'n-1', 'note', '2026-12-19T20:00:00-05:00', 'America/Toronto', 'secret-note')`, f.S)

	// Control user C: 1 sleep document and session, 1 gcal busy block.
	raw(f.C, "sleep", map[string]any{"id": "c-sleep-1", "day": "2026-12-19", "type": "long_sleep",
		"bedtime_start": "2026-12-18T22:00:00-05:00", "bedtime_end": "2026-12-19T06:00:00-05:00"}, fetched)
	session(f.C, "c-sleep-1", "2026-12-19", "2026-12-18T22:00:00-05:00", "2026-12-19T06:00:00-05:00", 26000)
	exec(`INSERT INTO busy_blocks (user_id, source, source_id, start_at, end_at, tz)
	      VALUES ($1, 'gcal', 'c-b-1', '2026-12-19T10:00:00-05:00', '2026-12-19T11:00:00-05:00', 'America/Toronto')`, f.C)
	return f
}

// TableHashes is the md5 of every row of every base table in public, by table.
func TableHashes(t *testing.T, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	ctx := context.Background()
	rows, err := pool.Query(ctx, `SELECT table_name FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	rows.Close()
	out := map[string]string{}
	for _, n := range names {
		var h *string
		// Table names come from the catalog, not from input.
		if err := pool.QueryRow(ctx, `SELECT md5(string_agg(t::text, '|' ORDER BY t::text)) FROM `+n+` t`).Scan(&h); err != nil {
			t.Fatal(err)
		}
		out[n] = fmt.Sprint(h)
		if h != nil {
			out[n] = *h
		}
	}
	return out
}
