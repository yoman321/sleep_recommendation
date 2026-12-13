package oura_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"sleepplanner/gateway/internal/providers/oura"
)

// Phase 3 drives refresh through Client.Start (once per sync) and
// Session.List; the sync route that calls them is phase 4. "A sync" in G4 and
// G15 is one Start, then one List of sleep.

// G4 (plans/oura-ingest.md, "Token refresh"): an expiring token is refreshed
// once and saved before the first data request; two syncs at once refresh
// once; invalid_grant sets status=error and makes no data request.
func TestOuraRefresh(t *testing.T) {
	ctx := context.Background()

	t.Run("expiring token: one refresh, saved before the first data request", func(t *testing.T) {
		// Stored expiry is an hour away by the wall clock, but the injected
		// clock is 58 minutes on: 2 minutes left, under the 5-minute line.
		t0 := time.Now().UTC()
		e := newEnv(t, t0.Add(time.Hour))
		c, waits := e.client(t0.Add(58 * time.Minute))

		var mu sync.Mutex
		var dbAccess, dbRefresh string
		e.fake.setData(func(n int, w http.ResponseWriter, r *http.Request) {
			if n == 1 {
				a, rt, _, err := e.storedTokens(r.Context())
				if err != nil {
					t.Errorf("read tokens at the first data request: %v", err)
				}
				mu.Lock()
				dbAccess, dbRefresh = a, rt
				mu.Unlock()
			}
			page(w, "", "s1")
		})

		before := time.Now().UTC()
		s, err := c.Start(ctx, e.userID)
		after := time.Now().UTC()
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		if n := e.fake.tokenCount(); n != 1 {
			t.Errorf("token URL hit %d times by Start, want 1", n)
		}
		got := e.fake.issuedTokens()
		if len(got) != 1 {
			t.Fatalf("%d refreshes answered, want 1", len(got))
		}
		if n := len(e.fake.requests()); n != 0 {
			t.Errorf("%d data requests during Start, want 0", n)
		}

		if _, err := s.List(ctx, "sleep", sleepQuery()); err != nil {
			t.Fatalf("List: %v", err)
		}
		mu.Lock()
		if dbRefresh != got[0].refresh {
			t.Errorf("at the first data request the database did not hold the new refresh token")
		}
		if dbAccess != got[0].access {
			t.Errorf("at the first data request the database did not hold the new access token")
		}
		mu.Unlock()
		reqs := e.fake.requests()
		if len(reqs) != 1 {
			t.Fatalf("%d data requests, want 1", len(reqs))
		}
		if reqs[0].auth != "Bearer "+got[0].access {
			t.Errorf("first data request does not carry the new access token")
		}
		if n := e.fake.tokenCount(); n != 1 {
			t.Errorf("token URL hit %d times in all, want 1", n)
		}

		access, refresh, exp := e.stored(t)
		if access != got[0].access || refresh != got[0].refresh {
			t.Errorf("database does not hold the refreshed tokens")
		}
		// expires_in counts from the refresh request, which ran between before and after.
		lo := before.Add(86400*time.Second - time.Millisecond)
		hi := after.Add(86400*time.Second + time.Millisecond)
		if exp == nil || exp.Before(lo) || exp.After(hi) {
			t.Errorf("token_expires_at %v, want between %v and %v", exp, lo, hi)
		}
		if status, _ := e.connection(t); status != "active" {
			t.Errorf("status %q, want active", status)
		}
		if n := e.fake.reusedCount(); n != 0 {
			t.Errorf("%d refreshes reused a spent refresh token, want 0", n)
		}
		if w := waits.all(); len(w) != 0 {
			t.Errorf("waits %v, want none", w)
		}
	})

	// Control for the case above: the same stored expiry, but the injected
	// clock says an hour is left.
	t.Run("an hour left: no refresh", func(t *testing.T) {
		t0 := time.Now().UTC()
		e := newEnv(t, t0.Add(time.Hour))
		c, _ := e.client(t0)
		e.fake.setData(func(n int, w http.ResponseWriter, r *http.Request) { page(w, "", "s1") })

		s, err := c.Start(ctx, e.userID)
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		if _, err := s.List(ctx, "sleep", sleepQuery()); err != nil {
			t.Fatalf("List: %v", err)
		}
		if n := e.fake.tokenCount(); n != 0 {
			t.Errorf("token URL hit %d times, want 0", n)
		}
		reqs := e.fake.requests()
		if len(reqs) != 1 || reqs[0].auth != "Bearer "+e.access {
			t.Errorf("%d data requests, want 1 carrying the stored access token", len(reqs))
		}
	})

	// Two clients, as two gateway processes would have: only the row lock
	// can keep them to one refresh.
	t.Run("two syncs started together hit the token URL once", func(t *testing.T) {
		now := time.Now().UTC()
		e := newEnv(t, now.Add(2*time.Minute))
		e.fake.tokenDelay = 300 * time.Millisecond // the first refresh is still in flight when the second sync starts
		e.fake.setData(func(n int, w http.ResponseWriter, r *http.Request) { page(w, "", "s1") })
		c1, _ := e.client(now)
		c2, _ := e.client(now)

		start := make(chan struct{})
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, c := range []*oura.Client{c1, c2} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				s, err := c.Start(ctx, e.userID)
				if err != nil {
					errs[i] = err
					return
				}
				_, errs[i] = s.List(ctx, "sleep", sleepQuery())
			}()
		}
		close(start)
		wg.Wait()

		for i, err := range errs {
			if err != nil {
				t.Errorf("sync %d: %v", i+1, err)
			}
		}
		if n := e.fake.tokenCount(); n != 1 {
			t.Errorf("token URL hit %d times, want exactly 1", n)
		}
		if n := e.fake.reusedCount(); n != 0 {
			t.Errorf("%d refreshes reused a spent refresh token, want 0", n)
		}
		got := e.fake.issuedTokens()
		if len(got) != 1 {
			t.Fatalf("%d refreshes answered, want 1", len(got))
		}
		reqs := e.fake.requests()
		if len(reqs) != 2 {
			t.Fatalf("%d data requests, want 2 (one per sync)", len(reqs))
		}
		for i, r := range reqs {
			if r.auth != "Bearer "+got[0].access {
				t.Errorf("data request %d does not carry the one refreshed access token", i+1)
			}
		}
		access, refresh, _ := e.stored(t)
		if access != got[0].access || refresh != got[0].refresh {
			t.Errorf("database does not hold the refreshed tokens")
		}
		if status, _ := e.connection(t); status != "active" {
			t.Errorf("status %q, want active", status)
		}
	})

	// invalid_grant sets status=error (user, 2026-12-12; plan G4).
	t.Run("invalid_grant: status error, one token call, no data requests", func(t *testing.T) {
		now := time.Now().UTC()
		e := newEnv(t, now.Add(2*time.Minute))
		e.fake.refuseGrants = true
		c, _ := e.client(now)

		_, err := c.Start(ctx, e.userID)
		if !errors.Is(err, oura.ErrReconnectNeeded) {
			t.Errorf("Start: %v, want ErrReconnectNeeded", err)
		}
		if n := e.fake.tokenCount(); n != 1 {
			t.Errorf("token URL hit %d times, want 1", n)
		}
		if n := len(e.fake.requests()); n != 0 {
			t.Errorf("%d data requests, want 0", n)
		}
		if status, _ := e.connection(t); status != "error" {
			t.Errorf("status %q, want error", status)
		}
	})
}

// G15 (plans/oura-ingest.md, invariant 14): 3 syncs in a row, each with an
// expiring token, never ask the person again. The fake's refresh replies say
// expires_in 120, so every sync starts with 2 minutes left and refreshes.
func TestOuraNoReask(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, time.Now().UTC().Add(2*time.Minute))
	e.fake.expiresIn = 120
	e.fake.setData(func(n int, w http.ResponseWriter, r *http.Request) { page(w, "", "s1") })

	for i := range 3 {
		c, _ := e.client(time.Now().UTC())
		s, err := c.Start(ctx, e.userID)
		if err != nil {
			t.Fatalf("sync %d: Start: %v", i+1, err)
		}
		docs, err := s.List(ctx, "sleep", sleepQuery())
		if err != nil {
			t.Fatalf("sync %d: List: %v", i+1, err)
		}
		if got := ids(t, docs); !slices.Equal(got, []string{"s1"}) {
			t.Errorf("sync %d: documents %v, want [s1]", i+1, got)
		}
		status, missing := e.connection(t)
		if status != "active" {
			t.Errorf("after sync %d: status %q, want active", i+1, status)
		}
		if len(missing) != 0 {
			t.Errorf("after sync %d: missing_scopes %v, want none (no notice)", i+1, missing)
		}
	}

	if n := e.fake.tokenCount(); n != 3 {
		t.Errorf("token URL hit %d times, want 3", n)
	}
	if n := e.fake.reusedCount(); n != 0 {
		t.Errorf("%d refreshes reused a spent refresh token, want 0", n)
	}
	got := e.fake.issuedTokens()
	reqs := e.fake.requests()
	if len(got) != 3 || len(reqs) != 3 {
		t.Fatalf("%d refreshes and %d data requests, want 3 and 3", len(got), len(reqs))
	}
	for i := range 3 {
		if reqs[i].auth != "Bearer "+got[i].access {
			t.Errorf("sync %d's data request does not carry that sync's refreshed access token", i+1)
		}
	}
	access, refresh, _ := e.stored(t)
	if access != got[2].access || refresh != got[2].refresh {
		t.Errorf("database does not hold the last refreshed tokens")
	}
}
