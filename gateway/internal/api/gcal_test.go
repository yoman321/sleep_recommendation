package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/providers/gcal"
	"sleepplanner/gateway/internal/store"
)

// Gates for phase 1 of plans/day-plan.md ("Calendar in"): C1 to C8. The
// ExtraParams part of C1 is in internal/auth, the 0008 round trip of C7 in
// internal/db.

const gcalReconnectMessage = "Google Calendar needs you to connect again. While this app is in testing, Google ends the connection every 7 days."

func gcalAuthorizePath(uid string) string { return "/v1/users/" + uid + "/connections/gcal/authorize" }
func gcalSyncPath(uid string) string      { return "/v1/users/" + uid + "/connections/gcal/sync" }
func gcalCallbackPath(q url.Values) string {
	return "/v1/oauth/gcal/callback?" + q.Encode()
}

// The C3 example: 09:30-10:00 local, 14:00-16:00 local written with an
// offset, and 23:30-00:30 local (past midnight).
var (
	gcalA = [2]string{"2026-12-15T14:30:00Z", "2026-12-15T15:00:00Z"}
	gcalB = [2]string{"2026-12-15T14:00:00-05:00", "2026-12-15T16:00:00-05:00"}
	gcalC = [2]string{"2026-12-16T04:30:00Z", "2026-12-16T05:30:00Z"}

	gcalIDA = "2026-12-15T14:30:00Z/2026-12-15T15:00:00Z"
	gcalIDB = "2026-12-15T19:00:00Z/2026-12-15T21:00:00Z"
	gcalIDC = "2026-12-16T04:30:00Z/2026-12-16T05:30:00Z"
)

// tsRe is a YYYY-MM-DDTHH:MM time, which no log line may hold (C8).
var tsRe = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}`)

// checkGCalLogs is C8: the logs hold none of secrets, no user id, no time
// string and no meeting title. Each line's own "time" stamp is left out
// (schedLogValues): it is when the line was written, not a data value.
func checkGCalLogs(t *testing.T, logs *logCapture, secrets ...string) {
	t.Helper()
	out := schedLogValues(logs.String())
	for _, s := range secrets {
		if s != "" && strings.Contains(out, s) {
			t.Errorf("C8: logs hold %q", s)
		}
	}
	if m := tsRe.FindString(out); m != "" {
		t.Errorf("C8: logs hold a time string %q", m)
	}
	if strings.Contains(out, "Team standup") {
		t.Errorf("C8: logs hold a meeting title")
	}
}

func (e *gcalEnv) saveState(t *testing.T, uid string) (state, verifier string) {
	t.Helper()
	state = "fixture-gcal-state-" + uuid.NewString()
	verifier = "fixture-gcal-verifier-" + uuid.NewString()
	if err := e.st.OAuthStates.Save(context.Background(), store.OAuthState{
		State: state, UserID: uid, Provider: "gcal", CodeVerifier: verifier, ExpiresAt: time.Now().UTC().Add(10 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	return state, verifier
}

func (e *gcalEnv) missingScopes(t *testing.T, uid string) []string {
	t.Helper()
	var out []string
	if err := e.st.Pool.QueryRow(context.Background(),
		`SELECT missing_scopes FROM connections WHERE user_id = $1 AND provider = 'gcal'`, uid).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *gcalEnv) status(t *testing.T, uid string) string {
	t.Helper()
	var s string
	if err := e.st.Pool.QueryRow(context.Background(),
		`SELECT status FROM connections WHERE user_id = $1 AND provider = 'gcal'`, uid).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (e *gcalEnv) rawCount(t *testing.T, uid string) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM raw_payloads WHERE user_id = $1 AND provider = 'gcal' AND resource_type = 'freebusy'`, uid)
}

// C1: not configured, then the authorize URL.
func TestGCalAuthorize(t *testing.T) {
	t.Run("not configured", func(t *testing.T) {
		e := newGCalEnv(t, nil, func(c *api.Config) { c.GCal = api.GCalConfig{} })
		uid := e.newUser(t, gcalTZ)
		for _, r := range []struct{ method, path, token string }{
			{http.MethodGet, gcalAuthorizePath(uid), tokenOf(uid)},
			{http.MethodGet, gcalCallbackPath(url.Values{"state": {"s"}, "code": {"c"}}), ""},
			{http.MethodPost, gcalSyncPath(uid), tokenOf(uid)},
		} {
			status, _, body := gcalSend(t, r.method, e.srv.URL+r.path, r.token)
			if status != http.StatusServiceUnavailable || errorCode(body) != "not_configured" {
				t.Errorf("%s %s: %d %q, want 503 not_configured", r.method, strings.SplitN(r.path, "?", 2)[0], status, errorCode(body))
			}
		}
	})

	t.Run("authorize URL", func(t *testing.T) {
		e := newGCalEnv(t, nil, nil)
		uid := e.newUser(t, gcalTZ)
		status, hdr, body := rawGetAuth(t, e.srv.URL+gcalAuthorizePath(uid), tokenOf(uid))
		loc := authorizeURL(t, status, hdr, body)
		want, _ := url.Parse(e.cfg.GCal.AuthURL)
		if loc.Host != want.Host || loc.Path != want.Path {
			t.Errorf("authorize_url goes to %s%s, want %s%s", loc.Host, loc.Path, want.Host, want.Path)
		}
		q := loc.Query()
		for k, v := range map[string]string{
			"access_type": "offline", "prompt": "consent", "code_challenge_method": "S256",
			"scope": gcal.Scope, "client_id": gcalClientID, "redirect_uri": gcalRedirectURL, "response_type": "code",
		} {
			if got := q[k]; len(got) != 1 || got[0] != v {
				t.Errorf("%s = %q, want exactly [%q]", k, got, v)
			}
		}
		if n := len(q["state"]); n != 1 {
			t.Errorf("state appears %d times, want 1", n)
		}
		if n := e.count(t, `SELECT count(*) FROM oauth_states WHERE user_id = $1 AND provider = 'gcal'`, uid); n != 1 {
			t.Errorf("oauth_states rows for gcal: %d, want 1", n)
		}
	})
}

// C2: the callback, the connection's public view, and who may call.
func TestGCalCallback(t *testing.T) {
	logs := captureLogs(t)
	e := newGCalEnv(t, nil, nil)
	var secrets []string

	t.Run("connect", func(t *testing.T) {
		uid := e.newUser(t, gcalTZ)
		state, verifier := e.saveState(t, uid)
		code := "fixture-gcal-code-" + uuid.NewString()
		g := e.google.expect(code, verifier, "openid "+gcal.Scope)
		secrets = append(secrets, uid, state, verifier, code, g.access, g.refresh, tokenOf(uid))

		status, _, body := gcalSend(t, http.MethodGet, e.srv.URL+gcalCallbackPath(url.Values{"state": {state}, "code": {code}}), "")
		if status != http.StatusOK {
			t.Fatalf("callback: %d, want 200; body %s", status, body)
		}
		if s := e.status(t, uid); s != "active" {
			t.Errorf("status %q, want active", s)
		}
		if m := e.missingScopes(t, uid); len(m) != 0 {
			t.Errorf("missing_scopes %v, want none", m)
		}
		var accEnc, refEnc []byte
		if err := e.st.Pool.QueryRow(context.Background(), `SELECT access_token_enc, refresh_token_enc FROM connections
			WHERE user_id = $1 AND provider = 'gcal'`, uid).Scan(&accEnc, &refEnc); err != nil {
			t.Fatal(err)
		}
		if len(accEnc) == 0 || len(refEnc) == 0 || bytes.Contains(accEnc, []byte(g.access)) || bytes.Contains(refEnc, []byte(g.refresh)) {
			t.Errorf("tokens are missing or stored in plain text")
		}
		_, _, list := rawGetAuth(t, e.srv.URL+"/v1/users/"+uid+"/connections", tokenOf(uid))
		if bytes.Contains(list, []byte(g.access)) || bytes.Contains(list, []byte(g.refresh)) {
			t.Errorf("GET connections holds a token")
		}
		if !bytes.Contains(list, []byte(`"has_tokens":true`)) {
			t.Errorf("GET connections: no has_tokens true in %s", list)
		}
	})

	t.Run("scopes", func(t *testing.T) {
		for _, c := range []struct {
			name, scope string
			want        []string
		}{
			{"full URL", gcal.Scope, []string{}},
			{"openid only", "openid", []string{gcal.Scope}},
			{"no scope key", "", []string{}},
		} {
			uid := e.newUser(t, gcalTZ)
			state, verifier := e.saveState(t, uid)
			code := "fixture-gcal-code-" + uuid.NewString()
			e.google.expect(code, verifier, c.scope)
			status, _, body := gcalSend(t, http.MethodGet, e.srv.URL+gcalCallbackPath(url.Values{"state": {state}, "code": {code}}), "")
			if status != http.StatusOK {
				t.Errorf("%s: callback %d; body %s", c.name, status, body)
				continue
			}
			if got := e.missingScopes(t, uid); !slices.Equal(got, c.want) {
				t.Errorf("%s: missing_scopes %v, want %v", c.name, got, c.want)
			}
		}
	})

	t.Run("refusals", func(t *testing.T) {
		uid := e.newUser(t, gcalTZ)
		status, _, body := gcalSend(t, http.MethodGet, e.srv.URL+gcalCallbackPath(url.Values{"state": {"no-such-state"}, "code": {"c"}}), "")
		if status != http.StatusBadRequest || errorCode(body) != "invalid_state" {
			t.Errorf("bad state: %d %q, want 400 invalid_state", status, errorCode(body))
		}
		state, _ := e.saveState(t, uid)
		status, _, body = gcalSend(t, http.MethodGet, e.srv.URL+gcalCallbackPath(url.Values{"state": {state}, "error": {"access_denied"}}), "")
		if status != http.StatusBadRequest || errorCode(body) != "oauth_denied" {
			t.Errorf("error=: %d %q, want 400 oauth_denied", status, errorCode(body))
		}
	})

	t.Run("web app return", func(t *testing.T) {
		w := newGCalEnv(t, nil, func(c *api.Config) { c.WebAppURL = "http://localhost:5173" })
		uid := w.newUser(t, gcalTZ)
		state, verifier := w.saveState(t, uid)
		code := "fixture-gcal-code-" + uuid.NewString()
		w.google.expect(code, verifier, gcal.Scope)
		status, hdr, _ := gcalSend(t, http.MethodGet, w.srv.URL+gcalCallbackPath(url.Values{"state": {state}, "code": {code}}), "")
		if status != http.StatusSeeOther || hdr.Get("Location") != "http://localhost:5173/?gcal=connected" {
			t.Errorf("callback: %d Location %q, want 303 http://localhost:5173/?gcal=connected", status, hdr.Get("Location"))
		}
	})

	t.Run("who may call", func(t *testing.T) {
		victim, other := e.newUser(t, gcalTZ), e.newUser(t, gcalTZ)
		_, _, before := e.google.counts()
		tokenBefore, _, _ := e.google.counts()
		for _, r := range []struct{ method, path string }{
			{http.MethodGet, gcalAuthorizePath(victim)},
			{http.MethodPost, gcalSyncPath(victim)},
		} {
			if status, _, _ := gcalSend(t, r.method, e.srv.URL+r.path, ""); status != http.StatusUnauthorized {
				t.Errorf("%s with no token: %d, want 401", r.method, status)
			}
			status, _, body := gcalSend(t, r.method, e.srv.URL+r.path, tokenOf(other))
			if status != http.StatusNotFound || errorCode(body) != "not_found" {
				t.Errorf("%s with another user's token: %d %q, want 404 not_found", r.method, status, errorCode(body))
			}
		}
		if n := e.count(t, `SELECT count(*) FROM oauth_states WHERE user_id = $1`, victim); n != 0 {
			t.Errorf("oauth_states rows for the victim: %d, want 0", n)
		}
		tokenAfter, _, after := e.google.counts()
		if after != before || tokenAfter != tokenBefore {
			t.Errorf("fake Google called %d API and %d token times, want 0", after-before, tokenAfter-tokenBefore)
		}
	})

	checkGCalLogs(t, logs, secrets...)
}

// C3, C4 and C5: the sync window, idempotence, deletes, and refused replies.
func TestGCalSync(t *testing.T) {
	logs := captureLogs(t)
	e := newGCalEnv(t, nil, nil)
	ctx := context.Background()
	uid := e.newUser(t, gcalTZ)
	access, refresh := e.connect(t, uid, gcalNow.Add(time.Hour))
	c := e.client(gcalNow)

	// C3.
	e.google.setReply(200, freeBusy(gcalA, gcalB, gcalC))
	n, err := c.Sync(ctx, uid)
	if err != nil || n != 3 {
		t.Fatalf("C3 sync: %d, %v; want 3, nil", n, err)
	}
	reqs := e.google.reqs()
	if len(reqs) != 1 {
		t.Fatalf("C3: %d free/busy requests, want 1", len(reqs))
	}
	body := reqs[0].Body
	items, _ := json.Marshal(body["items"])
	if body["timeMin"] != "2026-12-14T05:00:00Z" || body["timeMax"] != "2026-12-17T05:00:00Z" || string(items) != `[{"id":"primary"}]` {
		t.Errorf("C3 request: timeMin %v timeMax %v items %s; want 2026-12-14T05:00:00Z, 2026-12-17T05:00:00Z, [{\"id\":\"primary\"}]",
			body["timeMin"], body["timeMax"], items)
	}
	if reqs[0].Bearer != access {
		t.Errorf("C3: the request did not carry the stored access token")
	}
	first := e.blocks(t, uid)
	wantIDs := []string{gcalIDA, gcalIDB, gcalIDC} // by start_at
	if len(first) != 3 {
		t.Fatalf("C3: %d busy rows, want 3: %+v", len(first), first)
	}
	for i, r := range first {
		start, end, _ := strings.Cut(wantIDs[i], "/")
		if r.Source != "gcal" || r.SourceID != wantIDs[i] || r.TZ != gcalTZ ||
			r.Start.UTC().Format(time.RFC3339) != start || r.End.UTC().Format(time.RFC3339) != end {
			t.Errorf("C3 row %d: %+v, want gcal %s %s", i, r, wantIDs[i], gcalTZ)
		}
	}
	if got := e.rawCount(t, uid); got != 1 {
		t.Errorf("C3: %d raw rows, want 1", got)
	}
	if n, err := c.Sync(ctx, uid); err != nil || n != 3 {
		t.Fatalf("C3 second sync: %d, %v", n, err)
	}
	again := e.blocks(t, uid)
	if len(again) != 3 {
		t.Errorf("C3 again: %d rows, want 3", len(again))
	}
	for i := range again {
		if i < len(first) && !again[i].Updated.Equal(first[i].Updated) {
			t.Errorf("C3 again: row %d updated_at moved", i)
		}
	}
	if got := e.rawCount(t, uid); got != 1 {
		t.Errorf("C3 again: %d raw rows, want 1", got)
	}

	// C4: a gcal block outside the window and a manual block inside it stay.
	old := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	e.addBlock(t, uid, "gcal", "2026-12-10T15:00:00Z/2026-12-10T16:00:00Z", old, old.Add(time.Hour))
	in := time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)
	e.addBlock(t, uid, "manual", "by-hand-1", in, in.Add(time.Hour))
	keep := map[string]busyRow{}
	for _, r := range e.blocks(t, uid) {
		keep[r.Source+" "+r.SourceID] = r
	}
	e.google.setReply(200, freeBusy(gcalA, gcalC))
	if _, err := c.Sync(ctx, uid); err != nil {
		t.Fatalf("C4 sync: %v", err)
	}
	var gcalIn []string
	for _, r := range e.blocks(t, uid) {
		k := r.Source + " " + r.SourceID
		if r.Source == "gcal" && r.End.After(time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)) {
			gcalIn = append(gcalIn, r.SourceID)
		}
		if k == "gcal 2026-12-10T15:00:00Z/2026-12-10T16:00:00Z" || k == "manual by-hand-1" {
			if !r.Updated.Equal(keep[k].Updated) {
				t.Errorf("C4: %s changed", k)
			}
			delete(keep, k)
		}
	}
	if !slices.Equal(gcalIn, []string{gcalIDA, gcalIDC}) {
		t.Errorf("C4: gcal rows in the window %v, want %v", gcalIn, []string{gcalIDA, gcalIDC})
	}
	for k := range keep {
		if k == "gcal 2026-12-10T15:00:00Z/2026-12-10T16:00:00Z" || k == "manual by-hand-1" {
			t.Errorf("C4: %s was deleted", k)
		}
	}

	// C5: refused replies write nothing.
	rawBefore, busyBefore := e.rawCount(t, uid), len(e.blocks(t, uid))
	withSummary := strings.Replace(freeBusy(gcalA), `"end":"2026-12-15T15:00:00Z"`, `"end":"2026-12-15T15:00:00Z","summary":"Team standup"`, 1)
	if !strings.Contains(withSummary, "Team standup") {
		t.Fatal("C5 fixture: summary not added")
	}
	for name, reply := range map[string]string{
		"summary":     withSummary,
		"errors":      `{"kind":"calendar#freeBusy","timeMin":"x","timeMax":"y","groups":{},"calendars":{"primary":{"errors":[{"domain":"global","reason":"notFound"}],"busy":[]}}}`,
		"groups":      strings.Replace(freeBusy(gcalA), `"groups":{}`, `"groups":{"team":{"calendars":["a"]}}`, 1),
		"zero length": freeBusy([2]string{"2026-12-15T14:30:00Z", "2026-12-15T14:30:00Z"}),
		"reversed":    freeBusy([2]string{"2026-12-15T15:00:00Z", "2026-12-15T14:30:00Z"}),
	} {
		e.google.setReply(200, reply)
		if _, err := c.Sync(ctx, uid); !errors.Is(err, gcal.ErrBadReply) {
			t.Errorf("C5 %s: err %v, want ErrBadReply", name, err)
		}
		if r, b := e.rawCount(t, uid), len(e.blocks(t, uid)); r != rawBefore || b != busyBefore {
			t.Errorf("C5 %s: raw %d busy %d, want %d and %d", name, r, b, rawBefore, busyBefore)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM raw_payloads WHERE user_id = $1 AND body::text LIKE '%Team standup%'`, uid); n != 0 {
		t.Errorf("C5: %d raw rows hold the title", n)
	}

	checkGCalLogs(t, logs, uid, access, refresh, tokenOf(uid))
}

// C6: tokens on the sync route (real clock).
func TestGCalTokens(t *testing.T) {
	logs := captureLogs(t)
	e := newGCalEnv(t, nil, nil)
	e.google.setReply(200, freeBusy(gcalA, gcalB, gcalC))
	var secrets []string
	sync := func(uid string) (int, []byte) {
		status, _, body := gcalSend(t, http.MethodPost, e.srv.URL+gcalSyncPath(uid), tokenOf(uid))
		return status, body
	}
	check409 := func(name string, status int, body []byte) {
		t.Helper()
		if status != http.StatusConflict || errorCode(body) != "gcal_reconnect_needed" || errorMessage(body) != gcalReconnectMessage {
			t.Errorf("%s: %d %q %q, want 409 gcal_reconnect_needed with the fixed message", name, status, errorCode(body), errorMessage(body))
		}
	}

	t.Run("refresh ahead", func(t *testing.T) {
		uid := e.newUser(t, gcalTZ)
		access, refresh := e.connect(t, uid, time.Now().Add(time.Minute))
		secrets = append(secrets, uid, access, refresh, tokenOf(uid))
		_, r0, _ := e.google.counts()
		if status, body := sync(uid); status != http.StatusOK {
			t.Fatalf("sync: %d %s", status, body)
		}
		if _, r1, _ := e.google.counts(); r1-r0 != 1 {
			t.Errorf("refresh calls: %d, want 1", r1-r0)
		}
		tok, err := e.st.Tokens.Get(context.Background(), uid, "gcal")
		if err != nil {
			t.Fatal(err)
		}
		plain, err := e.sealer.Open(tok.AccessTokenEnc)
		if err != nil || string(plain) == access {
			t.Errorf("stored access token was not replaced (err %v)", err)
		}
	})

	t.Run("invalid_grant", func(t *testing.T) {
		uid := e.newUser(t, gcalTZ)
		access, refresh := e.connect(t, uid, time.Now().Add(time.Minute))
		secrets = append(secrets, uid, access, refresh)
		e.google.mu.Lock()
		e.google.refuseRefresh = "invalid_grant"
		e.google.mu.Unlock()
		status, body := sync(uid)
		e.google.mu.Lock()
		e.google.refuseRefresh = ""
		e.google.mu.Unlock()
		check409("invalid_grant", status, body)
		if s := e.status(t, uid); s != "error" {
			t.Errorf("status %q, want error", s)
		}
	})

	t.Run("401 then 200", func(t *testing.T) {
		uid := e.newUser(t, gcalTZ)
		access, refresh := e.connect(t, uid, time.Now().Add(time.Hour))
		secrets = append(secrets, uid, access, refresh)
		e.google.mu.Lock()
		delete(e.google.access, access) // Google no longer takes it, though unexpired
		e.google.mu.Unlock()
		_, r0, a0 := e.google.counts()
		if status, body := sync(uid); status != http.StatusOK {
			t.Fatalf("sync: %d %s", status, body)
		}
		_, r1, a1 := e.google.counts()
		if r1-r0 != 1 || a1-a0 != 2 {
			t.Errorf("refresh %d, free/busy %d calls; want 1 and 2", r1-r0, a1-a0)
		}
		if n := len(e.blocks(t, uid)); n != 3 {
			t.Errorf("%d rows, want 3", n)
		}
	})

	t.Run("401 then 401", func(t *testing.T) {
		uid := e.newUser(t, gcalTZ)
		access, refresh := e.connect(t, uid, time.Now().Add(time.Hour))
		secrets = append(secrets, uid, access, refresh)
		e.google.mu.Lock()
		delete(e.google.access, access)
		e.google.reject = true // every token is refused, even a fresh one
		e.google.mu.Unlock()
		_, r0, _ := e.google.counts()
		status, body := sync(uid)
		e.google.mu.Lock()
		e.google.reject = false
		e.google.mu.Unlock()
		check409("401 then 401", status, body)
		if _, r1, _ := e.google.counts(); r1-r0 != 1 {
			t.Errorf("refresh calls: %d, want 1", r1-r0)
		}
		if s := e.status(t, uid); s != "revoked" {
			t.Errorf("status %q, want revoked", s)
		}
	})

	t.Run("500", func(t *testing.T) {
		uid := e.newUser(t, gcalTZ)
		access, refresh := e.connect(t, uid, time.Now().Add(time.Hour))
		secrets = append(secrets, uid, access, refresh)
		e.google.setReply(500, "")
		status, body := sync(uid)
		e.google.setReply(200, freeBusy(gcalA, gcalB, gcalC))
		if status != http.StatusBadGateway {
			t.Errorf("free/busy 500: %d %s, want 502", status, body)
		}
		if r, b := e.rawCount(t, uid), len(e.blocks(t, uid)); r != 0 || b != 0 {
			t.Errorf("free/busy 500: raw %d busy %d, want 0 and 0", r, b)
		}
	})

	checkGCalLogs(t, logs, secrets...)
}

// C7 (and the scheduler half of C6): runs every 15 minutes, one sync_runs row
// each; a failed run's row; deleting the user leaves nothing. Own scratch
// database: the scheduler syncs every gcal connection it can see.
func TestGCalScheduler(t *testing.T) {
	logs := captureLogs(t)
	e := newGCalEnv(t, schedScratchDB(t), nil)
	ctx := context.Background()
	uid := e.newUser(t, gcalTZ)
	access, refresh := e.connect(t, uid, gcalNow.Add(30*24*time.Hour))
	e.saveState(t, uid)
	e.google.setReply(200, freeBusy(gcalA, gcalB, gcalC))
	clock := &fakeClock{now: gcalNow}
	s := &gcal.Scheduler{Store: e.st, Client: api.NewGCalClient(e.st, e.cfg, clock.Now), Now: clock.Now}

	type run struct{ kind, outcome, from, to string }
	runs := func() []run {
		rows, err := e.st.Pool.Query(ctx, `SELECT kind, outcome, from_day::text, to_day::text FROM sync_runs
			WHERE user_id = $1 AND provider = 'gcal' ORDER BY started_at, id`, uid)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []run
		for rows.Next() {
			var r run
			if err := rows.Scan(&r.kind, &r.outcome, &r.from, &r.to); err != nil {
				t.Fatal(err)
			}
			out = append(out, r)
		}
		return out
	}
	at := func(d time.Duration) {
		t.Helper()
		clock.set(gcalNow.Add(d))
		if err := s.RunDue(ctx); err != nil {
			t.Fatalf("RunDue at +%v: %v", d, err)
		}
	}

	at(0)
	at(14 * time.Minute)
	if got := runs(); len(got) != 1 {
		t.Fatalf("after t and t+14m: %d runs, want 1", len(got))
	}
	at(15 * time.Minute)
	got := runs()
	if len(got) != 2 {
		t.Fatalf("after t+15m: %d runs, want 2", len(got))
	}
	for i, r := range got {
		if r != (run{"window", "ok", "2026-12-14", "2026-12-16"}) {
			t.Errorf("run %d: %+v, want window ok 2026-12-14 to 2026-12-16", i, r)
		}
	}
	if n := len(e.blocks(t, uid)); n != 3 {
		t.Errorf("%d busy rows, want 3", n)
	}

	e.google.setReply(500, "")
	at(30 * time.Minute)
	if got := runs(); len(got) != 3 || got[2].outcome != "failed" {
		t.Errorf("after a 500 at t+30m: %+v, want a 3rd run, failed", got)
	}

	if err := e.st.Users.Delete(ctx, uid); err != nil {
		t.Fatal(err)
	}
	for _, tb := range []string{"connections", "busy_blocks", "oauth_states", "sync_runs", "raw_payloads"} {
		if n := e.count(t, `SELECT count(*) FROM `+tb+` WHERE user_id = $1`, uid); n != 0 {
			t.Errorf("after delete: %d rows in %s, want 0", n, tb)
		}
	}
	checkGCalLogs(t, logs, uid, access, refresh, tokenOf(uid))
}
