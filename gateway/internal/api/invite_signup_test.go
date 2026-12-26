package api_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

// G10 (plans/public-api.md, D7): sign-up by invite code, through the real
// chain. With SignupInvite, a missing, wrong, used or expired code gets one
// 403 body for every caller, before the email is read, with no mail and no
// row; verify uses the code up when it makes the account.

const invalidInviteBody = `{"error":{"code":"invalid_invite","message":"That invite code is wrong, used or expired. Ask for a new one."}}` + "\n"

// rateLimitedBody is what takeSlot writes (writeError through writeJSON).
const rateLimitedBody = `{"error":{"code":"rate_limited","message":"too many sign-in tries right now; try again in a moment"}}` + "\n"

type inviteOpts struct {
	open    bool // SignupInvite off
	mailOff bool // Mail nil
	limits  bool // the per-IP limiter on
}

// newInviteEnv serves the API with the invite settings in o.
func newInviteEnv(t *testing.T, o inviteOpts) *authEnv {
	t.Helper()
	newTestServer(t) // skips without TEST_DATABASE_URL; applies the migrations
	st := seedStore(t)
	cfg := api.Config{SignupInvite: !o.open, RateLimitOff: !o.limits}
	e := &authEnv{st: st}
	if !o.mailOff {
		e.mail = &fakeMail{}
		cfg.Mail = e.mail
	}
	e.srv = httptest.NewServer(api.NewServerWithConfig(st, cfg))
	t.Cleanup(e.srv.Close)
	return e
}

// newInvite makes an invite through the store; the row goes at the end.
func newInvite(t *testing.T, e *authEnv) (shown, id string) {
	t.Helper()
	code, hash, err := auth.NewInviteCode()
	if err != nil {
		t.Fatalf("NewInviteCode: %v", err)
	}
	inv, err := e.st.Invites.Create(context.Background(), hash)
	if err != nil {
		t.Fatalf("Invites.Create: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.st.Pool.Exec(context.Background(), `DELETE FROM invite_codes WHERE id = $1`, inv.ID)
	})
	return code, inv.ID
}

// inviteSignup posts a signup; code "" sends no invite_code field.
func inviteSignup(t *testing.T, e *authEnv, addr, name, code string) (int, []byte) {
	t.Helper()
	body := map[string]string{"email": addr, "display_name": name, "timezone": "America/Toronto"}
	if code != "" {
		body["invite_code"] = code
	}
	return e.post(t, "/v1/auth/signup", body)
}

// mustSignup wants a 202 and returns the emailed code.
func mustSignup(t *testing.T, e *authEnv, addr, name, code string) string {
	t.Helper()
	if s, b := inviteSignup(t, e, addr, name, code); s != 202 {
		t.Fatalf("signup %s with invite %q: status %d body %s, want 202", addr, code, s, b)
	}
	return e.lastCode(t, addr)
}

func verifyBody(addr, code string) map[string]string {
	return map[string]string{"email": addr, "code": code, "password": pw1}
}

// badCodeBytes is the one bad-code 400 body, from a verify of an email with no code.
func badCodeBytes(t *testing.T, e *authEnv) []byte {
	t.Helper()
	s, b := e.post(t, "/v1/auth/verify", verifyBody(e.newEmail(t, "g10-nocode"), "000000"))
	if s != 400 || errorCode(b) != "invalid_code" {
		t.Fatalf("verify with no code row: status %d body %s, want 400 invalid_code", s, b)
	}
	return b
}

// wantBadCode checks a verify answer is the one bad-code 400. A wrong answer
// shows only its status and error code: a 200 would hold a token.
func wantBadCode(t *testing.T, what string, status int, b, bad []byte) {
	t.Helper()
	if status != 400 || !bytes.Equal(b, bad) {
		t.Errorf("%s: status %d code %q, want 400 with the bad-code body %q", what, status, errorCode(b), bad)
	}
}

// uniqueName is a display name, and its users are deleted at the end.
func uniqueName(t *testing.T, e *authEnv, prefix string) string {
	t.Helper()
	name := prefix + "-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = e.st.Pool.Exec(context.Background(), `DELETE FROM users WHERE display_name = $1`, name)
	})
	return name
}

func (e *authEnv) inviteState(t *testing.T, id string) (used bool, usedBy *string) {
	t.Helper()
	if err := e.st.Pool.QueryRow(context.Background(),
		`SELECT used_at IS NOT NULL, used_by::text FROM invite_codes WHERE id = $1`, id).Scan(&used, &usedBy); err != nil {
		t.Fatalf("read invite %s: %v", id, err)
	}
	return used, usedBy
}

// --- (a) every refusal is one 403, with no mail and no row ------------------------

func TestInviteSignupRefused(t *testing.T) {
	e := newInviteEnv(t, inviteOpts{})
	known := e.newEmail(t, "g10a-known")
	if err := setEmail(t, e.st, storeUser(t, e.st, "g10a-known"), known); err != nil {
		t.Fatal(err)
	}
	unknown := e.newEmail(t, "g10a-unknown")

	check := func(what, code string) {
		t.Helper()
		for _, who := range []struct{ label, addr string }{{"known", known}, {"unknown", unknown}} {
			s, b := inviteSignup(t, e, who.addr, "g10a", code)
			if s != 403 || string(b) != invalidInviteBody {
				t.Errorf("%s, %s email: status %d body %q, want 403 %q", what, who.label, s, b, invalidInviteBody)
			}
		}
	}
	noMailNoRow := func(step string) {
		t.Helper()
		for _, addr := range []string{known, unknown} {
			if n := len(e.mail.to(addr)); n != 0 {
				t.Errorf("%s: %d mails to %s, want 0", step, n, addr)
			}
			if n := e.count(t, `SELECT count(*) FROM auth_emails WHERE email = $1`, strings.ToLower(addr)); n != 0 {
				t.Errorf("%s: %d auth_emails rows for %s, want 0", step, n, addr)
			}
		}
	}

	check("no code", "")
	check("a wrong code", "ABCD-EFGH-JKMN-PQRS")
	noMailNoRow("no code and a wrong code")

	// Used by a real verify.
	used, usedID := newInvite(t, e)
	other := e.newEmail(t, "g10a-user")
	c := mustSignup(t, e, other, uniqueName(t, e, "g10a-user"), used)
	e.tokenCall(t, "/v1/auth/verify", verifyBody(other, c))
	if u, _ := e.inviteState(t, usedID); !u {
		t.Fatalf("the invite is not used after its verify")
	}
	check("a used code", used)

	// Expired.
	expired, expiredID := newInvite(t, e)
	e.exec(t, `UPDATE invite_codes SET expires_at = now() - interval '1 second' WHERE id = $1`, expiredID)
	check("an expired code", expired)

	noMailNoRow("all eight")
}

// --- (b) a valid code: today's flow, and verify uses it up ------------------------

func TestInviteSignupValid(t *testing.T) {
	e := newInviteEnv(t, inviteOpts{})
	shown, id := newInvite(t, e)
	addr := e.newEmail(t, "g10b")

	c := mustSignup(t, e, addr, uniqueName(t, e, "g10b"), strings.ToLower(shown))
	if n := len(e.mail.to(addr)); n != 1 {
		t.Errorf("%d mails, want 1", n)
	}
	var inviteID *string
	if err := e.st.Pool.QueryRow(context.Background(),
		`SELECT invite_id::text FROM auth_emails WHERE email = $1 AND kind = 'signup'`, strings.ToLower(addr)).Scan(&inviteID); err != nil {
		t.Fatalf("read the signup row's invite_id: %v", err)
	}
	if inviteID == nil || *inviteID != id {
		t.Errorf("signup row invite_id %v, want %s", inviteID, id)
	}

	a := e.tokenCall(t, "/v1/auth/verify", verifyBody(addr, c))
	t.Cleanup(func() { _ = e.st.Users.Delete(context.Background(), a.UserID) })
	if used, by := e.inviteState(t, id); !used || by == nil || *by != a.UserID {
		t.Errorf("after verify: invite used %v by %v, want used by %s", used, by, a.UserID)
	}
}

// --- (c) one invite makes at most one account -------------------------------------

func TestInviteSignupOneAccount(t *testing.T) {
	e := newInviteEnv(t, inviteOpts{})
	shown, id := newInvite(t, e)
	first, second := e.newEmail(t, "g10c-1"), e.newEmail(t, "g10c-2")
	secondName := uniqueName(t, e, "g10c-2")

	c1 := mustSignup(t, e, first, uniqueName(t, e, "g10c-1"), shown)
	c2 := mustSignup(t, e, second, secondName, shown)
	bad := badCodeBytes(t, e)

	a := e.tokenCall(t, "/v1/auth/verify", verifyBody(first, c1))
	t.Cleanup(func() { _ = e.st.Users.Delete(context.Background(), a.UserID) })
	s, b := e.post(t, "/v1/auth/verify", verifyBody(second, c2))
	wantBadCode(t, "second verify", s, b, bad)
	if n := e.count(t, `SELECT count(*) FROM users WHERE display_name = $1`, secondName); n != 0 {
		t.Errorf("%d users made by the second verify, want 0", n)
	}
	if used, by := e.inviteState(t, id); !used || by == nil || *by != a.UserID {
		t.Errorf("invite used %v by %v, want used by the first user %s", used, by, a.UserID)
	}

	third := e.newEmail(t, "g10c-3")
	if s, b := inviteSignup(t, e, third, "g10c-3", shown); s != 403 || string(b) != invalidInviteBody {
		t.Errorf("third signup with the used code: status %d body %q, want 403 %q", s, b, invalidInviteBody)
	}
}

// --- (d) guard: open mode is today's flow -----------------------------------------

func TestInviteSignupOpenMode(t *testing.T) {
	e := newInviteEnv(t, inviteOpts{open: true})
	for _, code := range []string{"", "ABCD-EFGH-JKMN-PQRS"} { // open: invite_code is ignored
		addr := e.newEmail(t, "g10d")
		if s, b := inviteSignup(t, e, addr, "g10d", code); s != 202 {
			t.Errorf("open signup with invite %q: status %d body %s, want 202", code, s, b)
		}
		if n := len(e.mail.to(addr)); n != 1 {
			t.Errorf("open signup with invite %q: %d mails, want 1", code, n)
		}
	}
}

// --- (e) the invite check comes before the Mail check -----------------------------

func TestInviteSignupMailOff(t *testing.T) {
	e := newInviteEnv(t, inviteOpts{mailOff: true})
	if s, b := inviteSignup(t, e, e.newEmail(t, "g10e"), "g10e", ""); s != 403 || string(b) != invalidInviteBody {
		t.Errorf("mail off, no code: status %d body %q, want 403 %q", s, b, invalidInviteBody)
	}
}

// --- (f) the per-IP limit comes before the invite check ---------------------------

func TestInviteSignupLimitFirst(t *testing.T) {
	e := newInviteEnv(t, inviteOpts{limits: true})
	addr := e.newEmail(t, "g10f")
	var got []string
	for i := 1; i <= 11; i++ {
		s, b := inviteSignup(t, e, addr, "g10f", "")
		want, wantBody := 403, invalidInviteBody
		if i == 11 {
			want, wantBody = 429, rateLimitedBody
		}
		if s != want || string(b) != wantBody {
			got = append(got, fmt.Sprintf("call %d: %d %q, want %d %q", i, s, b, want, wantBody))
		}
	}
	if len(got) > 0 {
		t.Errorf("one IP, 11 signups with no code (%d wrong):\n%s", len(got), strings.Join(got, "\n"))
	}
}

// --- (g) verify refusals in invite mode -------------------------------------------

func TestInviteVerifyRefused(t *testing.T) {
	e := newInviteEnv(t, inviteOpts{})
	ctx := context.Background()
	bad := badCodeBytes(t, e)

	// (1) A signup row with no invite_id, as open mode writes it.
	addr := e.newEmail(t, "g10g-1")
	name := uniqueName(t, e, "g10g-1")
	tz := "America/Toronto"
	code, salt, hash, err := auth.NewEmailCode()
	if err != nil {
		t.Fatal(err)
	}
	added, err := e.st.AuthEmails.Add(ctx, store.NewAuthEmail{Email: strings.ToLower(addr), Kind: "signup",
		DisplayName: &name, Timezone: &tz, CodeHash: hash, CodeSalt: salt})
	if err != nil || !added {
		t.Fatalf("AuthEmails.Add: %v, %v; want true", added, err)
	}
	s, b := e.post(t, "/v1/auth/verify", verifyBody(addr, code))
	wantBadCode(t, "verify a row with no invite_id", s, b, bad)
	if n := e.count(t, `SELECT count(*) FROM users WHERE display_name = $1`, name); n != 0 {
		t.Errorf("verify a row with no invite_id: %d users made, want 0", n)
	}

	// (2) A valid invite signup, then the invite is revoked.
	shown, id := newInvite(t, e)
	addr2 := e.newEmail(t, "g10g-2")
	name2 := uniqueName(t, e, "g10g-2")
	c := mustSignup(t, e, addr2, name2, shown)
	if err := e.st.Invites.Revoke(ctx, id); err != nil {
		t.Fatalf("Invites.Revoke: %v", err)
	}
	s, b = e.post(t, "/v1/auth/verify", verifyBody(addr2, c))
	wantBadCode(t, "verify after revoke", s, b, bad)
	if n := e.count(t, `SELECT count(*) FROM users WHERE display_name = $1`, name2); n != 0 {
		t.Errorf("verify after revoke: %d users made, want 0", n)
	}
	if used, _ := e.inviteState(t, id); used {
		t.Errorf("verify after revoke: the invite's used_at is set, want null")
	}
}
