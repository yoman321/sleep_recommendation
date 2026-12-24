package api_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/demo"
	"sleepplanner/gateway/internal/store"
)

// G9 (plans/demo-account.md): is_demo is in no input. PUT with "is_demo"
// gets 400 naming it, and the user still reads false. A user from
// POST /v1/demo/start reads true.
func TestDemoFlagNotWritable(t *testing.T) {
	pool := testPool(t)
	srv := newDemoServer(t, pool, api.Config{Demo: fixtureSnapshot(t)})
	uid, tok := newTokenUser(t, store.New(pool), store.UserInput{DisplayName: "g9", Timezone: "America/Toronto"})

	status, _, body := send(t, "PUT", srv.URL+"/v1/users/"+uid, "Bearer "+tok,
		`{"display_name":"g9","timezone":"America/Toronto","is_demo":true}`)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "is_demo") {
		t.Errorf("PUT with is_demo: status %d body %s, want 400 naming is_demo", status, body)
	}
	c := client{t: t, base: srv.URL, token: tok}
	if got := c.must(200, "GET", "/v1/me", nil)["is_demo"]; got != false {
		t.Errorf("real user is_demo = %v, want false", got)
	}

	_, demoTok, _ := mustStart(t, pool, srv.URL)
	d := client{t: t, base: srv.URL, token: demoTok}
	if got := d.must(200, "GET", "/v1/me", nil)["is_demo"]; got != true {
		t.Errorf("demo user is_demo = %v, want true", got)
	}
}

// G10 (plans/demo-account.md): one start fills a demo user from fixture F's
// snapshot, every time shifted by the user's N days of Toronto wall clock.
func TestDemoStartFills(t *testing.T) {
	pool := testPool(t)
	srv := newDemoServer(t, pool, api.Config{Demo: fixtureSnapshot(t)})
	uid, tok, out := mustStart(t, pool, srv.URL)
	ctx := context.Background()

	me := client{t: t, base: srv.URL, token: tok}.must(200, "GET", "/v1/me", nil)
	settings, _ := json.Marshal(me["settings"])
	if me["is_demo"] != true || me["display_name"] != "Sam" || me["timezone"] != "America/Toronto" ||
		me["prep_minutes"] != 45.0 || me["default_sleep_need_minutes"] != 450.0 ||
		string(settings) != `{"ai_advice":true,"onboarding_step":"done"}` {
		t.Errorf("GET /v1/me = %v (settings %s); want the demo profile", me, settings)
	}
	created, _ := time.Parse(time.RFC3339Nano, me["created_at"].(string))
	expires, err := time.Parse(time.RFC3339Nano, out["expires_at"].(string))
	if err != nil || !expires.Equal(created.Add(24*time.Hour)) {
		t.Errorf("expires_at = %v, want created_at + 24 h = %v", out["expires_at"], created.Add(24*time.Hour))
	}

	for sql, want := range map[string]int{
		`SELECT count(*) FROM raw_payloads WHERE user_id = $1 AND provider = 'oura'`:                         35,
		`SELECT count(*) FROM sleep_sessions WHERE user_id = $1`:                                             8,
		`SELECT count(*) FROM daily_scores WHERE user_id = $1`:                                               24,
		`SELECT count(*) FROM workouts WHERE user_id = $1`:                                                   2,
		`SELECT count(*) FROM time_series WHERE user_id = $1`:                                                4,
		`SELECT count(*) FROM busy_blocks WHERE user_id = $1`:                                                3,
		`SELECT count(*) FROM nights WHERE user_id = $1`:                                                     8,
		`SELECT count(*) FROM recommendations WHERE user_id = $1`:                                            1,
		`SELECT count(*) FROM connections WHERE user_id = $1 AND status = 'active'`:                          2,
		`SELECT count(*) FROM connections WHERE user_id = $1 AND access_token_enc IS NOT NULL`:               0,
		`SELECT count(*) FROM connections WHERE user_id = $1 AND refresh_token_enc IS NOT NULL`:              0,
		`SELECT count(*) FROM api_tokens WHERE user_id = $1`:                                                 1,
		`SELECT count(*) FROM user_logins WHERE user_id = $1`:                                                0,
		`SELECT count(*) FROM time_series WHERE user_id = $1 AND source = 'oura'`:                            4,
		`SELECT count(*) FROM busy_blocks WHERE user_id = $1 AND source = 'gcal' AND tz = 'America/Toronto'`: 3,
	} {
		if got := countRows(t, pool, sql, uid); got != want {
			t.Errorf("%s: %d, want %d", sql, got, want)
		}
	}

	n := shiftOf(t, pool, uid)
	var (
		sid, day                  string
		start                     time.Time
		total, deep, rem, eff, lo int32
	)
	if err := pool.QueryRow(ctx, `SELECT id, day::text, start_at, total_sleep_seconds, deep_seconds, rem_seconds,
		efficiency, lowest_heart_rate FROM sleep_sessions WHERE user_id = $1 ORDER BY day DESC LIMIT 1`, uid).
		Scan(&sid, &day, &start, &total, &deep, &rem, &eff, &lo); err != nil {
		t.Fatal(err)
	}
	if day != dayPlus("2026-12-19", n) || !start.Equal(wall(2026, 12, 18, 23, 10, n)) ||
		total != 25420 || deep != 5400 || rem != 6300 || eff != 88 || lo != 52 {
		t.Errorf("newest session: day %s start %s total %d deep %d rem %d eff %d lowest %d; want %s, %s, 25420, 5400, 6300, 88, 52",
			day, start, total, deep, rem, eff, lo, dayPlus("2026-12-19", n), wall(2026, 12, 18, 23, 10, n))
	}
	for kind, want := range map[string]int32{"sleep": 87, "readiness": 77} {
		var d string
		var score int32
		if err := pool.QueryRow(ctx, `SELECT day::text, score FROM daily_scores WHERE user_id = $1 AND kind = $2
			ORDER BY day DESC LIMIT 1`, uid, kind).Scan(&d, &score); err != nil {
			t.Fatal(err)
		}
		if d != dayPlus("2026-12-19", n) || score != want {
			t.Errorf("newest %s score: day %s score %d, want %s and %d", kind, d, score, dayPlus("2026-12-19", n), want)
		}
	}
	checkTimes := func(name, sql string, want ...time.Time) {
		t.Helper()
		rows, err := pool.Query(ctx, sql, uid)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []time.Time
		for rows.Next() {
			var a time.Time
			if err := rows.Scan(&a); err != nil {
				t.Fatal(err)
			}
			got = append(got, a)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: %v, want %v", name, got, want)
		}
		for i := range want {
			if !got[i].Equal(want[i]) {
				t.Errorf("%s[%d] = %s, want %s", name, i, got[i], want[i])
			}
		}
	}
	checkTimes("workouts start_at", `SELECT start_at FROM workouts WHERE user_id = $1 ORDER BY start_at`,
		wall(2026, 12, 17, 18, 0, n), wall(2026, 12, 19, 12, 0, n))
	checkTimes("time_series ts", `SELECT ts FROM time_series WHERE user_id = $1 ORDER BY ts`,
		wall(2026, 12, 18, 7, 0, n), wall(2026, 12, 18, 8, 0, n), wall(2026, 12, 18, 9, 0, n), wall(2026, 12, 18, 10, 0, n))
	checkTimes("busy_blocks start_at", `SELECT start_at FROM busy_blocks WHERE user_id = $1 ORDER BY start_at`,
		wall(2026, 12, 18, 9, 30, n), wall(2026, 12, 19, 14, 0, n), wall(2026, 12, 20, 8, 30, n))
	checkTimes("busy_blocks end_at", `SELECT end_at FROM busy_blocks WHERE user_id = $1 ORDER BY start_at`,
		wall(2026, 12, 18, 10, 30, n), wall(2026, 12, 19, 15, 0, n), wall(2026, 12, 20, 9, 0, n))

	var newestMain, firstMain *string
	if err := pool.QueryRow(ctx, `SELECT main_sleep_id::text FROM nights WHERE user_id = $1 AND day = $2`,
		uid, dayPlus("2026-12-19", n)).Scan(&newestMain); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT main_sleep_id::text FROM nights WHERE user_id = $1 AND day = $2`,
		uid, dayPlus("2026-12-12", n)).Scan(&firstMain); err != nil {
		t.Fatal(err)
	}
	if newestMain == nil || *newestMain != sid || firstMain != nil {
		t.Errorf("nights main_sleep_id: newest %v (want %s), first %v (want null)", newestMain, sid, firstMain)
	}

	var night string
	var plan []byte
	if err := pool.QueryRow(ctx, `SELECT night::text, plan FROM recommendations WHERE user_id = $1`, uid).Scan(&night, &plan); err != nil {
		t.Fatal(err)
	}
	var p struct {
		Advice  []any  `json:"advice"`
		Bedtime string `json:"bedtime_target_utc"`
	}
	_ = json.Unmarshal(plan, &p)
	bed, _ := time.Parse(time.RFC3339, p.Bedtime)
	if night != dayPlus("2026-12-20", n) || len(p.Advice) != 2 || !bed.Equal(wall(2026, 12, 20, 22, 30, n)) {
		t.Errorf("plan: night %s, %d advice, bedtime %s; want %s, 2, %s",
			night, len(p.Advice), p.Bedtime, dayPlus("2026-12-20", n), wall(2026, 12, 20, 22, 30, n).UTC())
	}

	// A night whose main sleep is not in the snapshot fails the start, and
	// the one transaction leaves no user behind.
	name := "g10-dangling-" + uuid.NewString()
	nope := "nope"
	bad := &demo.Snapshot{
		Meta:    demo.Meta{Version: 1, Timezone: "America/Toronto", NewestNight: "2026-12-19"},
		Profile: demo.Profile{DisplayName: name, Timezone: "America/Toronto", PrepMinutes: 45, DefaultSleepNeedMinutes: 450},
		Nights: []demo.Night{{Day: "2026-12-19", LabelVersion: "v1", Labels: json.RawMessage(`{}`),
			Flags: json.RawMessage(`{}`), MainSleepSourceID: &nope}},
	}
	badSrv := newDemoServer(t, pool, api.Config{Demo: bad})
	if status, body := demoStart(t, pool, badSrv.URL); status != http.StatusInternalServerError {
		t.Errorf("dangling main sleep: status %d body %v, want 500", status, body)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM users WHERE display_name = $1`, name); got != 0 {
		t.Errorf("dangling main sleep: %d users left, want 0", got)
	}
}

// G11 (plans/demo-account.md): each click makes a new user and changes no
// other user's rows; with no snapshot the demo is off; the demo routes need
// no token.
func TestDemoStartIsolatedAndPublic(t *testing.T) {
	pool := testPool(t)
	srv := newDemoServer(t, pool, api.Config{Demo: fixtureSnapshot(t)})
	st := store.New(pool)

	rid, rtok := newTokenUser(t, st, store.UserInput{DisplayName: "g11-real", Timezone: "America/Toronto"})
	client{t: t, base: srv.URL, token: rtok}.must(201, "POST", "/v1/users/"+rid+"/sleep-sessions", map[string]any{
		"source": "oura", "source_id": "g11-s", "day": "2026-12-19", "start_at": "2026-12-18T23:00:00-05:00",
		"end_at": "2026-12-19T07:00:00-05:00", "tz": "America/Toronto", "sleep_type": "long_sleep"})

	first, ftok, _ := mustStart(t, pool, srv.URL)
	client{t: t, base: srv.URL, token: ftok}.must(200, "GET", "/v1/me", nil)
	beforeFirst, beforeReal := userRowHashes(t, pool, first), userRowHashes(t, pool, rid)
	second, _, _ := mustStart(t, pool, srv.URL)
	if second == first {
		t.Errorf("a second click gave the same user %s", first)
	}
	if after := userRowHashes(t, pool, first); !maps.Equal(after, beforeFirst) {
		t.Errorf("the first demo user's rows changed on a second click:\n%v\n%v", beforeFirst, after)
	}
	if after := userRowHashes(t, pool, rid); !maps.Equal(after, beforeReal) {
		t.Errorf("the real user's rows changed on a click:\n%v\n%v", beforeReal, after)
	}

	status, _, body := send(t, "GET", srv.URL+"/v1/demo", "", "")
	if status != 200 || strings.TrimSpace(string(body)) != `{"available":true}` {
		t.Errorf("GET /v1/demo with a snapshot, no token: status %d body %s, want 200 {\"available\":true}", status, body)
	}
	if status, _, _ := send(t, "GET", srv.URL+"/v1/me", "", ""); status != http.StatusUnauthorized {
		t.Errorf("GET /v1/me with no token: status %d, want 401", status)
	}

	off := newDemoServer(t, pool, api.Config{})
	status, _, body = send(t, "GET", off.URL+"/v1/demo", "", "")
	if status != 200 || strings.TrimSpace(string(body)) != `{"available":false}` {
		t.Errorf("GET /v1/demo with no snapshot: status %d body %s, want 200 {\"available\":false}", status, body)
	}
	status, _, body = send(t, "POST", off.URL+"/v1/demo/start", "", "")
	if status != http.StatusServiceUnavailable || errorCode(body) != "not_configured" {
		t.Errorf("POST /v1/demo/start with no snapshot: status %d body %s, want 503 not_configured", status, body)
	}
}

// G12 (plans/demo-account.md), on a scratch database: at most 20 live demo
// users; an expired one is deleted (with its rows) at the next start; two
// starts at 19 live make exactly one more.
func TestDemoStartCap(t *testing.T) {
	pool := schedScratchDB(t)
	srv := newDemoServer(t, pool, api.Config{Demo: fixtureSnapshot(t)})
	st := store.New(pool)
	ctx := context.Background()

	first, _, _ := mustStart(t, pool, srv.URL)
	var others []string
	for i := 0; i < 19; i++ {
		in := store.UserInput{DisplayName: "g12", Timezone: "America/Toronto"}
		if err := in.Normalize(); err != nil {
			t.Fatal(err)
		}
		u, err := st.Users.CreateDemo(ctx, in)
		if err != nil {
			t.Fatalf("CreateDemo: %v", err)
		}
		others = append(others, u.ID)
	}
	status, body := demoStart(t, pool, srv.URL)
	if code, _, _ := errMsg(body); status != http.StatusTooManyRequests || code != "demo_full" {
		t.Errorf("start at 20 live: status %d body %v, want 429 demo_full", status, body)
	}

	before := map[string]map[string]string{}
	for _, id := range others {
		before[id] = userRowHashes(t, pool, id)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET created_at = now() - interval '25 hours' WHERE id = $1`, first); err != nil {
		t.Fatal(err)
	}
	mustStart(t, pool, srv.URL)
	for _, table := range []string{"raw_payloads", "sleep_sessions", "api_tokens", "connections"} {
		if n := countRows(t, pool, `SELECT count(*) FROM `+table+` WHERE user_id = $1`, first); n != 0 {
			t.Errorf("expired user: %d %s rows, want 0", n, table)
		}
	}
	for _, id := range others {
		if after := userRowHashes(t, pool, id); !maps.Equal(after, before[id]) {
			t.Errorf("live demo user %s changed when an expired one was deleted", id)
		}
	}

	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, others[0]); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, _, _ := send(t, "POST", srv.URL+"/v1/demo/start", "", "")
			codes[i] = s
		}()
	}
	wg.Wait()
	ok, full := 0, 0
	for _, c := range codes {
		switch c {
		case 200:
			ok++
		case http.StatusTooManyRequests:
			full++
		}
	}
	if ok != 1 || full != 1 {
		t.Errorf("two starts at 19 live: statuses %v, want one 200 and one 429", codes)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM users WHERE is_demo`); n != 20 {
		t.Errorf("%d live demo users after the two starts, want 20", n)
	}
}
