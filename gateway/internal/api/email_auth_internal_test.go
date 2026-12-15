package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/mail"
	"sleepplanner/gateway/internal/store"
)

// G13 (unit half) and G18 (plans/email-auth.md).

// G13: handleAuth takes the five /v1/auth/ routes and panics for anything else.
func TestHandleAuthOnlyFive(t *testing.T) {
	s := &Server{mux: http.NewServeMux()}
	nop := func(http.ResponseWriter, *http.Request) {}
	for _, p := range []string{"POST /v1/auth/signup", "POST /v1/auth/verify", "POST /v1/auth/login", "POST /v1/auth/forgot", "POST /v1/auth/reset"} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("handleAuth(%q) panicked: %v", p, r)
				}
			}()
			s.handleAuth(p, nop)
		}()
	}
	for _, p := range []string{"GET /v1/users/{userID}", "POST /v1/auth/other", "GET /v1/auth/login", "POST /v1/me"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("handleAuth(%q) did not panic", p)
				}
			}()
			s.handleAuth(p, nop)
		}()
	}
}

type recMail struct {
	mu   sync.Mutex
	msgs []mail.Message
}

func (f *recMail) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, m)
	return nil
}

var codeRE = regexp.MustCompile(`[0-9]{6}`)

func (f *recMail) lastCode(t *testing.T) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.msgs) == 0 {
		t.Fatal("no mail sent")
	}
	c := codeRE.FindString(f.msgs[len(f.msgs)-1].Body)
	if c == "" {
		t.Fatalf("no code in %q", f.msgs[len(f.msgs)-1].Body)
	}
	return c
}

// G18: with every hash slot taken, login, verify and reset answer one 429
// and read or change nothing.
func TestHashSlots(t *testing.T) {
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
	if cap(s.hashSlots) != 4 {
		t.Fatalf("hash slots: %d, want 4", cap(s.hashSlots))
	}
	srv := httptest.NewServer(withMiddleware(s.mux))
	t.Cleanup(srv.Close)

	post := func(path string, body map[string]string) (int, []byte) {
		t.Helper()
		b, _ := json.Marshal(body)
		resp, err := http.Post(srv.URL+path, "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out bytes.Buffer
		out.ReadFrom(resp.Body)
		return resp.StatusCode, out.Bytes()
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}

	addr := "g18-" + uuid.NewString() + "@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM auth_emails WHERE email = $1`, addr) })
	const pw = "g18-password"
	if st, b := post("/v1/auth/signup", map[string]string{"email": addr}); st != 202 {
		t.Fatalf("signup: %d %s", st, b)
	}
	sc, b := post("/v1/auth/verify", map[string]string{"email": addr, "code": fm.lastCode(t), "password": pw})
	var v struct {
		UserID string `json:"user_id"`
	}
	if sc != 200 || json.Unmarshal(b, &v) != nil {
		t.Fatalf("verify: %d %s", sc, b)
	}
	t.Cleanup(func() { _ = st.Users.Delete(context.Background(), v.UserID) })
	if _, err := pool.Exec(ctx, `UPDATE auth_emails SET created_at = created_at - interval '61 seconds' WHERE email = $1`, addr); err != nil {
		t.Fatal(err)
	}
	if sc, b := post("/v1/auth/forgot", map[string]string{"email": addr}); sc != 202 {
		t.Fatalf("forgot: %d %s", sc, b)
	}
	resetCode := fm.lastCode(t)
	if _, err := pool.Exec(ctx, `UPDATE user_logins SET failed_logins = 2 WHERE user_id = $1`, v.UserID); err != nil {
		t.Fatal(err)
	}

	state := func() [3]int {
		return [3]int{
			count(`SELECT failed_logins FROM user_logins WHERE user_id = $1`, v.UserID),
			count(`SELECT tries FROM auth_emails WHERE email = $1 AND kind = 'reset' ORDER BY created_at DESC LIMIT 1`, addr),
			count(`SELECT count(*) FROM api_tokens WHERE user_id = $1`, v.UserID),
		}
	}
	before := state()

	for i := 0; i < 4; i++ {
		s.hashSlots <- struct{}{}
	}
	var first []byte
	for _, c := range []struct {
		path string
		body map[string]string
	}{
		{"/v1/auth/login", map[string]string{"email": addr, "password": pw}},
		{"/v1/auth/verify", map[string]string{"email": addr, "code": "000000", "password": pw}},
		{"/v1/auth/reset", map[string]string{"email": addr, "code": resetCode, "password": "g18-new-password"}},
	} {
		sc, b := post(c.path, c.body)
		if sc != 429 || !strings.Contains(string(b), `"rate_limited"`) {
			t.Errorf("%s with every slot taken: status %d body %s, want 429 rate_limited", c.path, sc, b)
		}
		if first == nil {
			first = b
		} else if !bytes.Equal(b, first) {
			t.Errorf("%s: body %q differs from the first 429's %q", c.path, b, first)
		}
	}
	if after := state(); after != before {
		t.Errorf("failed_logins, reset tries, token count: before %v, after %v; want unchanged", before, after)
	}

	for i := 0; i < 4; i++ {
		<-s.hashSlots
	}
	if sc, b := post("/v1/auth/login", map[string]string{"email": addr, "password": pw}); sc != 200 {
		t.Errorf("login with the slots free: status %d body %s, want 200", sc, b)
	}
}
