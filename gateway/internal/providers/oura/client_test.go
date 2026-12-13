package oura_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"sleepplanner/gateway/internal/providers/oura"
)

// G5 (plans/oura-ingest.md, "Client"): pagination, 429 and 5xx handling with
// injected waits, the User-Agent, and one refresh and one retry on a 401.
// The token expires in an hour by the injected clock, so Start never refreshes
// here: every refresh below comes from a 401.

// checkHeaders asserts what the plan says every Oura API request carries.
func checkHeaders(t *testing.T, reqs []dataReq) {
	t.Helper()
	for i, r := range reqs {
		if !strings.HasPrefix(r.userAgent, userAgentPrefix) || len(r.userAgent) == len(userAgentPrefix) {
			t.Errorf("request %d: User-Agent %q, want %q followed by a version", i+1, r.userAgent, userAgentPrefix+"<version>")
		}
		if r.accept != "application/json" {
			t.Errorf("request %d: Accept %q, want application/json", i+1, r.accept)
		}
		if !strings.HasPrefix(r.auth, "Bearer ") {
			t.Errorf("request %d: Authorization is not a bearer token", i+1)
		}
	}
}

// startFresh connects a user whose token expires in an hour, and starts a session.
func startFresh(t *testing.T) (*env, *oura.Session, *waitLog) {
	t.Helper()
	now := time.Now().UTC()
	e := newEnv(t, now.Add(time.Hour))
	c, waits := e.client(now)
	s, err := c.Start(context.Background(), e.userID)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if n := e.fake.tokenCount(); n != 0 {
		t.Fatalf("Start with an hour left hit the token URL %d times, want 0", n)
	}
	return e, s, waits
}

func TestOuraClient(t *testing.T) {
	ctx := context.Background()

	t.Run("3 pages joined by next_token give every document", func(t *testing.T) {
		e, s, waits := startFresh(t)
		e.fake.setData(func(n int, w http.ResponseWriter, r *http.Request) {
			switch n {
			case 1:
				page(w, "tok-2", "s1", "s2")
			case 2:
				page(w, "tok-3", "s3", "s4", "s5")
			case 3:
				page(w, "", "s6")
			default:
				t.Errorf("data request %d: the last page had next_token null", n)
				page(w, "")
			}
		})

		docs, err := s.List(ctx, "sleep", sleepQuery())
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if got, want := ids(t, docs), []string{"s1", "s2", "s3", "s4", "s5", "s6"}; !slices.Equal(got, want) {
			t.Errorf("documents %v (%d), want %v (2+3+1 = 6)", got, len(got), want)
		}
		reqs := e.fake.requests()
		if len(reqs) != 3 {
			t.Fatalf("%d data requests, want 3", len(reqs))
		}
		wantNext := []string{"", "tok-2", "tok-3"}
		for i, r := range reqs {
			if r.path != "/v2/usercollection/sleep" {
				t.Errorf("request %d path %q, want /v2/usercollection/sleep", i+1, r.path)
			}
			if got := strings.Join(r.query["next_token"], ","); got != wantNext[i] {
				t.Errorf("request %d next_token %q, want %q", i+1, got, wantNext[i])
			}
			if got := strings.Join(r.query["start_date"], ","); got != "2026-11-01" {
				t.Errorf("request %d start_date %q, want 2026-11-01", i+1, got)
			}
			if got := strings.Join(r.query["end_date"], ","); got != "2026-12-01" {
				t.Errorf("request %d end_date %q, want 2026-12-01", i+1, got)
			}
			if r.auth != "Bearer "+e.access {
				t.Errorf("request %d does not carry the stored access token", i+1)
			}
		}
		checkHeaders(t, reqs)
		if w := waits.all(); len(w) != 0 {
			t.Errorf("waits %v, want none", w)
		}
	})

	t.Run("429 with Retry-After 7 waits 7s once, then succeeds", func(t *testing.T) {
		e, s, waits := startFresh(t)
		e.fake.setData(func(n int, w http.ResponseWriter, r *http.Request) {
			if n == 1 {
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			page(w, "", "s1")
		})

		docs, err := s.List(ctx, "sleep", sleepQuery())
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if got := ids(t, docs); !slices.Equal(got, []string{"s1"}) {
			t.Errorf("documents %v, want [s1]", got)
		}
		if w := waits.all(); !slices.Equal(w, []time.Duration{7 * time.Second}) {
			t.Errorf("waits %v, want [7s]", w)
		}
		reqs := e.fake.requests()
		if len(reqs) != 2 {
			t.Errorf("%d data requests, want 2", len(reqs))
		}
		checkHeaders(t, reqs)
	})

	t.Run("5xx three times waits 1s and 2s, then fails", func(t *testing.T) {
		e, s, waits := startFresh(t)
		codes := []int{http.StatusInternalServerError, http.StatusServiceUnavailable, http.StatusBadGateway}
		e.fake.setData(func(n int, w http.ResponseWriter, r *http.Request) {
			if n > len(codes) {
				t.Errorf("data request %d: more than 3 tries", n)
				n = len(codes)
			}
			w.WriteHeader(codes[n-1])
			_, _ = io.WriteString(w, `{"detail":"fixture server error"}`)
		})

		_, err := s.List(ctx, "sleep", sleepQuery())
		if err == nil {
			t.Fatal("List after three 5xx: no error")
		}
		if errors.Is(err, oura.ErrReconnectNeeded) {
			t.Errorf("List after three 5xx: %v, which asks the person to connect again", err)
		}
		if w := waits.all(); !slices.Equal(w, []time.Duration{time.Second, 2 * time.Second}) {
			t.Errorf("waits %v, want [1s 2s]", w)
		}
		reqs := e.fake.requests()
		if len(reqs) != 3 {
			t.Errorf("%d data requests, want 3", len(reqs))
		}
		checkHeaders(t, reqs)
		if n := e.fake.tokenCount(); n != 0 {
			t.Errorf("token URL hit %d times, want 0", n)
		}
		if status, _ := e.connection(t); status != "active" {
			t.Errorf("status %q, want active", status)
		}
	})

	t.Run("401 then 200 gives one refresh and one retry", func(t *testing.T) {
		e, s, waits := startFresh(t)
		e.fake.setData(func(n int, w http.ResponseWriter, r *http.Request) {
			switch n {
			case 1:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"detail":"Unauthorized"}`)
			case 2:
				page(w, "", "s1")
			default:
				t.Errorf("data request %d: more than one retry", n)
				page(w, "")
			}
		})

		docs, err := s.List(ctx, "sleep", sleepQuery())
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if got := ids(t, docs); !slices.Equal(got, []string{"s1"}) {
			t.Errorf("documents %v, want [s1]", got)
		}
		if n := e.fake.tokenCount(); n != 1 {
			t.Errorf("token URL hit %d times, want 1", n)
		}
		got := e.fake.issuedTokens()
		if len(got) != 1 {
			t.Fatalf("%d refreshes answered, want 1", len(got))
		}
		reqs := e.fake.requests()
		if len(reqs) != 2 {
			t.Fatalf("%d data requests, want 2 (one try, one retry)", len(reqs))
		}
		if reqs[0].auth != "Bearer "+e.access {
			t.Errorf("first request does not carry the stored access token")
		}
		if reqs[1].auth != "Bearer "+got[0].access {
			t.Errorf("retry does not carry the refreshed access token")
		}
		checkHeaders(t, reqs)
		access, refresh, _ := e.stored(t)
		if access != got[0].access || refresh != got[0].refresh {
			t.Errorf("database does not hold the refreshed tokens")
		}
		if status, _ := e.connection(t); status != "active" {
			t.Errorf("status %q, want active", status)
		}
		if w := waits.all(); len(w) != 0 {
			t.Errorf("waits %v, want none", w)
		}
		for i, ua := range e.fake.tokenUserAgents() {
			if ua == "" {
				t.Errorf("token request %d has no User-Agent", i+1)
			}
		}
	})

	// Plan, "Token refresh"; kept by the user 2026-12-12.
	t.Run("401 straight after a good refresh sets revoked", func(t *testing.T) {
		e, s, _ := startFresh(t)
		e.fake.setData(func(n int, w http.ResponseWriter, r *http.Request) {
			if n > 2 {
				t.Errorf("data request %d: retried after the refreshed token was refused", n)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"detail":"Unauthorized"}`)
		})

		_, err := s.List(ctx, "sleep", sleepQuery())
		if !errors.Is(err, oura.ErrReconnectNeeded) {
			t.Errorf("List: %v, want ErrReconnectNeeded", err)
		}
		if n := e.fake.tokenCount(); n != 1 {
			t.Errorf("token URL hit %d times, want 1", n)
		}
		if n := len(e.fake.requests()); n != 2 {
			t.Errorf("%d data requests, want 2", n)
		}
		if status, _ := e.connection(t); status != "revoked" {
			t.Errorf("status %q, want revoked", status)
		}
	})
}
