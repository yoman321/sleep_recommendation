package oura_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"sleepplanner/gateway/internal/providers/oura"
)

// Gate for plans/oura-keep-failed.md. A heart-rate window fails (500 on all
// 3 tries), then a later window is refused for a missing scope (403). The
// type must stay failed, so the run is undone (D5), or, under KeepPartial,
// the type's rows are dropped (D7).

// keepFailedData answers sleep with one document, and heartrate with: one
// sample (window 1), 500 three times (window 2), then 403 (window 3). With
// scopeFirst, heartrate gets 403 at once. It counts heartrate requests
// itself: the n from setData counts sleep too.
type keepFailedData struct {
	scopeFirst bool

	mu sync.Mutex
	hr int
}

func (d *keepFailedData) serve(_ int, w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/v2/usercollection/sleep":
		page(w, "", "kf-sleep-1")
	case "/v2/usercollection/heartrate":
		d.mu.Lock()
		d.hr++
		n := d.hr
		d.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case d.scopeFirst:
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprint(w, `{"detail":"Forbidden"}`)
		case n == 1:
			_, _ = fmt.Fprint(w, `{"data":[{"bpm":61,"source":"rest","timestamp":"2026-11-01T12:00:00+00:00"}],"next_token":null}`)
		case n <= 4:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = fmt.Fprint(w, `{"detail":"boom"}`)
		default:
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprint(w, `{"detail":"Forbidden"}`)
		}
	default:
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"data":[],"next_token":null}`)
	}
}

func (d *keepFailedData) heartrateCalls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.hr
}

// rowCount counts this user's rows in table.
func (e *env) rowCount(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := e.st.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM `+table+` WHERE user_id = $1`, e.userID,
	).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// lastSynced reads the oura row's last_synced_at.
func (e *env) lastSynced(t *testing.T) *time.Time {
	t.Helper()
	var ls *time.Time
	if err := e.st.Pool.QueryRow(context.Background(),
		`SELECT last_synced_at FROM connections WHERE user_id = $1 AND provider = 'oura'`, e.userID,
	).Scan(&ls); err != nil {
		t.Fatalf("read last_synced_at: %v", err)
	}
	return ls
}

func TestOuraSyncKeepsFailedAfterScope(t *testing.T) {
	now := time.Date(2026, 11, 21, 15, 0, 0, 0, time.UTC)
	types := []string{"sleep", "heartrate"}

	t.Run("Sync undoes the run (D5)", func(t *testing.T) {
		e := newEnv(t, now.Add(24*time.Hour))
		d := &keepFailedData{}
		e.fake.setData(d.serve)
		c, _ := e.client(now)

		rep, err := c.Sync(context.Background(), e.userID, "2026-11-01", "2026-11-20", types)
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
		if r := rep["heartrate"]; r.Status != oura.StatusFailed || r.Fetched != 1 || r.Rejected != 0 {
			t.Errorf("heartrate report %+v, want status %q (a window failed before the scope refusal), fetched 1, rejected 0", r, oura.StatusFailed)
		}
		if got := rep["sleep"].Status; got != oura.StatusOK {
			t.Errorf("sleep status %q, want %q", got, oura.StatusOK)
		}
		for name, r := range rep {
			if r.Inserted != 0 || r.Updated != 0 || r.Deleted != 0 || r.RawAppended != 0 {
				t.Errorf("%s report %+v, want inserted, updated, deleted, raw_appended all 0 (the run was undone)", name, r)
			}
		}
		for _, tbl := range []string{"sleep_sessions", "raw_payloads", "time_series"} {
			if n := e.rowCount(t, tbl); n != 0 {
				t.Errorf("rows in %s: %d, want 0 (the run was undone)", tbl, n)
			}
		}
		if _, missing := e.connection(t); !slices.Equal(missing, []string{"heartrate"}) {
			t.Errorf("missing_scopes %v, want [heartrate] (recorded even when the run is undone)", missing)
		}
		if lastSynced := e.lastSynced(t); lastSynced != nil {
			t.Errorf("last_synced_at %v, want null (the run was undone)", lastSynced)
		}
		if n := d.heartrateCalls(); n != 5 {
			t.Errorf("heartrate requests %d, want 5 (window 1, window 2 three times, window 3; window 4 never)", n)
		}
	})

	t.Run("KeepPartial drops the failed type (D7)", func(t *testing.T) {
		e := newEnv(t, now.Add(24*time.Hour))
		d := &keepFailedData{}
		e.fake.setData(d.serve)
		c, _ := e.client(now)

		rep, err := c.SyncWith(context.Background(), e.userID, "2026-11-01", "2026-11-20", types, oura.SyncOptions{KeepPartial: true})
		if err != nil {
			t.Fatalf("SyncWith: %v", err)
		}
		if r := rep["heartrate"]; r.Status != oura.StatusFailed || r.Inserted != 0 {
			t.Errorf("heartrate report %+v, want status %q, inserted 0", r, oura.StatusFailed)
		}
		if r := rep["sleep"]; r.Status != oura.StatusOK || r.Inserted != 1 {
			t.Errorf("sleep report %+v, want status %q, inserted 1", r, oura.StatusOK)
		}
		for tbl, want := range map[string]int{"sleep_sessions": 1, "raw_payloads": 1, "time_series": 0} {
			if n := e.rowCount(t, tbl); n != want {
				t.Errorf("rows in %s: %d, want %d", tbl, n, want)
			}
		}
		if n := d.heartrateCalls(); n != 5 {
			t.Errorf("heartrate requests %d, want 5", n)
		}
	})

	// Guard, not a gate: passes before the fix. A scope refusal with no
	// failed window before it is still skipped_scope, and the run is kept.
	t.Run("plain scope refusal still skips (guard)", func(t *testing.T) {
		e := newEnv(t, now.Add(24*time.Hour))
		d := &keepFailedData{scopeFirst: true}
		e.fake.setData(d.serve)
		c, _ := e.client(now)

		rep, err := c.Sync(context.Background(), e.userID, "2026-11-01", "2026-11-20", types)
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
		if got := rep["heartrate"].Status; got != oura.StatusSkippedScope {
			t.Errorf("heartrate status %q, want %q", got, oura.StatusSkippedScope)
		}
		if got := rep["sleep"].Status; got != oura.StatusOK {
			t.Errorf("sleep status %q, want %q", got, oura.StatusOK)
		}
		if n := e.rowCount(t, "sleep_sessions"); n != 1 {
			t.Errorf("rows in sleep_sessions: %d, want 1 (the run is kept)", n)
		}
		if _, missing := e.connection(t); !slices.Equal(missing, []string{"heartrate"}) {
			t.Errorf("missing_scopes %v, want [heartrate]", missing)
		}
		if e.lastSynced(t) == nil {
			t.Error("last_synced_at is null, want set (the run is kept and sleep is ok)")
		}
		if n := d.heartrateCalls(); n != 1 {
			t.Errorf("heartrate requests %d, want 1", n)
		}
	})
}
