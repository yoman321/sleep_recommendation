package api_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/providers/gcal"
	"sleepplanner/gateway/internal/store"
)

// Gates G2 and G3 of plans/worker-scale.md: a token's last_used_at is stamped
// at most once an hour, and a person whose tokens are all unused for 14 days
// gets no scheduled Oura or Google fetch.

// stamp reads a token's last_used_at and updated_at, by the token's hash.
func stamp(t *testing.T, st *store.Store, tok string) (used, updated time.Time) {
	t.Helper()
	if err := st.Pool.QueryRow(context.Background(), `SELECT last_used_at, updated_at FROM api_tokens WHERE token_hash = $1`,
		tokenHash(tok)).Scan(&used, &updated); err != nil {
		t.Fatalf("read last_used_at: %v", err)
	}
	return used, updated
}

// setUsed moves every token of the user to last_used_at = now() - ago (database clock).
func setUsed(t *testing.T, st *store.Store, uid string, ago time.Duration) {
	t.Helper()
	if _, err := st.Pool.Exec(context.Background(),
		`UPDATE api_tokens SET last_used_at = now() - make_interval(secs => $2) WHERE user_id = $1`,
		uid, ago.Seconds()); err != nil {
		t.Fatalf("set last_used_at: %v", err)
	}
}

// G2: a request stamps last_used_at when the stamp is over an hour old, and
// leaves it (and updated_at) exactly alone when it is not. A bad or revoked
// token changes nothing.
func TestTokenLastUsedHourly(t *testing.T) {
	srv := newTestServer(t)
	st := seedStore(t)
	ctx := context.Background()
	uid, tok := newTokenUser(t, st, store.UserInput{DisplayName: "g2", Timezone: "America/Toronto"})
	c := client{t: t, base: srv.URL, token: tok}

	setUsed(t, st, uid, 2*time.Hour)
	c.must(200, "GET", "/v1/me", nil)
	var age float64
	if err := st.Pool.QueryRow(ctx, `SELECT extract(epoch FROM now() - last_used_at) FROM api_tokens WHERE token_hash = $1`,
		tokenHash(tok)).Scan(&age); err != nil {
		t.Fatal(err)
	}
	if age >= 5 {
		t.Errorf("after a request with a 2 h old stamp: last_used_at is %.0f s old, want under 5 s", age)
	}

	setUsed(t, st, uid, 30*time.Minute)
	used, updated := stamp(t, st, tok)
	for range 3 {
		c.must(200, "GET", "/v1/me", nil)
	}
	if u2, up2 := stamp(t, st, tok); !u2.Equal(used) || !up2.Equal(updated) {
		t.Errorf("3 requests with a 30 min old stamp: last_used_at %s → %s, updated_at %s → %s; want both unchanged",
			used, u2, updated, up2)
	}

	bad := client{t: t, base: srv.URL, token: "not-a-real-token"}
	if code, _ := bad.do("GET", "/v1/me", nil); code != http.StatusUnauthorized {
		t.Errorf("bad token: status %d, want 401", code)
	}
	if u2, up2 := stamp(t, st, tok); !u2.Equal(used) || !up2.Equal(updated) {
		t.Errorf("after a bad token: the user's token changed (%s → %s)", used, u2)
	}

	// A revoked token: Lookup refuses it and does not stamp it.
	setUsed(t, st, uid, 2*time.Hour)
	used, _ = stamp(t, st, tok)
	if err := st.APITokens.RevokeHash(ctx, tokenHash(tok)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.APITokens.Lookup(ctx, tokenHash(tok)); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Lookup of a revoked token: %v, want ErrNotFound", err)
	}
	if u2, _ := stamp(t, st, tok); !u2.Equal(used) {
		t.Errorf("revoked token: last_used_at %s → %s, want unchanged", used, u2)
	}
}

// G3, Oura: A last used 14 d 1 min ago gets no data request and no run; B at
// 13 d 23 h and C (token just made) get an import each. Once A's token is
// used, A's next pass imports.
func TestOuraSchedulerSkipsInactive(t *testing.T) {
	s := newSchedEnv(t)
	a, b, c := s.newSchedUser(t, schedTZ), s.newSchedUser(t, schedTZ), s.newSchedUser(t, schedTZ)
	setAllDocs(s.syncEnv, allFixtures())
	setUsed(t, s.st, a, 14*24*time.Hour+time.Minute)
	setUsed(t, s.st, b, 13*24*time.Hour+23*time.Hour)
	seen := tokenRecorder(s.h)

	s.runDueAt(t, schedT0)
	aTok := s.accessToken(t, a)
	for _, bearer := range seen() {
		if bearer == aTok {
			t.Fatalf("inactive A got an Oura data request")
		}
	}
	if n := len(s.runs(t, a)); n != 0 {
		t.Errorf("inactive A: %d sync_runs rows, want 0", n)
	}
	for name, uid := range map[string]string{"B": b, "C": c} {
		if r := s.runs(t, uid); len(r) != 1 || r[0].Kind != "import" {
			t.Errorf("active %s: runs %+v, want 1 import", name, r)
		}
	}

	setUsed(t, s.st, a, 0)
	s.runDueAt(t, schedT0.Add(time.Minute))
	if r := s.runs(t, a); len(r) != 1 || r[0].Kind != "import" {
		t.Errorf("A after a use: runs %+v, want 1 import", r)
	}
}

// G3, Google: A (14 d 1 min) gets no free/busy call and no run; B (13 d 23 h) gets one of each.
func TestGCalSchedulerSkipsInactive(t *testing.T) {
	e := newGCalEnv(t, schedScratchDB(t), nil)
	ctx := context.Background()
	a, b := e.newUser(t, gcalTZ), e.newUser(t, gcalTZ)
	aTok, _ := e.connect(t, a, gcalNow.Add(30*24*time.Hour))
	bTok, _ := e.connect(t, b, gcalNow.Add(30*24*time.Hour))
	setUsed(t, e.st, a, 14*24*time.Hour+time.Minute)
	setUsed(t, e.st, b, 13*24*time.Hour+23*time.Hour)
	e.google.setReply(200, freeBusy(gcalA))
	clock := &fakeClock{now: gcalNow}
	s := &gcal.Scheduler{Store: e.st, Client: api.NewGCalClient(e.st, e.cfg, clock.Now), Now: clock.Now}
	if err := s.RunDue(ctx); err != nil {
		t.Fatal(err)
	}

	calls := map[string]int{}
	e.google.mu.Lock()
	for _, r := range e.google.requests {
		calls[r.Bearer]++
	}
	e.google.mu.Unlock()
	if calls[aTok] != 0 || calls[bTok] != 1 {
		t.Errorf("free/busy calls: A %d, B %d; want 0 and 1", calls[aTok], calls[bTok])
	}
	runs := func(uid string) int {
		return e.count(t, `SELECT count(*) FROM sync_runs WHERE user_id = $1 AND provider = 'gcal'`, uid)
	}
	if ra, rb := runs(a), runs(b); ra != 0 || rb != 1 {
		t.Errorf("gcal sync_runs: A %d, B %d; want 0 and 1", ra, rb)
	}
}
