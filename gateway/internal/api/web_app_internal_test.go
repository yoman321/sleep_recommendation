package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

// G4 and G5 (plans/web-app.md).

// G5: handleSelf takes exactly the four /v1/me routes and panics for anything else.
func TestHandleSelfOnlyFour(t *testing.T) {
	s := &Server{mux: http.NewServeMux()}
	nop := func(http.ResponseWriter, *http.Request, string) {}
	for _, p := range []string{"GET /v1/me", "GET /v1/me/login", "POST /v1/me/logout", "POST /v1/me/password"} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("handleSelf(%q) panicked: %v", p, r)
				}
			}()
			s.handleSelf(p, nop)
		}()
	}
	for _, p := range []string{"POST /v1/me", "GET /v1/me/x", "POST /v1/me/login", "GET /v1/other"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("handleSelf(%q) did not panic", p)
				}
			}()
			s.handleSelf(p, nop)
		}()
	}
}

// G4: with every hash slot taken, change password answers 429 and changes nothing.
func TestChangePasswordSlots(t *testing.T) {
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
	st := store.New(pool)
	fm := &recMail{}
	s := newServer(st, Config{Mail: fm})
	srv := httptest.NewServer(withMiddleware(s.mux))
	t.Cleanup(srv.Close)

	post := func(path, token string, body map[string]string) (int, []byte) {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out bytes.Buffer
		out.ReadFrom(resp.Body)
		return resp.StatusCode, out.Bytes()
	}

	addr := "g4-" + uuid.NewString() + "@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM auth_emails WHERE email = $1`, addr) })
	const pw = "g4-password-1"
	if sc, b := post("/v1/auth/signup", "", map[string]string{"email": addr}); sc != 202 {
		t.Fatalf("signup: %d %s", sc, b)
	}
	sc, b := post("/v1/auth/verify", "", map[string]string{"email": addr, "code": fm.lastCode(t), "password": pw})
	var v struct {
		Token  string `json:"token"`
		UserID string `json:"user_id"`
	}
	if sc != 200 || json.Unmarshal(b, &v) != nil {
		t.Fatalf("verify: %d %s", sc, b)
	}
	t.Cleanup(func() { _ = st.Users.Delete(context.Background(), v.UserID) })
	if _, err := pool.Exec(ctx, `UPDATE user_logins SET failed_logins = 2 WHERE user_id = $1`, v.UserID); err != nil {
		t.Fatal(err)
	}

	type snapshot struct {
		hash         string
		failed, live int
	}
	state := func() snapshot {
		t.Helper()
		var sn snapshot
		if err := pool.QueryRow(ctx, `
			SELECT encode(password_hash, 'hex'), failed_logins,
				(SELECT count(*) FROM api_tokens WHERE user_id = $1 AND revoked_at IS NULL)
			FROM user_logins WHERE user_id = $1`, v.UserID).Scan(&sn.hash, &sn.failed, &sn.live); err != nil {
			t.Fatal(err)
		}
		return sn
	}
	before := state()

	for i := 0; i < cap(s.hashSlots); i++ {
		s.hashSlots <- struct{}{}
	}
	for _, cur := range []string{pw, "wrong-password-x"} {
		sc, b := post("/v1/me/password", v.Token, map[string]string{"current_password": cur, "new_password": "g4-new-password"})
		if sc != 429 || !strings.Contains(string(b), `"rate_limited"`) {
			t.Errorf("change password (current %q) with every slot taken: status %d body %s, want 429 rate_limited", cur, sc, b)
		}
	}
	if after := state(); after != before {
		t.Errorf("hash, failed_logins, live tokens: before %+v, after %+v; want unchanged", before, after)
	}
	for i := 0; i < cap(s.hashSlots); i++ {
		<-s.hashSlots
	}
}
