package api_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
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

// Helpers for the phase 5 gates (plans/oura-ingest.md, "Everything else"):
// all 19 types. allFake wraps the phase 4 syncFake. It records every data
// request's whole query, and itself serves the two kinds of endpoint the
// phase 4 fake can't:
//   - personal_info: one document, not a list (plan: "none, one document");
//   - heartrate and ring_battery_level: samples asked for by start_datetime
//     and end_datetime, each served only if its timestamp is in the window.
//
// Every other type goes to the syncFake as before. Type paths are the plan's
// type names, as in Oura's spec.

// The 19 types, copied from the plan's "Data types", not read from types.go.
var (
	shape2Types = []string{"daily_spo2", "daily_stress", "daily_resilience", "daily_cardiovascular_age", "vO2_max",
		"session", "tag", "enhanced_tag", "rest_mode_period", "sleep_time", "ring_configuration", "personal_info"}
	sampleTypes   = []string{"heartrate", "ring_battery_level"}
	noQueryTypes  = []string{"ring_configuration", "personal_info"}
	documentTypes = slices.Concat(shape1Types, shape2Types)
	allTypes      = slices.Concat(documentTypes, sampleTypes)
)

// fullReq is one data request as allFake saw it.
type fullReq struct {
	dataType string
	query    url.Values
}

type allFake struct {
	*syncFake
	mu   sync.Mutex
	reqs []fullReq
}

func (a *allFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, "/v2/usercollection/") {
		a.syncFake.ServeHTTP(w, r)
		return
	}
	dataType := strings.TrimPrefix(r.URL.Path, "/v2/usercollection/")
	a.mu.Lock()
	a.reqs = append(a.reqs, fullReq{dataType, r.URL.Query()})
	a.mu.Unlock()
	switch {
	case dataType == "personal_info":
		a.serveOne(w, r, dataType)
	case slices.Contains(sampleTypes, dataType):
		a.serveSamples(w, r, dataType)
	default:
		a.syncFake.ServeHTTP(w, r)
	}
}

// gate checks the token and refusals as the phase 4 fake does, and returns
// the type's documents. ok is false when it has already answered.
func (a *allFake) gate(w http.ResponseWriter, r *http.Request, dataType string) (docs []string, ok bool) {
	f := a.syncFake
	if r.Header.Get("User-Agent") == "" {
		f.t.Errorf("fake Oura: %s request with no User-Agent", dataType)
	}
	f.mu.Lock()
	tokenOK := f.access[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	ref, refused := f.refuse[dataType]
	docs, known := f.docs[dataType]
	docs = slices.Clone(docs)
	f.mu.Unlock()
	switch {
	case !tokenOK:
		writeJSONBody(w, http.StatusUnauthorized, `{"detail":"Unauthorized"}`)
		return nil, false
	case refused:
		writeJSONBody(w, ref.status, ref.body)
		return nil, false
	case !known:
		f.t.Errorf("fake Oura: sync fetched type %q, which the test did not ask for", dataType)
		writeJSONBody(w, http.StatusNotFound, `{"detail":"Not Found"}`)
		return nil, false
	}
	return docs, true
}

// serveOne answers with the type's one document itself, as Oura's
// personal_info does.
func (a *allFake) serveOne(w http.ResponseWriter, r *http.Request, dataType string) {
	docs, ok := a.gate(w, r, dataType)
	if !ok {
		return
	}
	if len(docs) != 1 {
		a.t.Errorf("fake Oura: %s needs exactly 1 document, the test set %d", dataType, len(docs))
		writeJSONBody(w, http.StatusInternalServerError, `{"detail":"fixture"}`)
		return
	}
	writeJSONBody(w, http.StatusOK, docs[0])
}

// serveSamples answers a sample type: start_datetime and end_datetime are
// required, and only samples with start <= timestamp <= end are served,
// paged by pageSize like the phase 4 fake.
func (a *allFake) serveSamples(w http.ResponseWriter, r *http.Request, dataType string) {
	q := r.URL.Query()
	start, errS := time.Parse(time.RFC3339, q.Get("start_datetime"))
	end, errE := time.Parse(time.RFC3339, q.Get("end_datetime"))
	if errS != nil || errE != nil {
		a.t.Errorf("fake Oura: %s asked with start_datetime %q end_datetime %q, want two RFC 3339 times",
			dataType, q.Get("start_datetime"), q.Get("end_datetime"))
		writeJSONBody(w, http.StatusBadRequest, `{"detail":"start_datetime and end_datetime are required"}`)
		return
	}
	docs, ok := a.gate(w, r, dataType)
	if !ok {
		return
	}
	var in []string
	for _, d := range docs {
		var s struct {
			Timestamp time.Time `json:"timestamp"`
		}
		if err := json.Unmarshal([]byte(d), &s); err != nil {
			a.t.Errorf("fixture sample has no timestamp: %s", d)
			continue
		}
		if !s.Timestamp.Before(start) && !s.Timestamp.After(end) {
			in = append(in, d)
		}
	}
	off := 0
	if nt := q.Get("next_token"); nt != "" {
		n, err := strconv.Atoi(nt)
		if err != nil || n <= 0 || n >= len(in) {
			a.t.Errorf("fake Oura: %s: bad next_token %q", dataType, nt)
			writeJSONBody(w, http.StatusBadRequest, `{"detail":"bad next_token"}`)
			return
		}
		off = n
	}
	stop := min(off+pageSize, len(in))
	next := "null"
	if stop < len(in) {
		next = strconv.Quote(strconv.Itoa(stop))
	}
	writeJSONBody(w, http.StatusOK, `{"data":[`+strings.Join(in[off:stop], ",")+`],"next_token":`+next+`}`)
}

func (a *allFake) requests() []fullReq {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.reqs)
}

// tokens returns every access and refresh token the fake knows: those the
// test registered and every one it handed out.
func (a *allFake) tokens() []string {
	a.syncFake.mu.Lock()
	defer a.syncFake.mu.Unlock()
	var out []string
	for k := range a.access {
		out = append(out, k)
	}
	for k := range a.refresh {
		out = append(out, k)
	}
	return out
}

// newAllSyncEnv is newSyncEnv with allFake in front of the syncFake.
func newAllSyncEnv(t *testing.T) (*syncEnv, *allFake) {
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
	a := &allFake{syncFake: f}
	f.srv = httptest.NewServer(a)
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
	return e, a
}

// syncRange is the fixed range every phase 5 gate sync uses (from/to only:
// with no types= the sync covers every type).
func syncRange() url.Values {
	return url.Values{"from": {"2026-11-01"}, "to": {"2026-12-01"}}
}

// --- shape 2 and sample fixtures, with the spec's field names --------------------

// fixtureTagText is free text a person typed into a tag. It is in no log line.
var fixtureTagText = "fixture-tag-text-" + uuid.NewString()

func fixtureSpO2(id, day string, avg float64) string {
	return fmt.Sprintf(`{"id":%q,"day":%q,"spo2_percentage":{"average":%g},"breathing_disturbance_index":3}`, id, day, avg)
}

func fixtureHeartRate(bpm int, source, ts string) string {
	return fmt.Sprintf(`{"bpm":%d,"source":%q,"timestamp":%q}`, bpm, source, ts)
}

func fixtureBattery(level int, charging, inCharger bool, ts string) string {
	return fmt.Sprintf(`{"level":%d,"charging":%t,"in_charger":%t,"timestamp":%q}`, level, charging, inCharger, ts)
}

// Sample timestamps sit at midday, away from any 7-day window edge counted
// from 2026-11-01 or back from 2026-12-01/02, so each is served exactly once.
var (
	hrFixtures = []string{
		fixtureHeartRate(143, "awake", "2026-11-12T13:05:00+01:00"),
		fixtureHeartRate(147, "workout", "2026-11-12T13:10:00+01:00"),
		fixtureHeartRate(152, "sleep", "2026-11-20T12:00:00Z"),
	}
	batteryFixtures = []string{
		fixtureBattery(87, true, true, "2026-11-13T12:00:00+00:00"),
		fixtureBattery(64, false, false, "2026-11-26T12:00:00+00:00"),
	}
)

// allFixtures is the first-run data set for all 19 types: the phase 4 shape 1
// set (workout-bad is rejected), 14 shape 2 documents, 3 heart-rate samples
// and 2 ring battery samples.
func allFixtures() map[string][]string {
	fx := shape1Fixtures()
	fx["daily_spo2"] = []string{fixtureSpO2("spo2-1", "2026-11-11", 96.375), fixtureSpO2("spo2-2", "2026-11-12", 97.125)}
	fx["daily_stress"] = []string{`{"id":"str-1","day":"2026-11-11","stress_high":5400,"recovery_high":3600,"day_summary":"normal"}`}
	fx["daily_resilience"] = []string{`{"id":"res-1","day":"2026-11-11","contributors":{"sleep_recovery":72.5,"daytime_recovery":55.0,"stress":61.25},"level":"solid"}`}
	fx["daily_cardiovascular_age"] = []string{`{"id":"cva-1","day":"2026-11-11","vascular_age":34,"pulse_wave_velocity":6.8125}`}
	fx["vO2_max"] = []string{`{"id":"vo2-1","day":"2026-11-11","timestamp":"2026-11-11T08:00:00+01:00","vo2_max":44.5}`}
	fx["session"] = []string{`{"id":"ses-1","day":"2026-11-12","start_datetime":"2026-11-12T07:00:00+01:00",` +
		`"end_datetime":"2026-11-12T07:10:00+01:00","type":"breathing","heart_rate":null,"heart_rate_variability":null,"mood":"good","motion_count":null}`}
	fx["tag"] = []string{`{"id":"tag-1","day":"2026-11-12","text":"` + fixtureTagText + `","timestamp":"2026-11-12T21:00:00+01:00","tags":["tag_generic_coffee"]}`}
	fx["enhanced_tag"] = []string{`{"id":"etag-1","tag_type_code":"tag_generic_alcohol","start_time":"2026-11-12T20:00:00+01:00",` +
		`"end_time":null,"start_day":"2026-11-12","end_day":null,"comment":null}`}
	fx["rest_mode_period"] = []string{`{"id":"rmp-1","start_day":"2026-11-14","start_time":"2026-11-14T09:00:00+01:00",` +
		`"end_day":"2026-11-16","end_time":"2026-11-16T09:00:00+01:00","episodes":[]}`}
	fx["sleep_time"] = []string{`{"id":"slt-1","day":"2026-11-12","optimal_bedtime":{"day_tz":3600,"end_offset":-1800,"start_offset":-3600},` +
		`"recommendation":"follow_optimal_bedtime","status":"optimal_found"}`}
	fx["ring_configuration"] = []string{
		`{"id":"ring-1","color":"stealth_black","design":"heritage","firmware_version":"2.9.24","hardware_type":"gen3","set_up_at":"2025-03-01T10:00:00+00:00","size":9}`,
		`{"id":"ring-2","color":"silver","design":"horizon","firmware_version":"2.9.24","hardware_type":"gen3","set_up_at":"2026-06-01T10:00:00+00:00","size":9}`,
	}
	fx["personal_info"] = []string{`{"id":"pi-1","age":34,"weight":71.5,"height":1.78,"biological_sex":"female"}`}
	fx["heartrate"] = slices.Clone(hrFixtures)
	fx["ring_battery_level"] = slices.Clone(batteryFixtures)
	return fx
}

// firstReports is the report of the first run over allFixtures. Shape 2 has
// no typed row, so it only fetches and appends raw. Samples have no raw row:
// inserted and updated count time_series rows.
func firstReports(fx map[string][]string) map[string]typeReport {
	want := map[string]typeReport{
		"sleep":           {Status: "ok", Fetched: 3, Inserted: 3, RawAppended: 3},
		"workout":         {Status: "ok", Fetched: 3, Inserted: 2, RawAppended: 3, Rejected: 1},
		"daily_sleep":     {Status: "ok", Fetched: 2, Inserted: 2, RawAppended: 2},
		"daily_readiness": {Status: "ok", Fetched: 2, Inserted: 2, RawAppended: 2},
		"daily_activity":  {Status: "ok", Fetched: 2, Inserted: 2, RawAppended: 2},
	}
	for _, typ := range shape2Types {
		want[typ] = typeReport{Status: "ok", Fetched: len(fx[typ]), RawAppended: len(fx[typ])}
	}
	for _, typ := range sampleTypes {
		want[typ] = typeReport{Status: "ok", Fetched: len(fx[typ]), Inserted: len(fx[typ])}
	}
	return want
}

// unchangedReports is the report of a run where nothing at Oura changed.
func unchangedReports(fx map[string][]string) map[string]typeReport {
	want := map[string]typeReport{}
	for _, typ := range allTypes {
		want[typ] = typeReport{Status: "ok", Fetched: len(fx[typ])}
	}
	want["workout"] = typeReport{Status: "ok", Fetched: 3, Rejected: 1}
	return want
}

// checkWindows checks how one sample type was asked for: by start_datetime
// and end_datetime only, in windows of at most 7 days that leave no gap and
// cover from..to, wantN windows in all.
func checkWindows(t *testing.T, reqs []fullReq, dataType string, from, to time.Time, wantN int) {
	t.Helper()
	type window struct{ start, end time.Time }
	var ws []window
	for _, r := range reqs {
		if r.dataType != dataType || r.query.Get("next_token") != "" {
			continue
		}
		if r.query.Has("start_date") || r.query.Has("end_date") {
			t.Errorf("%s asked with start_date/end_date %v, want start_datetime/end_datetime only", dataType, r.query)
		}
		s, err1 := time.Parse(time.RFC3339, r.query.Get("start_datetime"))
		e, err2 := time.Parse(time.RFC3339, r.query.Get("end_datetime"))
		if err1 != nil || err2 != nil {
			t.Errorf("%s window %v: start_datetime/end_datetime are not RFC 3339", dataType, r.query)
			continue
		}
		if !e.After(s) || e.Sub(s) > 7*24*time.Hour {
			t.Errorf("%s window %s .. %s: length %s, want > 0 and at most 7 days", dataType, s, e, e.Sub(s))
		}
		ws = append(ws, window{s, e})
	}
	if len(ws) != wantN {
		t.Errorf("%s fetched in %d windows, want %d", dataType, len(ws), wantN)
	}
	if len(ws) == 0 {
		return
	}
	slices.SortFunc(ws, func(a, b window) int { return a.start.Compare(b.start) })
	if ws[0].start.After(from) {
		t.Errorf("%s first window starts %s, after the range start %s", dataType, ws[0].start, from)
	}
	for i := 1; i < len(ws); i++ {
		if ws[i].start.After(ws[i-1].end) {
			t.Errorf("%s windows leave a gap: %s .. %s", dataType, ws[i-1].end, ws[i].start)
		}
	}
	if last := ws[len(ws)-1].end; last.Before(to) {
		t.Errorf("%s last window ends %s, before the range end %s", dataType, last, to)
	}
}
