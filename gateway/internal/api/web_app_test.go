package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/api"
)

// Gates for plans/web-app.md: G1, G2, G3, G7, G8. G4 and G5 are in
// web_app_internal_test.go, G6 in cmd/gateway.

const pw3 = "third-password-3"

// selfPost posts body to a /v1/me/... route with the token as Bearer ("" sends none).
func (e *authEnv) selfPost(t *testing.T, path, token string, body any) (int, []byte) {
	t.Helper()
	authz := ""
	if token != "" {
		authz = "Bearer " + token
	}
	b := ""
	if body != nil {
		b = jsonBody(body)
	}
	status, _, out := send(t, "POST", e.srv.URL+path, authz, b)
	return status, out
}

func errorFieldOf(body []byte) string {
	var e struct {
		Error struct {
			Field string `json:"field"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return e.Error.Field
}

func jsonKeys(t *testing.T, body []byte) []string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("body is not a JSON object: %s", body)
	}
	return slices.Sorted(maps.Keys(m))
}

// --- G1: logout revokes exactly the caller's token ------------------------------

func TestLogout(t *testing.T) {
	e := newMailEnv(t)
	addr := e.newEmail(t, "g1-logout")
	t1 := e.account(t, addr, "g1", pw1)
	t2 := e.tokenCall(t, "/v1/auth/login", map[string]string{"email": addr, "password": pw1})

	status, body := e.selfPost(t, "/v1/me/logout", t1.Token, nil)
	if status != 204 || len(body) != 0 {
		t.Fatalf("logout: status %d, %d body bytes (%s); want 204 and 0", status, len(body), body)
	}
	if s := meStatus(t, e, t1.Token); s != 401 {
		t.Errorf("logged-out token on /v1/me: %d, want 401", s)
	}
	if s := meStatus(t, e, t2.Token); s != 200 {
		t.Errorf("the other token on /v1/me: %d, want 200", s)
	}
	if n := e.count(t, `SELECT count(*) FROM api_tokens WHERE user_id = $1`, t1.UserID); n != 2 {
		t.Errorf("%d token rows, want 2 (revoked rows are kept)", n)
	}
	if n := e.count(t, `SELECT count(*) FROM api_tokens WHERE user_id = $1 AND revoked_at IS NOT NULL`, t1.UserID); n != 1 {
		t.Errorf("%d revoked tokens, want 1", n)
	}
	if status, body := e.selfPost(t, "/v1/me/logout", t1.Token, nil); status != 401 {
		t.Errorf("logout again with the same token: %d %s, want 401", status, body)
	}
	if status, body := e.selfPost(t, "/v1/me/logout", "", nil); status != 401 {
		t.Errorf("logout with no token: %d %s, want 401", status, body)
	}
}

// --- G2: GET /v1/me/login ----------------------------------------------------------

func TestMeLogin(t *testing.T) {
	e := newMailEnv(t)
	get := func(token string) (int, []byte) {
		t.Helper()
		status, _, b := rawGetAuth(t, e.srv.URL+"/v1/me/login", token)
		return status, b
	}

	addr := e.newEmail(t, "g2-login")
	a := e.account(t, addr, "g2", pw1)
	status, body := get(a.Token)
	if status != 200 {
		t.Fatalf("signed-up user: status %d body %s, want 200", status, body)
	}
	if keys := jsonKeys(t, body); !slices.Equal(keys, []string{"email", "has_password"}) {
		t.Errorf("keys %v, want [email has_password]", keys)
	}
	var got struct {
		Email       *string `json:"email"`
		HasPassword bool    `json:"has_password"`
	}
	_ = json.Unmarshal(body, &got)
	if got.Email == nil || *got.Email != strings.ToLower(addr) || !got.HasPassword {
		t.Errorf("answer %s, want email %q and has_password true", body, strings.ToLower(addr))
	}
	var hash, salt []byte
	if err := e.st.Pool.QueryRow(context.Background(),
		`SELECT password_hash, password_salt FROM user_logins WHERE user_id = $1`, a.UserID).Scan(&hash, &salt); err != nil {
		t.Fatal(err)
	}
	for _, secret := range [][]byte{hash, salt} {
		for _, enc := range []string{hex.EncodeToString(secret), base64.StdEncoding.EncodeToString(secret), base64.RawURLEncoding.EncodeToString(secret)} {
			if bytes.Contains(body, []byte(enc)) {
				t.Errorf("answer holds an encoding of the password hash or salt: %s", body)
			}
		}
	}

	// set-email only: an address, no password.
	uid := storeUser(t, e.st, "g2-set-email")
	setAddr := e.newEmail(t, "g2-set")
	if err := setEmail(t, e.st, uid, setAddr); err != nil {
		t.Fatal(err)
	}
	addToken(t, e.st, uid)
	status, body = get(tokenOf(uid))
	if want := `{"email":"` + strings.ToLower(setAddr) + `","has_password":false}`; status != 200 || strings.TrimSpace(string(body)) != want {
		t.Errorf("set-email user: status %d body %s, want 200 %s", status, body, want)
	}

	// No login at all.
	bare := storeUser(t, e.st, "g2-bare")
	addToken(t, e.st, bare)
	status, body = get(tokenOf(bare))
	if want := `{"email":null,"has_password":false}`; status != 200 || strings.TrimSpace(string(body)) != want {
		t.Errorf("user with no login: status %d body %s, want 200 %s", status, body, want)
	}

	if status, body := get(""); status != 401 {
		t.Errorf("no token: status %d body %s, want 401", status, body)
	}
	// /v1/me does not change (email-auth G14), but for is_demo
	// (plans/demo-account.md, Design 3).
	status, _, me := rawGetAuth(t, e.srv.URL+"/v1/me", a.Token)
	if keys := jsonKeys(t, me); status != 200 || len(keys) != 9 {
		t.Errorf("/v1/me: status %d keys %v, want 200 and 9 keys", status, keys)
	}
}

// --- G3: POST /v1/me/password --------------------------------------------------------

func TestChangePassword(t *testing.T) {
	e := newMailEnv(t)
	ctx := context.Background()
	change := func(token string, body any) (int, []byte) {
		t.Helper()
		return e.selfPost(t, "/v1/me/password", token, body)
	}
	failed := func(uid string) int {
		t.Helper()
		return e.count(t, `SELECT failed_logins FROM user_logins WHERE user_id = $1`, uid)
	}
	hashOf := func(uid string) []byte {
		t.Helper()
		var h []byte
		if err := e.st.Pool.QueryRow(ctx, `SELECT password_hash FROM user_logins WHERE user_id = $1`, uid).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}

	addr := e.newEmail(t, "g3-change")
	a0 := e.account(t, addr, "g3", pw1)
	a1 := e.tokenCall(t, "/v1/auth/login", map[string]string{"email": addr, "password": pw1})
	addToken(t, e.st, a0.UserID)
	cliTok := tokenOf(a0.UserID)
	other := e.account(t, e.newEmail(t, "g3-other"), "g3-other", pw1)

	status, body := change(a1.Token, map[string]string{"current_password": pw1, "new_password": pw2})
	if status != 200 {
		t.Fatalf("right current password: status %d body %s, want 200", status, body)
	}
	if keys := jsonKeys(t, body); !slices.Equal(keys, []string{"expires_at", "token", "user_id"}) {
		t.Errorf("answer keys %v, want [expires_at token user_id]", keys)
	}
	var n tokenAnswer
	_ = json.Unmarshal(body, &n)
	if len(n.Token) != 47 || n.UserID != a0.UserID {
		t.Errorf("new token is %d chars for user %s, want 47 for %s", len(n.Token), n.UserID, a0.UserID)
	}
	if s, b := e.post(t, "/v1/auth/login", map[string]string{"email": addr, "password": pw2}); s != 200 {
		t.Errorf("login with the new password: %d %s, want 200", s, b)
	}
	if s, b := e.post(t, "/v1/auth/login", map[string]string{"email": addr, "password": pw1}); s != 401 {
		t.Errorf("login with the old password: %d %s, want 401", s, b)
	}
	for name, tok := range map[string]string{"sign-up token": a0.Token, "caller's token": a1.Token, "CLI token": cliTok} {
		if s := meStatus(t, e, tok); s != 401 {
			t.Errorf("%s after the change: %d, want 401", name, s)
		}
	}
	if s := meStatus(t, e, n.Token); s != 200 {
		t.Errorf("returned token: %d, want 200", s)
	}
	if s := meStatus(t, e, other.Token); s != 200 {
		t.Errorf("another user's token: %d, want 200", s)
	}

	// Wrong current password: counted, and the 5th locks. A good login first
	// clears the count left by the old-password login above.
	if s, b := e.post(t, "/v1/auth/login", map[string]string{"email": addr, "password": pw2}); s != 200 {
		t.Fatalf("login with the new password: %d %s, want 200", s, b)
	}
	if f := failed(a0.UserID); f != 0 {
		t.Fatalf("failed_logins %d after a good login, want 0", f)
	}
	hashBefore := hashOf(a0.UserID)
	status, wrong := change(n.Token, map[string]string{"current_password": "wrong-password-x", "new_password": pw3})
	if status != 400 || errorCode(wrong) != "wrong_password" || errorFieldOf(wrong) != "current_password" {
		t.Fatalf("wrong current password: status %d body %s, want 400 wrong_password on current_password", status, wrong)
	}
	if f := failed(a0.UserID); f != 1 {
		t.Errorf("failed_logins %d after one wrong, want 1", f)
	}
	for i := 0; i < 4; i++ {
		if s, b := change(n.Token, map[string]string{"current_password": "wrong-password-x", "new_password": pw3}); s != 400 || !bytes.Equal(b, wrong) {
			t.Errorf("wrong #%d: status %d body %s, want the same 400 bytes", i+2, s, b)
		}
	}
	var until time.Time
	if err := e.st.Pool.QueryRow(ctx, `SELECT locked_until FROM user_logins WHERE user_id = $1`, a0.UserID).Scan(&until); err != nil {
		t.Fatalf("locked_until after 5 wrong: %v, want a time", err)
	}
	if d := time.Until(until) - 15*time.Minute; d < -5*time.Second || d > 5*time.Second {
		t.Errorf("locked_until is now + %v, want now + 15 min ± 5 s", time.Until(until))
	}
	if s, b := change(n.Token, map[string]string{"current_password": pw2, "new_password": pw3}); s != 400 || !bytes.Equal(b, wrong) {
		t.Errorf("right password while locked: status %d body %s, want the same 400 bytes as a wrong one", s, b)
	}
	if !bytes.Equal(hashOf(a0.UserID), hashBefore) {
		t.Errorf("password hash changed while locked")
	}

	// Input checks: a short new password is not a wrong current one.
	c := e.account(t, e.newEmail(t, "g3-short"), "g3-short", pw1)
	status, body = change(c.Token, map[string]string{"current_password": pw1, "new_password": "123456789"})
	if status != 400 || errorFieldOf(body) != "new_password" {
		t.Errorf("9-rune new password: status %d body %s, want 400 on new_password", status, body)
	}
	if f := failed(c.UserID); f != 0 {
		t.Errorf("failed_logins %d after a short new password, want 0", f)
	}
	status, body = change(c.Token, `{"current_password":"`+pw1+`","new_password":"`+pw3+`","extra":1}`)
	if status != 400 || errorCode(body) != "invalid_json" {
		t.Errorf("extra field: status %d body %s, want 400 invalid_json", status, body)
	}

	// No password to check.
	bare := storeUser(t, e.st, "g3-bare")
	addToken(t, e.st, bare)
	status, body = change(tokenOf(bare), map[string]string{"current_password": pw1, "new_password": pw3})
	if status != 400 || errorCode(body) != "no_password" {
		t.Errorf("user with no login: status %d body %s, want 400 no_password", status, body)
	}
	if s, b := change("", map[string]string{"current_password": pw1, "new_password": pw3}); s != 401 {
		t.Errorf("no token: status %d body %s, want 401", s, b)
	}
}

// --- G7: the Oura callback sends the browser back to the web app ------------------

func TestOuraReturn(t *testing.T) {
	const app = "http://localhost:5173"
	env := newOuraEnv(t, func(c *api.Config) { c.WebAppURL = app })
	fullScope := strings.Join(ouraScopes, " ")

	wantReturn := func(t *testing.T, q url.Values, code string) {
		t.Helper()
		status, hdr, body := rawGet(t, env.srv.URL+callbackPath(q))
		if status != 303 || hdr.Get("Location") != app+"/?oura="+code || hdr.Get("Cache-Control") != "no-store" || len(body) != 0 {
			t.Errorf("status %d Location %q Cache-Control %q, %d body bytes; want 303 %q no-store 0",
				status, hdr.Get("Location"), hdr.Get("Cache-Control"), len(body), app+"/?oura="+code)
		}
	}

	t.Run("connected", func(t *testing.T) {
		uid := env.newUser(t)
		state, verifier := env.saveState(t, uid, 10*time.Minute)
		code := "fixture-code-" + uuid.NewString()
		env.token.expect(code, verifier, fullScope)
		wantReturn(t, url.Values{"code": {code}, "state": {state}}, "connected")
		if n := env.count(t, `SELECT count(*) FROM connections WHERE user_id = $1 AND provider = 'oura' AND status = 'active'`, uid); n != 1 {
			t.Errorf("%d active oura connections, want 1", n)
		}
	})
	t.Run("bad state", func(t *testing.T) {
		wantReturn(t, url.Values{"code": {"x"}, "state": {"no-such-state-" + uuid.NewString()}}, "invalid_state")
	})
	t.Run("denied", func(t *testing.T) {
		uid := env.newUser(t)
		state, _ := env.saveState(t, uid, 10*time.Minute)
		wantReturn(t, url.Values{"error": {"access_denied"}, "state": {state}}, "oauth_denied")
	})
	t.Run("exchange refused", func(t *testing.T) {
		uid := env.newUser(t)
		state, _ := env.saveState(t, uid, 10*time.Minute)
		code := "fixture-refused-" + uuid.NewString()
		env.token.refuseWith(code, `{"error":"invalid_grant"}`)
		wantReturn(t, url.Values{"code": {code}, "state": {state}}, "oauth_exchange_failed")
	})
	t.Run("oura not configured", func(t *testing.T) {
		off := newOuraEnv(t, func(c *api.Config) { c.WebAppURL = app; c.Oura = api.OuraConfig{} })
		status, hdr, body := rawGet(t, off.srv.URL+callbackPath(url.Values{"code": {"x"}, "state": {"y"}}))
		if status != 303 || hdr.Get("Location") != app+"/?oura=not_configured" || len(body) != 0 {
			t.Errorf("status %d Location %q body %s; want 303 to ?oura=not_configured", status, hdr.Get("Location"), body)
		}
	})
}

// --- G8: none of it reaches the logs -------------------------------------------------

func TestWebAppLogs(t *testing.T) {
	e := newMailEnv(t)
	const app = "http://localhost:5173"
	oe := newOuraEnv(t, func(c *api.Config) { c.WebAppURL = app })
	logs := captureLogs(t)
	var secrets []string

	addr := e.newEmail(t, "g8-logs")
	a := e.account(t, addr, "g8", pw1)
	secrets = append(secrets, addr, strings.ToLower(addr), pw1, pw2, pw3, a.Token, a.UserID, e.lastCode(t, addr))
	l := e.tokenCall(t, "/v1/auth/login", map[string]string{"email": addr, "password": pw1})
	secrets = append(secrets, l.Token)

	if s, _, b := rawGetAuth(t, e.srv.URL+"/v1/me/login", l.Token); s != 200 {
		t.Fatalf("GET /v1/me/login: %d %s, want 200", s, b)
	}
	if s, b := e.selfPost(t, "/v1/me/password", l.Token, map[string]string{"current_password": pw3, "new_password": pw2}); s != 400 {
		t.Fatalf("wrong current password: %d %s, want 400", s, b)
	}
	s, b := e.selfPost(t, "/v1/me/password", l.Token, map[string]string{"current_password": pw1, "new_password": pw2})
	if s != 200 {
		t.Fatalf("change password: %d %s, want 200", s, b)
	}
	var n tokenAnswer
	_ = json.Unmarshal(b, &n)
	secrets = append(secrets, n.Token)
	if s, b := e.selfPost(t, "/v1/me/logout", n.Token, nil); s != 204 {
		t.Fatalf("logout: %d %s, want 204", s, b)
	}

	uid := oe.newUser(t)
	state, verifier := oe.saveState(t, uid, 10*time.Minute)
	code := "fixture-code-" + uuid.NewString()
	grant := oe.token.expect(code, verifier, strings.Join(ouraScopes, " "))
	secrets = append(secrets, uid, state, verifier, code, grant.access, grant.refresh)
	if s, _, b := rawGet(t, oe.srv.URL+callbackPath(url.Values{"code": {code}, "state": {state}})); s != 303 {
		t.Fatalf("callback: %d %s, want 303", s, b)
	}

	requests := 0
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		lower := strings.ToLower(line)
		for _, sec := range secrets {
			if strings.Contains(lower, strings.ToLower(sec)) {
				t.Errorf("a log line holds %.16s…: %s", sec, line)
			}
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %s", line)
		}
		if m["msg"] == "request" {
			requests++
			if len(m) != 7 {
				t.Errorf("request line has %d keys, want 7: %s", len(m), line)
			}
		}
	}
	if requests == 0 {
		t.Errorf("no request lines captured")
	}
}
