package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/api"
)

// Gates for plans/fe-ready.md: G3 to G7 (G1 is in cmd/gateway, G2 and G5b in cors_test.go).

const feOrigin = "http://localhost:5173"

// sendOrigin is send with extra headers (Origin, preflight headers).
func sendOrigin(t *testing.T, method, url, token string, hdr map[string]string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, b
}

func errorField(body []byte) string {
	var e struct {
		Error struct {
			Field string `json:"field"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return e.Error.Field
}

// authorizeURL checks the authorize route's answer (G4: 200, JSON, no-store,
// no Location, exactly one key) and returns the URL it holds.
func authorizeURL(t *testing.T, status int, hdr http.Header, body []byte) *url.URL {
	t.Helper()
	if status != http.StatusOK {
		t.Fatalf("authorize: status %d, want 200; body %s", status, body)
	}
	if ct := hdr.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("authorize: Content-Type %q, want application/json", ct)
	}
	if loc := hdr.Get("Location"); loc != "" {
		t.Errorf("authorize: Location %q, want none", loc)
	}
	if cc := hdr.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("authorize: Cache-Control %q, want no-store", cc)
	}
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("authorize body is not JSON: %v; body %s", err, body)
	}
	raw, ok := m["authorize_url"].(string)
	if len(m) != 1 || !ok || raw == "" {
		t.Fatalf("authorize body %s, want exactly {\"authorize_url\": \"...\"}", body)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("authorize_url %q does not parse: %v", raw, err)
	}
	return u
}

// G3: CORS through the real server.
func TestCORSServer(t *testing.T) {
	env := newOuraEnv(t, func(c *api.Config) { c.CORSOrigins = []string{feOrigin} })
	uid := env.newUser(t)
	path := env.srv.URL + "/v1/users/" + uid

	status, hdr, body := sendOrigin(t, "GET", path, "", map[string]string{"Origin": feOrigin})
	if status != 401 || hdr.Get("Access-Control-Allow-Origin") != feOrigin {
		t.Errorf("no token, listed origin: status %d allow-origin %q, want 401 and %q; body %s",
			status, hdr.Get("Access-Control-Allow-Origin"), feOrigin, body)
	}

	status, hdr, body = sendOrigin(t, "OPTIONS", path, "", map[string]string{
		"Origin": feOrigin, "Access-Control-Request-Method": "GET", "Access-Control-Request-Headers": "authorization"})
	if status != 204 || hdr.Get("Access-Control-Allow-Origin") != feOrigin {
		t.Errorf("preflight: status %d allow-origin %q, want 204 and %q; body %s",
			status, hdr.Get("Access-Control-Allow-Origin"), feOrigin, body)
	}

	status, hdr, body = sendOrigin(t, "GET", env.srv.URL+"/v1/me", tokenOf(uid), map[string]string{"Origin": feOrigin})
	if status != 200 || hdr.Get("Access-Control-Allow-Origin") != feOrigin {
		t.Errorf("/v1/me, listed origin: status %d allow-origin %q, want 200 and %q; body %s",
			status, hdr.Get("Access-Control-Allow-Origin"), feOrigin, body)
	}

	status, hdr, body = sendOrigin(t, "GET", env.srv.URL+"/v1/me", tokenOf(uid), map[string]string{"Origin": "http://localhost:3000"})
	if status != 200 {
		t.Errorf("/v1/me, unlisted origin: status %d, want 200; body %s", status, body)
	}
	for k := range hdr {
		if strings.HasPrefix(strings.ToLower(k), "access-control-") {
			t.Errorf("/v1/me, unlisted origin: header %s = %q, want no Access-Control-* header", k, hdr.Get(k))
		}
	}
}

// G5: GET /v1/me is the token's own user.
func TestMe(t *testing.T) {
	env := newOuraEnv(t, nil)
	a := env.newUser(t)
	b := env.newUser(t)
	me := env.srv.URL + "/v1/me"

	status, _, meBody := rawGetAuth(t, me, tokenOf(a))
	if status != 200 {
		t.Fatalf("/v1/me with A's token: status %d, want 200; body %s", status, meBody)
	}
	status, _, userBody := rawGetAuth(t, env.srv.URL+"/v1/users/"+a, tokenOf(a))
	if status != 200 {
		t.Fatalf("GET /v1/users/A: status %d; body %s", status, userBody)
	}
	var gotMe, gotUser map[string]any
	_ = json.Unmarshal(meBody, &gotMe)
	_ = json.Unmarshal(userBody, &gotUser)
	if gotMe["id"] != a || !reflect.DeepEqual(gotMe, gotUser) {
		t.Errorf("/v1/me = %s, want the same as GET /v1/users/A = %s", meBody, userBody)
	}

	status, _, body := rawGetAuth(t, me, tokenOf(b))
	var gotB map[string]any
	_ = json.Unmarshal(body, &gotB)
	if status != 200 || gotB["id"] != b {
		t.Errorf("/v1/me with B's token: status %d id %v, want 200 and %s", status, gotB["id"], b)
	}

	status, hdr, body := send(t, "GET", me, "", "")
	check401(t, "/v1/me with no header", status, hdr, body)
	status, hdr, body = send(t, "GET", me, "Bearer not-a-token", "")
	check401(t, "/v1/me with a malformed token", status, hdr, body)

	revoked, revokedID := newToken(t, env.st, a)
	if err := env.st.APITokens.Revoke(context.Background(), revokedID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	status, hdr, body = rawGetAuth(t, me, revoked)
	check401(t, "/v1/me with a revoked token", status, hdr, body)
}

// G6: missing_scopes is on the public connection.
func TestConnectionMissingScopes(t *testing.T) {
	env := newOuraEnv(t, nil)

	t.Run("refused scope shown", func(t *testing.T) {
		uid := env.newUser(t)
		state, verifier := env.saveState(t, uid, 10*time.Minute)
		code := "fixture-code-" + uuid.NewString()
		granted := slices.DeleteFunc(slices.Clone(ouraScopes), func(s string) bool { return s == "spo2" })
		env.token.expect(code, verifier, strings.Join(granted, " "))

		status, _, body := rawGet(t, env.srv.URL+callbackPath(url.Values{"code": {code}, "state": {state}}))
		if status != 200 {
			t.Fatalf("callback: status %d, want 200; body %s", status, body)
		}
		var cb struct {
			MissingScopes []string `json:"missing_scopes"`
		}
		_ = json.Unmarshal(body, &cb)
		if !slices.Equal(cb.MissingScopes, []string{"spo2"}) {
			t.Errorf("callback missing_scopes = %v, want [spo2]; body %s", cb.MissingScopes, body)
		}

		status, _, body = rawGetAuth(t, env.srv.URL+"/v1/users/"+uid+"/connections", tokenOf(uid))
		var list struct {
			Items []struct {
				Provider      string   `json:"provider"`
				MissingScopes []string `json:"missing_scopes"`
			} `json:"items"`
		}
		_ = json.Unmarshal(body, &list)
		if status != 200 || len(list.Items) != 1 || !slices.Equal(list.Items[0].MissingScopes, []string{"spo2"}) {
			t.Errorf("GET /connections: status %d, want 200 and one item with missing_scopes [spo2]; body %s", status, body)
		}
	})

	t.Run("none refused is an empty list", func(t *testing.T) {
		uid := env.newUser(t)
		c := client{t: t, base: env.srv.URL, token: tokenOf(uid)}
		got := c.must(201, "POST", "/v1/users/"+uid+"/connections", map[string]any{"provider": "oura"})
		ms, ok := got["missing_scopes"].([]any)
		if !ok || len(ms) != 0 {
			t.Errorf("missing_scopes = %#v, want [] (a JSON array, not null)", got["missing_scopes"])
		}
	})

	t.Run("not an input field", func(t *testing.T) {
		uid := env.newUser(t)
		status, _, body := send(t, "POST", env.srv.URL+"/v1/users/"+uid+"/connections", "Bearer "+tokenOf(uid),
			`{"provider": "oura", "missing_scopes": ["spo2"]}`)
		if status != 400 {
			t.Errorf("POST with missing_scopes: status %d, want 400; body %s", status, body)
		}
	})
}

// G7 (database part): the generic connections route cannot write "active".
func TestConnectionNoHandMadeActive(t *testing.T) {
	env := newOuraEnv(t, nil)
	uid := env.newUser(t)
	coll := env.srv.URL + "/v1/users/" + uid + "/connections"
	authz := "Bearer " + tokenOf(uid)

	status, _, body := send(t, "POST", coll, authz, `{"provider": "oura", "status": "active"}`)
	if status != 400 || errorField(body) != "status" {
		t.Errorf("POST status active: status %d field %q, want 400 status; body %s", status, errorField(body), body)
	}
	if n := env.ouraConnections(t, uid); n != 0 {
		t.Errorf("%d oura connections after the refused POST, want 0", n)
	}

	status, _, body = send(t, "POST", coll, authz, `{"provider": "oura"}`)
	if status != 201 {
		t.Fatalf("POST pending: status %d, want 201; body %s", status, body)
	}
	var row struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &row)
	status, _, body = send(t, "PUT", coll+"/"+row.ID, authz, `{"provider": "oura", "status": "active"}`)
	if status != 400 || errorField(body) != "status" {
		t.Errorf("PUT status active: status %d field %q, want 400 status; body %s", status, errorField(body), body)
	}
	var dbStatus string
	if err := env.st.Pool.QueryRow(context.Background(),
		`SELECT status FROM connections WHERE user_id = $1 AND provider = 'oura'`, uid).Scan(&dbStatus); err != nil {
		t.Fatal(err)
	}
	if dbStatus != "pending" {
		t.Errorf("status after the refused PUT = %q, want pending", dbStatus)
	}
}
