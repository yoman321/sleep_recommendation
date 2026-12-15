package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

// These tests run against a real Postgres. Set TEST_DATABASE_URL to run them
// (make test does this when .env is present). Each run makes its own user and
// deletes it at the end, so they are safe on a dev database.

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateUp(ctx, pool, "../../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.NewServer(store.New(pool)))
	t.Cleanup(srv.Close)
	return srv
}

type client struct {
	t     *testing.T
	base  string
	token string // sent as Authorization: Bearer when set
}

func (c client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var rdr io.Reader
	if body != nil {
		if s, ok := body.(string); ok {
			rdr = strings.NewReader(s)
		} else {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
	}
	req, _ := http.NewRequest(method, c.base+path, rdr)
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (c client) must(want int, method, path string, body any) map[string]any {
	c.t.Helper()
	got, out := c.do(method, path, body)
	if got != want {
		c.t.Fatalf("%s %s: status %d, want %d; body %v", method, path, got, want, out)
	}
	return out
}

func TestCRUD(t *testing.T) {
	srv := newTestServer(t)
	st := seedStore(t)
	prep := int32(45)
	uid, tok := newTokenUser(t, st, store.UserInput{DisplayName: "test", Timezone: "America/Toronto", PrepMinutes: &prep})
	u := "/v1/users/" + uid
	c := client{t: t, base: srv.URL, token: tok}

	c.must(200, "GET", "/healthz", nil)

	if user := c.must(200, "GET", u, nil); user["default_sleep_need_minutes"] != 480.0 || user["prep_minutes"] != 45.0 {
		t.Errorf("default sleep need or prep minutes not applied: %v", user)
	}
	c.must(200, "PUT", u, map[string]any{"timezone": "Europe/Paris", "settings": map[string]any{"work_start": "09:00"}})
	if got := c.must(200, "GET", u, nil)["timezone"]; got != "Europe/Paris" {
		t.Errorf("timezone after PUT = %v", got)
	}

	// Each resource: create, upsert the same natural key, get, list, update, delete.
	cases := []struct {
		path   string
		create map[string]any
		update map[string]any // replaces create on PUT
		check  string         // field to compare after update
		upsert bool           // a second POST of the same body updates instead of inserting
	}{
		{"connections",
			map[string]any{"provider": "oura", "scopes": []string{"daily", "heartrate"}},
			map[string]any{"provider": "oura", "status": "revoked", "scopes": []string{"daily"}}, // "active" only by connecting (fe-ready G7)
			"status", true},
		{"sleep-sessions",
			map[string]any{"source": "oura", "source_id": "s-1", "day": "2026-12-11",
				"start_at": "2026-12-10T23:10:00-05:00", "end_at": "2026-12-11T06:40:00-05:00",
				"tz": "America/Toronto", "sleep_type": "long_sleep", "total_sleep_seconds": 25200},
			map[string]any{"source": "oura", "source_id": "s-1", "day": "2026-12-11",
				"start_at": "2026-12-11T04:10:00Z", "end_at": "2026-12-11T11:40:00Z",
				"tz": "-05:00", "efficiency": 91},
			"efficiency", true},
		{"workouts",
			map[string]any{"source": "whoop", "source_id": "w-1", "sport": "running",
				"start_at": "2026-12-11T22:00:00Z", "end_at": "2026-12-11T23:00:00Z", "tz": "UTC", "strain": 12.4},
			map[string]any{"source": "whoop", "source_id": "w-1", "sport": "cycling",
				"start_at": "2026-12-11T22:00:00Z", "end_at": "2026-12-11T23:00:00Z", "tz": "UTC"},
			"sport", true},
		{"busy-blocks",
			map[string]any{"source": "gcal", "source_id": "b-1",
				"start_at": "2026-12-12T13:30:00Z", "end_at": "2026-12-12T14:00:00Z", "tz": "America/Toronto"},
			map[string]any{"source": "gcal", "source_id": "b-1",
				"start_at": "2026-12-12T12:30:00Z", "end_at": "2026-12-12T14:00:00Z", "tz": "America/Toronto"},
			"start_at", true},
		{"daily-scores",
			map[string]any{"source": "oura", "source_id": "d-1", "day": "2026-12-11", "kind": "sleep",
				"score": 82, "contributors": map[string]any{"deep_sleep": 70}},
			map[string]any{"source": "oura", "source_id": "d-1", "day": "2026-12-11", "kind": "sleep", "score": 85},
			"score", true},
		{"manual-logs",
			map[string]any{"source": "dashboard", "source_id": "m-1", "kind": "caffeine",
				"occurred_at": "2026-12-11T15:00:00-05:00", "tz": "America/Toronto", "value": 80},
			map[string]any{"source": "dashboard", "source_id": "m-1", "kind": "rested_rating",
				"occurred_at": "2026-12-12T07:00:00-05:00", "tz": "America/Toronto", "value": 4},
			"kind", true},
		{"nights",
			map[string]any{"day": "2026-12-11", "label_version": "1.0", "labels": map[string]any{"busy_hours_today": 6.5}},
			map[string]any{"day": "2026-12-11", "label_version": "1.1", "flags": map[string]any{"has_nap": true}},
			"label_version", true},
		{"recommendations",
			map[string]any{"night": "2026-12-12", "engine_version": "rules-1.0", "confidence": "moderate",
				"plan": map[string]any{"bedtime_target": "22:45", "reasons": []any{}}},
			map[string]any{"night": "2026-12-12", "engine_version": "rules-1.0", "confidence": "high",
				"plan": map[string]any{"bedtime_target": "23:00"}, "explanation_source": "template"},
			"confidence", false},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			c := client{t: t, base: srv.URL, token: tok}
			coll := u + "/" + tc.path

			row := c.must(201, "POST", coll, tc.create)
			id := row["id"].(string)
			if tc.upsert {
				again := c.must(200, "POST", coll, tc.create)
				if again["id"] != id {
					t.Fatalf("upsert made a new row: %v vs %v", again["id"], id)
				}
			}
			if _, ok := row["start_at"]; ok && !strings.HasSuffix(row["start_at"].(string), "Z") {
				t.Errorf("start_at not returned in UTC: %v", row["start_at"])
			}

			c.must(200, "GET", coll+"/"+id, nil)
			list := c.must(200, "GET", coll, nil)
			if n := len(list["items"].([]any)); n != 1 {
				t.Errorf("list returned %d items, want 1", n)
			}

			updated := c.must(200, "PUT", coll+"/"+id, tc.update)
			if fmt.Sprint(updated[tc.check]) == fmt.Sprint(row[tc.check]) {
				t.Errorf("PUT did not change %s (still %v)", tc.check, row[tc.check])
			}

			c.must(204, "DELETE", coll+"/"+id, nil)
			c.must(404, "GET", coll+"/"+id, nil)
			c.must(404, "DELETE", coll+"/"+id, nil)
		})
	}

	t.Run("errors", func(t *testing.T) {
		c := client{t: t, base: srv.URL, token: tok}
		c.must(400, "PUT", u, map[string]any{"timezone": "Mars/Base"})
		c.must(400, "PUT", u, `{"display_name": "x", "nope": 1}`)
		c.must(400, "GET", "/v1/users/not-a-uuid", nil)
		c.must(404, "GET", "/v1/users/00000000-0000-0000-0000-000000000000", nil)
		c.must(400, "POST", u+"/busy-blocks", map[string]any{"source": "gcal", "source_id": "x",
			"start_at": "2026-12-12T14:00:00Z", "end_at": "2026-12-12T13:00:00Z", "tz": "UTC"})
		c.must(400, "POST", u+"/manual-logs", map[string]any{"kind": "rested_rating",
			"occurred_at": "2026-12-12T07:00:00Z", "tz": "UTC", "value": 7})
		c.must(404, "POST", "/v1/users/00000000-0000-0000-0000-000000000000/workouts", map[string]any{
			"source": "whoop", "source_id": "x", "sport": "run",
			"start_at": "2026-12-12T13:00:00Z", "end_at": "2026-12-12T14:00:00Z", "tz": "UTC"})
		c.must(400, "GET", u+"/workouts?from=yesterday", nil)
	})

	t.Run("list filter", func(t *testing.T) {
		c := client{t: t, base: srv.URL, token: tok}
		for i, day := range []string{"2026-12-01", "2026-12-02", "2026-12-03"} {
			c.must(201, "POST", u+"/busy-blocks", map[string]any{"source": "gcal", "source_id": fmt.Sprint("f", i),
				"start_at": day + "T14:00:00Z", "end_at": day + "T15:00:00Z", "tz": "UTC"})
		}
		got := c.must(200, "GET", u+"/busy-blocks?from=2026-12-02&to=2026-12-03", nil)["items"].([]any)
		if len(got) != 1 {
			t.Fatalf("filtered list returned %d items, want 1", len(got))
		}
		got = c.must(200, "GET", u+"/busy-blocks?limit=2", nil)["items"].([]any)
		if len(got) != 2 || got[0].(map[string]any)["source_id"] != "f2" {
			t.Fatalf("limit/order wrong: %v", got)
		}
	})

	t.Run("delete user cascades", func(t *testing.T) {
		other, otok := newTokenUser(t, st, store.UserInput{})
		c := client{t: t, base: srv.URL, token: otok}
		ou := "/v1/users/" + other
		c.must(201, "POST", ou+"/workouts", map[string]any{"source": "manual", "source_id": "x", "sport": "lift",
			"start_at": "2026-12-12T13:00:00Z", "end_at": "2026-12-12T14:00:00Z", "tz": "UTC"})
		c.must(204, "DELETE", ou, nil)
		var n int
		if err := st.Pool.QueryRow(context.Background(), `SELECT count(*) FROM workouts WHERE user_id = $1`, other).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("%d workouts survived user delete", n)
		}
		c.must(401, "GET", ou+"/workouts", nil)
	})
}
