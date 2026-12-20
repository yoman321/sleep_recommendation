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

	"sleepplanner/gateway/internal/providers/oura"
)

// Gates for phase 4 of plans/oura-scheduled-sync.md ("The scheduler"): G12
// to G19. Invariants 1-4, 6, 7, 11, 12, 14, 16. Every gate uses the plan's
// fixed example: zone America/Toronto, t0 = schedT0.
// plans/oura-fewer-calls.md replaced the hourly steps of G12, G14, G15, G16
// and G19 with the morning daily (schedSlot), and a failed run's retry with
// one 30 minutes later; it adds G5 and G6. plans/oura-fetch-times.md moved
// the slot to 12:00 local (2026-12-14T17:00:00Z) and t0 to 12:30, and adds
// the evening run to G5 and the probe to G6.
//
// G12 to G16 are written as scenarios, so G19 can run them again with the
// log captured. Each scenario returns the runs it expects, oldest first.

// G12: the first run is an import; then nothing until the morning run, a
// daily. Unchanged Oura data adds no row.
func TestOuraSchedulerImportThenMorning(t *testing.T) {
	scenarioImportThenMorning(t, newSchedEnv(t))
}

func scenarioImportThenMorning(t *testing.T, s *schedEnv) []kindOutcome {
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

	// t0+30 min, t0+61 min and a minute before the slot: not due.
	for _, at := range []time.Time{schedT0.Add(30 * time.Minute), schedT0.Add(61 * time.Minute), schedSlot.Add(-time.Minute)} {
		reqs, tokens := s.runDueAt(t, at)
		if len(reqs) != 0 || tokens != 0 {
			t.Errorf("%s: %d data requests and %d token calls, want 0 and 0 (not due)", at.Format(time.RFC3339), len(reqs), tokens)
		}
	}
	s.checkRuns(t, uid, imp)

	// To is now 2026-12-14; the anchor (2026-12-13) is later than To-13.
	reqs, _ = s.runDueAt(t, schedSlot)
	s.checkRuns(t, uid, imp, runWant{"daily", dailyFrom, dayTo, "ok", nil, schedSlot})
	checkFetched(t, reqs, dailyFrom, dayTo)
	checkAllCounts(t, s.syncEnv, uid, counts)
	return []kindOutcome{{"import", "ok"}, {"daily", "ok"}}
}

// schedPasses runs a pass every 5 minutes from start to end, both included,
// and returns the data requests with no next_token (first pages) and the
// token calls of all of them. It wants exactly n passes.
func schedPasses(t *testing.T, s *schedEnv, start, end time.Time, n int) (first []fullReq, tokenCalls int) {
	t.Helper()
	passes := 0
	for at := start; !at.After(end); at = at.Add(5 * time.Minute) {
		passes++
		reqs, tokens := s.runDueAt(t, at)
		tokenCalls += tokens
		for _, r := range reqs {
			if r.query.Get("next_token") == "" {
				first = append(first, r)
			}
		}
	}
	if passes != n {
		t.Fatalf("%d passes, want %d", passes, n)
	}
	return first, tokenCalls
}

// schedPassEvery5 runs a pass every 5 minutes from t0+5 min to t0+24 h (288
// passes).
func schedPassEvery5(t *testing.T, s *schedEnv) (first []fullReq, tokenCalls int) {
	t.Helper()
	return schedPasses(t, s, schedT0.Add(5*time.Minute), schedT0.Add(24*time.Hour), 288)
}

// G5 (plans/oura-fewer-calls.md, moved by plans/oura-fetch-times.md): a day
// of passes after the import costs the 18:00 evening run and one daily run:
// 6 + 23 = 29 first-page requests, no token call.
func TestOuraSchedulerOneRunADay(t *testing.T) {
	s := newSchedEnv(t)
	uid := s.newSchedUser(t, schedTZ)
	setAllDocs(s.syncEnv, allFixtures())
	imp := runWant{"import", importFrom, t0To, "ok", nil, schedT0}
	s.runDueAt(t, schedT0)
	s.checkRuns(t, uid, imp)
	counts := allCounts(t, s.syncEnv, uid)

	first, tokens := schedPassEvery5(t, s)
	if len(first) != 29 {
		t.Errorf("%d first-page data requests in a day, want 29 (the evening run and one daily run)", len(first))
	}
	asked := map[string]int{}
	for _, r := range first {
		asked[r.dataType]++
	}
	twice := []string{"sleep", "workout", "daily_sleep", "daily_readiness", "daily_activity"}
	for _, typ := range allTypes {
		want := 1
		switch {
		case typ == "heartrate":
			want = 4 // the evening run's one window, and the daily's three 7-day windows
		case typ == "ring_battery_level":
			want = 3 // 14 dates: three 7-day windows
		case slices.Contains(twice, typ):
			want = 2
		}
		if asked[typ] != want {
			t.Errorf("%s asked %d times, want %d", typ, asked[typ], want)
		}
	}
	if tokens != 0 {
		t.Errorf("token URL hit %d times, want 0", tokens)
	}
	s.checkRuns(t, uid, imp,
		runWant{"hourly", "2026-12-11", t0To, "ok", nil, time.Date(2026, 12, 13, 23, 0, 0, 0, time.UTC)},
		runWant{"daily", dailyFrom, dayTo, "ok", nil, schedSlot})
	checkAllCounts(t, s.syncEnv, uid, counts)
}

// G6 (plans/oura-fewer-calls.md, moved by plans/oura-fetch-times.md): the
// morning run follows PLAN_AT_LOCAL. At 07:00 last night's sleep is not in,
// so it is a probe: sleep only, for last night's two dates. The passes start
// at local midnight, after the 12-13 evening run stopped being due.
func TestOuraSchedulerMorningFollowsPlanAt(t *testing.T) {
	s := newSchedEnv(t)
	uid := s.newSchedUser(t, schedTZ)
	setAllDocs(s.syncEnv, allFixtures())
	imp := runWant{"import", importFrom, t0To, "ok", nil, schedT0}
	s.runDueAt(t, schedT0)
	s.checkRuns(t, uid, imp)

	morning, err := oura.MorningAt("07:00")
	if err != nil {
		t.Fatalf("MorningAt(07:00): %v", err)
	}
	s.morning = &morning
	slot := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	for at := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC); at.Before(slot); at = at.Add(5 * time.Minute) {
		if reqs, _ := s.runDueAt(t, at); len(reqs) != 0 {
			t.Fatalf("a run at %s, before 12:00Z: %d data requests, want 0", at.Format(time.RFC3339), len(reqs))
		}
	}
	reqs, _ := s.runDueAt(t, slot)
	s.checkRuns(t, uid, imp, runWant{"hourly", t0To, dayTo, "ok", nil, slot})
	var first []fullReq // the fake pages sleep; count first pages, as G5 does
	for _, r := range reqs {
		if r.query.Get("next_token") == "" {
			first = append(first, r)
		}
	}
	if len(first) != 1 || first[0].dataType != "sleep" || first[0].query.Get("end_date") != "2026-12-15" {
		t.Errorf("first-page requests at 12:00Z %v, want 1: sleep with end_date 2026-12-15", first)
	}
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

	// t0+29 min: a failed run waits 30 minutes.
	reqs, tokens := s.runDueAt(t, schedT0.Add(29*time.Minute))
	if len(reqs) != 0 || tokens != 0 {
		t.Errorf("t0+29 min: %d data requests and %d token calls, want 0 and 0 (not due)", len(reqs), tokens)
	}
	s.checkRuns(t, uid, try1)

	t2 := schedT0.Add(30 * time.Minute)
	try2 := runWant{"import", importFrom, t0To, "failed", stress, t2}
	reqs, _ = s.runDueAt(t, t2)
	s.checkRuns(t, uid, try1, try2)
	checkFetched(t, reqs, importFrom, t0To)
	checkNoDataRows(t, s.syncEnv, uid)
	if at := s.importedAt(t, uid); at != nil {
		t.Errorf("imported_at = %s after the 2nd failed import, want null", at)
	}

	// The 3rd try in a row keeps what worked.
	t3 := schedT0.Add(60 * time.Minute)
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

	// Imported now: the next run is the morning daily. daily_stress still
	// fails, and the streak was broken by the partial run, so it is undone.
	t4 := schedSlot
	reqs, _ = s.runDueAt(t, t4)
	s.checkRuns(t, uid, try1, try2, try3, runWant{"daily", dailyFrom, dayTo, "failed", stress, t4})
	checkFetched(t, reqs, dailyFrom, dayTo)
	checkAllCounts(t, s.syncEnv, uid, counts)
	return []kindOutcome{{"import", "failed"}, {"import", "failed"}, {"import", "partial"}, {"daily", "failed"}}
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
	t1 := schedSlot
	failedDaily := runWant{"daily", dailyFrom, dayTo, "failed", []string{"sleep"}, t1}
	reqs, _ := s.runDueAt(t, t1)
	s.checkRuns(t, uid, imp, failedDaily)
	checkFetched(t, reqs, dailyFrom, dayTo)
	checkAllCounts(t, s.syncEnv, uid, counts)

	s.fake.setDocs("sleep", fx["sleep"]...) // Oura recovers
	t2 := schedSlot.Add(30 * time.Minute)   // a failed run's retry
	reqs, _ = s.runDueAt(t, t2)
	s.checkRuns(t, uid, imp, failedDaily, runWant{"daily", dailyFrom, dayTo, "ok", nil, t2})
	checkFetched(t, reqs, dailyFrom, dayTo)
	return []kindOutcome{{"import", "ok"}, {"daily", "failed"}, {"daily", "ok"}}
}

// g16Readiness is a document in the daily range, served from G16's daily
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
	t1 := schedSlot
	discarded := runWant{"daily", dailyFrom, dayTo, "discarded", nil, t1}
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

	// The slot+2 h (19:00Z, 14:00 local, before the evening run): revoked, so skipped.
	t2 := schedSlot.Add(2 * time.Hour)
	reqs, tokens := s.runDueAt(t, t2)
	if len(reqs) != 0 || tokens != 0 {
		t.Errorf("slot+2 h: %d data requests and %d token calls, want 0 and 0 (access lost)", len(reqs), tokens)
	}
	s.checkRuns(t, uid, imp, discarded)

	if at := s.importedAt(t, uid); at == nil || !at.Equal(schedT0) {
		t.Fatalf("imported_at = %v before the reconnect, want %s (the first import)", at, schedT0)
	}
	s.reconnect(t, ouraAuthorizePath(uid), ouraScopes)
	if at := s.importedAt(t, uid); at != nil {
		t.Errorf("imported_at = %s after the reconnect, want null", at)
	}

	// To is now 2026-12-14, so the import starts a day later than t0's.
	const reimportFrom = "2026-06-17"
	reqs, _ = s.runDueAt(t, t2)
	s.checkRuns(t, uid, imp, discarded, runWant{"import", reimportFrom, dayTo, "ok", nil, t2})
	checkFetched(t, reqs, reimportFrom, dayTo)
	if at := s.importedAt(t, uid); at == nil || !at.Equal(t2) {
		t.Errorf("imported_at = %v after the new import was kept, want %s", at, t2)
	}
	return []kindOutcome{{"import", "ok"}, {"daily", "discarded"}, {"import", "ok"}}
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
// is held until the other runner waits on this person's lock (or has
// returned).
func TestOuraSchedulerSecondRunner(t *testing.T) {
	scenarioSecondRunner(t, false)
}

// G23 (plans/fix-flaky-second-runner.md): G18, with the gap after the
// import's commit held open. A test transaction locks the person's
// connections row before the held request goes on, so a write of
// imported_at after the commit waits until both runners are stuck. The
// runner that waited on the lock must still see the import as done.
func TestOuraSchedulerSecondRunnerImportCommit(t *testing.T) {
	scenarioSecondRunner(t, true)
}

// scenarioSecondRunner runs G18, or with holdRow G23.
func scenarioSecondRunner(t *testing.T, holdRow bool) {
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

	// waitFor polls cond every 20 ms until it holds, a runner has returned,
	// or 10 s pass. It reports whether cond held.
	waitFor := func(cond func() bool) bool {
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && len(done) == 0; time.Sleep(20 * time.Millisecond) {
			if cond() {
				return true
			}
		}
		return false
	}

	select {
	case <-allDone:
		// Both returned with no request held: the checks below say what is missing.
	case <-held:
		// One runner is fetching and holds the lock. Wait until the other one
		// waits on this person's sync lock (store.syncLockClass, then
		// hashtext of the user id), or has returned.
		waiting := waitFor(func() bool {
			return s.count(t, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
				AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
				AND classid = 7402217 AND objid = hashtext($1)::oid AND objsubid = 2`, uid) > 0
		})
		if holdRow {
			if !waiting {
				t.Errorf("the second runner never waited on the person's lock")
			}
			rowLock, err := s.st.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer rowLock.Rollback(context.Background())
			if _, err := rowLock.Exec(ctx, `SELECT 1 FROM connections WHERE user_id = $1 AND provider = 'oura' FOR NO KEY UPDATE`, uid); err != nil {
				t.Fatal(err)
			}
			letGo()
			// Both runners stuck: before the fix, each waits on the row after
			// its commit; after it, one waits on the row in its transaction
			// and the other on the person's lock behind it.
			if !waitFor(func() bool {
				return s.count(t, `SELECT count(*) FROM pg_stat_activity
					WHERE datname = current_database() AND cardinality(pg_blocking_pids(pid)) > 0`) == 2
			}) {
				t.Errorf("the two runners were never both waiting while the connections row was held")
			}
			if err := rowLock.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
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
	if at := s.importedAt(t, uid); at == nil || !at.Equal(schedT0) {
		t.Errorf("imported_at = %v, want %s", at, schedT0)
	}
	checkAllCounts(t, s.syncEnv, uid, allFirstCounts)
}

// G24 (plans/fix-flaky-second-runner.md): when imported_at cannot be set
// because the connection was deleted during the import, the import is
// undone with it: one failed row, no data.
func TestOuraSchedulerImportLostConnection(t *testing.T) {
	s := newSchedEnv(t)
	uid := s.newSchedUser(t, schedTZ)
	setAllDocs(s.syncEnv, allFixtures())

	var once sync.Once
	s.h.setHook(func(w http.ResponseWriter, r *http.Request, dataType string) bool {
		once.Do(func() {
			if _, err := s.st.Pool.Exec(context.Background(),
				`DELETE FROM connections WHERE user_id = $1 AND provider = 'oura'`, uid); err != nil {
				t.Errorf("delete the connection: %v", err)
			}
		})
		return false
	})

	s.runDueAt(t, schedT0)
	s.checkRuns(t, uid, runWant{"import", importFrom, t0To, "failed", nil, schedT0})
	checkNoDataRows(t, s.syncEnv, uid)
	if n := s.count(t, `SELECT count(*) FROM connections WHERE user_id = $1`, uid); n != 0 {
		t.Errorf("connections rows: %d, want 0 (the hook deletes it)", n)
	}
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
		{"G12", scenarioImportThenMorning},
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
