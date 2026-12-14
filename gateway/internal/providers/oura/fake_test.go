package oura_test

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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/providers/oura"
	"sleepplanner/gateway/internal/store"
)

// Helpers for the phase 3 gates (plans/oura-ingest.md, "Client and refresh").
// A fake Oura runs on one httptest server: POST /oauth/token for refresh, and
// GET /v2/usercollection/... for data. Nothing here touches the network, and
// no test really waits: the client's Sleep is a recorder.

var allScopes = []string{"personal", "daily", "heartrate", "workout", "tag", "session", "spo2", "heart_health", "ring_configuration", "stress"}

const (
	fakeClientID       = "fixture-client-id-3f9a"
	fixtureRedirectURL = "http://localhost:8080/v1/oauth/oura/callback"
	userAgentPrefix    = "sleep-planner-gateway/"
)

// issued is one pair of tokens the fake handed out.
type issued struct{ access, refresh string }

// dataReq is what the fake saw on one data request.
type dataReq struct {
	path      string
	query     map[string][]string
	auth      string
	userAgent string
	accept    string
}

// fakeOura is Oura's API host. Refresh tokens are single-use, as at Oura: a
// used or unknown one is answered 400 invalid_grant and counted in reused.
type fakeOura struct {
	t            *testing.T
	srv          *httptest.Server
	clientSecret string

	mu           sync.Mutex
	tokenCalls   int
	tokenUAs     []string
	reused       int             // refresh requests with a used or unknown refresh token
	valid        map[string]bool // refresh tokens that still work
	issued       []issued        // by refresh, in order
	expiresIn    int             // expires_in of a refresh reply
	refuseGrants bool            // answer every refresh with 400 invalid_grant
	tokenDelay   time.Duration   // real delay before the token reply, to widen a race

	// data answers the n-th data request (1-based). Nil answers one empty page.
	data     func(n int, w http.ResponseWriter, r *http.Request)
	dataReqs []dataReq
}

func newFakeOura(t *testing.T) *fakeOura {
	f := &fakeOura{
		t:            t,
		clientSecret: "fixture-client-secret-" + uuid.NewString(),
		valid:        map[string]bool{},
		expiresIn:    86400,
	}
	f.srv = httptest.NewServer(f)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeOura) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/oauth/token":
		f.serveToken(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v2/"):
		f.mu.Lock()
		f.dataReqs = append(f.dataReqs, dataReq{
			path: r.URL.Path, query: r.URL.Query(),
			auth: r.Header.Get("Authorization"), userAgent: r.Header.Get("User-Agent"), accept: r.Header.Get("Accept"),
		})
		n, h := len(f.dataReqs), f.data
		f.mu.Unlock()
		if h == nil {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":[],"next_token":null}`)
			return
		}
		h(n, w, r)
	default:
		f.t.Errorf("fake Oura: unexpected request %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}
}

func (f *fakeOura) serveToken(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.tokenCalls++
	f.tokenUAs = append(f.tokenUAs, r.Header.Get("User-Agent"))
	delay := f.tokenDelay
	f.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}

	refuse := func(code string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"error":%q}`, code)
	}
	if err := r.ParseForm(); err != nil {
		f.t.Errorf("fake token endpoint: form does not parse")
		refuse("invalid_request")
		return
	}
	id, secret, basic := r.BasicAuth()
	if !basic {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != fakeClientID || secret != f.clientSecret {
		f.t.Errorf("fake token endpoint: client credentials do not match")
		refuse("invalid_client")
		return
	}
	if g := r.PostForm.Get("grant_type"); g != "refresh_token" {
		f.t.Errorf("fake token endpoint: grant_type %q, want refresh_token", g)
		refuse("unsupported_grant_type")
		return
	}

	f.mu.Lock()
	if f.refuseGrants {
		f.mu.Unlock()
		refuse("invalid_grant")
		return
	}
	rt := r.PostForm.Get("refresh_token")
	if !f.valid[rt] {
		f.reused++
		f.mu.Unlock()
		refuse("invalid_grant")
		return
	}
	delete(f.valid, rt) // single-use
	next := issued{
		access:  "fixture-access-" + uuid.NewString(),
		refresh: "fixture-refresh-" + uuid.NewString(),
	}
	f.valid[next.refresh] = true
	f.issued = append(f.issued, next)
	expiresIn := f.expiresIn
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token":  next.access,
		"token_type":    "bearer",
		"expires_in":    expiresIn,
		"refresh_token": next.refresh,
		"scope":         strings.Join(allScopes, " "),
	})
}

func (f *fakeOura) tokenCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenCalls
}

func (f *fakeOura) issuedTokens() []issued {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]issued(nil), f.issued...)
}

func (f *fakeOura) requests() []dataReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]dataReq(nil), f.dataReqs...)
}

func (f *fakeOura) tokenUserAgents() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.tokenUAs...)
}

// setData sets the data handler. Call it before the requests it answers.
func (f *fakeOura) setData(h func(n int, w http.ResponseWriter, r *http.Request)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data = h
}

func (f *fakeOura) reusedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reused
}

// waitLog records every wait the client asks for, and never waits.
type waitLog struct {
	mu    sync.Mutex
	waits []time.Duration
}

func (l *waitLog) sleep(_ context.Context, d time.Duration) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.waits = append(l.waits, d)
	return nil
}

func (l *waitLog) all() []time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]time.Duration(nil), l.waits...)
}

// env is one user with an active Oura connection, and the fake Oura it talks to.
type env struct {
	st      *store.Store
	sealer  *auth.Sealer
	fake    *fakeOura
	userID  string
	access  string // tokens stored at connect
	refresh string
}

// newEnv connects a fresh user to the fake Oura through Tokens.Connect, with
// all 10 scopes and the given token expiry.
func newEnv(t *testing.T, expiresAt time.Time) *env {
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
	if err := db.MigrateUp(ctx, pool, "../../../../db/migrations"); err != nil {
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
	e := &env{
		st:      store.New(pool),
		sealer:  sealer,
		fake:    newFakeOura(t),
		access:  "fixture-access-" + uuid.NewString(),
		refresh: "fixture-refresh-" + uuid.NewString(),
	}
	e.fake.valid[e.refresh] = true

	in := store.UserInput{DisplayName: "oura-phase3-gate"}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	u, err := e.st.Users.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	e.userID = u.ID
	t.Cleanup(func() { _ = e.st.Users.Delete(context.Background(), u.ID) })

	var sealed store.SealedTokens
	if sealed.AccessTokenEnc, err = sealer.Seal([]byte(e.access)); err != nil {
		t.Fatal(err)
	}
	if sealed.RefreshTokenEnc, err = sealer.Seal([]byte(e.refresh)); err != nil {
		t.Fatal(err)
	}
	exp := expiresAt.UTC()
	sealed.ExpiresAt = &exp
	if _, err := e.st.Tokens.Connect(ctx, e.userID, "oura", allScopes, nil, sealed); err != nil {
		t.Fatalf("Tokens.Connect: %v", err)
	}
	return e
}

// client is an Oura client on the fake, with the clock fixed at now and
// waits recorded in the returned log.
func (e *env) client(now time.Time) (*oura.Client, *waitLog) {
	l := &waitLog{}
	return oura.NewClient(oura.Config{
		APIURL: e.fake.srv.URL,
		OAuth: &auth.Client{
			ClientID:     fakeClientID,
			ClientSecret: e.fake.clientSecret,
			AuthorizeURL: e.fake.srv.URL + "/oauth/authorize",
			TokenURL:     e.fake.srv.URL + "/oauth/token",
			RedirectURL:  fixtureRedirectURL,
			Scopes:       allScopes,
		},
		Sealer: e.sealer,
		Store:  e.st,
		HTTP:   e.fake.srv.Client(),
		Sleep:  l.sleep,
		Now:    func() time.Time { return now },
	}), l
}

// storedTokens opens the tokens now committed in the database. It does not
// touch t, so the fake's handlers may call it.
func (e *env) storedTokens(ctx context.Context) (access, refresh string, expiresAt *time.Time, err error) {
	s, err := e.st.Tokens.Get(ctx, e.userID, "oura")
	if err != nil {
		return "", "", nil, fmt.Errorf("Tokens.Get: %w", err)
	}
	a, err := e.sealer.Open(s.AccessTokenEnc)
	if err != nil {
		return "", "", nil, fmt.Errorf("open access token: %w", err)
	}
	r, err := e.sealer.Open(s.RefreshTokenEnc)
	if err != nil {
		return "", "", nil, fmt.Errorf("open refresh token: %w", err)
	}
	return string(a), string(r), s.ExpiresAt, nil
}

// stored is storedTokens for the test goroutine.
func (e *env) stored(t *testing.T) (access, refresh string, expiresAt *time.Time) {
	t.Helper()
	a, r, exp, err := e.storedTokens(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return a, r, exp
}

// connection reads the oura row's status and missing_scopes.
func (e *env) connection(t *testing.T) (status string, missing []string) {
	t.Helper()
	if err := e.st.Pool.QueryRow(context.Background(),
		`SELECT status, missing_scopes FROM connections WHERE user_id = $1 AND provider = 'oura'`, e.userID,
	).Scan(&status, &missing); err != nil {
		t.Fatalf("read connection: %v", err)
	}
	return status, missing
}

// sleepDoc is one Oura sleep document, with the plan's field names.
func sleepDoc(id string) string {
	return fmt.Sprintf(`{"id":%q,"day":"2026-11-02","type":"long_sleep",`+
		`"bedtime_start":"2026-11-01T23:15:00+01:00","bedtime_end":"2026-11-02T07:00:00+01:00",`+
		`"total_sleep_duration":27000,"average_hrv":41}`, id)
}

// page writes one list page: {"data": [...], "next_token": ...}. An empty next means null.
func page(w http.ResponseWriter, next string, ids ...string) {
	docs := make([]string, len(ids))
	for i, id := range ids {
		docs[i] = sleepDoc(id)
	}
	nt := "null"
	if next != "" {
		nt = fmt.Sprintf("%q", next)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"data":[%s],"next_token":%s}`, strings.Join(docs, ","), nt)
}

// ids reads the "id" of each document.
func ids(t *testing.T, docs []json.RawMessage) []string {
	t.Helper()
	out := make([]string, len(docs))
	for i, d := range docs {
		var v struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(d, &v); err != nil {
			t.Fatalf("document %d is not JSON: %v", i, err)
		}
		out[i] = v.ID
	}
	return out
}

// sleepQuery is the date range every List call in these gates asks for.
func sleepQuery() url.Values {
	return url.Values{"start_date": {"2026-11-01"}, "end_date": {"2026-12-01"}}
}
