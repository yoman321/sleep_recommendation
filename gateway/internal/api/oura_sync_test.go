package api_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"sleepplanner/gateway/internal/store"
)

// Gates for phase 4 of plans/oura-ingest.md ("Typed sync"): G7 restricted to
// the 5 shape-1 types, G9 (on a shape-1 type; the daily_spo2 form lands with
// phase 5), and the route-level part of G13. G6 is in internal/normalize.

const (
	msgNotConnected = "Connect your Oura ring so we can read your sleep data."
	// The user's text for oura_reconnect_needed (2026-12-12), for both status error and revoked.
	msgReconnectNeeded = "Something went wrong with your Oura connection. Check that this app still has access in your Oura account, then connect again."
)

func ouraAuthorizePath(userID string) string {
	return "/v1/users/" + userID + "/connections/oura/authorize"
}

// G7, restricted to shape 1.
func TestOuraSyncTyped(t *testing.T) {
	env := newSyncEnv(t)
	uid := env.newUser(t)
	env.connect(t, uid, time.Now().Add(24*time.Hour))
	fx := shape1Fixtures()
	for typ, docs := range fx {
		env.fake.setDocs(typ, docs...)
	}
	q := syncQuery(shape1Types...)
	ctx := context.Background()

	counts := func() map[string]int {
		c := map[string]int{
			"sleep_sessions": env.count(t, `SELECT count(*) FROM sleep_sessions WHERE user_id = $1`, uid),
			"workouts":       env.count(t, `SELECT count(*) FROM workouts WHERE user_id = $1`, uid),
			"time_series":    env.count(t, `SELECT count(*) FROM time_series WHERE user_id = $1`, uid),
			"raw_payloads":   env.count(t, `SELECT count(*) FROM raw_payloads WHERE user_id = $1`, uid),
		}
		for _, kind := range []string{"sleep", "readiness", "activity"} {
			c["daily_scores kind="+kind] = env.count(t, `SELECT count(*) FROM daily_scores WHERE user_id = $1 AND kind = $2`, uid, kind)
		}
		c["daily_scores"] = env.count(t, `SELECT count(*) FROM daily_scores WHERE user_id = $1`, uid)
		for _, typ := range shape1Types {
			c["raw "+typ] = env.count(t,
				`SELECT count(*) FROM raw_payloads WHERE user_id = $1 AND provider = 'oura' AND resource_type = $2`, uid, typ)
		}
		return c
	}
	checkCounts := func(t *testing.T, want map[string]int) {
		t.Helper()
		got := counts()
		for _, k := range sortedKeys(want) {
			if got[k] != want[k] {
				t.Errorf("rows in %s: %d, want %d", k, got[k], want[k])
			}
		}
	}
	// unchanged is the report of a run where Oura's data did not change.
	unchanged := func() map[string]typeReport {
		return map[string]typeReport{
			"sleep":           {Status: "ok", Fetched: 3},
			"workout":         {Status: "ok", Fetched: 3, Rejected: 1},
			"daily_sleep":     {Status: "ok", Fetched: 2},
			"daily_readiness": {Status: "ok", Fetched: 2},
			"daily_activity":  {Status: "ok", Fetched: 2},
		}
	}
	firstCounts := map[string]int{
		"sleep_sessions": 3, "workouts": 2, "time_series": 0,
		"daily_scores": 6, "daily_scores kind=sleep": 2, "daily_scores kind=readiness": 2, "daily_scores kind=activity": 2,
		"raw sleep": 3, "raw workout": 3, "raw daily_sleep": 2, "raw daily_readiness": 2, "raw daily_activity": 2,
		"raw_payloads": 12,
	}

	// Guard: a new connection has never synced.
	if _, _, ls := env.connection(t, uid); ls != nil {
		t.Fatalf("last_synced_at = %v before any sync, want null", ls)
	}

	// --- first run ---------------------------------------------------------
	before := time.Now()
	status, body := env.sync(t, uid, q)
	after := time.Now()
	if status != http.StatusOK {
		t.Fatalf("first sync: status %d, want 200; body %s", status, body)
	}
	checkReports(t, parseSync(t, body, false), map[string]typeReport{
		"sleep":           {Status: "ok", Fetched: 3, Inserted: 3, RawAppended: 3},
		"workout":         {Status: "ok", Fetched: 3, Inserted: 2, RawAppended: 3, Rejected: 1},
		"daily_sleep":     {Status: "ok", Fetched: 2, Inserted: 2, RawAppended: 2},
		"daily_readiness": {Status: "ok", Fetched: 2, Inserted: 2, RawAppended: 2},
		"daily_activity":  {Status: "ok", Fetched: 2, Inserted: 2, RawAppended: 2},
	})
	checkCounts(t, firstCounts)

	connStatus, missing, lastSynced := env.connection(t, uid)
	if connStatus != "active" || len(missing) != 0 {
		t.Errorf("connection status %q missing_scopes %v, want active and empty", connStatus, missing)
	}
	if lastSynced == nil || lastSynced.Before(before.Add(-time.Second)) || lastSynced.After(after.Add(time.Second)) {
		t.Errorf("last_synced_at = %v, want a time during the sync (%s .. %s)", lastSynced, before.UTC(), after.UTC())
	}

	// Every type was asked for the given range, by start_date and end_date.
	// G1 of plans/oura-fetch-times.md: sleep asks one day more, so last
	// night's sleep (its day is today) comes the same day; the others ask to.
	seen := map[string]bool{}
	for _, r := range env.fake.requests() {
		seen[r.dataType] = true
		if r.nextToken != "" {
			continue
		}
		wantEnd := "2026-12-01"
		if r.dataType == "sleep" {
			wantEnd = "2026-12-02"
		}
		if r.startDate != "2026-11-01" || r.endDate != wantEnd {
			t.Errorf("%s asked for start_date %q end_date %q, want 2026-11-01 and %s", r.dataType, r.startDate, r.endDate, wantEnd)
		}
	}
	if got := sortedKeys(seen); !slices.Equal(got, sortedCopy(shape1Types)) {
		t.Errorf("types fetched %v, want %v", got, sortedCopy(shape1Types))
	}

	// Raw rows hold each document as received: content_hash is SHA-256 of its
	// bytes. The rejected document's raw row is written too.
	for _, c := range []struct{ typ, id, doc string }{
		{"sleep", "sleep-s1", fx["sleep"][0]},
		{"workout", "workout-bad", fx["workout"][2]},
	} {
		sum := sha256.Sum256([]byte(c.doc))
		if n := env.count(t, `SELECT count(*) FROM raw_payloads WHERE user_id = $1 AND provider = 'oura'
			AND resource_type = $2 AND external_id = $3 AND content_hash = $4`, uid, c.typ, c.id, hex.EncodeToString(sum[:])); n != 1 {
			t.Errorf("raw rows for %s %s with the hash of its bytes as received: %d, want 1", c.typ, c.id, n)
		}
	}

	// Typed rows carry the mapped values (G6 checks every field; this checks the sync uses the mapping).
	var sStart time.Time
	var sTZ string
	var sEff *int32
	if err := env.st.Pool.QueryRow(ctx, `SELECT start_at, tz, efficiency FROM sleep_sessions
		WHERE user_id = $1 AND source = 'oura' AND source_id = 'sleep-s1'`, uid).Scan(&sStart, &sTZ, &sEff); err != nil {
		t.Errorf("read sleep-s1: %v", err)
	} else if !sStart.Equal(time.Date(2026, 11, 9, 22, 15, 0, 0, time.UTC)) || sTZ != "+01:00" || sEff == nil || *sEff != 91 {
		t.Errorf("sleep-s1 start_at %s tz %q efficiency %v, want 2026-11-09T22:15:00Z +01:00 91", sStart, sTZ, sEff)
	}
	var wSport, wTZ string
	var wKcal *float64
	if err := env.st.Pool.QueryRow(ctx, `SELECT sport, tz, energy_kcal FROM workouts
		WHERE user_id = $1 AND source = 'oura' AND source_id = 'workout-w1'`, uid).Scan(&wSport, &wTZ, &wKcal); err != nil {
		t.Errorf("read workout-w1: %v", err)
	} else if wSport != "cycling" || wTZ != "-08:00" || wKcal == nil || *wKcal != 412.5 {
		t.Errorf("workout-w1 sport %q tz %q energy_kcal %v, want cycling -08:00 412.5", wSport, wTZ, wKcal)
	}

	readiness := func(t *testing.T) (id string, score *float64) {
		t.Helper()
		if err := env.st.Pool.QueryRow(ctx, `SELECT id, score FROM daily_scores
			WHERE user_id = $1 AND source = 'oura' AND source_id = 'drd-1' AND kind = 'readiness'`, uid).Scan(&id, &score); err != nil {
			t.Fatalf("read daily_scores drd-1: %v", err)
		}
		return id, score
	}
	drdID, drdScore := readiness(t)
	if drdScore == nil || *drdScore != 80 {
		t.Errorf("drd-1 score %v, want 80", drdScore)
	}

	// --- second identical run: nothing changes ----------------------------
	status, body = env.sync(t, uid, q)
	if status != http.StatusOK {
		t.Fatalf("second sync: status %d, want 200; body %s", status, body)
	}
	checkReports(t, parseSync(t, body, false), unchanged())
	checkCounts(t, firstCounts)

	// --- one changed document ---------------------------------------------
	changed := fixtureReadiness("drd-1", "2026-11-11", 85)
	env.fake.setDocs("daily_readiness", changed, fx["daily_readiness"][1])
	status, body = env.sync(t, uid, q)
	if status != http.StatusOK {
		t.Fatalf("sync after a change: status %d, want 200; body %s", status, body)
	}
	want := unchanged()
	want["daily_readiness"] = typeReport{Status: "ok", Fetched: 2, Updated: 1, RawAppended: 1}
	checkReports(t, parseSync(t, body, false), want)
	afterChange := overCounts(firstCounts, map[string]int{"raw daily_readiness": 3, "raw_payloads": 13})
	checkCounts(t, afterChange)

	id, score := readiness(t)
	if score == nil || *score != 85 {
		t.Errorf("drd-1 score after the change %v, want 85", score)
	}
	if id != drdID {
		t.Errorf("drd-1 row id %s after the change, want %s (updated in place)", id, drdID)
	}
	rows, err := env.st.Pool.Query(ctx, `SELECT body FROM provider_documents
		WHERE user_id = $1 AND provider = 'oura' AND resource_type = 'daily_readiness' AND external_id = 'drd-1'`, uid)
	if err != nil {
		t.Fatal(err)
	}
	var bodies []json.RawMessage
	for rows.Next() {
		var b json.RawMessage
		if err := rows.Scan(&b); err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, b)
	}
	rows.Close()
	if len(bodies) != 1 {
		t.Errorf("provider_documents has %d rows for drd-1, want 1", len(bodies))
	} else if !sameJSONValue(bodies[0], json.RawMessage(changed)) {
		t.Errorf("provider_documents body for drd-1 = %s, want the new body %s", bodies[0], changed)
	}

	// --- a sleep changed to type=deleted ----------------------------------
	env.fake.setDocs("sleep", fx["sleep"][0], fixtureSleep("sleep-s2", "deleted", 88), fx["sleep"][2])
	status, body = env.sync(t, uid, q)
	if status != http.StatusOK {
		t.Fatalf("sync after a deleted sleep: status %d, want 200; body %s", status, body)
	}
	want = unchanged()
	want["sleep"] = typeReport{Status: "ok", Fetched: 3, Deleted: 1, RawAppended: 1}
	checkReports(t, parseSync(t, body, false), want)
	checkCounts(t, overCounts(afterChange, map[string]int{"sleep_sessions": 2, "raw sleep": 4, "raw_payloads": 14}))
	if n := env.count(t, `SELECT count(*) FROM sleep_sessions WHERE user_id = $1 AND source_id = 'sleep-s2'`, uid); n != 0 {
		t.Errorf("sleep-s2 still has %d sleep_sessions rows after type=deleted, want 0", n)
	}
}

// overCounts returns a copy of base with over applied.
func overCounts(base, over map[string]int) map[string]int {
	out := make(map[string]int, len(base))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}

func sameJSONValue(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// G9, on a shape-1 type: one type refused for a missing scope never stops
// the others, and the connection stays active.
func TestOuraSyncMissingScope(t *testing.T) {
	env := newSyncEnv(t)
	fx := shape1Fixtures()
	for typ, docs := range fx {
		env.fake.setDocs(typ, docs...)
	}
	others := map[string]typeReport{
		"sleep":          {Status: "ok", Fetched: 3, Inserted: 3, RawAppended: 3},
		"workout":        {Status: "ok", Fetched: 3, Inserted: 2, RawAppended: 3, Rejected: 1},
		"daily_sleep":    {Status: "ok", Fetched: 2, Inserted: 2, RawAppended: 2},
		"daily_activity": {Status: "ok", Fetched: 2, Inserted: 2, RawAppended: 2},
	}

	for _, c := range []struct {
		name        string
		status      int
		body        string
		wantMissing []string
	}{
		// The phase 3 build reads scope names from detail. The real body is unchecked until phase 6.
		{"401 Missing Scopes naming daily", http.StatusUnauthorized, `{"detail":"Missing Scopes: daily"}`, []string{"daily"}},
		// No scope named: the type name is stored instead (plan, A9).
		{"403 naming no scope", http.StatusForbidden, `{"detail":"Forbidden"}`, []string{"daily_readiness"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			uid := env.newUser(t)
			env.connect(t, uid, time.Now().Add(24*time.Hour))
			env.fake.setRefusal("daily_readiness", c.status, c.body)
			tokens := env.fake.tokenCount()

			status, body := env.sync(t, uid, syncQuery(shape1Types...))
			if status != http.StatusOK {
				t.Fatalf("status %d, want 200 (skipped_scope alone is not a failure); body %s", status, body)
			}
			rep := parseSync(t, body, true)
			want := overReports(others, map[string]typeReport{"daily_readiness": {Status: "skipped_scope"}})
			checkReports(t, rep, want)

			connStatus, missing, lastSynced := env.connection(t, uid)
			if connStatus != "active" {
				t.Errorf("connection status %q, want active", connStatus)
			}
			if !slices.Equal(missing, c.wantMissing) {
				t.Errorf("missing_scopes %v, want %v", missing, c.wantMissing)
			}
			if lastSynced == nil {
				t.Errorf("last_synced_at is null, want set (other types finished ok)")
			}
			if n := env.fake.tokenCount() - tokens; n != 0 {
				t.Errorf("token URL hit %d times, want 0 (a refused scope is not a bad token)", n)
			}
			if n := env.count(t, `SELECT count(*) FROM daily_scores WHERE user_id = $1`, uid); n != 4 {
				t.Errorf("daily_scores rows %d, want 4 (sleep and activity only)", n)
			}
			if n := env.count(t, `SELECT count(*) FROM raw_payloads WHERE user_id = $1`, uid); n != 10 {
				t.Errorf("raw_payloads rows %d, want 10 (none for daily_readiness)", n)
			}
			var noticeMissing []string
			if err := json.Unmarshal(rep.notice["missing_scopes"], &noticeMissing); err != nil || !slices.Equal(noticeMissing, c.wantMissing) {
				t.Errorf("notice.missing_scopes %s, want %v", rep.notice["missing_scopes"], c.wantMissing)
			}
		})
	}
}

func overReports(base, over map[string]typeReport) map[string]typeReport {
	out := make(map[string]typeReport, len(base))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}

// checkPermissionError checks a 409 from the sync route: code, the exact
// message, and action_url = that user's authorize path.
func checkPermissionError(t *testing.T, status int, body []byte, userID, code, message string) permissionError {
	t.Helper()
	if status != http.StatusConflict {
		t.Fatalf("status %d, want 409 %s; body %s", status, code, body)
	}
	e := parsePermissionError(t, body)
	if e.Code != code {
		t.Errorf("code %q, want %q", e.Code, code)
	}
	if e.Message != message {
		t.Errorf("message %q, want %q", e.Message, message)
	}
	if want := ouraAuthorizePath(userID); e.ActionURL != want {
		t.Errorf("action_url %q, want %q", e.ActionURL, want)
	}
	return e
}

// checkCleanSync syncs once more and wants 200, every listed type ok, no
// notice, and an active connection with no missing scopes.
func checkCleanSync(t *testing.T, env *syncEnv, userID string, types ...string) {
	t.Helper()
	status, body := env.sync(t, userID, syncQuery(types...))
	if status != http.StatusOK {
		t.Fatalf("sync after reconnect: status %d, want 200; body %s", status, body)
	}
	rep := parseSync(t, body, false)
	for _, typ := range types {
		if rep.types[typ].Status != "ok" {
			t.Errorf("after reconnect, types.%s = %v, want status ok", typ, rep.types[typ])
		}
	}
	connStatus, missing, _ := env.connection(t, userID)
	if connStatus != "active" || len(missing) != 0 {
		t.Errorf("after reconnect, connection status %q missing_scopes %v, want active and empty", connStatus, missing)
	}
}

// G13: no usable connection.
func TestOuraSyncNotConnected(t *testing.T) {
	env := newSyncEnv(t)
	env.fake.setDocs("sleep") // an empty page once connected
	ctx := context.Background()

	for _, c := range []struct {
		name  string
		setup func(t *testing.T, userID string)
	}{
		{"no row", func(*testing.T, string) {}},
		{"status pending", func(t *testing.T, userID string) {
			in := store.ConnectionInput{Provider: "oura"}
			if err := in.Normalize(); err != nil {
				t.Fatal(err)
			}
			if _, _, err := env.st.Connections.Create(ctx, userID, in); err != nil {
				t.Fatal(err)
			}
		}},
		// An old row, or one edited by hand in the database: active, no tokens, so
		// not usable. The generic route can no longer make it (fe-ready G7).
		{"active with no tokens", func(t *testing.T, userID string) {
			if _, err := env.st.Pool.Exec(ctx,
				`INSERT INTO connections (user_id, provider, status) VALUES ($1, 'oura', 'active')`, userID); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			uid := env.newUser(t)
			c.setup(t, uid)
			tokens, reqs := env.fake.tokenCount(), len(env.fake.requests())

			status, body := env.sync(t, uid, syncQuery("sleep"))
			e := checkPermissionError(t, status, body, uid, "oura_not_connected", msgNotConnected)
			if n := env.fake.tokenCount() - tokens; n != 0 {
				t.Errorf("token URL hit %d times, want 0", n)
			}
			if n := len(env.fake.requests()) - reqs; n != 0 {
				t.Errorf("%d data requests, want 0", n)
			}

			// Opening action_url leads to Oura; connecting with all 10 ends the error.
			env.reconnect(t, e.ActionURL, ouraScopes)
			checkCleanSync(t, env, uid, "sleep")
		})
	}
}

// G13: access lost. The sync route itself answers 409 oura_reconnect_needed
// when the refresh is refused (status error) or when Oura refuses the token
// straight after a good refresh (status revoked).
func TestOuraSyncReconnectNeeded(t *testing.T) {
	env := newSyncEnv(t)
	env.fake.setDocs("sleep")

	for _, c := range []struct {
		name       string
		flag       func(f *syncFake, on bool)
		wantStatus string
		wantData   int // data requests the failing sync makes
	}{
		{"refresh invalid_grant", func(f *syncFake, on bool) { f.refuseRefresh = on }, "error", 0},
		{"401 straight after a good refresh", func(f *syncFake, on bool) { f.refreshedRefused = on }, "revoked", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			uid := env.newUser(t)
			env.connect(t, uid, time.Now().Add(2*time.Minute)) // expiring: the sync refreshes first
			env.fake.set(func(f *syncFake) { c.flag(f, true) })
			t.Cleanup(func() { env.fake.set(func(f *syncFake) { c.flag(f, false) }) })
			tokens, reqs := env.fake.tokenCount(), len(env.fake.requests())

			status, body := env.sync(t, uid, syncQuery("sleep"))
			e := checkPermissionError(t, status, body, uid, "oura_reconnect_needed", msgReconnectNeeded)
			if n := env.fake.tokenCount() - tokens; n != 1 {
				t.Errorf("token URL hit %d times, want 1", n)
			}
			if n := len(env.fake.requests()) - reqs; n != c.wantData {
				t.Errorf("%d data requests, want %d", n, c.wantData)
			}
			if s, _, _ := env.connection(t, uid); s != c.wantStatus {
				t.Errorf("connection status %q, want %q", s, c.wantStatus)
			}

			// A second sync is refused before any call to Oura.
			tokens = env.fake.tokenCount()
			status, body = env.sync(t, uid, syncQuery("sleep"))
			checkPermissionError(t, status, body, uid, "oura_reconnect_needed", msgReconnectNeeded)
			if n := env.fake.tokenCount() - tokens; n != 0 {
				t.Errorf("second sync hit the token URL %d times, want 0", n)
			}

			env.fake.set(func(f *syncFake) { c.flag(f, false) })
			env.reconnect(t, e.ActionURL, ouraScopes)
			checkCleanSync(t, env, uid, "sleep")
		})
	}
}

// G13: some data not shared. A 200 with a notice, which a reconnect granting
// all 10 scopes clears.
func TestOuraSyncNotice(t *testing.T) {
	env := newSyncEnv(t)
	env.fake.setDocs("sleep")

	checkNotice := func(t *testing.T, rep syncReport, userID string, missing []string) string {
		t.Helper()
		if rep.notice == nil {
			t.Fatalf("no notice in the sync response")
		}
		if k := sortedKeys(rep.notice); !slices.Equal(k, []string{"action_url", "code", "message", "missing_scopes"}) {
			t.Errorf("notice keys %v, want [action_url code message missing_scopes]", k)
		}
		if code := noticeString(t, rep.notice, "code"); code != "oura_missing_scopes" {
			t.Errorf("notice.code %q, want oura_missing_scopes", code)
		}
		wantMsg := "Some Oura data is not shared: " + strings.Join(missing, ", ") + ". Connect again and allow all items to share it."
		if msg := noticeString(t, rep.notice, "message"); msg != wantMsg {
			t.Errorf("notice.message %q, want %q", msg, wantMsg)
		}
		actionURL := noticeString(t, rep.notice, "action_url")
		if want := ouraAuthorizePath(userID); actionURL != want {
			t.Errorf("notice.action_url %q, want %q", actionURL, want)
		}
		var got []string
		if err := json.Unmarshal(rep.notice["missing_scopes"], &got); err != nil || !slices.Equal(got, missing) {
			t.Errorf("notice.missing_scopes %s, want %v", rep.notice["missing_scopes"], missing)
		}
		return actionURL
	}

	t.Run("token response grants 9 of 10", func(t *testing.T) {
		uid := env.newUser(t)
		nine := slices.DeleteFunc(slices.Clone(ouraScopes), func(s string) bool { return s == "heart_health" })
		env.reconnect(t, ouraAuthorizePath(uid), nine)

		status, body := env.sync(t, uid, syncQuery("sleep"))
		if status != http.StatusOK {
			t.Fatalf("status %d, want 200; body %s", status, body)
		}
		rep := parseSync(t, body, true)
		checkReports(t, rep, map[string]typeReport{"sleep": {Status: "ok"}})
		actionURL := checkNotice(t, rep, uid, []string{"heart_health"})

		env.reconnect(t, actionURL, ouraScopes)
		checkCleanSync(t, env, uid, "sleep")
	})

	t.Run("Missing Scopes reply naming spo2", func(t *testing.T) {
		uid := env.newUser(t)
		env.reconnect(t, ouraAuthorizePath(uid), ouraScopes)
		env.fake.setRefusal("daily_sleep", http.StatusUnauthorized, `{"detail":"Missing Scopes: spo2"}`)

		status, body := env.sync(t, uid, syncQuery("sleep", "daily_sleep"))
		if status != http.StatusOK {
			t.Fatalf("status %d, want 200; body %s", status, body)
		}
		rep := parseSync(t, body, true)
		checkReports(t, rep, map[string]typeReport{"sleep": {Status: "ok"}, "daily_sleep": {Status: "skipped_scope"}})
		actionURL := checkNotice(t, rep, uid, []string{"spo2"})
		if s, _, _ := env.connection(t, uid); s != "active" {
			t.Errorf("connection status %q, want active", s)
		}

		env.fake.setDocs("daily_sleep") // the person allowed it this time
		env.reconnect(t, actionURL, ouraScopes)
		checkCleanSync(t, env, uid, "sleep", "daily_sleep")
	})
}

// G1b of plans/oura-fetch-times.md: when Oura refuses sleep's end_date one
// day after to (400 or 422), sleep is asked once more with end_date = to, and
// the run goes on as before.
func TestOuraSyncSleepEndDateRefused(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnprocessableEntity} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			env, h := newHookSyncEnv(t)
			uid := env.newUser(t)
			env.connect(t, uid, time.Now().Add(24*time.Hour))
			fx := shape1Fixtures()
			env.fake.setDocs("sleep", fx["sleep"]...)
			h.setHook(func(w http.ResponseWriter, r *http.Request, dataType string) bool {
				if dataType == "sleep" && r.URL.Query().Get("end_date") == "2026-12-02" {
					writeJSONBody(w, status, `{"detail":"end_date is in the future"}`)
					return true
				}
				return false
			})

			code, body := env.sync(t, uid, syncQuery("sleep"))
			if code != http.StatusOK {
				t.Fatalf("sync: status %d, want 200; body %s", code, body)
			}
			var ends []string
			for _, r := range h.arrivals() {
				if r.dataType == "sleep" && r.query.Get("next_token") == "" {
					ends = append(ends, r.query.Get("end_date"))
				}
			}
			if want := []string{"2026-12-02", "2026-12-01"}; !slices.Equal(ends, want) {
				t.Errorf("%d sleep requests with end_date %v, want %d with %v", len(ends), ends, len(want), want)
			}
			checkReports(t, parseSync(t, body, false), map[string]typeReport{
				"sleep": {Status: "ok", Fetched: 3, Inserted: 3, RawAppended: 3},
			})
		})
	}
}
