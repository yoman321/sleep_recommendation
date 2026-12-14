package api_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Gates for phase 2 of plans/oura-scheduled-sync.md ("One transaction per
// sync"): G5 to G11, all through the hand route. Invariants 5, 8, 9, 10, 16.

// G5: any failure undoes the whole run. Each subtest starts from R0 (one good
// first sync), serves one changed document per shape, then breaks one thing.
func TestOuraSyncAnyFailureUndoes(t *testing.T) {
	for _, c := range []struct {
		name     string
		failType string
		breakIt  func(t *testing.T, env *syncEnv, h *hookFake)
	}{
		{"500 on every try for the 2nd heartrate window", "heartrate", func(t *testing.T, env *syncEnv, h *hookFake) {
			var mu sync.Mutex
			var starts []string // distinct start_datetime values, in the order asked
			h.setHook(func(w http.ResponseWriter, r *http.Request, dataType string) bool {
				if dataType != "heartrate" {
					return false
				}
				s := r.URL.Query().Get("start_datetime")
				mu.Lock()
				if !slices.Contains(starts, s) {
					starts = append(starts, s)
				}
				second := len(starts) >= 2 && s == starts[1]
				mu.Unlock()
				if second {
					writeJSONBody(w, http.StatusInternalServerError, `{"detail":"Internal Server Error"}`)
					return true
				}
				return false
			})
		}},
		{"dropped connection on workout", "workout", func(t *testing.T, env *syncEnv, h *hookFake) {
			h.setHook(func(w http.ResponseWriter, r *http.Request, dataType string) bool {
				if dataType != "workout" {
					return false
				}
				hj, ok := w.(http.Hijacker)
				if !ok {
					t.Errorf("fake Oura: cannot hijack the connection")
					return false
				}
				conn, _, err := hj.Hijack()
				if err != nil {
					t.Errorf("fake Oura: hijack: %v", err)
					return false
				}
				_ = conn.Close() // no status line, no body
				return true
			})
		}},
		{"500 for ring_battery_level, the last type", "ring_battery_level", func(t *testing.T, env *syncEnv, h *hookFake) {
			env.fake.setRefusal("ring_battery_level", http.StatusInternalServerError, `{"detail":"Internal Server Error"}`)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			env, h := newHookSyncEnv(t)
			base := firstRunR0(t, env)
			changeDocs(env, base.fx)
			c.breakIt(t, env, h)

			status, body := env.sync(t, base.uid, syncRange())
			if status != http.StatusBadGateway {
				t.Fatalf("status %d, want 502; body %s", status, body)
			}
			rep := parseSync(t, body, false)
			// Guard: the break hit the type it meant to, and only it.
			for _, name := range sortedKeys(rep.types) {
				want := "ok"
				if name == c.failType {
					want = "failed"
				}
				if rep.types[name].Status != want {
					t.Errorf("types.%s status %q, want %q", name, rep.types[name].Status, want)
				}
			}
			checkUndoneReport(t, rep)
			checkAllCounts(t, env, base.uid, base.counts)
			checkOldValues(t, env, base)
			if _, _, ls := env.connection(t, base.uid); ls == nil || !ls.Equal(base.lastSynced) {
				t.Errorf("last_synced_at = %v, want R0's %s unchanged (the run was undone)", ls, base.lastSynced)
			}
		})
	}
}

// G6: a refused scope is not a failure. daily_spo2 answers "Missing Scopes":
// 200, and every other type's rows are kept.
func TestOuraSyncRefusedScopeKeeps(t *testing.T) {
	env, _ := newHookSyncEnv(t)
	uid := env.newUser(t)
	env.connect(t, uid, time.Now().Add(24*time.Hour))
	fx := allFixtures()
	setAllDocs(env, fx)
	env.fake.setRefusal("daily_spo2", http.StatusUnauthorized, `{"detail":"Missing Scopes: spo2"}`)

	status, body := env.sync(t, uid, syncRange())
	if status != http.StatusOK {
		t.Fatalf("status %d, want 200 (skipped_scope is not a failure); body %s", status, body)
	}
	checkReports(t, parseSync(t, body, true), overReports(firstReports(fx), map[string]typeReport{"daily_spo2": {Status: "skipped_scope"}}))
	checkAllCounts(t, env, uid, overCounts(allFirstCounts, map[string]int{
		"raw daily_spo2": 0, "raw_payloads": 24, "provider_documents": 24,
	}))
	connStatus, missing, lastSynced := env.connection(t, uid)
	if connStatus != "active" || !slices.Equal(missing, []string{"spo2"}) || lastSynced == nil {
		t.Errorf("connection status %q missing_scopes %v last_synced_at %v, want active, [spo2], set", connStatus, missing, lastSynced)
	}
}

// refuseAfterRefresh makes the fake answer every ring_battery_level request
// with a token 401, so the sync refreshes (a good refresh) and is refused again.
func refuseAfterRefresh(h *hookFake) {
	h.setHook(func(w http.ResponseWriter, r *http.Request, dataType string) bool {
		if dataType != "ring_battery_level" {
			return false
		}
		writeJSONBody(w, http.StatusUnauthorized, `{"detail":"Unauthorized"}`)
		return true
	})
}

// G7: a 409 undoes the run's data, but the token the run got stays.
func TestOuraSync409Undoes(t *testing.T) {
	env, h := newHookSyncEnv(t)
	base := firstRunR0(t, env)
	changeDocs(env, base.fx)
	refuseAfterRefresh(h)
	refreshBefore := h.refreshTokens()
	tokens := env.fake.tokenCount()

	status, body := env.sync(t, base.uid, syncRange())
	checkPermissionError(t, status, body, base.uid, "oura_reconnect_needed", msgReconnectNeeded)
	if n := env.fake.tokenCount() - tokens; n != 1 {
		t.Errorf("token URL hit %d times, want 1 (the good refresh)", n)
	}
	if s, _, ls := env.connection(t, base.uid); s != "revoked" || ls == nil || !ls.Equal(base.lastSynced) {
		t.Errorf("connection status %q last_synced_at %v, want revoked and R0's %s", s, ls, base.lastSynced)
	}
	checkAllCounts(t, env, base.uid, base.counts)
	checkOldValues(t, env, base)

	// The refresh token stored is the one the fake issued in this run.
	var issued []string
	for _, rt := range h.refreshTokens() {
		if !slices.Contains(refreshBefore, rt) {
			issued = append(issued, rt)
		}
	}
	if len(issued) != 1 {
		t.Fatalf("the fake issued %d refresh tokens in the run, want 1", len(issued))
	}
	var sealed []byte
	if err := env.st.Pool.QueryRow(context.Background(), `SELECT refresh_token_enc FROM connections
		WHERE user_id = $1 AND provider = 'oura'`, base.uid).Scan(&sealed); err != nil {
		t.Fatalf("read refresh_token_enc: %v", err)
	}
	plain, err := env.sealer.Open(sealed)
	if err != nil {
		t.Fatalf("open stored refresh token: %v", err)
	}
	if string(plain) != issued[0] {
		t.Errorf("stored refresh token is not the one issued in the run (a used, dead one would lock the person out)")
	}
}

// G8: a 409 on a person's first run leaves 0 rows in all 5 data tables.
func TestOuraSync409FirstRunLeavesNothing(t *testing.T) {
	env, h := newHookSyncEnv(t)
	uid := env.newUser(t)
	env.connect(t, uid, time.Now().Add(24*time.Hour))
	setAllDocs(env, allFixtures())
	refuseAfterRefresh(h)
	tokens := env.fake.tokenCount()

	status, body := env.sync(t, uid, syncRange())
	checkPermissionError(t, status, body, uid, "oura_reconnect_needed", msgReconnectNeeded)
	// Guard: the run fetched the earlier types before the refusal.
	seen := map[string]bool{}
	for _, r := range h.arrivals() {
		seen[r.dataType] = true
	}
	if got := sortedKeys(seen); !slices.Equal(got, sortedCopy(allTypes)) {
		t.Errorf("types fetched %v, want all 19 (the refusal is on the last)", got)
	}
	if n := env.fake.tokenCount() - tokens; n != 1 {
		t.Errorf("token URL hit %d times, want 1 (the good refresh)", n)
	}
	checkNoDataRows(t, env, uid)
}

// G9: no self-wait. daily_spo2 is refused for a missing scope (written to
// the connection row), then the token dies, so the next type refreshes under
// the row lock. The sync must still finish.
func TestOuraSyncNoSelfWait(t *testing.T) {
	env, h := newHookSyncEnv(t)
	uid := env.newUser(t)
	env.connect(t, uid, time.Now().Add(24*time.Hour))
	fx := allFixtures()
	setAllDocs(env, fx)
	h.setHook(func(w http.ResponseWriter, r *http.Request, dataType string) bool {
		if dataType != "daily_spo2" {
			return false
		}
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		env.fake.set(func(f *syncFake) { f.access[tok] = false }) // expired from now on
		writeJSONBody(w, http.StatusUnauthorized, `{"detail":"Missing Scopes: spo2"}`)
		return true
	})
	tokens := env.fake.tokenCount()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	status, body, err := syncCtx(ctx, env, uid, syncRange())
	if err != nil {
		t.Fatalf("sync did not finish within 10 s: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("status %d, want 200; body %s", status, body)
	}
	checkReports(t, parseSync(t, body, true), overReports(firstReports(fx), map[string]typeReport{"daily_spo2": {Status: "skipped_scope"}}))
	if _, missing, _ := env.connection(t, uid); !slices.Contains(missing, "spo2") {
		t.Errorf("missing_scopes %v, want it to contain spo2", missing)
	}
	if n := env.fake.tokenCount() - tokens; n != 1 {
		t.Errorf("token URL hit %d times, want 1 (the refresh after the 401)", n)
	}
}

// G10: a database error undoes the run. A trigger the test adds makes one
// sleep_sessions write fail for this user only.
func TestOuraSyncDBErrorUndoes(t *testing.T) {
	env, _ := newHookSyncEnv(t)
	uid := env.newUser(t)
	env.connect(t, uid, time.Now().Add(24*time.Hour))
	setAllDocs(env, allFixtures())
	ctx := context.Background()

	// uid is a UUID this test made, so it is safe inside the SQL text.
	name := "g10_raise_" + strings.ReplaceAll(uid, "-", "")[:16]
	drop := func() {
		_, _ = env.st.Pool.Exec(ctx, `DROP TRIGGER IF EXISTS `+name+` ON sleep_sessions`)
		_, _ = env.st.Pool.Exec(ctx, `DROP FUNCTION IF EXISTS `+name+`()`)
	}
	t.Cleanup(drop)
	if _, err := env.st.Pool.Exec(ctx, `CREATE FUNCTION `+name+`() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.user_id = '`+uid+`'::uuid AND NEW.source_id = 'sleep-s2' THEN
				RAISE EXCEPTION 'g10 test trigger';
			END IF;
			RETURN NEW;
		END $$`); err != nil {
		t.Fatalf("create trigger function: %v", err)
	}
	if _, err := env.st.Pool.Exec(ctx, `CREATE TRIGGER `+name+` BEFORE INSERT OR UPDATE ON sleep_sessions
		FOR EACH ROW EXECUTE FUNCTION `+name+`()`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	status, body := env.sync(t, uid, syncRange())
	drop()
	if status != http.StatusBadGateway {
		t.Fatalf("status %d, want 502; body %s", status, body)
	}
	if s := parseSync(t, body, false).types["sleep"].Status; s != "failed" {
		t.Errorf("types.sleep status %q, want failed", s)
	}
	checkNoDataRows(t, env, uid)
}

// G11: two syncs for one person never write at the same time. A's first data
// response is held; B starts; 500 ms later A goes on. A asks from 2026-11-01
// and B from 2026-11-02, so the fake's log tells them apart.
func TestOuraSyncSamePersonLock(t *testing.T) {
	env, h := newHookSyncEnv(t)
	uid := env.newUser(t)
	env.connect(t, uid, time.Now().Add(24*time.Hour))
	setAllDocs(env, shape1Fixtures())
	qA, qB := syncQuery(shape1Types...), syncQuery(shape1Types...)
	qB.Set("from", "2026-11-02")

	held, release := make(chan struct{}), make(chan struct{})
	var holdOnce, releaseOnce sync.Once
	letGo := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(letGo)
	h.setHook(func(w http.ResponseWriter, r *http.Request, dataType string) bool {
		if r.URL.Query().Get("start_date") == "2026-11-01" {
			holdOnce.Do(func() { close(held); <-release })
		}
		return false
	})

	type result struct {
		status int
		body   []byte
		err    error
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	var resA, resB result
	wg.Add(1)
	go func() {
		defer wg.Done()
		resA.status, resA.body, resA.err = syncCtx(ctx, env, uid, qA)
	}()
	select {
	case <-held:
	case <-time.After(10 * time.Second):
		letGo()
		wg.Wait()
		t.Fatalf("sync A sent no data request within 10 s")
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		resB.status, resB.body, resB.err = syncCtx(ctx, env, uid, qB)
	}()
	time.Sleep(500 * time.Millisecond)
	letGo()
	wg.Wait()

	for _, c := range []struct {
		name string
		res  result
	}{{"A", resA}, {"B", resB}} {
		if c.res.err != nil {
			t.Fatalf("sync %s: %v", c.name, c.res.err)
		}
		if c.res.status != http.StatusOK {
			t.Errorf("sync %s: status %d, want 200; body %s", c.name, c.res.status, c.res.body)
		}
	}

	lastA, firstB, nA, nB := -1, -1, 0, 0
	var order []string
	for i, r := range h.arrivals() {
		switch r.query.Get("start_date") {
		case "2026-11-01":
			lastA, nA = i, nA+1
			order = append(order, "A:"+r.dataType)
		case "2026-11-02":
			if firstB < 0 {
				firstB = i
			}
			nB++
			order = append(order, "B:"+r.dataType)
		default:
			t.Errorf("data request %d for %s has start_date %q, from neither sync", i, r.dataType, r.query.Get("start_date"))
		}
	}
	if nA == 0 || nB == 0 {
		t.Fatalf("data requests: %d from A, %d from B, want both > 0", nA, nB)
	}
	if firstB < lastA {
		t.Errorf("B's first data request (#%d) came before A's last (#%d): the two syncs ran at the same time; order %v", firstB, lastA, order)
	}

	want := map[string]int{"sleep_sessions": 3, "workouts": 2, "daily_scores": 6, "raw_payloads": 12, "time_series": 0}
	got := dataRows(t, env, uid)
	for _, k := range sortedKeys(want) {
		if got[k] != want[k] {
			t.Errorf("rows in %s: %d, want %d (as after one run)", k, got[k], want[k])
		}
	}
}
