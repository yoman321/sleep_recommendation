package api_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Gates for phase 5 of plans/oura-ingest.md ("Everything else"): G7 in full
// (all 19 types), the second half of G8 (G8's first half is in
// internal/providers/oura), G9 on daily_spo2, G10, and all of G11.

var (
	rangeFrom = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	rangeTo   = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
)

// wantWindows is how many 7-day windows cover 2026-11-01 .. 2026-12-01
// (30 days, or 31 if the last day counts whole).
const wantWindows = 5

// metricOf is the time_series metric each sample type writes (plan, shape 3).
var metricOf = map[string]string{"heartrate": "heart_rate", "ring_battery_level": "ring_battery"}

// allCounts reads every count G7 compares, for one user.
func allCounts(t *testing.T, env *syncEnv, uid string) map[string]int {
	t.Helper()
	c := map[string]int{
		"sleep_sessions":     env.count(t, `SELECT count(*) FROM sleep_sessions WHERE user_id = $1`, uid),
		"workouts":           env.count(t, `SELECT count(*) FROM workouts WHERE user_id = $1`, uid),
		"daily_scores":       env.count(t, `SELECT count(*) FROM daily_scores WHERE user_id = $1`, uid),
		"raw_payloads":       env.count(t, `SELECT count(*) FROM raw_payloads WHERE user_id = $1`, uid),
		"provider_documents": env.count(t, `SELECT count(*) FROM provider_documents WHERE user_id = $1`, uid),
		"time_series":        env.count(t, `SELECT count(*) FROM time_series WHERE user_id = $1`, uid),
	}
	for _, typ := range allTypes {
		c["raw "+typ] = env.count(t,
			`SELECT count(*) FROM raw_payloads WHERE user_id = $1 AND provider = 'oura' AND resource_type = $2`, uid, typ)
	}
	for _, m := range []string{"heart_rate", "ring_battery"} {
		c["time_series "+m] = env.count(t,
			`SELECT count(*) FROM time_series WHERE user_id = $1 AND source = 'oura' AND metric = $2`, uid, m)
	}
	return c
}

func checkAllCounts(t *testing.T, env *syncEnv, uid string, want map[string]int) {
	t.Helper()
	got := allCounts(t, env, uid)
	if g, w := sortedKeys(got), sortedKeys(want); !slices.Equal(g, w) {
		t.Fatalf("test bug: counted %v, want keys %v", g, w)
	}
	for _, k := range sortedKeys(want) {
		if got[k] != want[k] {
			t.Errorf("rows in %s: %d, want %d", k, got[k], want[k])
		}
	}
}

// allFirstCounts is every count after the first run over allFixtures.
var allFirstCounts = map[string]int{
	"sleep_sessions": 3, "workouts": 2, "daily_scores": 6,
	"raw sleep": 3, "raw workout": 3, "raw daily_sleep": 2, "raw daily_readiness": 2, "raw daily_activity": 2,
	"raw daily_spo2": 2, "raw daily_stress": 1, "raw daily_resilience": 1, "raw daily_cardiovascular_age": 1,
	"raw vO2_max": 1, "raw session": 1, "raw tag": 1, "raw enhanced_tag": 1, "raw rest_mode_period": 1,
	"raw sleep_time": 1, "raw ring_configuration": 2, "raw personal_info": 1,
	"raw heartrate": 0, "raw ring_battery_level": 0, // samples never go to raw_payloads
	"raw_payloads": 26, "provider_documents": 26,
	"time_series": 5, "time_series heart_rate": 3, "time_series ring_battery": 2,
}

// providerBodies reads provider_documents' bodies for one document.
func providerBodies(t *testing.T, env *syncEnv, uid, typ, id string) []json.RawMessage {
	t.Helper()
	rows, err := env.st.Pool.Query(context.Background(), `SELECT body FROM provider_documents
		WHERE user_id = $1 AND provider = 'oura' AND resource_type = $2 AND external_id = $3`, uid, typ, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []json.RawMessage
	for rows.Next() {
		var b json.RawMessage
		if err := rows.Scan(&b); err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// G7 in full, and G8's second half: all 19 types served by the fake.
func TestOuraSyncAll(t *testing.T) {
	env, fake := newAllSyncEnv(t)
	uid := env.newUser(t)
	env.connect(t, uid, time.Now().Add(24*time.Hour))
	fx := allFixtures()
	for typ, docs := range fx {
		env.fake.setDocs(typ, docs...)
	}
	q := syncRange() // no types=: every type
	ctx := context.Background()

	// --- first run ---------------------------------------------------------
	before := time.Now()
	status, body := env.sync(t, uid, q)
	after := time.Now()
	if status != http.StatusOK {
		t.Fatalf("first sync: status %d, want 200; body %s", status, body)
	}
	checkReports(t, parseSync(t, body, false), firstReports(fx))
	checkAllCounts(t, env, uid, allFirstCounts)

	connStatus, missing, lastSynced := env.connection(t, uid)
	if connStatus != "active" || len(missing) != 0 {
		t.Errorf("connection status %q missing_scopes %v, want active and empty", connStatus, missing)
	}
	if lastSynced == nil || lastSynced.Before(before.Add(-time.Second)) || lastSynced.After(after.Add(time.Second)) {
		t.Errorf("last_synced_at = %v, want a time during the sync", lastSynced)
	}

	// Every one of the 19 types was fetched, each in its query style.
	reqs := fake.requests()
	seen := map[string]bool{}
	for _, r := range reqs {
		seen[r.dataType] = true
		if r.query.Get("next_token") != "" || slices.Contains(sampleTypes, r.dataType) {
			continue
		}
		rest := url.Values{}
		for k, v := range r.query {
			rest[k] = v
		}
		if slices.Contains(noQueryTypes, r.dataType) {
			if len(rest) != 0 {
				t.Errorf("%s asked with query %v, want none (plan: no date query)", r.dataType, rest)
			}
			continue
		}
		delete(rest, "start_date")
		delete(rest, "end_date")
		// G1 of plans/oura-fetch-times.md: only sleep asks one day more.
		wantEnd := "2026-12-01"
		if r.dataType == "sleep" {
			wantEnd = "2026-12-02"
		}
		if len(rest) != 0 || r.query.Get("start_date") != "2026-11-01" || r.query.Get("end_date") != wantEnd {
			t.Errorf("%s asked with %v, want start_date 2026-11-01, end_date %s, nothing else", r.dataType, r.query, wantEnd)
		}
	}
	if got, want := sortedKeys(seen), sortedCopy(allTypes); !slices.Equal(got, want) {
		t.Errorf("types fetched %v, want all 19 %v", got, want)
	}
	for _, typ := range sampleTypes {
		checkWindows(t, reqs, typ, rangeFrom, rangeTo, wantWindows)
	}

	// G8: every document type wrote raw, every sample type wrote time_series.
	for _, typ := range documentTypes {
		if n := env.count(t, `SELECT count(*) FROM raw_payloads WHERE user_id = $1 AND provider = 'oura' AND resource_type = $2`,
			uid, typ); n < 1 {
			t.Errorf("G8: document type %s has %d raw rows, want at least 1", typ, n)
		}
	}
	for _, typ := range sampleTypes {
		if n := env.count(t, `SELECT count(*) FROM time_series WHERE user_id = $1 AND source = 'oura' AND metric = $2`,
			uid, metricOf[typ]); n < 1 {
			t.Errorf("G8: sample type %s has %d time_series rows (metric %s), want at least 1", typ, n, metricOf[typ])
		}
	}
	var rawTypes []string
	rows, err := env.st.Pool.Query(ctx, `SELECT DISTINCT resource_type FROM raw_payloads WHERE user_id = $1 ORDER BY 1`, uid)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		rawTypes = append(rawTypes, s)
	}
	rows.Close()
	if want := sortedCopy(documentTypes); !slices.Equal(rawTypes, want) {
		t.Errorf("raw_payloads resource types %v, want exactly the 17 document types %v", rawTypes, want)
	}

	// Raw rows hold the document as received, keyed by its id; the two
	// no-date types land in raw too.
	for _, c := range []struct{ typ, id, doc string }{
		{"personal_info", "pi-1", fx["personal_info"][0]},
		{"ring_configuration", "ring-1", fx["ring_configuration"][0]},
		{"ring_configuration", "ring-2", fx["ring_configuration"][1]},
		{"tag", "tag-1", fx["tag"][0]},
	} {
		sum := sha256.Sum256([]byte(c.doc))
		if n := env.count(t, `SELECT count(*) FROM raw_payloads WHERE user_id = $1 AND provider = 'oura'
			AND resource_type = $2 AND external_id = $3 AND content_hash = $4`, uid, c.typ, c.id, hex.EncodeToString(sum[:])); n != 1 {
			t.Errorf("raw rows for %s %s with the hash of its bytes as received: %d, want 1", c.typ, c.id, n)
		}
	}

	// provider_documents: day from day, or from start_day; none for documents with neither.
	for _, c := range []struct{ typ, id, day string }{
		{"daily_spo2", "spo2-1", "2026-11-11"},
		{"enhanced_tag", "etag-1", "2026-11-12"},
		{"rest_mode_period", "rmp-1", "2026-11-14"},
		{"personal_info", "pi-1", ""},
		{"ring_configuration", "ring-1", ""},
	} {
		var day *time.Time
		err := env.st.Pool.QueryRow(ctx, `SELECT day FROM provider_documents
			WHERE user_id = $1 AND provider = 'oura' AND resource_type = $2 AND external_id = $3`, uid, c.typ, c.id).Scan(&day)
		got := ""
		if day != nil {
			got = day.Format(time.DateOnly)
		}
		if err != nil || got != c.day {
			t.Errorf("provider_documents day for %s %s: %q (err %v), want %q", c.typ, c.id, got, err, c.day)
		}
	}

	// --- second identical run: nothing changes ----------------------------
	status, body = env.sync(t, uid, q)
	if status != http.StatusOK {
		t.Fatalf("second sync: status %d, want 200; body %s", status, body)
	}
	checkReports(t, parseSync(t, body, false), unchangedReports(fx))
	checkAllCounts(t, env, uid, allFirstCounts)

	// --- one changed shape 2 document -------------------------------------
	changed := fixtureSpO2("spo2-1", "2026-11-11", 95.5)
	env.fake.setDocs("daily_spo2", changed, fx["daily_spo2"][1])
	status, body = env.sync(t, uid, q)
	if status != http.StatusOK {
		t.Fatalf("sync after a change: status %d, want 200; body %s", status, body)
	}
	want := unchangedReports(fx)
	want["daily_spo2"] = typeReport{Status: "ok", Fetched: 2, RawAppended: 1}
	checkReports(t, parseSync(t, body, false), want)
	checkAllCounts(t, env, uid, overCounts(allFirstCounts, map[string]int{"raw daily_spo2": 3, "raw_payloads": 27}))

	bodies := providerBodies(t, env, uid, "daily_spo2", "spo2-1")
	if len(bodies) != 1 {
		t.Errorf("provider_documents has %d rows for spo2-1, want 1", len(bodies))
	} else if !sameJSONValue(bodies[0], json.RawMessage(changed)) {
		t.Errorf("provider_documents body for spo2-1 = %s, want the new body %s", bodies[0], changed)
	}
}

// G9 in the plan's form: daily_spo2 refused for a missing scope never stops
// the other 18 types, and the connection stays active.
func TestOuraSyncMissingScopeSpO2(t *testing.T) {
	env, _ := newAllSyncEnv(t)
	uid := env.newUser(t)
	env.connect(t, uid, time.Now().Add(24*time.Hour))
	fx := allFixtures()
	for typ, docs := range fx {
		env.fake.setDocs(typ, docs...)
	}
	// The fixture guess at Oura's body; the real one is unchecked until phase 6.
	env.fake.setRefusal("daily_spo2", http.StatusUnauthorized, `{"detail":"Missing Scopes: spo2"}`)
	tokens := env.fake.tokenCount()

	status, body := env.sync(t, uid, syncRange())
	if status != http.StatusOK {
		t.Fatalf("status %d, want 200 (skipped_scope alone is not a failure); body %s", status, body)
	}
	rep := parseSync(t, body, true)
	checkReports(t, rep, overReports(firstReports(fx), map[string]typeReport{"daily_spo2": {Status: "skipped_scope"}}))

	connStatus, missing, lastSynced := env.connection(t, uid)
	if connStatus != "active" {
		t.Errorf("connection status %q, want active", connStatus)
	}
	if !slices.Equal(missing, []string{"spo2"}) {
		t.Errorf("missing_scopes %v, want [spo2]", missing)
	}
	if lastSynced == nil {
		t.Errorf("last_synced_at is null, want set (other types finished ok)")
	}
	if n := env.fake.tokenCount() - tokens; n != 0 {
		t.Errorf("token URL hit %d times, want 0 (a refused scope is not a bad token)", n)
	}
	var noticeMissing []string
	if err := json.Unmarshal(rep.notice["missing_scopes"], &noticeMissing); err != nil || !slices.Contains(noticeMissing, "spo2") {
		t.Errorf("notice.missing_scopes %s, want it to contain spo2", rep.notice["missing_scopes"])
	}
	checkAllCounts(t, env, uid, overCounts(allFirstCounts, map[string]int{
		"raw daily_spo2": 0, "raw_payloads": 24, "provider_documents": 24,
	}))
}

// seriesRow is one time_series row.
type seriesRow struct {
	source, metric string
	ts             time.Time
	value          float64
	attrs          json.RawMessage
}

func seriesRows(t *testing.T, env *syncEnv, uid string) []seriesRow {
	t.Helper()
	rows, err := env.st.Pool.Query(context.Background(),
		`SELECT source, metric, ts, value, attrs FROM time_series WHERE user_id = $1 ORDER BY metric, ts`, uid)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []seriesRow
	for rows.Next() {
		var r seriesRow
		if err := rows.Scan(&r.source, &r.metric, &r.ts, &r.value, &r.attrs); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func checkSeries(t *testing.T, got, want []seriesRow) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("time_series has %d rows, want %d", len(got), len(want))
	}
	for i := range min(len(got), len(want)) {
		g, w := got[i], want[i]
		if g.source != w.source || g.metric != w.metric || !g.ts.Equal(w.ts) || g.ts.Location() != time.UTC ||
			g.value != w.value || !sameJSONValue(g.attrs, w.attrs) {
			t.Errorf("time_series row %d = {%s %s %s %v %s}, want {%s %s %s %v %s}", i,
				g.source, g.metric, g.ts, g.value, g.attrs, w.source, w.metric, w.ts, w.value, w.attrs)
		}
	}
}

// G10: samples go to time_series, keyed on the instant, never to raw_payloads.
func TestOuraSyncTimeSeries(t *testing.T) {
	env, fake := newAllSyncEnv(t)

	t.Run("heartrate", func(t *testing.T) {
		uid := env.newUser(t)
		env.connect(t, uid, time.Now().Add(24*time.Hour))
		env.fake.setDocs("heartrate", hrFixtures...)
		q := syncRange()
		q.Set("types", "heartrate")

		row := func(ts time.Time, bpm float64, source string) seriesRow {
			return seriesRow{"oura", "heart_rate", ts, bpm, json.RawMessage(`{"context":"` + source + `"}`)}
		}
		first := []seriesRow{
			row(time.Date(2026, 11, 12, 12, 5, 0, 0, time.UTC), 143, "awake"),
			row(time.Date(2026, 11, 12, 12, 10, 0, 0, time.UTC), 147, "workout"),
			row(time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC), 152, "sleep"),
		}

		for run, want := range []typeReport{
			{Status: "ok", Fetched: 3, Inserted: 3},
			{Status: "ok", Fetched: 3},
		} {
			reqsBefore := len(fake.requests())
			status, body := env.sync(t, uid, q)
			if status != http.StatusOK {
				t.Fatalf("run %d: status %d, want 200; body %s", run+1, status, body)
			}
			checkReports(t, parseSync(t, body, false), map[string]typeReport{"heartrate": want})
			checkSeries(t, seriesRows(t, env, uid), first)
			checkWindows(t, fake.requests()[reqsBefore:], "heartrate", rangeFrom, rangeTo, wantWindows)
		}

		// One sample's bpm changes at Oura: still 3 rows, that value updated.
		env.fake.setDocs("heartrate", hrFixtures[0], fixtureHeartRate(149, "workout", "2026-11-12T13:10:00+01:00"), hrFixtures[2])
		status, body := env.sync(t, uid, q)
		if status != http.StatusOK {
			t.Fatalf("sync after a change: status %d, want 200; body %s", status, body)
		}
		checkReports(t, parseSync(t, body, false), map[string]typeReport{"heartrate": {Status: "ok", Fetched: 3, Updated: 1}})
		changed := slices.Clone(first)
		changed[1].value = 149
		checkSeries(t, seriesRows(t, env, uid), changed)

		if n := env.count(t, `SELECT count(*) FROM raw_payloads WHERE user_id = $1`, uid); n != 0 {
			t.Errorf("raw_payloads rows %d, want 0 (samples never go to raw)", n)
		}
	})

	t.Run("ring_battery_level", func(t *testing.T) {
		uid := env.newUser(t)
		env.connect(t, uid, time.Now().Add(24*time.Hour))
		env.fake.setDocs("ring_battery_level", batteryFixtures...)
		q := syncRange()
		q.Set("types", "ring_battery_level")

		want := []seriesRow{
			{"oura", "ring_battery", time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC), 87, json.RawMessage(`{"charging":true,"in_charger":true}`)},
			{"oura", "ring_battery", time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC), 64, json.RawMessage(`{"charging":false,"in_charger":false}`)},
		}
		for run, rep := range []typeReport{
			{Status: "ok", Fetched: 2, Inserted: 2},
			{Status: "ok", Fetched: 2},
		} {
			reqsBefore := len(fake.requests())
			status, body := env.sync(t, uid, q)
			if status != http.StatusOK {
				t.Fatalf("run %d: status %d, want 200; body %s", run+1, status, body)
			}
			checkReports(t, parseSync(t, body, false), map[string]typeReport{"ring_battery_level": rep})
			checkSeries(t, seriesRows(t, env, uid), want)
			checkWindows(t, fake.requests()[reqsBefore:], "ring_battery_level", rangeFrom, rangeTo, wantWindows)
		}
		if n := env.count(t, `SELECT count(*) FROM raw_payloads WHERE user_id = $1`, uid); n != 0 {
			t.Errorf("raw_payloads rows %d, want 0 (samples never go to raw)", n)
		}
	})
}

// healthValues are fixture health values. A log line must hold none of them.
var healthValues = []string{
	"143", "147", "152", // bpm
	"96.375", "97.125", // spo2_percentage
	"86", "74", "80", "68", "91", "57", // shape 1 scores
	"412.5",  // workout calories
	"44.5",   // vo2_max
	"6.8125", // pulse_wave_velocity
	"71.5",   // weight
}

// logValues is the log text with each JSON line's time and duration_ms
// removed: they are numbers the gateway makes, not values it was sent.
func logValues(out string) string {
	var b strings.Builder
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil {
			delete(m, "time")
			delete(m, "duration_ms")
			if j, err := json.Marshal(m); err == nil {
				line = string(j)
			}
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// G11 in full: slog output across a connect (G3), a refresh (G4) and a full
// sync of all 19 types (G7) holds no token, code, state, verifier, client
// secret, Oura body, user id or fixture health value.
func TestOuraLogsAll(t *testing.T) {
	logs := captureLogs(t)
	env, fake := newAllSyncEnv(t)
	ctx := context.Background()
	uid := env.newUser(t)
	secrets := map[string]string{"client secret": env.fake.clientSecret, "tag text (an Oura body)": fixtureTagText, "user id": uid}
	gatewayRequests := 0

	// Connect: authorize, then the callback with a code.
	state := env.followActionURL(t, ouraAuthorizePath(uid))
	gatewayRequests++
	var verifier string
	if err := env.st.Pool.QueryRow(ctx, `SELECT code_verifier FROM oauth_states WHERE state = $1`, state).Scan(&verifier); err != nil {
		t.Fatalf("read the state the authorize route saved: %v", err)
	}
	code := "fixture-code-" + uuid.NewString()
	env.fake.set(func(f *syncFake) { f.codes[code] = codeGrant{verifier, strings.Join(ouraScopes, " ")} })
	secrets["state"], secrets["verifier"], secrets["code"] = state, verifier, code
	status, _, body := rawGet(t, env.srv.URL+"/v1/oauth/oura/callback?"+url.Values{"code": {code}, "state": {state}}.Encode())
	gatewayRequests++
	if status != http.StatusOK {
		t.Fatalf("callback: status %d, want 200; body %s", status, body)
	}

	// The token now expires within 5 minutes, so the sync refreshes first.
	if _, err := env.st.Pool.Exec(ctx, `UPDATE connections SET token_expires_at = now() + interval '2 minutes'
		WHERE user_id = $1 AND provider = 'oura'`, uid); err != nil {
		t.Fatal(err)
	}
	fx := allFixtures()
	for typ, docs := range fx {
		env.fake.setDocs(typ, docs...)
	}
	tokens := env.fake.tokenCount()
	status, body = env.sync(t, uid, syncRange())
	gatewayRequests++
	if status != http.StatusOK {
		t.Fatalf("sync: status %d, want 200; body %s", status, body)
	}
	// Guard: the logs prove nothing unless the sync refreshed and fetched all 19 types.
	checkReports(t, parseSync(t, body, false), firstReports(fx))
	if n := env.fake.tokenCount() - tokens; n != 1 {
		t.Errorf("token URL hit %d times during the sync, want 1 (the refresh)", n)
	}

	for i, tok := range fake.tokens() {
		secrets["token "+strconv.Itoa(i+1)] = tok
	}
	out := logs.String()
	if n := strings.Count(out, `"msg":"request"`); n < gatewayRequests {
		t.Fatalf("captured %d request log lines for %d requests: log capture is not working", n, gatewayRequests)
	}
	for _, what := range sortedKeys(secrets) {
		if strings.Contains(out, secrets[what]) {
			t.Errorf("logs contain the %s", what)
		}
	}
	values := logValues(out)
	for _, v := range healthValues {
		if regexp.MustCompile(`(^|[^0-9.])` + regexp.QuoteMeta(v) + `([^0-9]|$)`).MatchString(values) {
			t.Errorf("logs contain the fixture health value %s", v)
		}
	}
}
