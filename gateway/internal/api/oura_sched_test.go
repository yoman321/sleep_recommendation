package api_test

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Gates for phase 4 of plans/oura-scheduled-sync.md ("The scheduler"): G12
// to G19. Invariants 1-4, 6, 7, 11, 12, 14, 16. Every gate uses the plan's
// fixed example: zone America/Toronto, t0 = 2026-12-13T15:00:00Z.
//
// G12 to G16 are written as scenarios, so G19 can run them again with the
// log captured. Each scenario returns the runs it expects, oldest first.

// G12: the first run is an import; then nothing for an hour; then hourly; a
// day later, daily. Unchanged Oura data adds no row.
func TestOuraSchedulerImportHourlyDaily(t *testing.T) {
	scenarioImportHourlyDaily(t, newSchedEnv(t))
}

func scenarioImportHourlyDaily(t *testing.T, s *schedEnv) []kindOutcome {
	uid := s.newSchedUser(t, schedTZ)
	setAllDocs(s.syncEnv, allFixtures())
	if at := s.importedAt(t, uid); at != nil {
		t.Fatalf("imported_at = %s before any run, want null", at)
	}
	imp := runWant{"import", importFrom, t0To, "ok", nil, schedT0}

	reqs, _ := s.runDueAt(t, schedT0)
	s.checkRuns(t, uid, imp)
	checkFetched(t, reqs, importFrom, t0To)
	if at := s.importedAt(t, uid); at == nil || !at.Equal(schedT0) {
		t.Errorf("imported_at = %v after the import was kept, want %s", at, schedT0)
	}
	checkAllCounts(t, s.syncEnv, uid, allFirstCounts)
	counts := allCounts(t, s.syncEnv, uid)

	// t0+30 min: not due.
	reqs, tokens := s.runDueAt(t, schedT0.Add(30*time.Minute))
	if len(reqs) != 0 || tokens != 0 {
		t.Errorf("t0+30 min: %d data requests and %d token calls, want 0 and 0 (not due)", len(reqs), tokens)
	}
	s.checkRuns(t, uid, imp)

	t1 := schedT0.Add(61 * time.Minute)
	hourly := runWant{"hourly", hourlyFrom, t0To, "ok", nil, t1}
	reqs, _ = s.runDueAt(t, t1)
	s.checkRuns(t, uid, imp, hourly)
	checkFetched(t, reqs, hourlyFrom, t0To)
	checkAllCounts(t, s.syncEnv, uid, counts)

	// To is now 2026-12-14; the anchor (2026-12-13) is later than To-13.
	t2 := schedT0.Add(24*time.Hour + time.Minute)
	reqs, _ = s.runDueAt(t, t2)
	s.checkRuns(t, uid, imp, hourly, runWant{"daily", dailyFrom, dayTo, "ok", nil, t2})
	checkFetched(t, reqs, dailyFrom, dayTo)
	checkAllCounts(t, s.syncEnv, uid, counts)
	return []kindOutcome{{"import", "ok"}, {"hourly", "ok"}, {"daily", "ok"}}
}

// G13: connections that are error, revoked, pending or hold no token get no
// Oura call and no sync_runs row. The plan names error and revoked;
// invariant 4 adds pending and no tokens, so they are here too.
func TestOuraSchedulerSkipsLostAccess(t *testing.T) {
	scenarioSkipsLostAccess(t, newSchedEnv(t))
}

func scenarioSkipsLostAccess(t *testing.T, s *schedEnv) []kindOutcome {
	ctx := context.Background()
	active := s.newSchedUser(t, schedTZ)
	others := map[string]struct {
		uid, sql, status string
	}{}
	for name, c := range map[string]struct{ sql, status string }{
		"error":     {`UPDATE connections SET status = 'error' WHERE user_id = $1`, "error"},
		"revoked":   {`UPDATE connections SET status = 'revoked' WHERE user_id = $1`, "revoked"},
		"pending":   {`UPDATE connections SET status = 'pending', access_token_enc = NULL, refresh_token_enc = NULL WHERE user_id = $1`, "pending"},
		"no tokens": {`UPDATE connections SET access_token_enc = NULL, refresh_token_enc = NULL WHERE user_id = $1`, "active"},
	} {
		uid := s.newSchedUser(t, schedTZ)
		if _, err := s.st.Pool.Exec(ctx, c.sql, uid); err != nil {
			t.Fatalf("make the %s connection: %v", name, err)
		}
		others[name] = struct{ uid, sql, status string }{uid, c.sql, c.status}
	}
	setAllDocs(s.syncEnv, allFixtures())
	activeToken := s.accessToken(t, active)
	seen := tokenRecorder(s.h)

	reqs, tokens := s.runDueAt(t, schedT0)
	if tokens != 0 {
		t.Errorf("token URL hit %d times, want 0 (only the active person ran, and their token is good)", tokens)
	}
	if len(reqs) == 0 {
		t.Errorf("no data request: the active person did not run")
	}
	for i, tok := range seen() {
		if tok != activeToken {
			t.Errorf("data request %d used a token that is not the active person's", i+1)
		}
	}
	checkFetched(t, reqs, importFrom, t0To)
	s.checkRuns(t, active, runWant{"import", importFrom, t0To, "ok", nil, schedT0})
	for _, name := range sortedKeys(others) {
		o := others[name]
		if n := len(s.runs(t, o.uid)); n != 0 {
			t.Errorf("%s connection: %d sync_runs rows, want 0", name, n)
		}
		if status, _, _ := s.connection(t, o.uid); status != o.status {
			t.Errorf("%s connection: status %q after the pass, want %q unchanged", name, status, o.status)
		}
	}
	return []kindOutcome{{"import", "ok"}}
}

// G14: a type that always fails undoes the run twice; the 3rd try in a row
// keeps the types that finished, and counts as the import.
func TestOuraSchedulerFailureStreakThenKeep(t *testing.T) {
	scenarioFailureStreakThenKeep(t, newSchedEnv(t))
}

func scenarioFailureStreakThenKeep(t *testing.T, s *schedEnv) []kindOutcome {
	uid := s.newSchedUser(t, schedTZ)
	setAllDocs(s.syncEnv, allFixtures())
	s.fake.setRefusal("daily_stress", http.StatusInternalServerError, `{"detail":"Internal Server Error"}`)
	stress := []string{"daily_stress"}

	try1 := runWant{"import", importFrom, t0To, "failed", stress, schedT0}
	reqs, _ := s.runDueAt(t, schedT0)
	s.checkRuns(t, uid, try1)
	checkFetched(t, reqs, importFrom, t0To)
	checkNoDataRows(t, s.syncEnv, uid)
	if at := s.importedAt(t, uid); at != nil {
		t.Errorf("imported_at = %s after a failed import, want null", at)
	}

	// t0+1 min: a failed run waits for the next hour.
	reqs, tokens := s.runDueAt(t, schedT0.Add(time.Minute))
	if len(reqs) != 0 || tokens != 0 {
		t.Errorf("t0+1 min: %d data requests and %d token calls, want 0 and 0 (not due)", len(reqs), tokens)
	}
	s.checkRuns(t, uid, try1)

	t2 := schedT0.Add(61 * time.Minute)
	try2 := runWant{"import", importFrom, t0To, "failed", stress, t2}
	reqs, _ = s.runDueAt(t, t2)
	s.checkRuns(t, uid, try1, try2)
	checkFetched(t, reqs, importFrom, t0To)
	checkNoDataRows(t, s.syncEnv, uid)
	if at := s.importedAt(t, uid); at != nil {
		t.Errorf("imported_at = %s after the 2nd failed import, want null", at)
	}

	// The 3rd try in a row keeps what worked.
	t3 := schedT0.Add(122 * time.Minute)
	try3 := runWant{"import", importFrom, t0To, "partial", stress, t3}
	reqs, _ = s.runDueAt(t, t3)
	s.checkRuns(t, uid, try1, try2, try3)
	checkFetched(t, reqs, importFrom, t0To)
	checkAllCounts(t, s.syncEnv, uid, overCounts(allFirstCounts, map[string]int{
		"raw daily_stress": 0, "raw_payloads": 25, "provider_documents": 25,
	}))
	if at := s.importedAt(t, uid); at == nil || !at.Equal(t3) {
		t.Errorf("imported_at = %v after the partial import was kept, want %s", at, t3)
	}
	counts := allCounts(t, s.syncEnv, uid)

	// Imported now: the next hour is hourly. daily_stress still fails, and
	// the streak was broken by the partial run, so this one is undone.
	t4 := schedT0.Add(183 * time.Minute)
	reqs, _ = s.runDueAt(t, t4)
	s.checkRuns(t, uid, try1, try2, try3, runWant{"hourly", hourlyFrom, t0To, "failed", stress, t4})
	checkFetched(t, reqs, hourlyFrom, t0To)
	checkAllCounts(t, s.syncEnv, uid, counts)
	return []kindOutcome{{"import", "failed"}, {"import", "failed"}, {"import", "partial"}, {"hourly", "failed"}}
}

// G15: an undone daily run is a daily run again on the next try, over the
// same range.
func TestOuraSchedulerUndoneDailyStaysDaily(t *testing.T) {
	scenarioUndoneDailyStaysDaily(t, newSchedEnv(t))
}

func scenarioUndoneDailyStaysDaily(t *testing.T, s *schedEnv) []kindOutcome {
	uid := s.newSchedUser(t, schedTZ)
	fx := allFixtures()
	setAllDocs(s.syncEnv, fx)
	imp := runWant{"import", importFrom, t0To, "ok", nil, schedT0}
	s.runDueAt(t, schedT0)
	s.checkRuns(t, uid, imp)
	counts := allCounts(t, s.syncEnv, uid)

	s.fake.setRefusal("sleep", http.StatusInternalServerError, `{"detail":"Internal Server Error"}`)
	t1 := schedT0.Add(24*time.Hour + time.Minute)
	failedDaily := runWant{"daily", dailyFrom, dayTo, "failed", []string{"sleep"}, t1}
	reqs, _ := s.runDueAt(t, t1)
	s.checkRuns(t, uid, imp, failedDaily)
	checkFetched(t, reqs, dailyFrom, dayTo)
	checkAllCounts(t, s.syncEnv, uid, counts)

	s.fake.setDocs("sleep", fx["sleep"]...) // Oura recovers
	t2 := schedT0.Add(25*time.Hour + 2*time.Minute)
	reqs, _ = s.runDueAt(t, t2)
	s.checkRuns(t, uid, imp, failedDaily, runWant{"daily", dailyFrom, dayTo, "ok", nil, t2})
	checkFetched(t, reqs, dailyFrom, dayTo)
	return []kindOutcome{{"import", "ok"}, {"daily", "failed"}, {"daily", "ok"}}
}

// g16Readiness is a document in the hourly range, served from G16's hourly
// run on: a run that kept anything would add rows for it.
var g16Readiness = fixtureReadiness("drd-3", "2026-12-12", 77)

// G16: a 409 mid-run is discarded and undone; the person is skipped until
// they connect again; the reconnect clears imported_at, and the same minute's
// pass imports again.
func TestOuraScheduler409ThenReconnect(t *testing.T) {
	scenario409ThenReconnect(t, newSchedEnv(t))
}

func scenario409ThenReconnect(t *testing.T, s *schedEnv) []kindOutcome {
	uid := s.newSchedUser(t, schedTZ)
	fx := allFixtures()
	setAllDocs(s.syncEnv, fx)
	imp := runWant{"import", importFrom, t0To, "ok", nil, schedT0}
	s.runDueAt(t, schedT0)
	s.checkRuns(t, uid, imp)

	s.fake.setDocs("daily_readiness", slices.Concat(fx["daily_readiness"], []string{g16Readiness})...)
	counts := allCounts(t, s.syncEnv, uid)
	refuseAfterRefresh(s.h)
	t1 := schedT0.Add(61 * time.Minute)
	discarded := runWant{"hourly", hourlyFrom, t0To, "discarded", nil, t1}
	_, tokens := s.runDueAt(t, t1)
	s.checkRuns(t, uid, imp, discarded)
	if tokens != 1 {
		t.Errorf("token URL hit %d times, want 1 (the good refresh before the refusal)", tokens)
	}
	checkAllCounts(t, s.syncEnv, uid, counts)
	if status, _, _ := s.connection(t, uid); status != "revoked" {
		t.Errorf("status %q after the refusal, want revoked", status)
	}
	s.h.setHook(nil)

	// t0+2 h: revoked, so skipped.
	t2 := schedT0.Add(2 * time.Hour)
	reqs, tokens := s.runDueAt(t, t2)
	if len(reqs) != 0 || tokens != 0 {
		t.Errorf("t0+2 h: %d data requests and %d token calls, want 0 and 0 (access lost)", len(reqs), tokens)
	}
	s.checkRuns(t, uid, imp, discarded)

	if at := s.importedAt(t, uid); at == nil || !at.Equal(schedT0) {
		t.Fatalf("imported_at = %v before the reconnect, want %s (the first import)", at, schedT0)
	}
	s.reconnect(t, ouraAuthorizePath(uid), ouraScopes)
	if at := s.importedAt(t, uid); at != nil {
		t.Errorf("imported_at = %s after the reconnect, want null", at)
	}

	reqs, _ = s.runDueAt(t, t2)
	s.checkRuns(t, uid, imp, discarded, runWant{"import", importFrom, t0To, "ok", nil, t2})
	checkFetched(t, reqs, importFrom, t0To)
	if at := s.importedAt(t, uid); at == nil || !at.Equal(t2) {
		t.Errorf("imported_at = %v after the new import was kept, want %s", at, t2)
	}
	return []kindOutcome{{"import", "ok"}, {"hourly", "discarded"}, {"import", "ok"}}
}

// G17: the hand route never sets imported_at and never writes sync_runs.
func TestOuraSchedulerHandRouteSetsNothing(t *testing.T) {
	s := newSchedEnv(t)
	uid := s.newSchedUser(t, schedTZ)
	fx := allFixtures()
	setAllDocs(s.syncEnv, fx)

	status, body := s.sync(t, uid, syncRange())
	if status != http.StatusOK {
		t.Fatalf("hand sync: status %d, want 200; body %s", status, body)
	}
	checkReports(t, parseSync(t, body, false), firstReports(fx))
	if at := s.importedAt(t, uid); at != nil {
		t.Errorf("imported_at = %s after a hand sync, want null", at)
	}
	if n := s.count(t, `SELECT count(*) FROM sync_runs`); n != 0 {
		t.Errorf("sync_runs rows after a hand sync: %d, want 0", n)
	}
}

// G18: two Schedulers on one database run RunDue together for one due
// person: one run, one row, one set of Oura requests. The first data request
// is held until the other runner waits on a lock (or has returned).
func TestOuraSchedulerSecondRunner(t *testing.T) {
	s := newSchedEnv(t)
	uid := s.newSchedUser(t, schedTZ)
	setAllDocs(s.syncEnv, allFixtures())

	held, release := make(chan struct{}), make(chan struct{})
	var holdOnce, releaseOnce sync.Once
	letGo := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(letGo)
	s.h.setHook(func(w http.ResponseWriter, r *http.Request, dataType string) bool {
		holdOnce.Do(func() { close(held); <-release })
		return false
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	runners := []string{"A", "B"}
	errs := make([]error, len(runners))
	done := make(chan struct{}, len(runners))
	allDone := make(chan struct{})
	var wg sync.WaitGroup
	for i := range runners {
		sch := s.scheduler()
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { done <- struct{}{} }()
			errs[i] = sch.RunDue(ctx)
		}()
	}
	go func() { wg.Wait(); close(allDone) }()

	select {
	case <-allDone:
		// Both returned with no request held: the checks below say what is missing.
	case <-held:
		// One runner is fetching and holds the lock. Wait until the other one
		// waits on a lock, or has returned, for at most 10 s.
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) && len(done) == 0 {
			if s.count(t, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
				AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`) > 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	case <-time.After(10 * time.Second):
		t.Errorf("no data request within 10 s")
	}
	letGo()
	<-allDone

	for i, name := range runners {
		if errs[i] != nil {
			t.Errorf("RunDue %s: %v", name, errs[i])
		}
	}
	s.checkRuns(t, uid, runWant{"import", importFrom, t0To, "ok", nil, schedT0})
	reqs := s.h.arrivals()
	checkFetched(t, reqs, importFrom, t0To)
	asked := map[string]int{}
	for _, r := range reqs {
		asked[r.dataType+"?"+r.query.Encode()]++
	}
	for _, k := range sortedKeys(asked) {
		if asked[k] != 1 {
			t.Errorf("data request %s sent %d times, want once (one set of requests)", k, asked[k])
		}
	}
	if n := s.fake.tokenCount(); n != 0 {
		t.Errorf("token URL hit %d times, want 0", n)
	}
	checkAllCounts(t, s.syncEnv, uid, allFirstCounts)
}

// G19: across G12 to G16, the log holds no user id, token, client secret,
// Oura body or fixture health value; each run logs exactly one line with kind
// and outcome, in the order the runs happened.
func TestOuraSchedulerLogs(t *testing.T) {
	logs := captureLogs(t)
	values := slices.Concat(healthValues, []string{"77"}) // 77: g16Readiness's score
	for _, sc := range []struct {
		name string
		run  func(*testing.T, *schedEnv) []kindOutcome
	}{
		{"G12", scenarioImportHourlyDaily},
		{"G13", scenarioSkipsLostAccess},
		{"G14", scenarioFailureStreakThenKeep},
		{"G15", scenarioUndoneDailyStaysDaily},
		{"G16", scenario409ThenReconnect},
	} {
		t.Run(sc.name, func(t *testing.T) {
			s := newSchedEnv(t)
			start := len(logs.String())
			want := sc.run(t, s)
			out := logs.String()[start:]

			secrets := map[string]string{"client secret": s.fake.clientSecret, "tag text (an Oura body)": fixtureTagText}
			for i, tok := range s.h.tokens() {
				secrets["token "+strconv.Itoa(i+1)] = tok
			}
			rows, err := s.st.Pool.Query(context.Background(), `SELECT id::text FROM users`)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					t.Fatal(err)
				}
				secrets["user id "+id[:8]] = id
			}
			rows.Close()
			for _, what := range sortedKeys(secrets) {
				if strings.Contains(out, secrets[what]) {
					t.Errorf("logs contain the %s", what)
				}
			}
			stripped := schedLogValues(out)
			for _, v := range values {
				if regexp.MustCompile(`(^|[^0-9.])` + regexp.QuoteMeta(v) + `([^0-9]|$)`).MatchString(stripped) {
					t.Errorf("logs contain the fixture health value %s", v)
				}
			}

			got := runLines(t, out)
			if !slices.Equal(got, want) {
				t.Errorf("log lines with kind and outcome: %v, want one per run %v", got, want)
			}
		})
	}
}
