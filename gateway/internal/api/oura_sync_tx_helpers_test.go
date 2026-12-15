package api_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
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

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

// Helpers for the phase 2 gates of plans/oura-scheduled-sync.md ("The sync
// writes in one transaction"). hookFake puts a per-request hook in front of
// allFake, so a gate can fail one window, drop a connection, hold a response,
// or spoil a token at a chosen moment. Everything else is allFake as before.

// hookFake logs every data request on arrival, before the hook runs, so a
// request the hook holds is still logged in the order it came.
type hookFake struct {
	*allFake
	hmu  sync.Mutex
	hook func(w http.ResponseWriter, r *http.Request, dataType string) bool
	log  []fullReq
}

func (h *hookFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, "/v2/usercollection/") {
		h.allFake.ServeHTTP(w, r)
		return
	}
	dataType := strings.TrimPrefix(r.URL.Path, "/v2/usercollection/")
	h.hmu.Lock()
	h.log = append(h.log, fullReq{dataType, r.URL.Query()})
	hook := h.hook
	h.hmu.Unlock()
	// The hook runs unlocked: a hook that holds one request must not hold the others.
	if hook != nil && hook(w, r, dataType) {
		return
	}
	h.allFake.ServeHTTP(w, r)
}

// setHook installs fn (nil removes it). fn answers the request itself and
// returns true, or returns false to let allFake serve it. fn does its own locking.
func (h *hookFake) setHook(fn func(w http.ResponseWriter, r *http.Request, dataType string) bool) {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	h.hook = fn
}

func (h *hookFake) arrivals() []fullReq {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	return slices.Clone(h.log)
}

// refreshTokens returns the refresh tokens the fake would still accept.
func (h *hookFake) refreshTokens() []string {
	h.syncFake.mu.Lock()
	defer h.syncFake.mu.Unlock()
	var out []string
	for k, ok := range h.refresh {
		if ok {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// newHookSyncEnv is newAllSyncEnv with hookFake in front of allFake.
func newHookSyncEnv(t *testing.T) (*syncEnv, *hookFake) {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateUp(ctx, pool, "../../../db/migrations"); err != nil {
		t.Fatal(err)
	}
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
	return e, h
}

// syncCtx calls the hand sync route under ctx. It returns an error instead of
// failing the test, so it can run in a goroutine and report a deadline.
func syncCtx(ctx context.Context, env *syncEnv, userID string, q url.Values) (int, []byte, error) {
	u := env.srv.URL + "/v1/users/" + userID + "/connections/oura/sync"
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tokenOf(userID))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}

// setAllDocs serves fx for every type.
func setAllDocs(env *syncEnv, fx map[string][]string) {
	for typ, docs := range fx {
		env.fake.setDocs(typ, docs...)
	}
}

// r0 is the state after a first good sync over allFixtures.
type r0 struct {
	uid        string
	fx         map[string][]string
	counts     map[string]int
	lastSynced time.Time
}

// firstRunR0 makes a user, connects, syncs all 19 types once (200, the first
// run's report and counts), and returns that state.
func firstRunR0(t *testing.T, env *syncEnv) r0 {
	t.Helper()
	uid := env.newUser(t)
	env.connect(t, uid, time.Now().Add(24*time.Hour))
	fx := allFixtures()
	setAllDocs(env, fx)
	status, body := env.sync(t, uid, syncRange())
	if status != http.StatusOK {
		t.Fatalf("first sync: status %d, want 200; body %s", status, body)
	}
	checkReports(t, parseSync(t, body, false), firstReports(fx))
	checkAllCounts(t, env, uid, allFirstCounts)
	_, _, ls := env.connection(t, uid)
	if ls == nil {
		t.Fatalf("last_synced_at is null after the first sync")
	}
	return r0{uid: uid, fx: fx, counts: allCounts(t, env, uid), lastSynced: *ls}
}

// The one changed document per shape that the undo gates serve after R0.
// The heart-rate sample sits in the 3rd 7-day window, after the 2nd one G5a fails.
var (
	changedReadiness = fixtureReadiness("drd-1", "2026-11-11", 85) // was 80
	changedSpO2      = fixtureSpO2("spo2-1", "2026-11-11", 95.5)   // was 96.375
	changedHR        = fixtureHeartRate(155, "sleep", "2026-11-20T12:00:00Z")
	changedHRAt      = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC) // was 152 bpm
)

// changeDocs makes the fake serve one changed document per shape.
func changeDocs(env *syncEnv, fx map[string][]string) {
	env.fake.setDocs("daily_readiness", changedReadiness, fx["daily_readiness"][1])
	env.fake.setDocs("daily_spo2", changedSpO2, fx["daily_spo2"][1])
	env.fake.setDocs("heartrate", hrFixtures[0], hrFixtures[1], changedHR)
}

// checkOldValues wants each changed document's stored values to be R0's.
func checkOldValues(t *testing.T, env *syncEnv, base r0) {
	t.Helper()
	ctx := context.Background()
	var score *float64
	if err := env.st.Pool.QueryRow(ctx, `SELECT score FROM daily_scores
		WHERE user_id = $1 AND source = 'oura' AND source_id = 'drd-1' AND kind = 'readiness'`, base.uid).Scan(&score); err != nil {
		t.Errorf("read daily_scores drd-1: %v", err)
	} else if score == nil || *score != 80 {
		t.Errorf("drd-1 readiness score = %v, want the old 80 (the changed 85 came from an undone run)", fmtPtr(score))
	}
	bodies := providerBodies(t, env, base.uid, "daily_spo2", "spo2-1")
	if len(bodies) != 1 || !sameJSONValue(bodies[0], []byte(base.fx["daily_spo2"][0])) {
		t.Errorf("provider_documents for spo2-1 = %s, want only the old body %s", bodies, base.fx["daily_spo2"][0])
	}
	var bpm float64
	if err := env.st.Pool.QueryRow(ctx, `SELECT value FROM time_series
		WHERE user_id = $1 AND source = 'oura' AND metric = 'heart_rate' AND ts = $2`, base.uid, changedHRAt).Scan(&bpm); err != nil {
		t.Errorf("read heart_rate at %s: %v", changedHRAt, err)
	} else if bpm != 152 {
		t.Errorf("heart_rate at %s = %v, want the old 152 (the changed 155 came from an undone run)", changedHRAt, bpm)
	}
}

func fmtPtr(p *float64) string {
	if p == nil {
		return "null"
	}
	return fmt.Sprint(*p)
}

// checkUndoneReport wants every type of the 19 in the report, each with
// inserted, updated, deleted and raw_appended 0: nothing of the run was kept.
func checkUndoneReport(t *testing.T, rep syncReport) {
	t.Helper()
	if got, want := sortedKeys(rep.types), sortedCopy(allTypes); !slices.Equal(got, want) {
		t.Errorf("report has types %v, want all 19 %v", got, want)
	}
	for _, name := range sortedKeys(rep.types) {
		r := rep.types[name]
		if r.Inserted != 0 || r.Updated != 0 || r.Deleted != 0 || r.RawAppended != 0 {
			t.Errorf("types.%s = %v, want inserted, updated, deleted, raw_appended all 0 (the run was undone)", name, r)
		}
	}
}

// dataRows counts one user's rows in the 5 data tables.
func dataRows(t *testing.T, env *syncEnv, uid string) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, tbl := range []string{"raw_payloads", "sleep_sessions", "workouts", "daily_scores", "time_series"} {
		out[tbl] = env.count(t, `SELECT count(*) FROM `+tbl+` WHERE user_id = $1`, uid)
	}
	return out
}

// checkNoDataRows wants 0 rows for the user in all 5 data tables.
func checkNoDataRows(t *testing.T, env *syncEnv, uid string) {
	t.Helper()
	got := dataRows(t, env, uid)
	for _, tbl := range sortedKeys(got) {
		if got[tbl] != 0 {
			t.Errorf("rows in %s: %d, want 0 (the run was undone)", tbl, got[tbl])
		}
	}
}
