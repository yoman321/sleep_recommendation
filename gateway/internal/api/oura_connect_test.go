package api_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/api"
)

// Gates for phase 2 of plans/oura-ingest.md ("Connect"): G2, G3 and G11 for
// the callback. G14 is in errors_unchanged_test.go.

func authorizePath(userID string) string {
	return "/v1/users/" + userID + "/connections/oura/authorize"
}

func callbackPath(q url.Values) string {
	return "/v1/oauth/oura/callback?" + q.Encode()
}

// G2: the authorize route.
func TestOuraAuthorize(t *testing.T) {
	env := newOuraEnv(t, nil)

	t.Run("redirect to Oura", func(t *testing.T) {
		uid := env.newUser(t)
		status, hdr, body := rawGetAuth(t, env.srv.URL+authorizePath(uid), tokenOf(uid))
		if status != 302 {
			t.Fatalf("status %d, want 302; body %s", status, body)
		}

		loc, err := url.Parse(hdr.Get("Location"))
		if err != nil {
			t.Fatalf("Location %q does not parse: %v", hdr.Get("Location"), err)
		}
		authBase, _ := url.Parse(env.cfg.Oura.AuthURL)
		if loc.Scheme != authBase.Scheme || loc.Host != authBase.Host || loc.Path != "/oauth/authorize" {
			t.Errorf("Location is %s://%s%s, want %s://%s/oauth/authorize",
				loc.Scheme, loc.Host, loc.Path, authBase.Scheme, authBase.Host)
		}

		q := loc.Query()
		wantKeys := []string{"response_type", "client_id", "redirect_uri", "scope", "state", "code_challenge", "code_challenge_method"}
		if len(q) != 7 {
			keys := make([]string, 0, len(q))
			for k := range q {
				keys = append(keys, k)
			}
			t.Errorf("query has %d params %v, want exactly 7 %v", len(q), sortedCopy(keys), wantKeys)
		}
		for _, k := range wantKeys {
			if n := len(q[k]); n != 1 {
				t.Errorf("query param %s appears %d times, want 1", k, n)
			}
		}
		for k, want := range map[string]string{
			"response_type":         "code",
			"client_id":             fixtureClientID,
			"redirect_uri":          fixtureRedirectURL,
			"code_challenge_method": "S256",
		} {
			if got := q.Get(k); got != want {
				t.Errorf("%s = %q, want %q", k, got, want)
			}
		}

		scopes := strings.Fields(q.Get("scope"))
		if len(scopes) != 10 || !slices.Equal(sortedCopy(scopes), sortedCopy(ouraScopes)) {
			t.Errorf("scope = %q (%d scopes), want exactly the 10 %v", q.Get("scope"), len(scopes), ouraScopes)
		}
		if slices.Contains(scopes, "email") {
			t.Errorf("scope asks for email: %q", q.Get("scope"))
		}

		state := q.Get("state")
		if len(state) < 43 {
			t.Errorf("state is %d chars, want at least 43", len(state))
		}

		// The state row the route saved: owner, provider, verifier, 10-minute life.
		var owner, provider, verifier string
		var lifeSeconds float64
		err = env.st.Pool.QueryRow(context.Background(), `
			SELECT user_id::text, provider, code_verifier, extract(epoch FROM expires_at - now())::float8
			FROM oauth_states WHERE state = $1`, state).Scan(&owner, &provider, &verifier, &lifeSeconds)
		if err != nil {
			t.Fatalf("read the saved state: %v", err)
		}
		if owner != uid || provider != "oura" {
			t.Errorf("saved state has user %s provider %s, want user %s provider oura", owner, provider, uid)
		}
		if lifeSeconds < 590 || lifeSeconds > 601 {
			t.Errorf("saved state expires in %.1f s, want about 600 (10 minutes)", lifeSeconds)
		}
		if n := len(verifier); n < 43 || n > 128 {
			t.Errorf("code_verifier is %d chars, PKCE needs 43 to 128", n)
		}
		sum := sha256.Sum256([]byte(verifier))
		if want := base64.RawURLEncoding.EncodeToString(sum[:]); q.Get("code_challenge") != want {
			t.Errorf("code_challenge = %q, want base64url(SHA-256(stored verifier)) = %q", q.Get("code_challenge"), want)
		}
	})

	t.Run("unknown user", func(t *testing.T) {
		// The route must exist for a known user, or a 404 below would prove nothing.
		known := env.newUser(t)
		if status, _, body := rawGetAuth(t, env.srv.URL+authorizePath(known), tokenOf(known)); status != 302 {
			t.Fatalf("known user: status %d, want 302 (route not served); body %s", status, body)
		}
		status, _, body := rawGetAuth(t, env.srv.URL+authorizePath(uuid.NewString()), tokenOf(known))
		if status != 404 || errorCode(body) != "not_found" {
			t.Errorf("unknown user: status %d code %q, want 404 not_found; body %s", status, errorCode(body), body)
		}
	})

	for name, edit := range map[string]func(*api.Config){
		"oura vars unset": func(c *api.Config) { c.Oura = api.OuraConfig{} },
		"no token key":    func(c *api.Config) { c.Sealer = nil },
	} {
		t.Run(name, func(t *testing.T) {
			env := newOuraEnv(t, edit)
			uid := env.newUser(t)
			status, _, body := rawGetAuth(t, env.srv.URL+authorizePath(uid), tokenOf(uid))
			if status != 503 || errorCode(body) != "not_configured" {
				t.Errorf("status %d code %q, want 503 not_configured; body %s", status, errorCode(body), body)
			}
			if n := env.count(t, `SELECT count(*) FROM oauth_states WHERE user_id = $1`, uid); n != 0 {
				t.Errorf("%d states saved while not configured, want 0", n)
			}
		})
	}
}

// callbackResult is the parts of the callback's 200 body the gates check.
type callbackResult struct {
	UserID         string   `json:"user_id"`
	Provider       string   `json:"provider"`
	Status         string   `json:"status"`
	Scopes         []string `json:"scopes"`
	HasTokens      bool     `json:"has_tokens"`
	TokenExpiresAt string   `json:"token_expires_at"`
}

// G3: the callback route.
func TestOuraCallback(t *testing.T) {
	env := newOuraEnv(t, nil)
	fullScope := strings.Join(ouraScopes, " ")

	t.Run("valid state", func(t *testing.T) {
		uid := env.newUser(t)
		state, verifier := env.saveState(t, uid, 10*time.Minute)
		code := "fixture-code-" + uuid.NewString()
		grant := env.token.expect(code, verifier, fullScope)
		callsBefore := env.token.callCount()

		before := time.Now()
		status, _, body := rawGet(t, env.srv.URL+callbackPath(url.Values{"code": {code}, "state": {state}}))
		after := time.Now()
		if status != 200 {
			t.Fatalf("status %d, want 200; body %s", status, body)
		}
		if n := env.token.callCount() - callsBefore; n != 1 {
			t.Errorf("token URL hit %d times, want 1", n)
		}

		var got callbackResult
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("body is not a Connection: %v; body %s", err, body)
		}
		if got.Status != "active" || !got.HasTokens || got.Provider != "oura" || got.UserID != uid {
			t.Errorf("connection = status %q has_tokens %v provider %q user %s, want active true oura %s",
				got.Status, got.HasTokens, got.Provider, got.UserID, uid)
		}
		if !slices.Equal(sortedCopy(got.Scopes), sortedCopy(ouraScopes)) {
			t.Errorf("scopes = %v, want the 10 granted %v", got.Scopes, ouraScopes)
		}
		exp, err := time.Parse(time.RFC3339, got.TokenExpiresAt)
		lo := before.Add(fixtureExpiresIn*time.Second - 2*time.Second)
		hi := after.Add(fixtureExpiresIn*time.Second + 2*time.Second)
		if err != nil || exp.Before(lo) || exp.After(hi) {
			t.Errorf("token_expires_at = %q, want now + expires_in (%d s)", got.TokenExpiresAt, fixtureExpiresIn)
		}

		for what, secret := range map[string]string{
			"access token": grant.access, "refresh token": grant.refresh, "code": code,
			"state": state, "verifier": verifier, "client secret": env.clientSecret,
		} {
			if bytes.Contains(body, []byte(secret)) {
				t.Errorf("response body contains the %s", what)
			}
		}

		if n := env.ouraConnections(t, uid); n != 1 {
			t.Fatalf("%d oura connections for the user, want 1", n)
		}
		var accessEnc, refreshEnc []byte
		var dbStatus string
		var missing []string
		if err := env.st.Pool.QueryRow(context.Background(), `
			SELECT access_token_enc, refresh_token_enc, status, missing_scopes
			FROM connections WHERE user_id = $1 AND provider = 'oura'`, uid,
		).Scan(&accessEnc, &refreshEnc, &dbStatus, &missing); err != nil {
			t.Fatal(err)
		}
		if dbStatus != "active" {
			t.Errorf("stored status = %q, want active", dbStatus)
		}
		if len(missing) != 0 {
			t.Errorf("missing_scopes = %v after all 10 were granted, want empty", missing)
		}
		for _, tok := range []struct {
			name   string
			sealed []byte
			plain  string
		}{{"access_token_enc", accessEnc, grant.access}, {"refresh_token_enc", refreshEnc, grant.refresh}} {
			if len(tok.sealed) == 0 {
				t.Errorf("%s is empty", tok.name)
				continue
			}
			if bytes.Equal(tok.sealed, []byte(tok.plain)) || bytes.Contains(tok.sealed, []byte(tok.plain)) {
				t.Errorf("%s holds the plain token", tok.name)
			}
			opened, err := env.sealer.Open(tok.sealed)
			if err != nil || string(opened) != tok.plain {
				t.Errorf("%s does not open to the token (err %v)", tok.name, err)
			}
		}

		if n := env.count(t, `SELECT count(*) FROM oauth_states WHERE state = $1`, state); n != 0 {
			t.Errorf("used state still stored (%d rows), want 0", n)
		}
	})

	t.Run("same state a second time", func(t *testing.T) {
		uid := env.newUser(t)
		state, verifier := env.saveState(t, uid, 10*time.Minute)
		code := "fixture-code-" + uuid.NewString()
		env.token.expect(code, verifier, fullScope)
		path := env.srv.URL + callbackPath(url.Values{"code": {code}, "state": {state}})

		if status, _, body := rawGet(t, path); status != 200 {
			t.Fatalf("first use: status %d, want 200; body %s", status, body)
		}
		calls := env.token.callCount()
		status, _, body := rawGet(t, path)
		if status != 400 || errorCode(body) != "invalid_state" {
			t.Errorf("second use: status %d code %q, want 400 invalid_state; body %s", status, errorCode(body), body)
		}
		if n := env.token.callCount() - calls; n != 0 {
			t.Errorf("second use hit the token URL %d times, want 0", n)
		}
	})

	t.Run("expired state", func(t *testing.T) {
		uid := env.newUser(t)
		state, verifier := env.saveState(t, uid, -time.Minute)
		code := "fixture-code-" + uuid.NewString()
		env.token.expect(code, verifier, fullScope)
		calls := env.token.callCount()

		status, _, body := rawGet(t, env.srv.URL+callbackPath(url.Values{"code": {code}, "state": {state}}))
		if status != 400 || errorCode(body) != "invalid_state" {
			t.Errorf("status %d code %q, want 400 invalid_state; body %s", status, errorCode(body), body)
		}
		if n := env.token.callCount() - calls; n != 0 {
			t.Errorf("token URL hit %d times, want 0", n)
		}
		if n := env.ouraConnections(t, uid); n != 0 {
			t.Errorf("%d oura connections made, want 0", n)
		}
	})

	t.Run("unknown state", func(t *testing.T) {
		calls := env.token.callCount()
		status, _, body := rawGet(t, env.srv.URL+callbackPath(url.Values{
			"code": {"fixture-code-" + uuid.NewString()}, "state": {"fixture-state-unknown-" + uuid.NewString()}}))
		if status != 400 || errorCode(body) != "invalid_state" {
			t.Errorf("status %d code %q, want 400 invalid_state; body %s", status, errorCode(body), body)
		}
		if n := env.token.callCount() - calls; n != 0 {
			t.Errorf("token URL hit %d times, want 0", n)
		}
	})

	t.Run("missing state", func(t *testing.T) {
		status, _, body := rawGet(t, env.srv.URL+callbackPath(url.Values{"code": {"fixture-code-" + uuid.NewString()}}))
		if status != 400 || errorCode(body) != "invalid_state" {
			t.Errorf("status %d code %q, want 400 invalid_state; body %s", status, errorCode(body), body)
		}
	})

	t.Run("access denied", func(t *testing.T) {
		uid := env.newUser(t)
		state, _ := env.saveState(t, uid, 10*time.Minute)
		calls := env.token.callCount()

		status, _, body := rawGet(t, env.srv.URL+callbackPath(url.Values{"error": {"access_denied"}, "state": {state}}))
		if status != 400 || errorCode(body) != "oauth_denied" {
			t.Errorf("status %d code %q, want 400 oauth_denied; body %s", status, errorCode(body), body)
		}
		if n := env.ouraConnections(t, uid); n != 0 {
			t.Errorf("%d oura connections made, want 0", n)
		}
		if n := env.token.callCount() - calls; n != 0 {
			t.Errorf("token URL hit %d times, want 0", n)
		}
	})

	t.Run("9 of 10 scopes granted", func(t *testing.T) {
		uid := env.newUser(t)
		state, verifier := env.saveState(t, uid, 10*time.Minute)
		code := "fixture-code-" + uuid.NewString()
		granted := slices.DeleteFunc(slices.Clone(ouraScopes), func(s string) bool { return s == "spo2" })
		env.token.expect(code, verifier, strings.Join(granted, " "))

		status, _, body := rawGet(t, env.srv.URL+callbackPath(url.Values{"code": {code}, "state": {state}}))
		if status != 200 {
			t.Fatalf("status %d, want 200; body %s", status, body)
		}
		var got callbackResult
		_ = json.Unmarshal(body, &got)
		if !slices.Equal(sortedCopy(got.Scopes), sortedCopy(granted)) {
			t.Errorf("scopes = %v, want the 9 granted %v", got.Scopes, granted)
		}
		var missing []string
		if err := env.st.Pool.QueryRow(context.Background(),
			`SELECT missing_scopes FROM connections WHERE user_id = $1 AND provider = 'oura'`, uid,
		).Scan(&missing); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(missing, []string{"spo2"}) {
			t.Errorf("missing_scopes = %v, want [spo2]", missing)
		}
	})

	for name, edit := range map[string]func(*api.Config){
		"oura vars unset": func(c *api.Config) { c.Oura = api.OuraConfig{} },
		"no token key":    func(c *api.Config) { c.Sealer = nil },
	} {
		t.Run(name, func(t *testing.T) {
			env := newOuraEnv(t, edit)
			uid := env.newUser(t)
			state, _ := env.saveState(t, uid, 10*time.Minute)
			status, _, body := rawGet(t, env.srv.URL+callbackPath(url.Values{
				"code": {"fixture-code-" + uuid.NewString()}, "state": {state}}))
			if status != 503 || errorCode(body) != "not_configured" {
				t.Errorf("status %d code %q, want 503 not_configured; body %s", status, errorCode(body), body)
			}
			if n := env.ouraConnections(t, uid); n != 0 {
				t.Errorf("%d oura connections made, want 0", n)
			}
		})
	}
}

// G11, callback part: across a successful callback and each way one can fail,
// no log line holds a fixture token, code, state, verifier, the client secret,
// or the body of an Oura error reply.
func TestOuraCallbackLogs(t *testing.T) {
	logs := captureLogs(t)
	env := newOuraEnv(t, nil)
	fullScope := strings.Join(ouraScopes, " ")
	secrets := map[string]string{"client secret": env.clientSecret}
	requests := 0
	get := func(q url.Values) (int, []byte) {
		requests++
		status, _, body := rawGet(t, env.srv.URL+callbackPath(q))
		return status, body
	}

	// A successful connect, then the same state again.
	uid := env.newUser(t)
	state, verifier := env.saveState(t, uid, 10*time.Minute)
	code := "fixture-code-" + uuid.NewString()
	grant := env.token.expect(code, verifier, fullScope)
	secrets["state"], secrets["verifier"], secrets["code"] = state, verifier, code
	secrets["access token"], secrets["refresh token"] = grant.access, grant.refresh
	status, body := get(url.Values{"code": {code}, "state": {state}})
	var got callbackResult
	_ = json.Unmarshal(body, &got)
	if status != 200 || !got.HasTokens {
		t.Fatalf("callback did not connect (status %d, has_tokens %v), so its logs prove nothing; body %s",
			status, got.HasTokens, body)
	}
	get(url.Values{"code": {code}, "state": {state}})

	// An expired state.
	expired, expiredVerifier := env.saveState(t, uid, -time.Minute)
	secrets["expired state"], secrets["expired verifier"] = expired, expiredVerifier
	get(url.Values{"code": {code}, "state": {expired}})

	// An unknown state.
	unknown := "fixture-state-unknown-" + uuid.NewString()
	secrets["unknown state"] = unknown
	get(url.Values{"code": {code}, "state": {unknown}})

	// Access denied at Oura.
	denied, deniedVerifier := env.saveState(t, uid, 10*time.Minute)
	secrets["denied state"], secrets["denied verifier"] = denied, deniedVerifier
	get(url.Values{"error": {"access_denied"}, "state": {denied}})

	// Oura refuses the code exchange; its reply body must not reach the logs.
	refusedState, refusedVerifier := env.saveState(t, uid, 10*time.Minute)
	refusedCode := "fixture-code-" + uuid.NewString()
	marker := "fixture-oura-error-body-" + uuid.NewString()
	env.token.refuseWith(refusedCode, `{"error":"invalid_grant","error_description":"`+marker+`"}`)
	secrets["refused state"], secrets["refused verifier"], secrets["refused code"] = refusedState, refusedVerifier, refusedCode
	secrets["Oura error body"] = marker
	get(url.Values{"code": {refusedCode}, "state": {refusedState}})

	out := logs.String()
	if n := strings.Count(out, `"msg":"request"`); n < requests {
		t.Fatalf("captured %d request log lines for %d requests: log capture is not working", n, requests)
	}
	for what, secret := range secrets {
		if strings.Contains(out, secret) {
			t.Errorf("logs contain the %s", what)
		}
	}
}
