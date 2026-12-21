package api_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/providers/oura"
	"sleepplanner/gateway/internal/store"
)

// Helpers for the phase 4 gates of plans/oura-scheduled-sync.md ("The
// scheduler"): G12 to G19.
//
// Each gate runs in its own scratch database, made and dropped by the test.
// The scheduler syncs every active Oura connection in the database it is
// given, and go test runs packages in parallel: in sleep_planner_test it
// would also sync the other packages' users, against this test's fake.
//
// The clock is a fakeClock shared by the Scheduler and its Client. The
// Client's Sleep returns at once, so retries never really wait.

// schedT0 is the plan's fixed example, To = 2026-12-13: 12:30 in
// America/Toronto, after that day's 12:00 slot, so the import counts as that
// day's sweep and the next daily is at schedSlot (plans/oura-fetch-times.md
// moved the slot from 03:30 to 12:00, and t0 from 10:00 to 12:30 with it).
var schedT0 = time.Date(2026, 12, 13, 17, 30, 0, 0, time.UTC)

const schedTZ = "America/Toronto"

// schedMorning is oura.MorningAt("12:00"), written out: the morning run is
// at 12:00 in America/Toronto, 17:00Z in December. 12:00 is the latest
// morning time, so the morning run is a daily, never a probe
// (plans/oura-fetch-times.md).
const schedMorning = 12 * time.Hour

// schedSlot is the first morning run after t0: 2026-12-14T17:00:00Z.
var schedSlot = time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC)

// The ranges of the fixed example (plan, "Gates").
const (
	importFrom = "2026-06-16"
	t0To       = "2026-12-13"
	// At the morning run, To is 2026-12-14 and a daily run starts 13 days before.
	dayTo     = "2026-12-14"
	dailyFrom = "2026-12-01"
)

// dateTypes are the types asked for by start_date and end_date (plan of
// oura-ingest, "Data types"): every document type but the two with no query.
var dateTypes = func() []string {
	var out []string
	for _, typ := range documentTypes {
		if !slices.Contains(noQueryTypes, typ) {
			out = append(out, typ)
		}
	}
	return out
}()

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// schedEnv is newHookSyncEnv on a scratch database, plus a fake clock.
type schedEnv struct {
	*syncEnv
	h     *hookFake
	clock *fakeClock
	// morning, when set, is the scheduler's Morning in place of schedMorning.
	morning *time.Duration
}

// schedScratchDB makes an empty database next to the one TEST_DATABASE_URL
// names, migrates it, and drops it when the test ends.
func schedScratchDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	testURL := os.Getenv("TEST_DATABASE_URL")
	if testURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	ctx := context.Background()
	admin, err := db.Open(ctx, testURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	// Only hex digits and underscores, so the name is safe in the SQL text.
	name := "sched_scratch_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create scratch database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop scratch database %s: %v", name, err)
		}
	})
	u, err := url.Parse(testURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	// G23 holds 4 connections at once; leave room over pgxpool's floor of 4
	// (plans/fix-flaky-second-runner.md, Decisions round 1).
	q := u.Query()
	q.Set("pool_max_conns", "8")
	u.RawQuery = q.Encode()
	pool, err := db.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // registered after the drop, so it runs first
	if err := db.MigrateUp(ctx, pool, "../../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	return pool
}

func newSchedEnv(t *testing.T) *schedEnv {
	t.Helper()
	pool := schedScratchDB(t)
	key := make([]byte, auth.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	sealer, err := auth.NewSealer(key)
	if err != nil {
		t.Fatal(err)
	}
	f := &syncFake{
		t:            t,
		clientSecret: "fixture-client-secret-" + uuid.NewString(),
		access:       map[string]bool{},
		refresh:      map[string]bool{},
		codes:        map[string]codeGrant{},
		docs:         map[string][]string{},
		refuse:       map[string]refusal{},
	}
	h := &hookFake{allFake: &allFake{syncFake: f}}
	f.srv = httptest.NewServer(h)
	t.Cleanup(f.srv.Close)

	e := &syncEnv{st: store.New(pool), sealer: sealer, fake: f}
	e.srv = httptest.NewServer(api.NewServerWithConfig(e.st, api.Config{
		Sealer: sealer,
		Oura: api.OuraConfig{
			ClientID:     syncClientID,
			ClientSecret: f.clientSecret,
			RedirectURL:  fixtureRedirectURL,
			AuthURL:      f.srv.URL,
			APIURL:       f.srv.URL,
		},
	}))
	t.Cleanup(e.srv.Close)
	return &schedEnv{syncEnv: e, h: h, clock: &fakeClock{now: schedT0}}
}

// scheduler is an oura.Scheduler on the env's pool store, its fake Oura and
// its fake clock. Field names are the plan's ("The scheduler").
func (s *schedEnv) scheduler() *oura.Scheduler {
	client := oura.NewClient(oura.Config{
		APIURL: s.fake.srv.URL,
		OAuth: &auth.Client{
			ClientID:     syncClientID,
			ClientSecret: s.fake.clientSecret,
			AuthorizeURL: s.fake.srv.URL + "/oauth/authorize",
			TokenURL:     s.fake.srv.URL + "/oauth/token",
			RedirectURL:  fixtureRedirectURL,
			Scopes:       ouraScopes,
		},
		Sealer: s.sealer,
		Store:  s.st,
		Sleep:  func(ctx context.Context, _ time.Duration) error { return ctx.Err() }, // nothing really waits
		Now:    s.clock.Now,
	})
	morning := schedMorning
	if s.morning != nil {
		morning = *s.morning
	}
	return &oura.Scheduler{
		Store:      s.st,
		Client:     client,
		Now:        s.clock.Now,
		RunTimeout: 2 * time.Minute,
		Morning:    morning,
	}
}

// runDueAt moves the clock to at and runs one pass. It returns the data
// requests and token calls the pass made.
func (s *schedEnv) runDueAt(t *testing.T, at time.Time) (reqs []fullReq, tokenCalls int) {
	t.Helper()
	s.clock.set(at)
	before, tokens := len(s.h.arrivals()), s.fake.tokenCount()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := s.scheduler().RunDue(ctx); err != nil {
		t.Fatalf("RunDue at %s: %v", at.Format(time.RFC3339), err)
	}
	return s.h.arrivals()[before:], s.fake.tokenCount() - tokens
}

// newSchedUser makes a user in zone tz, connects Oura with a token that
// stays good for 30 days of fake time, and serves allFixtures.
func (s *schedEnv) newSchedUser(t *testing.T, tz string) string {
	t.Helper()
	in := store.UserInput{DisplayName: "oura-sched-gate", Timezone: tz}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	u, err := s.st.Users.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.st.Users.Delete(context.Background(), u.ID) })
	addToken(t, s.st, u.ID)
	s.connect(t, u.ID, schedT0.Add(30*24*time.Hour))
	return u.ID
}

// runRow is one sync_runs row.
type runRow struct {
	Kind        string
	From, To    string
	Outcome     string
	FailedTypes []string
	StartedAt   time.Time
	FinishedAt  time.Time
}

// want is what a gate expects of a row: everything but finished_at.
type runWant struct {
	kind, from, to, outcome string
	failed                  []string
	started                 time.Time
}

// runs reads the user's sync_runs rows, oldest first.
func (s *schedEnv) runs(t *testing.T, uid string) []runRow {
	t.Helper()
	rows, err := s.st.Pool.Query(context.Background(), `SELECT kind, from_day::text, to_day::text, outcome,
		failed_types, started_at, finished_at FROM sync_runs WHERE user_id = $1 ORDER BY started_at, id`, uid)
	if err != nil {
		t.Fatalf("read sync_runs: %v", err)
	}
	defer rows.Close()
	var out []runRow
	for rows.Next() {
		var r runRow
		if err := rows.Scan(&r.Kind, &r.From, &r.To, &r.Outcome, &r.FailedTypes, &r.StartedAt, &r.FinishedAt); err != nil {
			t.Fatalf("scan sync_runs: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// checkRuns wants the user's sync_runs rows to be exactly want, in order.
func (s *schedEnv) checkRuns(t *testing.T, uid string, want ...runWant) {
	t.Helper()
	got := s.runs(t, uid)
	if len(got) != len(want) {
		t.Errorf("sync_runs rows: %d, want %d; rows %+v", len(got), len(want), got)
	}
	for i := 0; i < min(len(got), len(want)); i++ {
		g, w := got[i], want[i]
		failed := slices.Clone(g.FailedTypes)
		slices.Sort(failed)
		if g.Kind != w.kind || g.From != w.from || g.To != w.to || g.Outcome != w.outcome ||
			!slices.Equal(failed, w.failed) || !g.StartedAt.Equal(w.started) {
			t.Errorf("sync_runs row %d = {%s %s..%s %s failed_types %v started %s}, want {%s %s..%s %s failed_types %v started %s}",
				i+1, g.Kind, g.From, g.To, g.Outcome, failed, g.StartedAt.UTC().Format(time.RFC3339),
				w.kind, w.from, w.to, w.outcome, w.failed, w.started.UTC().Format(time.RFC3339))
		}
		if g.FinishedAt.Before(g.StartedAt) {
			t.Errorf("sync_runs row %d: finished_at %s before started_at %s", i+1, g.FinishedAt, g.StartedAt)
		}
	}
}

// importedAt reads connections.imported_at.
func (s *schedEnv) importedAt(t *testing.T, uid string) *time.Time {
	t.Helper()
	var at *time.Time
	if err := s.st.Pool.QueryRow(context.Background(),
		`SELECT imported_at FROM connections WHERE user_id = $1 AND provider = 'oura'`, uid).Scan(&at); err != nil {
		t.Fatalf("read imported_at: %v", err)
	}
	return at
}

// checkFetched wants one pass's data requests to cover all 19 types, and
// every date-based request to ask exactly from..to, but sleep from..to+1
// (plans/oura-fetch-times.md, Design 1).
func checkFetched(t *testing.T, reqs []fullReq, from, to string) {
	t.Helper()
	seen := map[string]bool{}
	for _, r := range reqs {
		seen[r.dataType] = true
		if !slices.Contains(dateTypes, r.dataType) {
			continue
		}
		end := to
		if r.dataType == "sleep" {
			end = nextDay(to)
		}
		if s, e := r.query.Get("start_date"), r.query.Get("end_date"); s != from || e != end {
			t.Errorf("%s asked with start_date=%q end_date=%q, want %s..%s", r.dataType, s, e, from, end)
		}
	}
	if got := sortedKeys(seen); !slices.Equal(got, sortedCopy(allTypes)) {
		t.Errorf("types fetched %v, want all 19 %v", got, sortedCopy(allTypes))
	}
}

// accessToken opens the user's stored access token.
func (s *schedEnv) accessToken(t *testing.T, uid string) string {
	t.Helper()
	var sealed []byte
	if err := s.st.Pool.QueryRow(context.Background(),
		`SELECT access_token_enc FROM connections WHERE user_id = $1 AND provider = 'oura'`, uid).Scan(&sealed); err != nil {
		t.Fatalf("read access_token_enc: %v", err)
	}
	plain, err := s.sealer.Open(sealed)
	if err != nil {
		t.Fatalf("open stored access token: %v", err)
	}
	return string(plain)
}

// tokenRecorder installs a hook that notes the bearer token of every data
// request, and lets allFake serve it.
func tokenRecorder(h *hookFake) func() []string {
	var mu sync.Mutex
	var seen []string
	h.setHook(func(w http.ResponseWriter, r *http.Request, dataType string) bool {
		mu.Lock()
		seen = append(seen, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		mu.Unlock()
		return false
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
}

// kindOutcome is one run as a gate expects to see it in the log.
type kindOutcome struct{ kind, outcome string }

// runLines returns the kind and outcome of every log line that has both keys.
func runLines(t *testing.T, out string) []kindOutcome {
	t.Helper()
	var got []kindOutcome
	for _, line := range strings.Split(out, "\n") {
		var m map[string]any
		if line == "" || json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		k, okK := m["kind"].(string)
		o, okO := m["outcome"].(string)
		if okK && okO {
			got = append(got, kindOutcome{k, o})
		}
	}
	return got
}

// schedLogValues is the log text with each JSON line's time and any
// duration-like attribute removed: numbers the gateway makes, not values it
// was sent. Without this, a duration of 86 ms would read as a fixture score.
func schedLogValues(out string) string {
	var b strings.Builder
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil {
			for k := range m {
				lk := strings.ToLower(k)
				if lk == "time" || strings.Contains(lk, "dur") || strings.Contains(lk, "elapsed") ||
					strings.Contains(lk, "took") || strings.HasSuffix(lk, "_ms") {
					delete(m, k)
				}
			}
			if j, err := json.Marshal(m); err == nil {
				line = string(j)
			}
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}
