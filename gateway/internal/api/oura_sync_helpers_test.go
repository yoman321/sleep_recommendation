package api_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

// Helpers for the phase 4 gates (plans/oura-ingest.md, "Typed sync"): the
// sync route against one fake Oura on an httptest server. The fake serves
// POST /oauth/token (code exchange and refresh) and GET
// /v2/usercollection/{type}. Nothing touches the network.

// shape1Types are the 5 types phase 4 syncs. Every sync in these gates names
// them in types=, so the gates still hold when phase 5 adds the other 14.
var shape1Types = []string{"sleep", "workout", "daily_sleep", "daily_readiness", "daily_activity"}

const syncClientID = "fixture-client-id-sync-5d2b"

// refusal is how the fake answers one data type instead of serving it.
type refusal struct {
	status int
	body   string
}

// syncReq is what the fake saw on one data request.
type syncReq struct {
	dataType  string
	startDate string
	endDate   string
	nextToken string
}

// codeGrant is what the fake expects for one authorization code.
type codeGrant struct{ verifier, scope string }

// syncFake is Oura's API host for the sync gates. Access tokens are checked:
// a token the fake did not hand out (or that the test did not register) gets
// 401 {"detail":"Unauthorized"}. Refresh tokens are single-use.
type syncFake struct {
	t            *testing.T
	srv          *httptest.Server
	clientSecret string

	mu      sync.Mutex
	access  map[string]bool // access tokens that work
	refresh map[string]bool // refresh tokens that still work
	codes   map[string]codeGrant
	// refuseRefresh answers every refresh with 400 invalid_grant.
	refuseRefresh bool
	// refreshedRefused: tokens handed out by a refresh get 401, as when Oura
	// refuses a token straight after a good refresh.
	refreshedRefused bool
	docs             map[string][]string // type -> documents served, in order
	refuse           map[string]refusal  // type -> answer instead of documents
	tokenCalls       int
	reqs             []syncReq
}

// pageSize is the fake's page size: types with more documents are paged with next_token.
const pageSize = 2

func newSyncFake(t *testing.T) *syncFake {
	f := &syncFake{
		t:            t,
		clientSecret: "fixture-client-secret-" + uuid.NewString(),
		access:       map[string]bool{},
		refresh:      map[string]bool{},
		codes:        map[string]codeGrant{},
		docs:         map[string][]string{},
		refuse:       map[string]refusal{},
	}
	f.srv = httptest.NewServer(f)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *syncFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/oauth/token":
		f.serveToken(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v2/usercollection/"):
		f.serveData(w, r)
	default:
		f.t.Errorf("fake Oura: unexpected request %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}
}

func writeJSONBody(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func (f *syncFake) serveData(w http.ResponseWriter, r *http.Request) {
	dataType := strings.TrimPrefix(r.URL.Path, "/v2/usercollection/")
	q := r.URL.Query()
	if r.Header.Get("User-Agent") == "" {
		f.t.Errorf("fake Oura: %s request with no User-Agent", dataType)
	}

	f.mu.Lock()
	f.reqs = append(f.reqs, syncReq{dataType: dataType, startDate: q.Get("start_date"),
		endDate: q.Get("end_date"), nextToken: q.Get("next_token")})
	tokenOK := f.access[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	ref, refused := f.refuse[dataType]
	docs, known := f.docs[dataType]
	docs = slices.Clone(docs)
	f.mu.Unlock()

	if !tokenOK {
		writeJSONBody(w, http.StatusUnauthorized, `{"detail":"Unauthorized"}`)
		return
	}
	if refused {
		writeJSONBody(w, ref.status, ref.body)
		return
	}
	if !known {
		// types= limits the sync to the listed types; nothing else may be fetched.
		f.t.Errorf("fake Oura: sync fetched type %q, which the test did not ask for", dataType)
		writeJSONBody(w, http.StatusNotFound, `{"detail":"Not Found"}`)
		return
	}
	off := 0
	if nt := q.Get("next_token"); nt != "" {
		n, err := strconv.Atoi(nt)
		if err != nil || n <= 0 || n >= len(docs) {
			f.t.Errorf("fake Oura: %s: bad next_token %q", dataType, nt)
			writeJSONBody(w, http.StatusBadRequest, `{"detail":"bad next_token"}`)
			return
		}
		off = n
	}
	end := min(off+pageSize, len(docs))
	next := "null"
	if end < len(docs) {
		next = strconv.Quote(strconv.Itoa(end))
	}
	writeJSONBody(w, http.StatusOK, `{"data":[`+strings.Join(docs[off:end], ",")+`],"next_token":`+next+`}`)
}

func (f *syncFake) serveToken(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.tokenCalls++
	f.mu.Unlock()
	if err := r.ParseForm(); err != nil {
		f.t.Errorf("fake token endpoint: form does not parse")
		writeJSONBody(w, http.StatusBadRequest, `{"error":"invalid_request"}`)
		return
	}
	id, secret, basic := r.BasicAuth()
	if !basic {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != syncClientID || secret != f.clientSecret {
		f.t.Errorf("fake token endpoint: client credentials do not match")
		writeJSONBody(w, http.StatusBadRequest, `{"error":"invalid_client"}`)
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	scope := ""
	fromRefresh := false
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		g, ok := f.codes[r.PostForm.Get("code")]
		if !ok || r.PostForm.Get("code_verifier") != g.verifier {
			f.t.Errorf("fake token endpoint: unknown code, or verifier does not match")
			writeJSONBody(w, http.StatusBadRequest, `{"error":"invalid_grant"}`)
			return
		}
		delete(f.codes, r.PostForm.Get("code"))
		scope = g.scope
	case "refresh_token":
		rt := r.PostForm.Get("refresh_token")
		if f.refuseRefresh || !f.refresh[rt] {
			writeJSONBody(w, http.StatusBadRequest, `{"error":"invalid_grant"}`)
			return
		}
		delete(f.refresh, rt)
		fromRefresh = true
	default:
		f.t.Errorf("fake token endpoint: grant_type %q", r.PostForm.Get("grant_type"))
		writeJSONBody(w, http.StatusBadRequest, `{"error":"unsupported_grant_type"}`)
		return
	}

	access := "fixture-access-" + uuid.NewString()
	refresh := "fixture-refresh-" + uuid.NewString()
	f.access[access] = !(fromRefresh && f.refreshedRefused)
	f.refresh[refresh] = true
	resp := map[string]any{
		"access_token": access, "token_type": "bearer", "expires_in": 86400, "refresh_token": refresh,
	}
	if scope != "" {
		resp["scope"] = scope
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

// setDocs replaces the documents served for one type.
func (f *syncFake) setDocs(dataType string, docs ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.docs[dataType] = docs
	delete(f.refuse, dataType)
}

// setRefusal makes the fake answer one type with status and body.
func (f *syncFake) setRefusal(dataType string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refuse[dataType] = refusal{status, body}
}

func (f *syncFake) set(fn func(f *syncFake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *syncFake) tokenCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenCalls
}

func (f *syncFake) requests() []syncReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.reqs)
}

// syncEnv is the gateway, fully configured for Oura, on the fake.
type syncEnv struct {
	srv    *httptest.Server
	st     *store.Store
	sealer *auth.Sealer
	fake   *syncFake
}

func newSyncEnv(t *testing.T) *syncEnv {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateUp(ctx, pool, "../../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, auth.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	sealer, err := auth.NewSealer(key)
	if err != nil {
		t.Fatal(err)
	}
	e := &syncEnv{st: store.New(pool), sealer: sealer, fake: newSyncFake(t)}
	e.srv = httptest.NewServer(api.NewServerWithConfig(e.st, api.Config{
		Sealer: sealer,
		Oura: api.OuraConfig{
			ClientID:     syncClientID,
			ClientSecret: e.fake.clientSecret,
			RedirectURL:  fixtureRedirectURL,
			AuthURL:      e.fake.srv.URL, // the person's browser would go here; tests never do
			APIURL:       e.fake.srv.URL,
		},
	}))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *syncEnv) newUser(t *testing.T) string {
	t.Helper()
	in := store.UserInput{DisplayName: "oura-sync-gate"}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	u, err := e.st.Users.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.Users.Delete(context.Background(), u.ID) })
	addToken(t, e.st, u.ID)
	return u.ID
}

// connect stores an active Oura connection with all 10 scopes and the given
// expiry, as a finished connect would, and gives its tokens to the fake.
func (e *syncEnv) connect(t *testing.T, userID string, expiresAt time.Time) {
	t.Helper()
	access, refresh := "fixture-access-"+uuid.NewString(), "fixture-refresh-"+uuid.NewString()
	var sealed store.SealedTokens
	var err error
	if sealed.AccessTokenEnc, err = e.sealer.Seal([]byte(access)); err != nil {
		t.Fatal(err)
	}
	if sealed.RefreshTokenEnc, err = e.sealer.Seal([]byte(refresh)); err != nil {
		t.Fatal(err)
	}
	exp := expiresAt.UTC()
	sealed.ExpiresAt = &exp
	if _, err := e.st.Tokens.Connect(context.Background(), userID, "oura", ouraScopes, nil, sealed); err != nil {
		t.Fatalf("Tokens.Connect: %v", err)
	}
	e.fake.set(func(f *syncFake) { f.access[access], f.refresh[refresh] = true, true })
}

// reconnect follows actionURL the way a person would: the gateway must answer
// 302 to Oura's authorize URL; "Oura" then sends the person back to the
// callback with a code for the given scopes. The callback must answer 200.
func (e *syncEnv) reconnect(t *testing.T, actionURL string, scopes []string) {
	t.Helper()
	state := e.followActionURL(t, actionURL)
	var verifier string
	if err := e.st.Pool.QueryRow(context.Background(),
		`SELECT code_verifier FROM oauth_states WHERE state = $1`, state).Scan(&verifier); err != nil {
		t.Fatalf("read the state the authorize route saved: %v", err)
	}
	code := "fixture-code-" + uuid.NewString()
	e.fake.set(func(f *syncFake) { f.codes[code] = codeGrant{verifier, strings.Join(scopes, " ")} })
	status, _, body := rawGet(t, e.srv.URL+"/v1/oauth/oura/callback?"+url.Values{"code": {code}, "state": {state}}.Encode())
	if status != http.StatusOK {
		t.Fatalf("callback: status %d, want 200; body %s", status, body)
	}
}

// followActionURL opens actionURL on the gateway and checks it is a 302 to
// Oura's authorize URL. It returns the state in that URL.
func (e *syncEnv) followActionURL(t *testing.T, actionURL string) string {
	t.Helper()
	if !strings.HasPrefix(actionURL, "/") {
		t.Fatalf("action_url %q is not a path on the gateway", actionURL)
	}
	userID := strings.Split(actionURL, "/")[3] // /v1/users/{userID}/connections/oura/authorize
	status, hdr, body := rawGetAuth(t, e.srv.URL+actionURL, tokenOf(userID))
	if status != http.StatusFound {
		t.Fatalf("GET action_url %s: status %d, want 302; body %s", actionURL, status, body)
	}
	loc, err := url.Parse(hdr.Get("Location"))
	if err != nil {
		t.Fatalf("Location %q does not parse: %v", hdr.Get("Location"), err)
	}
	oura, _ := url.Parse(e.fake.srv.URL)
	if loc.Scheme != oura.Scheme || loc.Host != oura.Host || loc.Path != "/oauth/authorize" {
		t.Fatalf("action_url leads to %s://%s%s, want Oura's %s://%s/oauth/authorize", loc.Scheme, loc.Host, loc.Path, oura.Scheme, oura.Host)
	}
	if loc.Query().Get("state") == "" {
		t.Fatalf("authorize URL has no state: %s", loc)
	}
	return loc.Query().Get("state")
}

// sync calls POST /v1/users/{userID}/connections/oura/sync with the query.
func (e *syncEnv) sync(t *testing.T, userID string, q url.Values) (int, []byte) {
	t.Helper()
	u := e.srv.URL + "/v1/users/" + userID + "/connections/oura/sync"
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequest(http.MethodPost, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tokenOf(userID))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, body
}

func (e *syncEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.st.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// connection reads the oura row's status, missing_scopes and last_synced_at.
func (e *syncEnv) connection(t *testing.T, userID string) (status string, missing []string, lastSynced *time.Time) {
	t.Helper()
	if err := e.st.Pool.QueryRow(context.Background(),
		`SELECT status, missing_scopes, last_synced_at FROM connections WHERE user_id = $1 AND provider = 'oura'`, userID,
	).Scan(&status, &missing, &lastSynced); err != nil {
		t.Fatalf("read connection: %v", err)
	}
	return status, missing, lastSynced
}

// typeReport is one type's entry in the sync response.
type typeReport struct {
	Status      string `json:"status"`
	Fetched     int    `json:"fetched"`
	Inserted    int    `json:"inserted"`
	Updated     int    `json:"updated"`
	Deleted     int    `json:"deleted"`
	RawAppended int    `json:"raw_appended"`
	Rejected    int    `json:"rejected"`
}

func (r typeReport) String() string {
	return fmt.Sprintf("{status %s fetched %d inserted %d updated %d deleted %d raw_appended %d rejected %d}",
		r.Status, r.Fetched, r.Inserted, r.Updated, r.Deleted, r.RawAppended, r.Rejected)
}

// syncReport is a decoded sync response. notice is nil when the key is absent.
type syncReport struct {
	types  map[string]typeReport
	notice map[string]json.RawMessage
}

var reportKeys = []string{"deleted", "fetched", "inserted", "raw_appended", "rejected", "status", "updated"}

// parseSync decodes a sync response and checks its keys: top level "types"
// and, only if wantNotice, "notice"; each type entry exactly the plan's 7.
func parseSync(t *testing.T, body []byte, wantNotice bool) syncReport {
	t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		t.Fatalf("sync body is not a JSON object: %v; body %s", err, body)
	}
	keys := sortedKeys(top)
	want := []string{"types"}
	if wantNotice {
		want = []string{"notice", "types"}
	}
	if !slices.Equal(keys, want) {
		t.Errorf("sync body has keys %v, want %v; body %s", keys, want, body)
	}
	var out syncReport
	var rawTypes map[string]map[string]json.RawMessage
	if err := json.Unmarshal(top["types"], &rawTypes); err != nil {
		t.Fatalf("types is not an object of objects: %v; body %s", err, body)
	}
	out.types = map[string]typeReport{}
	for name, entry := range rawTypes {
		if k := sortedKeys(entry); !slices.Equal(k, reportKeys) {
			t.Errorf("types.%s has keys %v, want %v", name, k, reportKeys)
		}
		b, _ := json.Marshal(entry)
		var r typeReport
		if err := json.Unmarshal(b, &r); err != nil {
			t.Errorf("types.%s does not decode: %v", name, err)
		}
		out.types[name] = r
	}
	if n, ok := top["notice"]; ok {
		if err := json.Unmarshal(n, &out.notice); err != nil {
			t.Errorf("notice is not an object: %v", err)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

// checkReports compares every type's report with want, and the set of types.
func checkReports(t *testing.T, got syncReport, want map[string]typeReport) {
	t.Helper()
	if g, w := sortedKeys(got.types), sortedKeys(want); !slices.Equal(g, w) {
		t.Errorf("report has types %v, want %v", g, w)
	}
	for _, name := range sortedKeys(want) {
		if g := got.types[name]; g != want[name] {
			t.Errorf("types.%s = %v, want %v", name, g, want[name])
		}
	}
}

// noticeString reads one string field of the notice.
func noticeString(t *testing.T, notice map[string]json.RawMessage, key string) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(notice[key], &s); err != nil {
		t.Errorf("notice.%s is not a string: %s", key, notice[key])
	}
	return s
}

// permissionError reads a 409 permission error body.
type permissionError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	ActionURL string `json:"action_url"`
}

func parsePermissionError(t *testing.T, body []byte) permissionError {
	t.Helper()
	var b struct {
		Error permissionError `json:"error"`
	}
	if err := json.Unmarshal(body, &b); err != nil {
		t.Fatalf("body is not JSON: %v; body %s", err, body)
	}
	return b.Error
}

// syncQuery is the query every gate sync uses: a fixed range and the given types.
func syncQuery(types ...string) url.Values {
	return url.Values{"from": {"2026-11-01"}, "to": {"2026-12-01"}, "types": {strings.Join(types, ",")}}
}

// --- shape 1 fixtures, with the spec's field names -----------------------------

func fixtureSleep(id, typ string, efficiency int) string {
	return fmt.Sprintf(`{"id":%q,"day":"2026-11-%s","type":%q,`+
		`"bedtime_start":"2026-11-%sT23:15:00+01:00","bedtime_end":"2026-11-%sT07:03:30+01:00",`+
		`"total_sleep_duration":25740,"deep_sleep_duration":5130,"rem_sleep_duration":6270,"light_sleep_duration":14340,`+
		`"awake_time":2370,"latency":540,"efficiency":%d,"average_hrv":47,"lowest_heart_rate":49,"average_heart_rate":53.625,`+
		`"time_in_bed":28110,"average_breath":14.875}`,
		id, sleepDay(id), typ, sleepDay(id, -1), sleepDay(id), efficiency)
}

// sleepDay gives each fixture sleep its own night: s1 on the 10th, s2 the 11th, s3 the 12th.
func sleepDay(id string, shift ...int) string {
	d := map[string]int{"sleep-s1": 10, "sleep-s2": 11, "sleep-s3": 12}[id]
	for _, s := range shift {
		d += s
	}
	return fmt.Sprintf("%02d", d)
}

func fixtureWorkout(id, start, end string, calories float64) string {
	return fmt.Sprintf(`{"id":%q,"activity":"cycling","calories":%g,"day":%q,"distance":15230.0,`+
		`"end_datetime":%q,"intensity":"moderate","label":null,"source":"manual","start_datetime":%q}`,
		id, calories, start[:10], end, start)
}

func fixtureDailySleep(id, day string, score int) string {
	return fmt.Sprintf(`{"id":%q,"contributors":{"deep_sleep":88,"efficiency":95,"latency":81,"rem_sleep":92,`+
		`"restfulness":70,"timing":84,"total_sleep":89},"day":%q,"score":%d,"timestamp":"%sT00:00:00+01:00"}`, id, day, score, day)
}

func fixtureReadiness(id, day string, score int) string {
	return fmt.Sprintf(`{"id":%q,"contributors":{"activity_balance":77,"body_temperature":98,"hrv_balance":null,`+
		`"previous_day_activity":81,"previous_night":74,"recovery_index":90,"resting_heart_rate":85,"sleep_balance":79},`+
		`"day":%q,"score":%d,"temperature_deviation":-0.12,"temperature_trend_deviation":0.04,"timestamp":"%sT00:00:00+01:00"}`,
		id, day, score, day)
}

func fixtureActivity(id, day string, score int) string {
	return fmt.Sprintf(`{"id":%q,"score":%d,"active_calories":412,"steps":9312,"total_calories":2534,`+
		`"contributors":{"meet_daily_targets":60,"move_every_hour":100,"recovery_time":95,"stay_active":82,`+
		`"training_frequency":71,"training_volume":64},"day":%q,"timestamp":"%sT04:00:00+01:00"}`, id, score, day, day)
}

// shape1Fixtures is the first-run data set for G7 and G9. workout-bad ends
// before it starts, so Normalize() rejects it: it is counted as rejected and
// its raw row is still written.
func shape1Fixtures() map[string][]string {
	return map[string][]string{
		"sleep": {
			fixtureSleep("sleep-s1", "long_sleep", 91),
			fixtureSleep("sleep-s2", "long_sleep", 88),
			fixtureSleep("sleep-s3", "late_nap", 76),
		},
		"workout": {
			fixtureWorkout("workout-w1", "2026-11-09T17:32:00-08:00", "2026-11-09T18:47:00-08:00", 412.5),
			fixtureWorkout("workout-w2", "2026-11-12T07:00:00+01:00", "2026-11-12T07:45:00+01:00", 301),
			fixtureWorkout("workout-bad", "2026-11-13T09:00:00+01:00", "2026-11-13T08:00:00+01:00", 120),
		},
		"daily_sleep":     {fixtureDailySleep("dsl-1", "2026-11-11", 86), fixtureDailySleep("dsl-2", "2026-11-12", 74)},
		"daily_readiness": {fixtureReadiness("drd-1", "2026-11-11", 80), fixtureReadiness("drd-2", "2026-11-12", 68)},
		"daily_activity":  {fixtureActivity("dac-1", "2026-11-10", 91), fixtureActivity("dac-2", "2026-11-11", 57)},
	}
}
