package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http/httptest"
	"net/textproto"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/cli"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/mail"
	"sleepplanner/gateway/internal/store"
)

// Gates for plans/email-auth.md: G6 to G16 (G13's HTTP half). A fake
// mail.Sender records each message. Time moves by changing created_at,
// expires_at or locked_until in SQL; nothing sleeps.

// --- helpers --------------------------------------------------------------------

type fakeMail struct {
	mu   sync.Mutex
	msgs []mail.Message
	err  error // returned by every Send, after the message is recorded
}

func (f *fakeMail) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, m)
	return f.err
}

// to is every message sent to addr (compared lowercase).
func (f *fakeMail) to(addr string) []mail.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []mail.Message
	for _, m := range f.msgs {
		if strings.EqualFold(m.To, addr) {
			out = append(out, m)
		}
	}
	return out
}

var sixDigits = regexp.MustCompile(`(^|[^0-9])([0-9]{6})([^0-9]|$)`)

// codeIn is the 6-digit code in a message body, or "" when there is none.
func codeIn(t *testing.T, m mail.Message) string {
	t.Helper()
	all := sixDigits.FindAllStringSubmatch(m.Body, -1)
	if len(all) > 1 {
		t.Fatalf("body holds %d six-digit numbers, want at most 1: %q", len(all), m.Body)
	}
	if len(all) == 0 {
		return ""
	}
	return all[0][2]
}

type authEnv struct {
	srv  *httptest.Server
	st   *store.Store
	mail *fakeMail
}

// newAuthEnv serves the API with sender as its mail (nil: mail off), with the
// per-IP limits off: these tests sign in far past the burst (plans/public-api.md, D2).
func newAuthEnv(t *testing.T, sender mail.Sender) *authEnv {
	t.Helper()
	newTestServer(t) // skips without TEST_DATABASE_URL; applies the migrations
	st := seedStore(t)
	srv := httptest.NewServer(api.NewServerWithConfig(st, api.Config{Mail: sender, RateLimitOff: true}))
	t.Cleanup(srv.Close)
	e := &authEnv{srv: srv, st: st}
	if f, ok := sender.(*fakeMail); ok {
		e.mail = f
	}
	return e
}

func newMailEnv(t *testing.T) *authEnv { return newAuthEnv(t, &fakeMail{}) }

func jsonBody(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// post sends a POST with no Authorization header.
func (e *authEnv) post(t *testing.T, path string, body any) (int, []byte) {
	t.Helper()
	status, _, b := send(t, "POST", e.srv.URL+path, "", jsonBody(body))
	return status, b
}

// newEmail is a fresh address with upper-case letters; its auth_emails rows
// go at the end.
func (e *authEnv) newEmail(t *testing.T, prefix string) string {
	t.Helper()
	addr := prefix + "-" + uuid.NewString() + "@Example.com"
	t.Cleanup(func() {
		_, _ = e.st.Pool.Exec(context.Background(), `DELETE FROM auth_emails WHERE email = $1`, strings.ToLower(addr))
	})
	return addr
}

func (e *authEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.st.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (e *authEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.st.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// age moves every mail of addr 61 seconds back, past the one-a-minute limit.
func (e *authEnv) age(t *testing.T, addr string) {
	t.Helper()
	e.exec(t, `UPDATE auth_emails SET created_at = created_at - interval '61 seconds' WHERE email = $1`, strings.ToLower(addr))
}

// lastCode is the code in the newest message to addr.
func (e *authEnv) lastCode(t *testing.T, addr string) string {
	t.Helper()
	msgs := e.mail.to(addr)
	if len(msgs) == 0 {
		t.Fatalf("no mail to %s", addr)
	}
	c := codeIn(t, msgs[len(msgs)-1])
	if c == "" {
		t.Fatalf("the newest mail to %s holds no code: %q", addr, msgs[len(msgs)-1].Body)
	}
	return c
}

func (e *authEnv) signup(t *testing.T, addr, name string) string {
	t.Helper()
	if status, b := e.post(t, "/v1/auth/signup", map[string]string{"email": addr, "display_name": name, "timezone": "America/Toronto"}); status != 202 {
		t.Fatalf("signup %s: status %d, want 202; body %s", addr, status, b)
	}
	return e.lastCode(t, addr)
}

func (e *authEnv) forgot(t *testing.T, addr string) {
	t.Helper()
	if status, b := e.post(t, "/v1/auth/forgot", map[string]string{"email": addr}); status != 202 {
		t.Fatalf("forgot %s: status %d, want 202; body %s", addr, status, b)
	}
}

type tokenAnswer struct {
	Token     string `json:"token"`
	UserID    string `json:"user_id"`
	ExpiresAt string `json:"expires_at"`
}

// tokenCall posts body to path and wants 200 with a token answer.
func (e *authEnv) tokenCall(t *testing.T, path string, body any) tokenAnswer {
	t.Helper()
	status, b := e.post(t, path, body)
	if status != 200 {
		t.Fatalf("%s: status %d, want 200; body %s", path, status, b)
	}
	var a tokenAnswer
	if err := json.Unmarshal(b, &a); err != nil || a.Token == "" || a.UserID == "" {
		t.Fatalf("%s: answer %s, want token and user_id", path, b)
	}
	return a
}

// account signs addr up and verifies it, and deletes the user at the end.
func (e *authEnv) account(t *testing.T, addr, name, pw string) tokenAnswer {
	t.Helper()
	code := e.signup(t, addr, name)
	a := e.tokenCall(t, "/v1/auth/verify", map[string]string{"email": addr, "code": code, "password": pw})
	t.Cleanup(func() { _ = e.st.Users.Delete(context.Background(), a.UserID) })
	return a
}

// setEmail runs the CLI's user set-email.
func setEmail(t *testing.T, st *store.Store, userID, addr string) error {
	t.Helper()
	var out, errOut bytes.Buffer
	err := cli.Run(context.Background(), st, []string{"user", "set-email", "--user", userID, "--email", addr}, &out, &errOut)
	if out.Len() != 0 {
		t.Errorf("user set-email wrote %q to stdout, want nothing", out.String())
	}
	return err
}

// storeUser makes a user through the store, with no token, deleted at the end.
func storeUser(t *testing.T, st *store.Store, name string) string {
	t.Helper()
	in := store.UserInput{DisplayName: name}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	u, err := st.Users.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Users.Delete(context.Background(), u.ID) })
	return u.ID
}

func meStatus(t *testing.T, e *authEnv, token string) int {
	t.Helper()
	status, _, _ := rawGetAuth(t, e.srv.URL+"/v1/me", token)
	return status
}

// wrongCode is a 6-digit code that is not c.
func wrongCode(c string) string {
	var n int
	fmt.Sscanf(c, "%d", &n)
	return fmt.Sprintf("%06d", (n+1)%1000000)
}

const pw1 = "first-password-1"
const pw2 = "second-password-2"

// --- G6: the happy path ----------------------------------------------------------

func TestEmailAuthHappyPath(t *testing.T) {
	e := newMailEnv(t)
	addr := e.newEmail(t, "G6")
	name := "g6-" + uuid.NewString()

	if status, b := e.post(t, "/v1/auth/signup", map[string]string{"email": addr, "display_name": name, "timezone": "America/Toronto"}); status != 202 || string(b) != "{\"status\":\"accepted\"}\n" {
		t.Fatalf("signup: status %d body %q, want 202 {\"status\":\"accepted\"}", status, b)
	}
	msgs := e.mail.to(addr)
	if len(msgs) != 1 || msgs[0].To != strings.ToLower(addr) {
		t.Fatalf("mails to %s: %d %+v, want 1 to the lowercase address", addr, len(msgs), msgs)
	}
	code := codeIn(t, msgs[0])
	if code == "" {
		t.Fatalf("the mail holds no 6-digit code: %q", msgs[0].Body)
	}
	if n := e.count(t, `SELECT count(*) FROM users WHERE display_name = $1`, name); n != 0 {
		t.Errorf("%d users after signup, want 0 (made only at verify)", n)
	}

	v := e.tokenCall(t, "/v1/auth/verify", map[string]string{"email": addr, "code": code, "password": pw1})
	t.Cleanup(func() { _ = e.st.Users.Delete(context.Background(), v.UserID) })
	if len(v.Token) != 47 || !strings.HasPrefix(v.Token, "slp_") {
		t.Errorf("verify token %q: %d chars, want 47 starting slp_", v.Token, len(v.Token))
	}
	status, _, b := rawGetAuth(t, e.srv.URL+"/v1/me", v.Token)
	var me store.User
	if status != 200 || json.Unmarshal(b, &me) != nil || me.ID != v.UserID || me.DisplayName != name || me.Timezone != "America/Toronto" {
		t.Errorf("/v1/me: status %d body %s; want 200, id %s, name %s, zone America/Toronto", status, b, v.UserID, name)
	}

	l := e.tokenCall(t, "/v1/auth/login", map[string]string{"email": strings.ToUpper(addr), "password": pw1})
	if l.UserID != v.UserID || l.Token == v.Token {
		t.Errorf("login: user %s token %q; want user %s and a new token", l.UserID, l.Token, v.UserID)
	}
	for _, tok := range []string{v.Token, l.Token} {
		if s := meStatus(t, e, tok); s != 200 {
			t.Errorf("/v1/me with %s token: status %d, want 200", tok[:8], s)
		}
	}
}

// --- G7: no enumeration -----------------------------------------------------------

func TestEmailAuthNoEnumeration(t *testing.T) {
	e := newMailEnv(t)
	taken := e.newEmail(t, "g7-taken")
	e.account(t, taken, "g7-"+uuid.NewString(), pw1)
	e.age(t, taken)
	fresh := e.newEmail(t, "g7-fresh")
	low := strings.ToLower(taken)
	signupRows := func() int {
		return e.count(t, `SELECT count(*) FROM auth_emails WHERE email = $1 AND kind = 'signup'`, low)
	}

	signupsBefore, takenBefore := signupRows(), len(e.mail.to(taken))
	s1, b1 := e.post(t, "/v1/auth/signup", map[string]string{"email": taken})
	s2, b2 := e.post(t, "/v1/auth/signup", map[string]string{"email": fresh})
	if s1 != 202 || s2 != 202 || !bytes.Equal(b1, b2) {
		t.Errorf("signup taken: %d %q; new: %d %q; want 202 and the same bytes", s1, b1, s2, b2)
	}
	if got := e.mail.to(taken); len(got) != takenBefore+1 || codeIn(t, got[len(got)-1]) != "" {
		t.Errorf("signup for a taken email: %d new mails, want 1 with no code", len(got)-takenBefore)
	}
	if got := e.mail.to(fresh); len(got) != 1 || codeIn(t, got[0]) == "" {
		t.Errorf("signup for a new email: %d mails, want 1 with a code", len(got))
	}
	if n := signupRows(); n != signupsBefore {
		t.Errorf("signup rows for the taken email: %d, want %d (no new one)", n, signupsBefore)
	}

	e.age(t, taken)
	unknown := e.newEmail(t, "g7-unknown")
	takenBefore = len(e.mail.to(taken))
	s3, b3 := e.post(t, "/v1/auth/forgot", map[string]string{"email": unknown})
	s4, b4 := e.post(t, "/v1/auth/forgot", map[string]string{"email": taken})
	if s3 != 202 || s4 != 202 || !bytes.Equal(b3, b4) || !bytes.Equal(b3, b1) {
		t.Errorf("forgot unknown: %d %q; known: %d %q; want 202 and the signup bytes %q", s3, b3, s4, b4, b1)
	}
	if got := e.mail.to(unknown); len(got) != 1 || codeIn(t, got[0]) != "" {
		t.Errorf("forgot for an unknown email: %d mails, want 1 with no code", len(got))
	}
	if got := e.mail.to(taken); len(got) != takenBefore+1 || codeIn(t, got[len(got)-1]) == "" {
		t.Errorf("forgot for a known email: %d new mails, want 1 with a code", len(got)-takenBefore)
	}

	locked := e.newEmail(t, "g7-locked")
	e.account(t, locked, "g7-"+uuid.NewString(), pw1)
	e.exec(t, `UPDATE user_logins SET locked_until = now() + interval '15 minutes' WHERE email = $1`, strings.ToLower(locked))
	nopw := e.newEmail(t, "g7-nopw")
	if err := setEmail(t, e.st, storeUser(t, e.st, "g7-nopw"), nopw); err != nil {
		t.Fatalf("user set-email: %v", err)
	}
	var first []byte
	for _, c := range []struct{ what, email, pw string }{
		{"unknown email", e.newEmail(t, "g7-none"), pw1},
		{"wrong password", taken, pw2},
		{"locked, right password", locked, pw1},
		{"no password yet", nopw, pw1},
	} {
		status, b := e.post(t, "/v1/auth/login", map[string]string{"email": c.email, "password": c.pw})
		if status != 401 || errorCode(b) != "invalid_login" {
			t.Errorf("login, %s: status %d body %s, want 401 invalid_login", c.what, status, b)
		}
		if first == nil {
			first = b
		} else if !bytes.Equal(b, first) {
			t.Errorf("login, %s: body %q differs from the first 401's %q", c.what, b, first)
		}
	}
}

// --- G8: codes --------------------------------------------------------------------

func TestEmailAuthCodes(t *testing.T) {
	e := newMailEnv(t)
	verify := func(addr, code string) (int, []byte) {
		return e.post(t, "/v1/auth/verify", map[string]string{"email": addr, "code": code, "password": pw1})
	}
	cleanupName := func(name string) {
		t.Cleanup(func() {
			_, _ = e.st.Pool.Exec(context.Background(), `DELETE FROM users WHERE display_name = $1`, name)
		})
	}
	var bad []byte
	want400 := func(what string, status int, b []byte) {
		t.Helper()
		if status != 400 || errorCode(b) != "invalid_code" {
			t.Errorf("%s: status %d body %s, want 400 invalid_code", what, status, b)
			return
		}
		if bad == nil {
			bad = b
		} else if !bytes.Equal(b, bad) {
			t.Errorf("%s: body %q differs from the first invalid_code body %q", what, b, bad)
		}
	}

	// Five wrong tries kill the code.
	a := e.newEmail(t, "g8-tries")
	ca := e.signup(t, a, "g8-tries")
	for i := 0; i < 5; i++ {
		s, b := verify(a, wrongCode(ca))
		want400(fmt.Sprintf("wrong code %d", i+1), s, b)
	}
	s, b := verify(a, ca)
	want400("the right code after 5 wrong", s, b)
	if n := e.count(t, `SELECT tries FROM auth_emails WHERE email = $1 AND kind = 'signup' ORDER BY created_at DESC LIMIT 1`, strings.ToLower(a)); n != 5 {
		t.Errorf("tries = %d, want 5", n)
	}

	// Expired.
	x := e.newEmail(t, "g8-expired")
	cx := e.signup(t, x, "g8-expired")
	e.exec(t, `UPDATE auth_emails SET expires_at = now() - interval '1 second' WHERE email = $1`, strings.ToLower(x))
	s, b = verify(x, cx)
	want400("an expired code", s, b)

	// Only the newest code counts; a used code is dead.
	nw := e.newEmail(t, "g8-newest")
	nameN := "g8-newest-" + uuid.NewString()
	cleanupName(nameN)
	older := e.signup(t, nw, nameN)
	var newer string
	for i := 0; i < 3 && (newer == "" || newer == older); i++ {
		e.age(t, nw)
		newer = e.signup(t, nw, nameN)
	}
	if newer == older {
		t.Fatalf("three new codes all equal the old one %s", older)
	}
	s, b = verify(nw, older)
	want400("the older code after a newer one", s, b)
	if s, b := verify(nw, newer); s != 200 {
		t.Errorf("the newer code: status %d, want 200; body %s", s, b)
	}
	s, b = verify(nw, newer)
	want400("the same code again", s, b)

	// Two verifies at once with one code: one user.
	two := e.newEmail(t, "g8-race")
	nameR := "g8-race-" + uuid.NewString()
	cleanupName(nameR)
	cr := e.signup(t, two, nameR)
	statuses := make([]int, 2)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i], _, _ = send(t, "POST", e.srv.URL+"/v1/auth/verify", "", jsonBody(map[string]string{"email": two, "code": cr, "password": pw1}))
		}()
	}
	wg.Wait()
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{200, 400}) {
		t.Errorf("two verifies at once: statuses %v, want [200 400]", statuses)
	}
	if n := e.count(t, `SELECT count(*) FROM users WHERE display_name = $1`, nameR); n != 1 {
		t.Errorf("%d users made, want 1", n)
	}

	// The address goes to another user between signup and verify.
	gone := e.newEmail(t, "g8-taken-meanwhile")
	nameG := "g8-gone-" + uuid.NewString()
	cleanupName(nameG)
	cg := e.signup(t, gone, nameG)
	if err := setEmail(t, e.st, storeUser(t, e.st, "g8-other"), gone); err != nil {
		t.Fatalf("user set-email: %v", err)
	}
	s, b = verify(gone, cg)
	want400("a signup code for an email taken meanwhile", s, b)
	if n := e.count(t, `SELECT count(*) FROM users WHERE display_name = $1`, nameG); n != 0 {
		t.Errorf("%d users made, want 0", n)
	}
}

// --- G9: send limits --------------------------------------------------------------

func TestEmailAuthSendLimits(t *testing.T) {
	e := newMailEnv(t)
	a := e.newEmail(t, "g9-a")
	low := strings.ToLower(a)
	rows := func() int { return e.count(t, `SELECT count(*) FROM auth_emails WHERE email = $1`, low) }

	e.signup(t, a, "g9")
	if s, b := e.post(t, "/v1/auth/signup", map[string]string{"email": a}); s != 202 {
		t.Fatalf("second signup: status %d, want 202; body %s", s, b)
	}
	if m, r := len(e.mail.to(a)), rows(); m != 1 || r != 1 {
		t.Errorf("two signups within 60 s: %d mails, %d rows; want 1, 1", m, r)
	}

	for i := 2; i <= 6; i++ {
		e.age(t, a)
		if s, b := e.post(t, "/v1/auth/signup", map[string]string{"email": a}); s != 202 {
			t.Fatalf("signup %d: status %d, want 202; body %s", i, s, b)
		}
	}
	if m, r := len(e.mail.to(a)), rows(); m != 5 || r != 5 {
		t.Errorf("six signups a minute apart: %d mails, %d rows; want 5, 5", m, r)
	}

	// All emails together: 100 an hour.
	hour := e.count(t, `SELECT count(*) FROM auth_emails WHERE created_at > now() - interval '1 hour'`)
	if hour > 99 {
		t.Fatalf("%d mails in the last hour already; the gate needs fewer than 100", hour)
	}
	fill := "g9-fill-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = e.st.Pool.Exec(context.Background(), `DELETE FROM auth_emails WHERE email LIKE $1`, fill+"%")
	})
	e.exec(t, `INSERT INTO auth_emails (email, kind) SELECT $1 || '-' || i || '@example.com', 'notice' FROM generate_series(1, $2::int) i`, fill, 99-hour)
	last := e.newEmail(t, "g9-hundredth")
	if s, _ := e.post(t, "/v1/auth/signup", map[string]string{"email": last}); s != 202 || len(e.mail.to(last)) != 1 {
		t.Errorf("the 100th mail of the hour: status %d, %d mails; want 202, 1", s, len(e.mail.to(last)))
	}
	over := e.newEmail(t, "g9-over")
	if s, _ := e.post(t, "/v1/auth/signup", map[string]string{"email": over}); s != 202 || len(e.mail.to(over)) != 0 {
		t.Errorf("the 101st mail of the hour: status %d, %d mails; want 202, 0", s, len(e.mail.to(over)))
	}
	if n := e.count(t, `SELECT count(*) FROM auth_emails WHERE email = $1`, strings.ToLower(over)); n != 0 {
		t.Errorf("%d rows for the 101st, want 0", n)
	}
}

// --- G10: the login lock ------------------------------------------------------------

func TestEmailAuthLock(t *testing.T) {
	e := newMailEnv(t)
	a := e.newEmail(t, "g10")
	low := strings.ToLower(a)
	e.account(t, a, "g10", pw1)
	login := func(pw string) int {
		s, _ := e.post(t, "/v1/auth/login", map[string]string{"email": a, "password": pw})
		return s
	}
	failed := func() int { return e.count(t, `SELECT failed_logins FROM user_logins WHERE email = $1`, low) }

	for i := 0; i < 5; i++ {
		if s := login(pw2); s != 401 {
			t.Errorf("wrong password %d: status %d, want 401", i+1, s)
		}
	}
	lockSecs := e.count(t, `SELECT round(extract(epoch FROM locked_until - now()))::int FROM user_logins WHERE email = $1`, low)
	if lockSecs < 895 || lockSecs > 905 {
		t.Errorf("locked_until is now + %d s, want 900 ± 5", lockSecs)
	}
	if n := failed(); n != 0 {
		t.Errorf("failed_logins after the lock = %d, want 0", n)
	}
	if s := login(pw1); s != 401 {
		t.Errorf("right password while locked: status %d, want 401", s)
	}
	if n := failed(); n != 0 {
		t.Errorf("failed_logins after a try while locked = %d, want 0 (not counted)", n)
	}

	e.exec(t, `UPDATE user_logins SET locked_until = now() - interval '1 second' WHERE email = $1`, low)
	if s := login(pw1); s != 200 {
		t.Errorf("right password after the lock: status %d, want 200", s)
	}
	if n := failed(); n != 0 {
		t.Errorf("failed_logins = %d, want 0", n)
	}

	for i := 0; i < 4; i++ {
		login(pw2)
	}
	if n := failed(); n != 4 {
		t.Errorf("failed_logins after 4 wrong = %d, want 4", n)
	}
	if s := login(pw1); s != 200 {
		t.Errorf("right password after 4 wrong: status %d, want 200", s)
	}
	if n := failed(); n != 0 {
		t.Errorf("failed_logins after a good login = %d, want 0", n)
	}
}

// --- G11: forgot and reset ----------------------------------------------------------

func TestEmailAuthReset(t *testing.T) {
	e := newMailEnv(t)
	login := func(addr, pw string) int {
		s, _ := e.post(t, "/v1/auth/login", map[string]string{"email": addr, "password": pw})
		return s
	}
	reset := func(addr, pw string) tokenAnswer {
		t.Helper()
		e.age(t, addr)
		e.forgot(t, addr)
		return e.tokenCall(t, "/v1/auth/reset", map[string]string{"email": addr, "code": e.lastCode(t, addr), "password": pw})
	}

	// A CLI user gets a password.
	uid := storeUser(t, e.st, "g11")
	a := e.newEmail(t, "g11")
	if err := setEmail(t, e.st, uid, a); err != nil {
		t.Fatalf("user set-email: %v", err)
	}
	if s := login(a, pw1); s != 401 {
		t.Errorf("login with no password set: status %d, want 401", s)
	}
	e.forgot(t, a)
	if n := len(e.mail.to(a)); n != 1 {
		t.Fatalf("forgot: %d mails, want 1", n)
	}
	r := e.tokenCall(t, "/v1/auth/reset", map[string]string{"email": a, "code": e.lastCode(t, a), "password": pw1})
	if r.UserID != uid {
		t.Errorf("reset answered user %s, want %s", r.UserID, uid)
	}
	if s := login(a, pw1); s != 200 {
		t.Errorf("login after reset: status %d, want 200", s)
	}
	reset(a, pw2)
	if s := login(a, pw1); s != 401 {
		t.Errorf("the old password after a reset: status %d, want 401", s)
	}
	if s := login(a, pw2); s != 200 {
		t.Errorf("the new password: status %d, want 200", s)
	}

	// A reset clears a lock.
	e.exec(t, `UPDATE user_logins SET failed_logins = 3, locked_until = now() + interval '10 minutes' WHERE user_id = $1`, uid)
	reset(a, pw1)
	var failed int
	var locked *string
	if err := e.st.Pool.QueryRow(context.Background(), `SELECT failed_logins, locked_until::text FROM user_logins WHERE user_id = $1`, uid).Scan(&failed, &locked); err != nil {
		t.Fatal(err)
	}
	if failed != 0 || locked != nil {
		t.Errorf("after a reset: failed_logins %d, locked_until %v; want 0, null", failed, locked)
	}

	// D5: a reset revokes every other token of the user.
	b := e.newEmail(t, "g11-d5")
	t1 := e.account(t, b, "g11-d5", pw1)
	t2, _ := newToken(t, e.st, t1.UserID)
	_, other := newTokenUser(t, e.st, store.UserInput{DisplayName: "g11-other"})
	for _, tok := range []string{t1.Token, t2, other} {
		if s := meStatus(t, e, tok); s != 200 {
			t.Fatalf("before the reset: a token answers %d, want 200", s)
		}
	}
	rb := reset(b, pw2)
	for _, c := range []struct {
		what, tok string
		want      int
	}{{"login token", t1.Token, 401}, {"CLI token", t2, 401}, {"the reset's token", rb.Token, 200}, {"another user's token", other, 200}} {
		if s := meStatus(t, e, c.tok); s != c.want {
			t.Errorf("after the reset, %s: status %d, want %d", c.what, s, c.want)
		}
	}
	all := e.count(t, `SELECT count(*) FROM api_tokens WHERE user_id = $1`, t1.UserID)
	live := e.count(t, `SELECT count(*) FROM api_tokens WHERE user_id = $1 AND revoked_at IS NULL`, t1.UserID)
	if all != 3 || live != 1 {
		t.Errorf("api_tokens of the user: %d rows, %d live; want 3, 1", all, live)
	}
}

// --- G12: mail off ------------------------------------------------------------------

func TestEmailAuthMailOff(t *testing.T) {
	e := newAuthEnv(t, nil)
	a := e.newEmail(t, "g12")
	for _, path := range []string{"/v1/auth/signup", "/v1/auth/forgot"} {
		if s, b := e.post(t, path, map[string]string{"email": a}); s != 503 || errorCode(b) != "not_configured" {
			t.Errorf("%s with mail off: status %d body %s, want 503 not_configured", path, s, b)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM auth_emails WHERE email = $1`, strings.ToLower(a)); n != 0 {
		t.Errorf("%d auth_emails rows, want 0", n)
	}
	if s, b := e.post(t, "/v1/auth/login", map[string]string{"email": a, "password": pw1}); s != 401 || errorCode(b) != "invalid_login" {
		t.Errorf("login with mail off: status %d body %s, want 401 invalid_login", s, b)
	}
	if s, b := e.post(t, "/v1/auth/verify", map[string]string{"email": a, "code": "123456", "password": pw1}); s != 400 || errorCode(b) != "invalid_code" {
		t.Errorf("verify with mail off: status %d body %s, want 400 invalid_code", s, b)
	}
}

// --- G13: the five routes need no token, and refuse unknown fields ----------------------

func TestEmailAuthRoutesOpen(t *testing.T) {
	e := newMailEnv(t)
	a := e.newEmail(t, "g13")
	name := "g13-" + uuid.NewString()
	bodies := map[string]map[string]any{
		"/v1/auth/signup": {"email": a, "display_name": name},
		"/v1/auth/verify": {"email": a, "code": "123456", "password": pw1},
		"/v1/auth/login":  {"email": a, "password": pw1},
		"/v1/auth/forgot": {"email": a},
		"/v1/auth/reset":  {"email": a, "code": "123456", "password": pw1},
	}
	for _, path := range slices.Sorted(maps.Keys(bodies)) {
		extra := maps.Clone(bodies[path])
		extra["x"] = 1
		if s, b := e.post(t, path, extra); s != 400 || errorCode(b) != "invalid_json" {
			t.Errorf("%s with an extra field: status %d body %s, want 400 invalid_json", path, s, b)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM auth_emails WHERE email = $1`, strings.ToLower(a)); n != 0 {
		t.Errorf("%d auth_emails rows after the extra-field calls, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM users WHERE display_name = $1`, name); n != 0 {
		t.Errorf("%d users after the extra-field calls, want 0", n)
	}
	for _, path := range slices.Sorted(maps.Keys(bodies)) {
		// Login may answer 401 invalid_login (no such account); never the token 401.
		s, b := e.post(t, path, bodies[path])
		if errorCode(b) == "unauthorized" || s == 404 || s == 405 {
			t.Errorf("%s with no token: status %d body %s; want the route to answer, not 401 unauthorized, 404 or 405", path, s, b)
		}
	}
}

// --- G14: nothing leaks -------------------------------------------------------------

func TestEmailAuthNothingLeaks(t *testing.T) {
	e := newMailEnv(t)
	a := e.newEmail(t, "g14")
	low := strings.ToLower(a)
	var bodies [][]byte
	s, b := e.post(t, "/v1/auth/signup", map[string]string{"email": a, "display_name": "g14"})
	bodies = append(bodies, b)
	if s != 202 {
		t.Fatalf("signup: %d %s", s, b)
	}
	code := e.lastCode(t, a)
	s, b = e.post(t, "/v1/auth/verify", map[string]string{"email": a, "code": code, "password": pw1})
	bodies = append(bodies, b)
	var v tokenAnswer
	if s != 200 || json.Unmarshal(b, &v) != nil {
		t.Fatalf("verify: %d %s", s, b)
	}
	t.Cleanup(func() { _ = e.st.Users.Delete(context.Background(), v.UserID) })
	s, b = e.post(t, "/v1/auth/login", map[string]string{"email": a, "password": pw1})
	bodies = append(bodies, b)
	if s != 200 {
		t.Fatalf("login: %d %s", s, b)
	}
	for _, path := range []string{"/v1/me", "/v1/users/" + v.UserID} {
		s, _, b := rawGetAuth(t, e.srv.URL+path, v.Token)
		bodies = append(bodies, b)
		var m map[string]any
		if s != 200 || json.Unmarshal(b, &m) != nil {
			t.Fatalf("%s: %d %s", path, s, b)
		}
		keys := slices.Sorted(maps.Keys(m))
		// is_demo joined with plans/demo-account.md (Design 3); still no login field.
		want := []string{"created_at", "default_sleep_need_minutes", "display_name", "id", "is_demo", "prep_minutes", "settings", "timezone", "updated_at"}
		if !slices.Equal(keys, want) {
			t.Errorf("%s keys %v, want exactly %v", path, keys, want)
		}
	}

	var ph, ps, ch, cs []byte
	if err := e.st.Pool.QueryRow(context.Background(), `SELECT password_hash, password_salt FROM user_logins WHERE email = $1`, low).Scan(&ph, &ps); err != nil {
		t.Fatal(err)
	}
	if err := e.st.Pool.QueryRow(context.Background(), `SELECT code_hash, code_salt FROM auth_emails WHERE email = $1 AND kind = 'signup'`, low).Scan(&ch, &cs); err != nil {
		t.Fatal(err)
	}
	secrets := []string{pw1, code}
	for _, raw := range [][]byte{ph, ps, ch, cs} {
		secrets = append(secrets, hex.EncodeToString(raw), base64.StdEncoding.EncodeToString(raw),
			base64.RawStdEncoding.EncodeToString(raw), base64.URLEncoding.EncodeToString(raw), base64.RawURLEncoding.EncodeToString(raw))
	}
	for i, b := range bodies {
		for _, sec := range secrets {
			if strings.Contains(string(b), sec) {
				t.Errorf("answer %d holds a secret (%.12s…): %s", i, sec, b)
			}
		}
	}

	var loginText, emailText string
	if err := e.st.Pool.QueryRow(context.Background(), `SELECT l::text FROM user_logins l WHERE email = $1`, low).Scan(&loginText); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(loginText, pw1) {
		t.Errorf("user_logins row holds the password: %s", loginText)
	}
	if err := e.st.Pool.QueryRow(context.Background(), `SELECT string_agg(concat_ws('|', email, kind, display_name, timezone, encode(code_hash, 'escape'), encode(code_salt, 'escape')), ',') FROM auth_emails WHERE email = $1`, low).Scan(&emailText); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(emailText, code) {
		t.Errorf("auth_emails holds the code: %s", emailText)
	}
}

// --- G15: logs ------------------------------------------------------------------------

func TestEmailAuthLogs(t *testing.T) {
	e := newMailEnv(t)
	failing := newAuthEnv(t, &fakeMail{err: &textproto.Error{Code: 550, Msg: "5.1.1 <someone@example.com> no such user"}})
	ctx := context.Background()
	pool, err := db.Open(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	dead := httptest.NewServer(api.NewServerWithConfig(store.New(pool), api.Config{Mail: &fakeMail{}, RateLimitOff: true}))
	t.Cleanup(dead.Close)
	pool.Close()

	logs := captureLogs(t)
	var secrets []string

	// G6's path.
	a := e.newEmail(t, "g15-a")
	acc := e.account(t, a, "g15-a", pw1)
	secrets = append(secrets, a, strings.ToLower(a), pw1, acc.Token, acc.UserID, e.lastCode(t, a))
	l := e.tokenCall(t, "/v1/auth/login", map[string]string{"email": a, "password": pw1})
	secrets = append(secrets, l.Token)

	// G7's: a taken email, an unknown one.
	e.age(t, a)
	e.post(t, "/v1/auth/signup", map[string]string{"email": a})
	unknown := e.newEmail(t, "g15-unknown")
	secrets = append(secrets, unknown, strings.ToLower(unknown))
	e.post(t, "/v1/auth/forgot", map[string]string{"email": unknown})
	e.post(t, "/v1/auth/login", map[string]string{"email": unknown, "password": pw2})

	// G10's: five wrong passwords, a lock.
	for i := 0; i < 6; i++ {
		e.post(t, "/v1/auth/login", map[string]string{"email": a, "password": pw2})
	}
	secrets = append(secrets, pw2)

	// A login on a closed pool.
	gone := "g15-dead-" + uuid.NewString() + "@example.com"
	secrets = append(secrets, gone)
	if s, _, b := send(t, "POST", dead.URL+"/v1/auth/login", "", jsonBody(map[string]string{"email": gone, "password": pw1})); s != 500 || errorCode(b) != "internal" {
		t.Errorf("login on a closed pool: status %d body %s, want 500 internal", s, b)
	}

	// A sender that fails: still 202.
	f := failing.newEmail(t, "g15-fail")
	secrets = append(secrets, f, strings.ToLower(f), "someone@example.com")
	if s, b := failing.post(t, "/v1/auth/signup", map[string]string{"email": f}); s != 202 {
		t.Errorf("signup with a failing sender: status %d body %s, want 202", s, b)
	}
	secrets = append(secrets, failing.lastCode(t, f))

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	sendFails, requests := 0, 0
	for _, line := range lines {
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
		switch m["msg"] {
		case "email send failed":
			sendFails++
			keys := slices.Sorted(maps.Keys(m))
			if want := []string{"kind", "level", "msg", "smtp_code", "time"}; !slices.Equal(keys, want) {
				t.Errorf("send-failure line keys %v, want %v", keys, want)
			}
			if m["smtp_code"] != float64(550) || m["kind"] != "signup" {
				t.Errorf("send-failure line: smtp_code %v kind %v, want 550 signup", m["smtp_code"], m["kind"])
			}
		case "request":
			requests++
			if len(m) != 7 {
				t.Errorf("request line has %d keys, want 7: %s", len(m), line)
			}
		}
	}
	if sendFails != 1 {
		t.Errorf("%d send-failure lines, want 1", sendFails)
	}
	if requests == 0 {
		t.Errorf("no request lines captured")
	}
}

// --- G16: deleting a user deletes their auth rows --------------------------------------

func TestEmailAuthDelete(t *testing.T) {
	e := newMailEnv(t)
	a := e.newEmail(t, "g16-a")
	low := strings.ToLower(a)
	acc := e.account(t, a, "g16-a", pw1)
	e.age(t, a)
	e.forgot(t, a) // a pending reset code
	e.age(t, a)
	e.post(t, "/v1/auth/signup", map[string]string{"email": a}) // a notice: the email is taken

	owned := e.count(t, `SELECT count(*) FROM auth_emails WHERE email = $1 AND user_id = $2`, low, acc.UserID)
	if all := e.count(t, `SELECT count(*) FROM auth_emails WHERE email = $1`, low); all != 3 || owned != 3 {
		t.Fatalf("auth_emails of the email: %d rows, %d with the user's id; want 3, 3", all, owned)
	}

	b := e.newEmail(t, "g16-b")
	other := e.account(t, b, "g16-b", pw1)
	otherCounts := func() map[string]int {
		m := ownedCounts(t, e.st, other.UserID)
		m["auth_emails by email"] = e.count(t, `SELECT count(*) FROM auth_emails WHERE email = $1`, strings.ToLower(b))
		return m
	}
	before := otherCounts()

	if s, _, body := send(t, "DELETE", e.srv.URL+"/v1/users/"+acc.UserID, "Bearer "+acc.Token, ""); s != 204 {
		t.Fatalf("DELETE the user: status %d, want 204; body %s", s, body)
	}
	for what, n := range map[string]int{
		"user_logins": e.count(t, `SELECT count(*) FROM user_logins WHERE user_id = $1 OR email = $2`, acc.UserID, low),
		"auth_emails": e.count(t, `SELECT count(*) FROM auth_emails WHERE email = $1`, low),
		"api_tokens":  e.count(t, `SELECT count(*) FROM api_tokens WHERE user_id = $1`, acc.UserID),
	} {
		if n != 0 {
			t.Errorf("after the delete, %s rows: %d, want 0", what, n)
		}
	}
	if after := otherCounts(); !maps.Equal(before, after) {
		t.Errorf("another user's rows changed: before %v, after %v", before, after)
	}
}
