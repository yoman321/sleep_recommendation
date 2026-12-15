package api_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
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

// Helpers for the Oura connect gates (plans/oura-ingest.md, phase 2).
// Fake Oura runs on httptest servers. Nothing here touches the network.

// The 10 scopes the gateway asks for (user, 2026-12-13: the plan's 8 plus
// ring_configuration and stress). Never "email".
var ouraScopes = []string{"personal", "daily", "heartrate", "workout", "tag", "session", "spo2", "heart_health", "ring_configuration", "stress"}

const (
	fixtureClientID    = "fixture-client-id-7c1e"
	fixtureRedirectURL = "http://localhost:8080/v1/oauth/oura/callback"
	fixtureExpiresIn   = 86400 // seconds, as Oura's token response gives it in expires_in
)

// ouraEnv is a gateway wired to a fake Oura: authSrv stands in for
// cloud.ouraring.com (the person's browser would go there; tests never do),
// and token serves POST /oauth/token on the API host.
type ouraEnv struct {
	srv     *httptest.Server
	st      *store.Store
	sealer  *auth.Sealer
	cfg     api.Config
	authSrv *httptest.Server
	token   *fakeTokenEndpoint
	// clientSecret is unique per env, so a leak can't be confused with another run.
	clientSecret string
}

// newOuraEnv opens the test database and starts the gateway with Oura fully
// configured. edit, if set, may change the config before the server starts.
func newOuraEnv(t *testing.T, edit func(*api.Config)) *ouraEnv {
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

	key := make([]byte, auth.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	sealer, err := auth.NewSealer(key)
	if err != nil {
		t.Fatal(err)
	}

	env := &ouraEnv{
		st:           store.New(pool),
		sealer:       sealer,
		clientSecret: "fixture-client-secret-" + uuid.NewString(),
	}
	env.authSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("fake Oura authorize host was called: %s %s (tests never follow the redirect)", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(env.authSrv.Close)
	env.token = &fakeTokenEndpoint{t: t, clientID: fixtureClientID, clientSecret: env.clientSecret}
	apiSrv := httptest.NewServer(env.token)
	t.Cleanup(apiSrv.Close)

	env.cfg = api.Config{
		Sealer: sealer,
		Oura: api.OuraConfig{
			ClientID:     fixtureClientID,
			ClientSecret: env.clientSecret,
			RedirectURL:  fixtureRedirectURL,
			AuthURL:      env.authSrv.URL,
			APIURL:       apiSrv.URL,
		},
	}
	if edit != nil {
		edit(&env.cfg)
	}
	env.srv = httptest.NewServer(api.NewServerWithConfig(env.st, env.cfg))
	t.Cleanup(env.srv.Close)
	return env
}

// newUser makes a user through the store and deletes it (and so every row it owns) at the end.
func (e *ouraEnv) newUser(t *testing.T) string {
	t.Helper()
	in := store.UserInput{DisplayName: "oura-gate"}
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

// saveState stores an Oura state for the user through the store helper, as if
// the authorize route had made it, expiring after life (negative = already expired).
func (e *ouraEnv) saveState(t *testing.T, userID string, life time.Duration) (state, verifier string) {
	t.Helper()
	state = "fixture-state-" + uuid.NewString()
	verifier = "fixture-verifier-" + uuid.NewString() // 53 chars: inside PKCE's 43..128
	if err := e.st.OAuthStates.Save(context.Background(), store.OAuthState{
		State: state, UserID: userID, Provider: "oura", CodeVerifier: verifier,
		ExpiresAt: time.Now().UTC().Add(life),
	}); err != nil {
		t.Fatalf("OAuthStates.Save: %v", err)
	}
	return state, verifier
}

func (e *ouraEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.st.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (e *ouraEnv) ouraConnections(t *testing.T, userID string) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM connections WHERE user_id = $1 AND provider = 'oura'`, userID)
}

// rawGet does a GET without following redirects and returns the raw body.
func rawGet(t *testing.T, url string) (int, http.Header, []byte) {
	t.Helper()
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, body
}

// errorCode reads error.code from an error body, or "" if there is none.
func errorCode(body []byte) string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return e.Error.Code
}

func sortedCopy(s []string) []string {
	c := slices.Clone(s)
	slices.Sort(c)
	return c
}

// --- fake token endpoint ------------------------------------------------------

// tokenGrant is what the fake expects for one code, and what it answers.
type tokenGrant struct {
	verifier string // the PKCE verifier the exchange must carry
	access   string
	refresh  string
	scope    string // "" leaves scope out of the response
}

// fakeTokenEndpoint serves Oura's POST /oauth/token for the authorization_code
// grant. It answers only a request that carries a known code, its verifier,
// the configured redirect_uri and the client credentials (form body or Basic auth).
type fakeTokenEndpoint struct {
	t            *testing.T
	clientID     string
	clientSecret string

	mu     sync.Mutex
	grants map[string]tokenGrant // by code
	refuse map[string]string     // code -> error body to answer with 400
	calls  int
}

// expect registers a code and returns the tokens the fake will hand out for it.
func (f *fakeTokenEndpoint) expect(code, verifier, scope string) tokenGrant {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.grants == nil {
		f.grants = map[string]tokenGrant{}
	}
	g := tokenGrant{
		verifier: verifier,
		access:   "fixture-access-token-" + uuid.NewString(),
		refresh:  "fixture-refresh-token-" + uuid.NewString(),
		scope:    scope,
	}
	f.grants[code] = g
	return g
}

// refuseWith makes the fake answer this code with a 400 and the given body.
func (f *fakeTokenEndpoint) refuseWith(code, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse == nil {
		f.refuse = map[string]string{}
	}
	f.refuse[code] = body
}

func (f *fakeTokenEndpoint) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeTokenEndpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/oauth/token" {
		f.t.Errorf("fake Oura API: unexpected request %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
		return
	}
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()

	fail := func(why string) {
		f.t.Errorf("fake Oura token endpoint refused the exchange: %s", why)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_request"}`)
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
		fail("Content-Type is " + ct + ", want a form body")
		return
	}
	if err := r.ParseForm(); err != nil {
		fail("form does not parse")
		return
	}
	id, secret, basic := r.BasicAuth()
	if !basic {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != f.clientID || secret != f.clientSecret {
		fail("client credentials do not match the configured client")
		return
	}
	if r.PostForm.Get("grant_type") != "authorization_code" {
		fail("grant_type is " + r.PostForm.Get("grant_type"))
		return
	}
	if r.PostForm.Get("redirect_uri") != fixtureRedirectURL {
		fail("redirect_uri is " + r.PostForm.Get("redirect_uri"))
		return
	}

	code := r.PostForm.Get("code")
	f.mu.Lock()
	g, ok := f.grants[code]
	refusal, refused := f.refuse[code]
	f.mu.Unlock()
	if refused {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, refusal)
		return
	}
	if !ok {
		fail("unknown code")
		return
	}
	if r.PostForm.Get("code_verifier") != g.verifier {
		fail("code_verifier does not match the state's verifier")
		return
	}

	resp := map[string]any{
		"access_token":  g.access,
		"token_type":    "bearer",
		"expires_in":    fixtureExpiresIn,
		"refresh_token": g.refresh,
	}
	if g.scope != "" {
		resp["scope"] = g.scope
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// --- log capture --------------------------------------------------------------

// logCapture collects everything written through slog (and the log package)
// while a test runs. Handlers write from other goroutines, hence the lock.
type logCapture struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (c *logCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.Write(p)
}

func (c *logCapture) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}

// captureLogs points slog's default logger at a buffer, at debug level, until the test ends.
func captureLogs(t *testing.T) *logCapture {
	t.Helper()
	c := &logCapture{}
	oldLogger, oldWriter, oldFlags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewJSONHandler(c, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() {
		slog.SetDefault(oldLogger)
		log.SetOutput(oldWriter)
		log.SetFlags(oldFlags)
	})
	return c
}
