package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"sleepplanner/gateway/internal/store"
)

// G14 (plans/oura-ingest.md): adding action_url to the error shape changes no
// other error. The wanted bodies below are the exact bytes the gateway sent
// before phase 2, captured from the code at that point.
//
// This gate passed before phase 2 was built: it is a regression guard, not a
// failing gate.
func TestOtherErrorsUnchanged(t *testing.T) {
	cases := []struct {
		name, method, path, body string
		status                   int
		want                     string
	}{
		{"validation 400", "PUT", "/v1/users/{own}", `{"timezone": "Mars/Base"}`, 400,
			`{"error":{"code":"invalid","message":"must be an IANA time zone such as America/Toronto, or an offset such as -05:00","field":"timezone"}}` + "\n"},
		{"unknown field 400", "PUT", "/v1/users/{own}", `{"display_name": "x", "nope": 1}`, 400,
			`{"error":{"code":"invalid_json","message":"unknown field \"nope\""}}` + "\n"},
		{"unknown record 404", "GET", "/v1/users/00000000-0000-0000-0000-000000000000", "", 404,
			`{"error":{"code":"not_found","message":"no such record"}}` + "\n"},
		{"unknown route 404", "GET", "/v1/no-such-route", "", 404,
			`{"error":{"code":"not_found","message":"no such route"}}` + "\n"},
	}

	env := newOuraEnv(t, nil)
	servers := map[string]string{"with Oura configured": env.srv.URL}
	plain := newTestServer(t) // api.NewServer, no Oura settings
	servers["without Oura settings"] = plain.URL
	own, tok := newTokenUser(t, env.st, store.UserInput{DisplayName: "errors-unchanged"})

	for sname, base := range servers {
		for _, tc := range cases {
			t.Run(sname+"/"+tc.name, func(t *testing.T) {
				var rdr io.Reader
				if tc.body != "" {
					rdr = strings.NewReader(tc.body)
				}
				req, _ := http.NewRequest(tc.method, base+strings.ReplaceAll(tc.path, "{own}", own), rdr)
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer "+tok)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				got, _ := io.ReadAll(resp.Body)

				if resp.StatusCode != tc.status {
					t.Errorf("status %d, want %d", resp.StatusCode, tc.status)
				}
				if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
					t.Errorf("Content-Type %q, want application/json", ct)
				}
				if string(got) != tc.want {
					t.Errorf("body changed\n got: %q\nwant: %q", got, tc.want)
				}
				var parsed struct {
					Error map[string]json.RawMessage `json:"error"`
				}
				if err := json.Unmarshal(got, &parsed); err != nil {
					t.Fatalf("body is not JSON: %v", err)
				}
				if _, ok := parsed.Error["action_url"]; ok {
					t.Errorf("error has an action_url key: %s", got)
				}
			})
		}
	}
}
