package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"sleepplanner/gateway/internal/store"
)

// Gates G8 and G10 of plans/oura-fewer-calls.md: POST
// /v1/users/{userID}/connections/oura/refresh, the page's short run. Real
// clock. "Requests" are fake-Oura data requests with no next_token.

const refreshPattern = "POST /v1/users/{userID}/connections/oura/refresh"

// pageTypes are the plan's PageTypes, copied, not read from the oura package.
var pageTypes = []string{"daily_activity", "daily_readiness", "daily_sleep", "heartrate", "sleep", "workout"}

// refreshUser makes a user in America/Toronto with an API token, connects
// Oura with a token that expires at expires, and serves allFixtures. With
// imported, imported_at is now(). Either way the person has one kept daily
// run that started 31 minutes ago.
func refreshUser(t *testing.T, env *syncEnv, expires time.Time, imported bool) string {
	t.Helper()
	ctx := context.Background()
	in := store.UserInput{DisplayName: "oura-refresh-gate", Timezone: schedTZ}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	u, err := env.st.Users.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.st.Users.Delete(context.Background(), u.ID) })
	addToken(t, env.st, u.ID)
	env.connect(t, u.ID, expires)
	setAllDocs(env, allFixtures())
	if imported {
		if _, err := env.st.Pool.Exec(ctx, `UPDATE connections SET imported_at = now() WHERE user_id = $1 AND provider = 'oura'`, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := env.st.Pool.Exec(ctx, `INSERT INTO sync_runs
		(user_id, provider, kind, from_day, to_day, outcome, failed_types, started_at, finished_at)
		VALUES ($1, 'oura', 'daily', current_date - 13, current_date, 'ok', '{}',
		        now() - interval '31 minutes', now() - interval '30 minutes')`, u.ID); err != nil {
		t.Fatal(err)
	}
	return u.ID
}

// refreshRun is what one POST did.
type refreshRun struct {
	status   int
	body     string // the body, less writeJSON's one trailing newline
	first    []fullReq
	tokens   int
	took     time.Duration
	runsRows int
}

// postRefresh calls the route with the user's token and counts what it did.
func postRefresh(t *testing.T, env *syncEnv, h *hookFake, uid string) refreshRun {
	t.Helper()
	before, tokens := len(h.arrivals()), env.fake.tokenCount()
	start := time.Now()
	status, _, body := send(t, "POST", env.srv.URL+"/v1/users/"+uid+"/connections/oura/refresh", "Bearer "+tokenOf(uid), "")
	r := refreshRun{status: status, body: strings.TrimSuffix(string(body), "\n"), took: time.Since(start)}
	for _, q := range h.arrivals()[before:] {
		if q.query.Get("next_token") == "" {
			r.first = append(r.first, q)
		}
	}
	r.tokens = env.fake.tokenCount() - tokens
	r.runsRows = env.count(t, `SELECT count(*) FROM sync_runs WHERE user_id = $1`, uid)
	return r
}

// refreshDates are today-2 and today in America/Toronto.
func refreshDates() (from, to string) {
	loc, err := time.LoadLocation(schedTZ)
	if err != nil {
		panic(err)
	}
	y, m, d := time.Now().In(loc).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return today.AddDate(0, 0, -2).Format(time.DateOnly), today.Format(time.DateOnly)
}

// checkPageRun wants 6 first-page requests, one per page type, the date
// types asking today-2..today, and sleep today-2..today+1
// (plans/oura-fetch-times.md, Design 1).
func checkPageRun(t *testing.T, r refreshRun) {
	t.Helper()
	if len(r.first) != 6 {
		t.Errorf("%d first-page data requests, want 6", len(r.first))
	}
	var types []string
	from, to := refreshDates()
	for _, q := range r.first {
		types = append(types, q.dataType)
		if !slices.Contains(dateTypes, q.dataType) {
			continue
		}
		end := to
		if q.dataType == "sleep" {
			end = nextDay(to)
		}
		if s, e := q.query.Get("start_date"), q.query.Get("end_date"); s != from || e != end {
			t.Errorf("%s asked %s..%s, want %s..%s", q.dataType, s, e, from, end)
		}
	}
	slices.Sort(types)
	if !slices.Equal(types, pageTypes) {
		t.Errorf("types fetched %v, want %v", types, pageTypes)
	}
}

// nextDay is the day after day (YYYY-MM-DD).
func nextDay(day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return d.AddDate(0, 0, 1).Format(time.DateOnly)
}

// newestRun reads the user's newest sync_runs row.
func newestRun(t *testing.T, env *syncEnv, uid string) (kind, outcome, from, to string, failed []string) {
	t.Helper()
	if err := env.st.Pool.QueryRow(context.Background(), `SELECT kind, outcome, from_day::text, to_day::text, failed_types
		FROM sync_runs WHERE user_id = $1 ORDER BY started_at DESC, id DESC LIMIT 1`, uid).Scan(&kind, &outcome, &from, &to, &failed); err != nil {
		t.Fatalf("read the newest sync_runs row: %v", err)
	}
	return kind, outcome, from, to, failed
}

// refreshScenarioKept is G8a: a due person gets one page run, kept.
func refreshScenarioKept(t *testing.T, env *syncEnv, h *hookFake) (uid string, counts map[string]int) {
	t.Helper()
	uid = refreshUser(t, env, time.Now().Add(24*time.Hour), true)
	r := postRefresh(t, env, h, uid)
	if r.status != http.StatusOK || r.body != `{"refreshed":true}` {
		t.Fatalf("POST refresh: status %d body %s, want 200 {\"refreshed\":true}", r.status, r.body)
	}
	checkPageRun(t, r)
	if r.runsRows != 2 {
		t.Errorf("%d sync_runs rows, want 2 (the daily and 1 new)", r.runsRows)
	}
	from, to := refreshDates()
	if k, o, f, e, _ := newestRun(t, env, uid); k != "hourly" || o != "ok" || f != from || e != to {
		t.Errorf("new row %s %s %s..%s, want hourly ok %s..%s", k, o, f, e, from, to)
	}
	return uid, dataRows(t, env, uid)
}

// refreshScenarioFailed is G8g: a type that fails undoes the page run.
func refreshScenarioFailed(t *testing.T, env *syncEnv, h *hookFake) string {
	t.Helper()
	uid := refreshUser(t, env, time.Now().Add(24*time.Hour), true)
	env.fake.setRefusal("sleep", http.StatusInternalServerError, `{"detail":"Internal Server Error"}`)
	before := dataRows(t, env, uid)
	r := postRefresh(t, env, h, uid)
	if r.status != http.StatusOK || r.body != `{"refreshed":false}` {
		t.Fatalf("POST refresh: status %d body %s, want 200 {\"refreshed\":false}", r.status, r.body)
	}
	if r.runsRows != 2 {
		t.Errorf("%d sync_runs rows, want 2 (the daily and 1 new)", r.runsRows)
	}
	if k, o, _, _, failed := newestRun(t, env, uid); k != "hourly" || o != "failed" || !slices.Equal(failed, []string{"sleep"}) {
		t.Errorf("new row %s %s failed_types %v, want hourly failed [sleep]", k, o, failed)
	}
	if after := dataRows(t, env, uid); !maps.Equal(before, after) {
		t.Errorf("data rows %v after an undone page run, want %v unchanged", after, before)
	}
	return uid
}

// G8 a to c: a run, then none for 30 minutes, then another that adds nothing.
func TestOuraRefreshThrottle(t *testing.T) {
	env, h := newHookSyncEnv(t)
	uid, counts := refreshScenarioKept(t, env, h)

	r := postRefresh(t, env, h, uid)
	if r.status != http.StatusOK || r.body != `{"refreshed":false}` {
		t.Errorf("POST again at once: status %d body %s, want 200 {\"refreshed\":false}", r.status, r.body)
	}
	if len(r.first) != 0 || r.tokens != 0 || r.runsRows != 2 {
		t.Errorf("POST again at once: %d data requests, %d token calls, %d sync_runs rows; want 0, 0, 2",
			len(r.first), r.tokens, r.runsRows)
	}

	if _, err := env.st.Pool.Exec(context.Background(), `UPDATE sync_runs SET started_at = started_at - interval '31 minutes',
		finished_at = finished_at - interval '31 minutes' WHERE user_id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	r = postRefresh(t, env, h, uid)
	if r.status != http.StatusOK || r.body != `{"refreshed":true}` {
		t.Errorf("POST 31 min later: status %d body %s, want 200 {\"refreshed\":true}", r.status, r.body)
	}
	checkPageRun(t, r)
	if after := dataRows(t, env, uid); !maps.Equal(counts, after) {
		t.Errorf("data rows %v after the same data again, want %v", after, counts)
	}
}

// G8d: a person not imported yet gets no page run.
func TestOuraRefreshNotImported(t *testing.T) {
	env, h := newHookSyncEnv(t)
	uid := refreshUser(t, env, time.Now().Add(24*time.Hour), false)
	r := postRefresh(t, env, h, uid)
	if r.status != http.StatusOK || r.body != `{"refreshed":false}` {
		t.Errorf("POST refresh: status %d body %s, want 200 {\"refreshed\":false}", r.status, r.body)
	}
	if len(r.first) != 0 || r.runsRows != 1 {
		t.Errorf("%d data requests, %d sync_runs rows; want 0 and 1", len(r.first), r.runsRows)
	}
}

// G8e: while another connection holds the person's sync lock, the page run
// answers at once and fetches nothing.
func TestOuraRefreshLockHeld(t *testing.T) {
	env, h := newHookSyncEnv(t)
	uid := refreshUser(t, env, time.Now().Add(time.Hour), true)

	locked, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- env.st.InTx(context.Background(), func(tx *store.Store) error {
			if err := tx.SyncRuns.LockPerson(context.Background(), uid); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	select {
	case <-locked:
	case err := <-done:
		t.Fatalf("hold the lock: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("could not take the lock within 10 s")
	}

	r := postRefresh(t, env, h, uid)
	close(release)
	if err := <-done; err != nil {
		t.Errorf("hold the lock: %v", err)
	}
	if r.took >= 3*time.Second {
		t.Errorf("answered in %s, want under 3 s", r.took)
	}
	if r.status != http.StatusOK || r.body != `{"refreshed":false}` {
		t.Errorf("POST refresh: status %d body %s, want 200 {\"refreshed\":false}", r.status, r.body)
	}
	if len(r.first) != 0 || r.tokens != 0 || r.runsRows != 1 {
		t.Errorf("%d data requests, %d token calls, %d sync_runs rows; want 0, 0, 1", len(r.first), r.tokens, r.runsRows)
	}
}

// G8f: a revoked connection answers 409; a server without Oura, 503.
func TestOuraRefreshRefusals(t *testing.T) {
	env, h := newHookSyncEnv(t)
	uid := refreshUser(t, env, time.Now().Add(24*time.Hour), true)
	if _, err := env.st.Pool.Exec(context.Background(), `UPDATE connections SET status = 'revoked' WHERE user_id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	r := postRefresh(t, env, h, uid)
	if r.status != http.StatusConflict || errorCode([]byte(r.body)) != "oura_reconnect_needed" {
		t.Errorf("revoked: status %d body %s, want 409 oura_reconnect_needed", r.status, r.body)
	}
	if len(r.first) != 0 {
		t.Errorf("revoked: %d data requests, want 0", len(r.first))
	}

	plain := newTestServer(t)
	pid, tok := newTokenUser(t, seedStore(t), store.UserInput{DisplayName: "g8f"})
	status, _, body := send(t, "POST", plain.URL+"/v1/users/"+pid+"/connections/oura/refresh", "Bearer "+tok, "")
	if status != http.StatusServiceUnavailable || errorCode(body) != "not_configured" {
		t.Errorf("no Oura config: status %d body %s, want 503 not_configured", status, body)
	}
}

// G8g.
func TestOuraRefreshFailedType(t *testing.T) {
	env, h := newHookSyncEnv(t)
	refreshScenarioFailed(t, env, h)
}

// G10: the page runs log no user id, token or client secret; one line per
// run with kind and outcome; the request line names the route pattern.
func TestOuraRefreshLogs(t *testing.T) {
	logs := captureLogs(t)
	env, h := newHookSyncEnv(t)
	start := len(logs.String())
	a, _ := refreshScenarioKept(t, env, h)
	g := refreshScenarioFailed(t, env, h)
	out := logs.String()[start:]

	secrets := map[string]string{"client secret": env.fake.clientSecret, "user id a": a, "user id g": g}
	for i, tok := range h.tokens() {
		secrets["access token "+strconv.Itoa(i+1)] = tok
	}
	for _, what := range sortedKeys(secrets) {
		if strings.Contains(out, secrets[what]) {
			t.Errorf("logs contain the %s", what)
		}
	}
	if got, want := runLines(t, out), []kindOutcome{{"hourly", "ok"}, {"hourly", "failed"}}; !slices.Equal(got, want) {
		t.Errorf("log lines with kind and outcome: %v, want %v", got, want)
	}
	n := 0
	for _, line := range strings.Split(out, "\n") {
		var m map[string]any
		if line == "" || json.Unmarshal([]byte(line), &m) != nil || m["msg"] != "request" {
			continue
		}
		if m["pattern"] == refreshPattern {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d request lines with pattern %q, want 2", n, refreshPattern)
	}
}

// fixtureSleepOn is a long_sleep whose day is day: the night that ended on
// the morning of day, in UTC-5.
func fixtureSleepOn(id, day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	prev := d.AddDate(0, 0, -1).Format(time.DateOnly)
	return fmt.Sprintf(`{"id":%q,"day":%q,"type":"long_sleep",`+
		`"bedtime_start":"%sT23:15:00-05:00","bedtime_end":"%sT07:03:30-05:00",`+
		`"total_sleep_duration":25740,"deep_sleep_duration":5130,"rem_sleep_duration":6270,"light_sleep_duration":14340,`+
		`"awake_time":2370,"latency":540,"efficiency":90,"average_hrv":47,"lowest_heart_rate":49,"average_heart_rate":53.625,`+
		`"time_in_bed":28110,"average_breath":14.875}`, id, day, prev, day)
}

// serveSleepBefore makes the fake answer sleep as Oura does, by the evidence
// in plans/oura-fetch-times.md (Goal 1): only documents whose day is before
// end_date. docs are every document it holds.
func serveSleepBefore(h *hookFake, docs []string) {
	h.setHook(func(w http.ResponseWriter, r *http.Request, dataType string) bool {
		if dataType != "sleep" {
			return false
		}
		end := r.URL.Query().Get("end_date")
		var out []string
		for _, doc := range docs {
			var d struct {
				Day string `json:"day"`
			}
			if json.Unmarshal([]byte(doc), &d) == nil && d.Day < end {
				out = append(out, doc)
			}
		}
		writeJSONBody(w, http.StatusOK, `{"data":[`+strings.Join(out, ",")+`],"next_token":null}`)
		return true
	})
}

// G2 of plans/oura-fetch-times.md: a page run brings last night's sleep, whose
// day is today, the same day.
func TestOuraRefreshBringsLastNight(t *testing.T) {
	env, h := newHookSyncEnv(t)
	uid := refreshUser(t, env, time.Now().Add(24*time.Hour), true)
	_, today := refreshDates()
	serveSleepBefore(h, append(allFixtures()["sleep"], fixtureSleepOn("sleep-today", today)))

	r := postRefresh(t, env, h, uid)
	if r.status != http.StatusOK || r.body != `{"refreshed":true}` {
		t.Fatalf("POST refresh: status %d body %s, want 200 {\"refreshed\":true}", r.status, r.body)
	}
	if n := env.count(t, `SELECT count(*) FROM sleep_sessions WHERE user_id = $1 AND day = $2::date`, uid, today); n != 1 {
		t.Errorf("%d sleep_sessions rows for today (%s), want 1 (last night)", n, today)
	}
}
