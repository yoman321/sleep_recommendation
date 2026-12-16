package api_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/providers/gcal"
	"sleepplanner/gateway/internal/store"
)

// Helpers for the phase 1 gates of plans/day-plan.md (C1 to C8). Fake Google
// runs on httptest servers: one for the token endpoint and the free/busy
// API, one for the authorize page (which tests never visit). Nothing here
// touches the network.

const (
	gcalClientID    = "fixture-gcal-client-id-51a0"
	gcalRedirectURL = "http://localhost:8080/v1/oauth/gcal/callback"
	gcalExpiresIn   = 3599 // seconds, as Google's token reply gives it
	gcalTZ          = "America/Toronto"
)

// gcalNow is the plan's C3 clock: 12:00 in Toronto on 2026-12-15.
var gcalNow = time.Date(2026, 12, 15, 17, 0, 0, 0, time.UTC)

// gcalEnv is a gateway wired to a fake Google.
type gcalEnv struct {
	srv          *httptest.Server
	st           *store.Store
	sealer       *auth.Sealer
	cfg          api.Config
	google       *fakeGoogle
	authSrv      *httptest.Server
	clientSecret string
}

// newGCalEnv opens the test database (or pool, when given) and starts the
// gateway with Google Calendar fully configured. edit may change the config.
func newGCalEnv(t *testing.T, pool *pgxpool.Pool, edit func(*api.Config)) *gcalEnv {
	t.Helper()
	ctx := context.Background()
	if pool == nil {
		u := os.Getenv("TEST_DATABASE_URL")
		if u == "" {
			t.Skip("TEST_DATABASE_URL not set; skipping database tests")
		}
		p, err := db.Open(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		if err := db.MigrateUp(ctx, p, "../../../db/migrations"); err != nil {
			t.Fatal(err)
		}
		pool = p
	}
	key := make([]byte, auth.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	sealer, err := auth.NewSealer(key)
	if err != nil {
		t.Fatal(err)
	}
	e := &gcalEnv{st: store.New(pool), sealer: sealer, clientSecret: "fixture-gcal-secret-" + uuid.NewString()}
	e.google = &fakeGoogle{t: t, clientSecret: e.clientSecret,
		grants: map[string]tokenGrant{}, access: map[string]bool{}, refresh: map[string]bool{}}
	e.google.srv = httptest.NewServer(e.google)
	t.Cleanup(e.google.srv.Close)
	e.authSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("fake Google authorize host was called: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(e.authSrv.Close)

	e.cfg = api.Config{
		Sealer: sealer,
		GCal: api.GCalConfig{
			ClientID:     gcalClientID,
			ClientSecret: e.clientSecret,
			RedirectURL:  gcalRedirectURL,
			AuthURL:      e.authSrv.URL + "/o/oauth2/v2/auth",
			TokenURL:     e.google.srv.URL + "/token", // another host than AuthURL, as Google's is
			APIURL:       e.google.srv.URL + "/calendar/v3",
		},
	}
	if edit != nil {
		edit(&e.cfg)
	}
	e.srv = httptest.NewServer(api.NewServerWithConfig(e.st, e.cfg))
	t.Cleanup(e.srv.Close)
	return e
}

// newUser makes a user in zone tz with an API token, deleted at the end.
func (e *gcalEnv) newUser(t *testing.T, tz string) string {
	t.Helper()
	in := store.UserInput{DisplayName: "gcal-gate", Timezone: tz}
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

// connect stores an active gcal connection whose access token expires at
// exp, as a finished connect would, and tells the fake its tokens.
func (e *gcalEnv) connect(t *testing.T, uid string, exp time.Time) (access, refresh string) {
	t.Helper()
	access = "fixture-gcal-access-" + uuid.NewString()
	refresh = "fixture-gcal-refresh-" + uuid.NewString()
	e.google.mu.Lock()
	e.google.access[access] = true
	e.google.refresh[refresh] = true
	e.google.mu.Unlock()
	var sealed store.SealedTokens
	var err error
	if sealed.AccessTokenEnc, err = e.sealer.Seal([]byte(access)); err != nil {
		t.Fatal(err)
	}
	if sealed.RefreshTokenEnc, err = e.sealer.Seal([]byte(refresh)); err != nil {
		t.Fatal(err)
	}
	sealed.ExpiresAt = &exp
	if _, err := e.st.Tokens.Connect(context.Background(), uid, "gcal", []string{gcal.Scope}, nil, sealed); err != nil {
		t.Fatal(err)
	}
	return access, refresh
}

// client is the gateway's own gcal client, on a fixed clock.
func (e *gcalEnv) client(now time.Time) *gcal.Client {
	return api.NewGCalClient(e.st, e.cfg, func() time.Time { return now })
}

func (e *gcalEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.st.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// busyRow is one busy_blocks row as the gates read it.
type busyRow struct {
	Source, SourceID, TZ string
	Start, End, Updated  time.Time
}

func (e *gcalEnv) blocks(t *testing.T, uid string) []busyRow {
	t.Helper()
	rows, err := e.st.Pool.Query(context.Background(), `
		SELECT source, source_id, tz, start_at, end_at, updated_at FROM busy_blocks
		WHERE user_id = $1 ORDER BY start_at, source`, uid)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []busyRow
	for rows.Next() {
		var r busyRow
		if err := rows.Scan(&r.Source, &r.SourceID, &r.TZ, &r.Start, &r.End, &r.Updated); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// addManualBlock stores a block by hand, as the CRUD route would.
func (e *gcalEnv) addBlock(t *testing.T, uid, source, sourceID string, start, end time.Time) {
	t.Helper()
	in := store.BusyBlockInput{Source: source, SourceID: sourceID, StartAt: start, EndAt: end, TZ: gcalTZ}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.st.BusyBlocks.Create(context.Background(), uid, in); err != nil {
		t.Fatal(err)
	}
}

// send makes one request with a Bearer token ("" sends none) and returns the
// status and raw body, never following a redirect.
func gcalSend(t *testing.T, method, url, token string) (int, http.Header, []byte) {
	t.Helper()
	bearer := ""
	if token != "" {
		bearer = "Bearer " + token
	}
	return send(t, method, url, bearer, "")
}

// freeBusy builds a Google free/busy reply for the primary calendar from
// start/end pairs, as Google lists them, with the empty groups Google sends.
func freeBusy(pairs ...[2]string) string {
	busy := make([]map[string]string, len(pairs))
	for i, p := range pairs {
		busy[i] = map[string]string{"start": p[0], "end": p[1]}
	}
	b, _ := json.Marshal(map[string]any{
		"kind": "calendar#freeBusy", "timeMin": "2026-12-14T05:00:00.000Z", "timeMax": "2026-12-17T05:00:00.000Z",
		"groups": map[string]any{}, "calendars": map[string]any{"primary": map[string]any{"busy": busy}},
	})
	return string(b)
}

// --- fake Google ---------------------------------------------------------------

// fakeGoogle serves POST /token (both grants) and POST /calendar/v3/freeBusy.
type fakeGoogle struct {
	t            *testing.T
	srv          *httptest.Server
	clientSecret string

	mu            sync.Mutex
	grants        map[string]tokenGrant // by code
	access        map[string]bool       // access tokens the API accepts
	refresh       map[string]bool       // refresh tokens the token endpoint accepts
	refuseRefresh string                // an OAuth error code to answer every refresh with
	reject        bool                  // the API refuses every token, even a fresh one
	reply         string                // the free/busy body to answer
	replyStatus   int                   // 0: 200
	tokenCalls    int
	refreshCalls  int
	apiCalls      int
	requests      []freeBusyReq
}

// freeBusyReq is one free/busy request as the fake received it.
type freeBusyReq struct {
	Bearer string
	Body   map[string]any
}

func (f *fakeGoogle) setReply(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replyStatus, f.reply = status, body
}

// expect registers a code for the authorization_code grant.
func (f *fakeGoogle) expect(code, verifier, scope string) tokenGrant {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := tokenGrant{verifier: verifier, access: "fixture-gcal-access-" + uuid.NewString(),
		refresh: "fixture-gcal-refresh-" + uuid.NewString(), scope: scope}
	f.grants[code] = g
	return g
}

func (f *fakeGoogle) counts() (token, refresh, api int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenCalls, f.refreshCalls, f.apiCalls
}

func (f *fakeGoogle) reqs() []freeBusyReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]freeBusyReq(nil), f.requests...)
}

func (f *fakeGoogle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/token":
		f.serveToken(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/calendar/v3/freeBusy":
		f.serveFreeBusy(w, r)
	default:
		f.t.Errorf("fake Google: unexpected request %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}
}

func (f *fakeGoogle) serveToken(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenCalls++
	refuse := func(code string) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"error":%q}`, code)
	}
	if err := r.ParseForm(); err != nil {
		refuse("invalid_request")
		return
	}
	if r.PostForm.Get("client_id") != gcalClientID || r.PostForm.Get("client_secret") != f.clientSecret {
		f.t.Errorf("fake Google token: client credentials do not match")
		refuse("invalid_client")
		return
	}
	resp := map[string]any{"token_type": "Bearer", "expires_in": gcalExpiresIn}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		g, ok := f.grants[r.PostForm.Get("code")]
		if !ok || r.PostForm.Get("code_verifier") != g.verifier || r.PostForm.Get("redirect_uri") != gcalRedirectURL {
			f.t.Errorf("fake Google token: bad exchange (code known %v)", ok)
			refuse("invalid_grant")
			return
		}
		f.access[g.access], f.refresh[g.refresh] = true, true
		resp["access_token"], resp["refresh_token"] = g.access, g.refresh
		if g.scope != "" {
			resp["scope"] = g.scope
		}
	case "refresh_token":
		f.refreshCalls++
		if f.refuseRefresh != "" || !f.refresh[r.PostForm.Get("refresh_token")] {
			code := f.refuseRefresh
			if code == "" {
				code = "invalid_grant"
			}
			refuse(code)
			return
		}
		next := "fixture-gcal-access-" + uuid.NewString()
		f.access[next] = true
		resp["access_token"], resp["scope"] = next, gcal.Scope // Google sends no new refresh token
	default:
		refuse("unsupported_grant_type")
		return
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (f *fakeGoogle) serveFreeBusy(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.apiCalls++
	bearer := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	f.requests = append(f.requests, freeBusyReq{Bearer: bearer, Body: m})
	if f.reject || !f.access[bearer] {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"code":401,"message":"Invalid Credentials"}}`)
		return
	}
	if f.replyStatus != 0 && f.replyStatus != http.StatusOK {
		w.WriteHeader(f.replyStatus)
		_, _ = io.WriteString(w, `{"error":{"code":500}}`)
		return
	}
	_, _ = io.WriteString(w, f.reply)
}
