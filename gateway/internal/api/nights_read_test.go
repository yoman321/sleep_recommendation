package api_test

// Gates G2 to G4 (plans/oura-nights.md, "Go read routes"): night detail,
// time series and provider documents. Read only; rows are seeded through the
// CRUD routes or the store.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

// seedStore opens a second pool on the test database, for rows no route writes.
func seedStore(t *testing.T) *store.Store {
	t.Helper()
	pool, err := db.Open(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return store.New(pool)
}

// newReadUser makes a user with a token, and a client that sends it: a token
// reaches only its own user, so each user gets its own client.
func newReadUser(t *testing.T, st *store.Store, base string) (string, client) {
	t.Helper()
	uid, tok := newTokenUser(t, st, store.UserInput{DisplayName: "read", Timezone: "America/Toronto"})
	return uid, client{t: t, base: base, token: tok}
}

func errMsg(out map[string]any) (code, msg, field string) {
	e, _ := out["error"].(map[string]any)
	code, _ = e["code"].(string)
	msg, _ = e["message"].(string)
	field, _ = e["field"].(string)
	return
}

func wantError(t *testing.T, c client, status int, path, wantCode, wantField, wantMsg string) {
	t.Helper()
	got, out := c.do("GET", path, nil)
	code, msg, field := errMsg(out)
	if got != status || code != wantCode || field != wantField || (wantMsg != "" && msg != wantMsg) {
		t.Errorf("GET %s: %d %q %q %q, want %d %q %q %q", path, got, code, field, msg, status, wantCode, wantField, wantMsg)
	}
}

func ids(t *testing.T, v any) []string {
	t.Helper()
	list, ok := v.([]any)
	if !ok {
		t.Fatalf("want a list, got %#v", v)
	}
	out := []string{}
	for _, x := range list {
		out = append(out, x.(map[string]any)["id"].(string))
	}
	return out
}

func sameList(a, b []string) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}

// G2 --------------------------------------------------------------------------

func TestNightDetail(t *testing.T) {
	srv := newTestServer(t)
	seed := seedStore(t)
	a, c := newReadUser(t, seed, srv.URL)
	b, cb := newReadUser(t, seed, srv.URL)
	ua, ub := "/v1/users/"+a, "/v1/users/"+b

	session := func(u, sid, typ, start string, secs int) string {
		st, _ := time.Parse(time.RFC3339, start)
		c := c
		if u == ub {
			c = cb
		}
		return c.must(201, "POST", u+"/sleep-sessions", map[string]any{
			"source": "oura", "source_id": sid, "day": "2026-12-11", "tz": "-05:00", "sleep_type": typ,
			"start_at": st.Format(time.RFC3339), "end_at": st.Add(time.Duration(secs) * time.Second).Format(time.RFC3339),
			"total_sleep_seconds": secs,
		})["id"].(string)
	}
	mainID := session(ua, "main", "long_sleep", "2026-12-11T04:00:00Z", 27000)
	nap1 := session(ua, "nap1", "sleep", "2026-12-10T18:00:00Z", 1800)
	nap2 := session(ua, "nap2", "late_nap", "2026-12-10T21:00:00Z", 2400)
	frag := session(ua, "frag", "sleep", "2026-12-11T12:00:00Z", 300)
	otherUsers := session(ub, "b-nap", "sleep", "2026-12-10T19:00:00Z", 1800)

	score := func(sid, day, kind string, v int) string {
		return c.must(201, "POST", ua+"/daily-scores", map[string]any{
			"source": "oura", "source_id": sid, "day": day, "kind": kind, "score": v,
		})["id"].(string)
	}
	sleepScore := score("ds", "2026-12-11", "sleep", 81)
	readiness := score("dr", "2026-12-11", "readiness", 77)
	activity := score("da", "2026-12-10", "activity", 64)

	refs := map[string]any{
		"nap_sleep_ids":                     []string{nap2, otherUsers, nap1},
		"fragment_sleep_ids":                []string{frag},
		"oura_sleep_score_id":               sleepScore,
		"oura_readiness_score_id":           readiness,
		"oura_activity_score_day_before_id": activity,
	}
	night := func(r map[string]any) {
		c.must(200, "POST", ua+"/nights", map[string]any{
			"day": "2026-12-11", "main_sleep_id": mainID, "label_version": "v1",
			"labels": map[string]any{"nap_count": 2, "refs": r}, "flags": map[string]any{},
		})
	}
	c.must(201, "POST", ua+"/nights", map[string]any{
		"day": "2026-12-11", "main_sleep_id": mainID, "label_version": "v1",
		"labels": map[string]any{"nap_count": 2, "refs": refs}, "flags": map[string]any{},
	})

	path := ua + "/nights/2026-12-11/detail"
	out := c.must(200, "GET", path, nil)
	if got := out["night"].(map[string]any)["day"]; got != "2026-12-11" {
		t.Errorf("night.day = %v", got)
	}
	if got := out["main_sleep"].(map[string]any)["id"]; got != mainID {
		t.Errorf("main_sleep.id = %v, want %s", got, mainID)
	}
	if got := ids(t, out["naps"]); !sameList(got, []string{nap2, nap1}) {
		t.Errorf("naps = %v, want [%s %s] (refs order, other user's row left out)", got, nap2, nap1)
	}
	if got := ids(t, out["fragments"]); !sameList(got, []string{frag}) {
		t.Errorf("fragments = %v", got)
	}
	scores := out["scores"].(map[string]any)
	for k, want := range map[string]string{
		"oura_sleep_score": sleepScore, "oura_readiness_score": readiness, "oura_activity_score_day_before": activity,
	} {
		s, _ := scores[k].(map[string]any)
		if s == nil || s["id"] != want {
			t.Errorf("scores.%s = %v, want id %s", k, scores[k], want)
		}
	}

	// A deleted nap is left out.
	c.must(204, "DELETE", ua+"/sleep-sessions/"+nap1, nil)
	if got := ids(t, c.must(200, "GET", path, nil)["naps"]); !sameList(got, []string{nap2}) {
		t.Errorf("naps after delete = %v, want [%s]", got, nap2)
	}

	// No sleep score id in refs: null.
	delete(refs, "oura_sleep_score_id")
	night(refs)
	scores = c.must(200, "GET", path, nil)["scores"].(map[string]any)
	if v, ok := scores["oura_sleep_score"]; !ok || v != nil {
		t.Errorf("scores.oura_sleep_score = %v (present %v), want null", v, ok)
	}
	if s, _ := scores["oura_readiness_score"].(map[string]any); s == nil {
		t.Errorf("scores.oura_readiness_score lost: %v", scores)
	}

	wantError(t, c, 404, ua+"/nights/2026-12-12/detail", "not_found", "", "no such record")
	wantError(t, c, 400, ua+"/nights/2026-13-01/detail", "invalid", "day", "")
	wantError(t, c, 404, ub+"/nights/2026-12-11/detail", "not_found", "", "no such record")

	// A hand-written night with ids that are not UUIDs, and one with no refs.
	c.must(201, "POST", ua+"/nights", map[string]any{
		"day": "2026-12-09", "label_version": "v1",
		"labels": map[string]any{"refs": map[string]any{"nap_sleep_ids": []string{"x"}, "oura_sleep_score_id": "y"}},
		"flags":  map[string]any{},
	})
	out = c.must(200, "GET", ua+"/nights/2026-12-09/detail", nil)
	if got := ids(t, out["naps"]); len(got) != 0 {
		t.Errorf("hand night naps = %v, want []", got)
	}
	if out["main_sleep"] != nil || out["scores"].(map[string]any)["oura_sleep_score"] != nil {
		t.Errorf("hand night: main_sleep %v, sleep score %v, want null", out["main_sleep"], out["scores"])
	}
	c.must(201, "POST", ua+"/nights", map[string]any{
		"day": "2026-12-08", "label_version": "v1", "labels": map[string]any{}, "flags": map[string]any{},
	})
	out = c.must(200, "GET", ua+"/nights/2026-12-08/detail", nil)
	if len(ids(t, out["naps"])) != 0 || len(ids(t, out["fragments"])) != 0 {
		t.Errorf("night with no refs: %v", out)
	}
}

// G3 --------------------------------------------------------------------------

func TestTimeSeriesRead(t *testing.T) {
	srv := newTestServer(t)
	st := seedStore(t)
	a, c := newReadUser(t, st, srv.URL)
	b, cb := newReadUser(t, st, srv.URL)
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	hr := func(ts time.Time, v float64, ctx string) store.Sample {
		return store.Sample{Source: "oura", Metric: "heart_rate", TS: ts, Value: v,
			Attrs: json.RawMessage(fmt.Sprintf(`{"context":%q}`, ctx))}
	}
	ctx := context.Background()
	if _, _, err := st.TimeSeries.Upsert(ctx, a, []store.Sample{
		hr(to.Add(-time.Second), 61.5, "rest"), hr(from, 55, "rest"), hr(from.Add(time.Second), 72, "awake"), hr(to, 99, "rest"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.TimeSeries.Upsert(ctx, b, []store.Sample{hr(from.Add(2*time.Second), 120, "rest")}); err != nil {
		t.Fatal(err)
	}

	f := func(t time.Time) string { return t.Format(time.RFC3339) }
	base := "/v1/users/" + a + "/time-series"
	q := fmt.Sprintf("%s?metric=heart_rate&from=%s&to=%s", base, f(from), f(to))
	items := c.must(200, "GET", q, nil)["items"].([]any)
	want := []struct {
		ts string
		v  float64
	}{{"2026-12-01T00:00:00Z", 55}, {"2026-12-01T00:00:01Z", 72}, {"2026-12-01T23:59:59Z", 61.5}}
	if len(items) != len(want) {
		t.Fatalf("items = %v, want %d", items, len(want))
	}
	for i, w := range want {
		it := items[i].(map[string]any)
		if it["ts"] != w.ts || it["value"] != w.v || it["source"] != "oura" || it["metric"] != "heart_rate" {
			t.Errorf("item %d = %v, want ts %s value %v", i, it, w.ts, w.v)
		}
	}
	rest := c.must(200, "GET", q+"&context=rest", nil)["items"].([]any)
	if len(rest) != 2 || rest[0].(map[string]any)["ts"] != "2026-12-01T00:00:00Z" {
		t.Errorf("context=rest items = %v, want 2", rest)
	}
	if n := len(c.must(200, "GET", q+"&source=whoop", nil)["items"].([]any)); n != 0 {
		t.Errorf("source=whoop items = %d, want 0", n)
	}
	bItems := cb.must(200, "GET", fmt.Sprintf("/v1/users/%s/time-series?metric=heart_rate&from=%s&to=%s", b, f(from), f(to)), nil)["items"].([]any)
	if len(bItems) != 1 || bItems[0].(map[string]any)["value"] != 120.0 {
		t.Errorf("user B items = %v, want only B's sample", bItems)
	}

	c.must(200, "GET", fmt.Sprintf("%s?metric=heart_rate&from=%s&to=%s", base, f(from), f(from.Add(7*24*time.Hour))), nil)
	wantError(t, c, 400, fmt.Sprintf("%s?metric=heart_rate&from=%s&to=%s", base, f(from), f(from.Add(7*24*time.Hour+time.Second))), "invalid", "to", "")
	wantError(t, c, 400, fmt.Sprintf("%s?metric=heart_rate&from=%s&to=%s", base, f(from), f(from)), "invalid", "to", "")
	wantError(t, c, 400, fmt.Sprintf("%s?from=%s&to=%s", base, f(from), f(to)), "invalid", "metric", "")
	wantError(t, c, 400, fmt.Sprintf("%s?metric=steps&from=%s&to=%s", base, f(from), f(to)), "invalid", "metric", "")
	wantError(t, c, 400, fmt.Sprintf("%s?metric=heart_rate&to=%s", base, f(to)), "invalid", "from", "")
	wantError(t, c, 400, fmt.Sprintf("%s?metric=heart_rate&from=%s", base, f(from)), "invalid", "to", "")
	wantError(t, c, 400, fmt.Sprintf("%s?metric=ring_battery&from=%s&to=%s&context=rest", base, f(from), f(to)), "invalid", "context", "")
	wantError(t, c, 400, q+"&source=fitbit", "invalid", "source", "")
}

// G4 --------------------------------------------------------------------------

func TestProviderDocumentsRead(t *testing.T) {
	srv := newTestServer(t)
	st := seedStore(t)
	a, c := newReadUser(t, st, srv.URL)
	b, cb := newReadUser(t, st, srv.URL)
	ctx := context.Background()
	doc := func(uid, typ, id, body string) {
		t.Helper()
		ext := id
		if _, err := st.RawPayloads.Append(ctx, uid, store.RawPayloadInput{
			Provider: "oura", ResourceType: typ, ExternalID: &ext, Body: json.RawMessage(body),
		}); err != nil {
			t.Fatal(err)
		}
	}
	doc(a, "daily_spo2", "s1", `{"id":"s1","day":"2026-12-02","v":1}`)
	doc(a, "daily_spo2", "s1", `{"id":"s1","day":"2026-12-02","v":2}`)
	doc(a, "daily_spo2", "s2", `{"id":"s2","day":"2026-12-03","v":7}`)
	doc(a, "daily_stress", "t1", `{"id":"t1","day":"2026-12-03"}`)
	doc(a, "personal_info", "p1", `{"id":"p1","age":40}`)
	doc(b, "daily_spo2", "sb", `{"id":"sb","day":"2026-12-02","v":9}`)

	base := "/v1/users/" + a + "/provider-documents"
	items := c.must(200, "GET", base+"?type=daily_spo2", nil)["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("daily_spo2 items = %v, want 2", items)
	}
	first, second := items[0].(map[string]any), items[1].(map[string]any)
	if first["external_id"] != "s2" || first["day"] != "2026-12-03" || first["resource_type"] != "daily_spo2" {
		t.Errorf("first item = %v, want s2 on 2026-12-03 (newest day first)", first)
	}
	if second["external_id"] != "s1" || second["body"].(map[string]any)["v"] != 2.0 {
		t.Errorf("second item = %v, want s1 at its newest version (v 2)", second)
	}
	if _, ok := first["fetched_at"].(string); !ok {
		t.Errorf("fetched_at missing: %v", first)
	}

	one := func(q, wantID string) {
		t.Helper()
		got := c.must(200, "GET", base+q, nil)["items"].([]any)
		if len(got) != 1 || got[0].(map[string]any)["external_id"] != wantID {
			t.Errorf("%s: items = %v, want only %s", q, got, wantID)
		}
	}
	one("?type=daily_spo2&from=2026-12-03", "s2")
	one("?type=daily_spo2&to=2026-12-03", "s1")
	one("?type=daily_spo2&limit=1", "s2")
	one("?type=personal_info", "p1")
	if got := c.must(200, "GET", base+"?type=personal_info", nil)["items"].([]any)[0].(map[string]any); got["day"] != nil {
		t.Errorf("personal_info day = %v, want null", got["day"])
	}
	if n := len(c.must(200, "GET", base+"?type=personal_info&from=2026-01-01", nil)["items"].([]any)); n != 0 {
		t.Errorf("personal_info with a range: %d items, want 0", n)
	}
	one("?type=daily_stress", "t1")

	bItems := cb.must(200, "GET", "/v1/users/"+b+"/provider-documents?type=daily_spo2", nil)["items"].([]any)
	if len(bItems) != 1 || bItems[0].(map[string]any)["external_id"] != "sb" {
		t.Errorf("user B items = %v, want only sb", bItems)
	}

	wantError(t, c, 400, base, "invalid", "type", "")
	wantError(t, c, 400, base+"?type=heartrate", "invalid", "type", "")
	wantError(t, c, 400, base+"?type=ring_battery_level", "invalid", "type", "")
	wantError(t, c, 400, base+"?type=daily_spo2&limit=0", "invalid", "", "")
}
