package api_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

// outsideCounter wraps http.DefaultTransport: requests to the test server
// pass; every other host is counted and refused. The providers' clients set
// no Transport, so they all come through here.
type outsideCounter struct {
	base  http.RoundTripper
	allow atomic.Value // the test server's host:port
	n     atomic.Int32
}

func (o *outsideCounter) RoundTrip(r *http.Request) (*http.Response, error) {
	if host, _ := o.allow.Load().(string); host != "" && r.URL.Host == host {
		return o.base.RoundTrip(r)
	}
	o.n.Add(1)
	return nil, errors.New("outside call refused by the G14 test")
}

func countOutside(t *testing.T) *outsideCounter {
	t.Helper()
	o := &outsideCounter{base: http.DefaultTransport}
	http.DefaultTransport = o
	t.Cleanup(func() { http.DefaultTransport = o.base })
	return o
}

// demoState is every count and newest change time the demo calls must leave alone.
func demoState(t *testing.T, pool *pgxpool.Pool, uid string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range []string{"raw_payloads", "sleep_sessions", "daily_scores", "workouts", "time_series",
		"busy_blocks", "nights", "recommendations", "connections", "oauth_states", "sync_runs", "api_tokens"} {
		out[table] = fmt.Sprint(countRows(t, pool, `SELECT count(*) FROM `+table+` WHERE user_id = $1`, uid))
	}
	for _, col := range []string{"sleep_sessions.updated_at", "daily_scores.updated_at", "workouts.updated_at",
		"busy_blocks.updated_at", "connections.updated_at", "nights.computed_at"} {
		table, column, _ := strings.Cut(col, ".")
		var at *time.Time
		if err := pool.QueryRow(context.Background(), `SELECT max(`+column+`) FROM `+table+` WHERE user_id = $1`, uid).Scan(&at); err != nil {
			t.Fatal(err)
		}
		out[col] = fmt.Sprint(at)
	}
	return out
}

type demoCall struct {
	method, path, want string // want: the exact body, or "" to check below
}

// runDemoCalls makes Connect, Refresh and Sync calls for a demo user and
// checks each fixed answer, its wait, and that nothing was written.
func runDemoCalls(t *testing.T, pool *pgxpool.Pool, base, uid, tok string) {
	t.Helper()
	u := "/v1/users/" + uid + "/connections/"
	before := demoState(t, pool, uid)
	for _, c := range []demoCall{
		{"GET", u + "oura/authorize", `{"authorize_url":"/?oura=connected"}`},
		{"GET", u + "gcal/authorize", `{"authorize_url":"/?gcal=connected"}`},
		{"POST", u + "oura/refresh", `{"refreshed":false}`},
		{"POST", u + "oura/sync", ""},
		{"POST", u + "gcal/sync", `{"busy_blocks":0}`},
	} {
		start := time.Now()
		status, _, body := send(t, c.method, base+c.path, "Bearer "+tok, "")
		took := time.Since(start)
		got := strings.TrimSpace(string(body))
		if c.want == "" {
			var s struct {
				Types map[string]any `json:"types"`
			}
			if status != 200 || json.Unmarshal(body, &s) != nil || len(s.Types) != 0 {
				t.Errorf("demo %s %s: status %d body %s, want 200 with no types", c.method, c.path, status, got)
			}
		} else if status != 200 || got != c.want {
			t.Errorf("demo %s %s: status %d body %s, want 200 %s", c.method, c.path, status, got, c.want)
		}
		if took < 1400*time.Millisecond || took > 3*time.Second {
			t.Errorf("demo %s %s answered in %s, want 1.4 to 3 s", c.method, c.path, took)
		}
	}
	if after := demoState(t, pool, uid); !maps.Equal(after, before) {
		t.Errorf("demo calls wrote:\nbefore %v\nafter  %v", before, after)
	}
}

// G14 (plans/demo-account.md): for a demo user, Connect, Refresh and Sync
// wait about 1.5 s, answer a fixed body, write nothing and call nothing
// outside, on a server with no Oura or Google settings (run 1) and on one
// whose every Oura and Google URL is a closed port (run 2). Pairs: a real
// user gets 503 in run 1, and in run 2 calls out and gets no 200.
func TestDemoConnectNoOutsideCall(t *testing.T) {
	pool := testPool(t)
	snap := fixtureSnapshot(t)
	out := countOutside(t)
	st := store.New(pool)

	// Run 1: no Oura or Google settings.
	srv := newDemoServer(t, pool, api.Config{Demo: snap})
	out.allow.Store(srv.Listener.Addr().String())
	uid, tok, _ := mustStart(t, pool, srv.URL)
	runDemoCalls(t, pool, srv.URL, uid, tok)
	rid, rtok := newTokenUser(t, st, store.UserInput{DisplayName: "g14-real", Timezone: "America/Toronto"})
	for _, p := range []string{"GET oura/authorize", "GET gcal/authorize", "POST oura/refresh", "POST oura/sync", "POST gcal/sync"} {
		method, path, _ := strings.Cut(p, " ")
		status, _, body := send(t, method, srv.URL+"/v1/users/"+rid+"/connections/"+path, "Bearer "+rtok, "")
		if status != http.StatusServiceUnavailable || errorCode(body) != "not_configured" {
			t.Errorf("run 1, real user %s: status %d body %s, want 503 not_configured", p, status, body)
		}
	}
	if n := out.n.Load(); n != 0 {
		t.Errorf("run 1: %d outside calls, want 0", n)
	}

	// Run 2: every Oura and Google URL at a closed port, and a token key.
	key := make([]byte, auth.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	sealer, err := auth.NewSealer(key)
	if err != nil {
		t.Fatal(err)
	}
	closed := "http://127.0.0.1:1"
	cfg := api.Config{
		Demo:   snap,
		Sealer: sealer,
		Oura:   api.OuraConfig{ClientID: "g14", ClientSecret: "g14-secret", RedirectURL: closed + "/cb", AuthURL: closed, APIURL: closed},
		GCal: api.GCalConfig{ClientID: "g14", ClientSecret: "g14-secret", RedirectURL: closed + "/cb",
			AuthURL: closed + "/auth", TokenURL: closed + "/token", APIURL: closed + "/api"},
	}
	srv2 := newDemoServer(t, pool, cfg)
	out.allow.Store(srv2.Listener.Addr().String())
	uid2, tok2, _ := mustStart(t, pool, srv2.URL)
	runDemoCalls(t, pool, srv2.URL, uid2, tok2)
	if n := out.n.Load(); n != 0 {
		t.Errorf("run 2, demo user: %d outside calls, want 0", n)
	}

	// Pair: a real user with sealed Oura tokens, expired, so a run must ask
	// Oura's token endpoint first.
	var sealed store.SealedTokens
	if sealed.AccessTokenEnc, err = sealer.Seal([]byte("g14-access")); err != nil {
		t.Fatal(err)
	}
	if sealed.RefreshTokenEnc, err = sealer.Seal([]byte("g14-refresh")); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	sealed.ExpiresAt = &past
	ctx := context.Background()
	if _, err := st.Tokens.Connect(ctx, rid, "oura", nil, nil, sealed); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE connections SET imported_at = now() WHERE user_id = $1 AND provider = 'oura'`, rid); err != nil {
		t.Fatal(err)
	}
	send(t, "POST", srv2.URL+"/v1/users/"+rid+"/connections/oura/refresh", "Bearer "+rtok, "")
	status, _, body := send(t, "POST", srv2.URL+"/v1/users/"+rid+"/connections/oura/sync", "Bearer "+rtok, "")
	if out.n.Load() < 1 || status == http.StatusOK {
		t.Errorf("run 2, real user: %d outside calls, sync status %d body %s; want at least 1 call and no 200",
			out.n.Load(), status, body)
	}
}
