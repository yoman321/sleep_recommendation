package api_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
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
	"github.com/jackc/pgx/v5"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/cli"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

// Gates for plans/api-auth.md: G2 to G8, G11, G12.

// newTokenUser makes a user and one API token for it through the store. The
// user, and so its tokens, are deleted at the end.
func newTokenUser(t *testing.T, st *store.Store, in store.UserInput) (id, token string) {
	t.Helper()
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	u, err := st.Users.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Users.Delete(context.Background(), u.ID) })
	token, _ = newToken(t, st, u.ID)
	return u.ID, token
}

// userTokens maps a user id to an API token for it, for helpers that are
// given only the id (the Oura envs' sync and authorize calls).
var userTokens sync.Map

// addToken makes a token for the user and keeps it in userTokens.
func addToken(t *testing.T, st *store.Store, userID string) {
	t.Helper()
	tok, _ := newToken(t, st, userID)
	userTokens.Store(userID, tok)
}

// tokenOf is the token addToken kept for the user, or "".
func tokenOf(userID string) string {
	tok, _ := userTokens.Load(userID)
	s, _ := tok.(string)
	return s
}

// newToken makes one more API token for the user and returns it and its row id.
func newToken(t *testing.T, st *store.Store, userID string) (token, id string) {
	t.Helper()
	token, hash, err := auth.NewAPIToken()
	if err != nil {
		t.Fatalf("NewAPIToken: %v", err)
	}
	row, err := st.APITokens.Create(context.Background(), store.APITokenInput{UserID: userID, Name: "gate"}, hash)
	if err != nil {
		t.Fatalf("APITokens.Create: %v", err)
	}
	return token, row.ID
}

// tokenHash is sha256(token), worked out here so the gates do not trust the code under test.
func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// send makes one request without following redirects. authz is the whole
// Authorization header; "" sends none.
func send(t *testing.T, method, url, authz, body string) (int, http.Header, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if authz != "" {
		req.Header.Set("Authorization", authz)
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

// rawGetAuth is rawGet with the token sent as Bearer.
func rawGetAuth(t *testing.T, url, token string) (int, http.Header, []byte) {
	t.Helper()
	return send(t, http.MethodGet, url, "Bearer "+token, "")
}

func errorMessage(body []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return e.Error.Message
}

// resources and a valid create body for each (TestCRUD's).
var resources = []struct{ name, body string }{
	{"connections", `{"provider": "oura", "scopes": ["daily"]}`},
	{"sleep-sessions", `{"source": "oura", "source_id": "g-s", "day": "2026-12-11", "start_at": "2026-12-11T04:10:00Z", "end_at": "2026-12-11T11:40:00Z", "tz": "UTC"}`},
	{"workouts", `{"source": "whoop", "source_id": "g-w", "sport": "running", "start_at": "2026-12-11T22:00:00Z", "end_at": "2026-12-11T23:00:00Z", "tz": "UTC"}`},
	{"busy-blocks", `{"source": "gcal", "source_id": "g-b", "start_at": "2026-12-12T13:30:00Z", "end_at": "2026-12-12T14:00:00Z", "tz": "UTC"}`},
	{"daily-scores", `{"source": "oura", "source_id": "g-d", "day": "2026-12-11", "kind": "sleep", "score": 82}`},
	{"manual-logs", `{"source": "dashboard", "source_id": "g-m", "kind": "caffeine", "occurred_at": "2026-12-11T20:00:00Z", "tz": "UTC", "value": 80}`},
	{"nights", `{"day": "2026-12-11", "label_version": "1.0"}`},
	{"recommendations", `{"night": "2026-12-12", "engine_version": "rules-1.0", "confidence": "moderate", "plan": {"bedtime_target": "22:45"}}`},
}

type route struct{ method, path, body string }

// userRoutes lists the 48 protected routes for user uid, with valid bodies.
// Item routes use rowIDs[resource], or a random id when there is none.
// DELETE of the user comes last.
func userRoutes(uid string, rowIDs map[string]string) []route {
	u := "/v1/users/" + uid
	var rs []route
	for _, res := range resources {
		coll := u + "/" + res.name
		item := coll + "/" + uuid.NewString()
		if id, ok := rowIDs[res.name]; ok {
			item = coll + "/" + id
		}
		rs = append(rs,
			route{"POST", coll, res.body}, route{"GET", coll, ""},
			route{"GET", item, ""}, route{"PUT", item, res.body}, route{"DELETE", item, ""})
	}
	return append(rs,
		route{"GET", u + "/connections/oura/authorize", ""},
		route{"POST", u + "/connections/oura/sync", ""},
		route{"GET", u + "/nights/2026-12-11/detail", ""},
		route{"GET", u + "/time-series?metric=heart_rate&from=2026-12-10&to=2026-12-11", ""},
		route{"GET", u + "/provider-documents?type=daily_sleep", ""},
		route{"GET", u, ""},
		route{"PUT", u, `{"display_name": "changed"}`},
		route{"DELETE", u, ""},
	)
}

// ownedCounts counts the user's row in users and their rows in every table with a user_id.
func ownedCounts(t *testing.T, st *store.Store, uid string) map[string]int {
	t.Helper()
	ctx := context.Background()
	rows, err := st.Pool.Query(ctx, `SELECT DISTINCT table_name FROM information_schema.columns
		WHERE table_schema = 'public' AND column_name = 'user_id' ORDER BY table_name`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	count := func(key, sql string) {
		var n int
		if err := st.Pool.QueryRow(ctx, sql, uid).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		out[key] = n
	}
	count("users", `SELECT count(*) FROM users WHERE id = $1`)
	for _, tb := range tables {
		count(tb, `SELECT count(*) FROM `+pgx.Identifier{tb}.Sanitize()+` WHERE user_id = $1`)
	}
	return out
}

func check401(t *testing.T, what string, status int, hdr http.Header, body []byte) {
	t.Helper()
	if status != 401 || errorCode(body) != "unauthorized" || !strings.HasPrefix(hdr.Get("WWW-Authenticate"), "Bearer") {
		t.Errorf("%s: status %d code %q WWW-Authenticate %q, want 401 unauthorized Bearer; body %s",
			what, status, errorCode(body), hdr.Get("WWW-Authenticate"), body)
	}
}

// G2: every protected route answers 401 without a token, and changes nothing.
func TestAuthAllRoutesNeedToken(t *testing.T) {
	plain := newTestServer(t)
	oenv := newOuraEnv(t, nil)
	for _, s := range []struct {
		name, url string
		st        *store.Store
	}{{"plain", plain.URL, seedStore(t)}, {"oura", oenv.srv.URL, oenv.st}} {
		t.Run(s.name, func(t *testing.T) {
			uid, _ := newTokenUser(t, s.st, store.UserInput{DisplayName: "g2"})
			before := ownedCounts(t, s.st, uid)
			routes := userRoutes(uid, nil)
			if len(routes) != 48 {
				t.Fatalf("%d routes, want 48", len(routes))
			}
			for _, r := range routes {
				status, hdr, body := send(t, r.method, s.url+r.path, "", r.body)
				check401(t, r.method+" "+r.path, status, hdr, body)
			}
			status, hdr, body := send(t, "GET", s.url+"/v1/users/not-a-uuid", "", "")
			check401(t, "GET /v1/users/not-a-uuid", status, hdr, body)
			if after := ownedCounts(t, s.st, uid); !maps.Equal(before, after) {
				t.Errorf("rows changed: before %v, after %v", before, after)
			}
		})
	}
}

// G3: one 401, byte for byte, whatever is wrong with the token.
func TestAuthOne401(t *testing.T) {
	srv := newTestServer(t)
	st := seedStore(t)
	ctx := context.Background()
	uid, tok := newTokenUser(t, st, store.UserInput{DisplayName: "g3"})
	revoked, revokedID := newToken(t, st, uid)
	if err := st.APITokens.Revoke(ctx, revokedID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	expired, _ := newToken(t, st, uid)
	if _, err := st.Pool.Exec(ctx, `UPDATE api_tokens SET created_at = now() - interval '90 days' WHERE token_hash = $1`, tokenHash(expired)); err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	unknown := "slp_" + base64.RawURLEncoding.EncodeToString(raw)

	path := srv.URL + "/v1/users/" + uid
	if status, _, body := send(t, "GET", path, "Bearer "+tok, ""); status != 200 {
		t.Fatalf("the good token: status %d, want 200; body %s", status, body)
	}
	var first []byte
	for _, c := range []struct{ what, url, authz string }{
		{"no header", path, ""},
		{"Basic scheme", path, "Basic x"},
		{"Bearer alone", path, "Bearer"},
		{"three fields", path, "Bearer " + tok + " x"},
		{"unknown token", path, "Bearer " + unknown},
		{"revoked token", path, "Bearer " + revoked},
		{"expired token", path, "Bearer " + expired},
		{"token only in the query", path + "?access_token=" + url.QueryEscape(tok), ""},
	} {
		status, hdr, body := send(t, "GET", c.url, c.authz, "")
		check401(t, c.what, status, hdr, body)
		if first == nil {
			first = body
		} else if !bytes.Equal(body, first) {
			t.Errorf("%s: body %q differs from the first 401's %q", c.what, body, first)
		}
	}
}

// G4: a token on another person's routes answers 404 like an unknown id, and changes nothing.
func TestAuthOtherPerson404(t *testing.T) {
	srv := newTestServer(t)
	st := seedStore(t)
	a, atok := newTokenUser(t, st, store.UserInput{DisplayName: "g4-a"})
	b, btok := newTokenUser(t, st, store.UserInput{DisplayName: "g4-b"})

	bc := client{t: t, base: srv.URL, token: btok}
	rowIDs := map[string]string{}
	for _, res := range resources {
		rowIDs[res.name] = bc.must(201, "POST", "/v1/users/"+b+"/"+res.name, res.body)["id"].(string)
	}

	status, _, unknownBody := send(t, "GET", srv.URL+"/v1/users/"+uuid.NewString(), "Bearer "+atok, "")
	if status != 404 {
		t.Fatalf("an unknown id: status %d, want 404; body %s", status, unknownBody)
	}
	before := ownedCounts(t, st, b)
	routes := userRoutes(b, rowIDs)
	if len(routes) != 48 {
		t.Fatalf("%d routes, want 48", len(routes))
	}
	for _, r := range routes {
		status, _, body := send(t, r.method, srv.URL+r.path, "Bearer "+atok, r.body)
		if status != 404 || !bytes.Equal(body, unknownBody) {
			t.Errorf("%s %s with A's token: status %d body %q, want 404 %q", r.method, r.path, status, body, unknownBody)
		}
	}
	if after := ownedCounts(t, st, b); !maps.Equal(before, after) {
		t.Errorf("B's rows changed: before %v, after %v", before, after)
	}

	upper := "/v1/users/" + strings.ToUpper(a)
	for _, p := range []string{upper, upper + "/workouts"} {
		if status, _, body := send(t, "GET", srv.URL+p, "Bearer "+atok, ""); status != 200 {
			t.Errorf("GET %s (own id in upper case): status %d, want 200; body %s", p, status, body)
		}
	}
}

// G5 (regression guard): the public routes stay public.
func TestAuthPublicRoutes(t *testing.T) {
	env := newOuraEnv(t, nil)
	a, atok := newTokenUser(t, env.st, store.UserInput{DisplayName: "g5-a"})
	b, _ := newTokenUser(t, env.st, store.UserInput{DisplayName: "g5-b"})

	if status, _, body := send(t, "GET", env.srv.URL+"/healthz", "", ""); status != 200 {
		t.Errorf("healthz with no header: status %d, want 200; body %s", status, body)
	}

	state, verifier := env.saveState(t, b, 10*time.Minute)
	code := "fixture-code-" + uuid.NewString()
	env.token.expect(code, verifier, strings.Join(ouraScopes, " "))
	status, _, body := rawGetAuth(t, env.srv.URL+callbackPath(url.Values{"code": {code}, "state": {state}}), atok)
	if status != 200 {
		t.Fatalf("callback with A's token in the header: status %d, want 200; body %s", status, body)
	}
	if nb, na := env.ouraConnections(t, b), env.ouraConnections(t, a); nb != 1 || na != 0 {
		t.Errorf("Oura connections: B %d, A %d; want 1, 0", nb, na)
	}
}

// G6: the authorize route needs the owner's token, and still answers 302.
func TestAuthAuthorize(t *testing.T) {
	env := newOuraEnv(t, nil)
	_, atok := newTokenUser(t, env.st, store.UserInput{DisplayName: "g6-a"})
	b, btok := newTokenUser(t, env.st, store.UserInput{DisplayName: "g6-b"})
	states := func() int { return env.count(t, `SELECT count(*) FROM oauth_states WHERE user_id = $1`, b) }
	path := env.srv.URL + authorizePath(b)

	status, hdr, body := send(t, "GET", path, "", "")
	check401(t, "authorize with no header", status, hdr, body)
	if n := states(); n != 0 {
		t.Errorf("after the 401: %d states for B, want 0", n)
	}
	if status, _, body := rawGetAuth(t, path, atok); status != 404 {
		t.Errorf("authorize for B with A's token: status %d, want 404; body %s", status, body)
	}
	if n := states(); n != 0 {
		t.Errorf("after the 404: %d states for B, want 0", n)
	}
	status, hdr, body = rawGetAuth(t, path, btok)
	if status != 302 || hdr.Get("Location") == "" {
		t.Errorf("authorize with B's token: status %d Location %q, want 302 and a Location; body %s", status, hdr.Get("Location"), body)
	}
	if n := states(); n != 1 {
		t.Errorf("after the 302: %d states for B, want 1", n)
	}
}

// G7: no route creates or lists users.
func TestAuthUsersRoutesGone(t *testing.T) {
	srv := newTestServer(t)
	st := seedStore(t)
	_, tok := newTokenUser(t, st, store.UserInput{DisplayName: "g7"})
	name := "g7-new-" + uuid.NewString()
	t.Cleanup(func() { _, _ = st.Pool.Exec(context.Background(), `DELETE FROM users WHERE display_name = $1`, name) })

	status, _, body := send(t, "POST", srv.URL+"/v1/users", "Bearer "+tok, `{"display_name": "`+name+`"}`)
	if status != 404 || errorMessage(body) != "no such route" {
		t.Errorf("POST /v1/users: status %d message %q, want 404 \"no such route\"", status, errorMessage(body))
	}
	var n int
	if err := st.Pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE display_name = $1`, name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("POST /v1/users made %d users, want 0", n)
	}
	status, _, body = send(t, "GET", srv.URL+"/v1/users", "Bearer "+tok, "")
	if status != 404 || errorMessage(body) != "no such route" {
		t.Errorf("GET /v1/users: status %d message %q, want 404 \"no such route\"", status, errorMessage(body))
	}
}

// G8: revoking one token, then deleting the user.
func TestAuthRevokeAndDelete(t *testing.T) {
	srv := newTestServer(t)
	st := seedStore(t)
	ctx := context.Background()
	u, t1 := newTokenUser(t, st, store.UserInput{DisplayName: "g8"})
	t2, _ := newToken(t, st, u)
	other, _ := newTokenUser(t, st, store.UserInput{DisplayName: "g8-other"})
	tokensOf := func(id string) int {
		var n int
		if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM api_tokens WHERE user_id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	otherTokens := tokensOf(other)
	path := srv.URL + "/v1/users/" + u
	get := func(tok string) int {
		status, _, _ := rawGetAuth(t, path, tok)
		return status
	}

	if s1, s2 := get(t1), get(t2); s1 != 200 || s2 != 200 {
		t.Fatalf("before revoke: T1 %d, T2 %d; want 200, 200", s1, s2)
	}
	var id1 string
	if err := st.Pool.QueryRow(ctx, `SELECT id FROM api_tokens WHERE token_hash = $1`, tokenHash(t1)).Scan(&id1); err != nil {
		t.Fatal(err)
	}
	if err := st.APITokens.Revoke(ctx, id1); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if s1, s2 := get(t1), get(t2); s1 != 401 || s2 != 200 {
		t.Errorf("after revoking T1: T1 %d, T2 %d; want 401, 200", s1, s2)
	}
	var out bytes.Buffer
	if err := cli.Run(ctx, st, []string{"token", "list", "--user", u}, &out, io.Discard); err != nil {
		t.Errorf("token list: %v", err)
	} else {
		lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		revoked := 0
		for _, l := range lines {
			if f := strings.Split(l, "\t"); len(f) == 5 && f[4] != "-" {
				revoked++
			}
		}
		if len(lines) != 2 || revoked != 1 {
			t.Errorf("token list: %d lines, %d revoked; want 2, 1", len(lines), revoked)
		}
	}

	if status, _, body := send(t, "DELETE", path, "Bearer "+t2, ""); status != 204 {
		t.Fatalf("DELETE the user with T2: status %d, want 204; body %s", status, body)
	}
	if s := get(t2); s != 401 {
		t.Errorf("T2 after its user is deleted: %d, want 401", s)
	}
	if n := tokensOf(u); n != 0 {
		t.Errorf("%d api_tokens rows left for the deleted user, want 0", n)
	}
	if n := tokensOf(other); n != otherTokens {
		t.Errorf("the other user's tokens went from %d to %d", otherTokens, n)
	}
}

// secretForms is the token and every usual text form of its hash.
func secretForms(tok string) []string {
	h := tokenHash(tok)
	return []string{tok, hex.EncodeToString(h),
		base64.StdEncoding.EncodeToString(h), base64.RawStdEncoding.EncodeToString(h),
		base64.URLEncoding.EncodeToString(h), base64.RawURLEncoding.EncodeToString(h)}
}

// logLines parses captured JSON log lines.
func logLines(t *testing.T, text string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(text), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", l)
		}
		out = append(out, m)
	}
	return out
}

// G11: logs hold no token, hash or user id; the CLI writes no log lines.
func TestAuthLogs(t *testing.T) {
	srv := newTestServer(t)
	st := seedStore(t)
	ctx := context.Background()
	a, atok := newTokenUser(t, st, store.UserInput{DisplayName: "g11-a"})
	b, btok := newTokenUser(t, st, store.UserInput{DisplayName: "g11-b"})

	// A server whose pool is closed before the request, so the token lookup fails.
	pool, err := db.Open(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	dead := httptest.NewServer(api.NewServer(store.New(pool)))
	t.Cleanup(dead.Close)
	pool.Close()

	logs := captureLogs(t)
	if status, _, body := rawGetAuth(t, srv.URL+"/v1/users/"+a, atok); status != 200 {
		t.Errorf("own id: status %d, want 200; body %s", status, body)
	}
	if status, _, _ := send(t, "GET", srv.URL+"/v1/users/"+a, "", ""); status != 401 {
		t.Errorf("no header: status %d, want 401", status)
	}
	if status, _, _ := rawGetAuth(t, srv.URL+"/v1/users/"+b, atok); status != 404 {
		t.Errorf("other id: status %d, want 404", status)
	}
	goodForm := "slp_" + strings.Repeat("A", 43)
	if status, _, body := rawGetAuth(t, dead.URL+"/v1/users/"+a, goodForm); status != 500 || errorCode(body) != "internal" {
		t.Errorf("lookup on a closed pool: status %d code %q, want 500 internal", status, errorCode(body))
	}

	// CLI: create a user and a token, list, revoke. No log lines.
	beforeCLI := len(logs.String())
	run := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := cli.Run(ctx, st, args, &out, io.Discard); err != nil {
			t.Fatalf("cli %v: %v", args, err)
		}
		return strings.TrimSuffix(out.String(), "\n")
	}
	cu := run("user", "create", "--name", "g11-cli")
	t.Cleanup(func() { _ = st.Users.Delete(ctx, cu) })
	ctok := run("token", "create", "--user", cu)
	listed := run("token", "list", "--user", cu)
	run("token", "revoke", "--id", strings.Split(listed, "\t")[0])
	if n := len(logs.String()) - beforeCLI; n != 0 {
		t.Errorf("the CLI wrote %d bytes of log lines, want 0", n)
	}

	text := logs.String()
	var secrets []string
	for _, tok := range []string{atok, btok, ctok, goodForm} {
		secrets = append(secrets, secretForms(tok)...)
	}
	for _, s := range append(secrets, a, b, cu) {
		if strings.Contains(text, s) {
			t.Errorf("logs hold a token, a form of its hash, or a user id")
			break
		}
	}

	var saw401, sawFail bool
	for _, m := range logLines(t, text) {
		switch m["msg"] {
		case "request":
			keys := slices.Sorted(maps.Keys(m))
			if want := []string{"duration_ms", "level", "method", "msg", "pattern", "status", "time"}; !slices.Equal(keys, want) {
				t.Errorf("request line keys %v, want %v", keys, want)
			}
			if m["status"] == float64(401) {
				saw401 = true
				if m["pattern"] != "GET /v1/users/{userID}" {
					t.Errorf("401 line pattern %v, want GET /v1/users/{userID}", m["pattern"])
				}
			}
		case "token check failed":
			sawFail = true
			keys := slices.Sorted(maps.Keys(m))
			if want := []string{"err", "level", "method", "msg", "pattern", "time"}; !slices.Equal(keys, want) {
				t.Errorf("token check failed line keys %v, want %v", keys, want)
			}
		}
	}
	if !saw401 {
		t.Errorf("no request line with status 401")
	}
	if !sawFail {
		t.Errorf("no \"token check failed\" line for the lookup on a closed pool")
	}
}

// G12: a token stops working 90 days after it was made.
func TestAuthExpiry(t *testing.T) {
	srv := newTestServer(t)
	st := seedStore(t)
	ctx := context.Background()
	u, tok := newTokenUser(t, st, store.UserInput{DisplayName: "g12"})
	fresh, _ := newToken(t, st, u)
	path := srv.URL + "/v1/users/" + u
	_, _, want401 := send(t, "GET", path, "", "")

	setCreated := func(expr string) {
		t.Helper()
		if _, err := st.Pool.Exec(ctx, `UPDATE api_tokens SET created_at = `+expr+` WHERE token_hash = $1`, tokenHash(tok)); err != nil {
			t.Fatal(err)
		}
	}

	setCreated(`now() - interval '90 days'`)
	if status, _, body := rawGetAuth(t, path, tok); status != 401 || !bytes.Equal(body, want401) {
		t.Errorf("made 90 days ago: status %d body %q, want 401 %q", status, body, want401)
	}
	if _, err := st.APITokens.Lookup(ctx, tokenHash(tok)); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Lookup of a token made 90 days ago: %v, want ErrNotFound", err)
	}
	if status, _, _ := rawGetAuth(t, path, fresh); status != 200 {
		t.Errorf("a token made now: status %d, want 200", status)
	}

	setCreated(`now() - interval '90 days' + interval '1 minute'`)
	if status, _, body := rawGetAuth(t, path, tok); status != 200 {
		t.Errorf("made 1 minute short of 90 days ago: status %d, want 200; body %s", status, body)
	}
	if got, err := st.APITokens.Lookup(ctx, tokenHash(tok)); err != nil || got != u {
		t.Errorf("Lookup of a token 1 minute short of 90 days: %q, %v; want %q", got, err, u)
	}
	if status, _, _ := rawGetAuth(t, path, fresh); status != 200 {
		t.Errorf("a token made now: status %d, want 200", status)
	}
}
