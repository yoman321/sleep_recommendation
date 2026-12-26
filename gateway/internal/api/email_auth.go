package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/textproto"
	"time"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/mail"
	"sleepplanner/gateway/internal/store"
)

// Email and password sign-in (plans/email-auth.md). The five routes need no
// token. They never tell whether an email has an account: signup and forgot
// answer the same 202 and send one mail either way; login has one 401 body;
// every bad code is one 400 body; none answers 409. Passwords and codes are
// never logged, returned or stored in clear.
//
// With SIGNUP=invite (Config.SignupInvite, plans/public-api.md D7), signup
// needs an invite code: a missing, wrong, used or expired one gets one 403
// body for every caller, decided before the email is read, with no mail and
// no row. The signup row keeps the invite's id, and verify uses the invite up
// when it makes the account. In open mode invite_code is accepted and ignored.

// authPatterns are the only routes handleAuth takes.
var authPatterns = map[string]bool{
	"POST /v1/auth/signup": true,
	"POST /v1/auth/verify": true,
	"POST /v1/auth/login":  true,
	"POST /v1/auth/forgot": true,
	"POST /v1/auth/reset":  true,
}

// handleAuth registers one of the five sign-in routes, which read no token.
// Any other pattern panics, so no route can skip the token check by mistake.
func (s *Server) handleAuth(pattern string, h http.HandlerFunc) {
	if !authPatterns[pattern] {
		panic("api: " + pattern + " is not a sign-in route and may not skip the token check")
	}
	s.mux.HandleFunc(pattern, s.limited(pattern, h)) // per-IP limit first (plans/public-api.md, D2)
}

// hashSlotCount caps the password hashes (600000 PBKDF2 rounds each) that
// run at once, so anonymous callers cannot pin every CPU (A10).
const hashSlotCount = 4

func (s *Server) mountEmailAuth() {
	s.handleAuth("POST /v1/auth/signup", s.authSignup)
	s.handleAuth("POST /v1/auth/verify", s.authVerify)
	s.handleAuth("POST /v1/auth/login", s.authLogin)
	s.handleAuth("POST /v1/auth/forgot", s.authForgot)
	s.handleAuth("POST /v1/auth/reset", s.authReset)
}

type tokenAnswer struct {
	Token     string `json:"token"`
	UserID    string `json:"user_id"`
	ExpiresAt string `json:"expires_at"`
}

var accepted = map[string]string{"status": "accepted"}

func badCode(w http.ResponseWriter) {
	writeError(w, http.StatusBadRequest, "invalid_code", "that code is wrong, used up or expired; ask for a new one")
}

func badLogin(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, "invalid_login", "wrong email or password; after 5 wrong tries, wait 15 minutes")
}

// badInvite is the one invite-mode signup refusal, the same for every caller.
func badInvite(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "invalid_invite", "That invite code is wrong, used or expired. Ask for a new one.")
}

func mailOff(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "not_configured", "email is not set up on this server (SMTP_*)")
}

// takeSlot takes a hash slot without waiting. None free: one 429, and the
// caller reads and changes nothing.
func (s *Server) takeSlot(w http.ResponseWriter) bool {
	select {
	case s.hashSlots <- struct{}{}:
		return true
	default:
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many sign-in tries right now; try again in a moment")
		return false
	}
}

func (s *Server) freeSlot() { <-s.hashSlots }

// --- mail -------------------------------------------------------------------------

const codeNote = "It works for 15 minutes. If you did not ask for it, you can ignore this email."

func signupMail(to, code string) mail.Message {
	return mail.Message{To: to, Subject: "Your sleep planner code",
		Body: "Your sleep planner sign-up code is " + code + ".\n\n" + codeNote}
}

func resetMail(to, code string) mail.Message {
	return mail.Message{To: to, Subject: "Your sleep planner reset code",
		Body: "Your code to set a new sleep planner password is " + code + ".\n\n" + codeNote + " Your password stays the same."}
}

func takenMail(to string) mail.Message {
	return mail.Message{To: to, Subject: "Your sleep planner account",
		Body: "Someone tried to sign up with this email address, but it already has an account.\n\n" +
			"To get in, use Forgot password on the sign-in page. If this was not you, you can ignore this email."}
}

func noAccountMail(to string) mail.Message {
	return mail.Message{To: to, Subject: "Your sleep planner account",
		Body: "Someone asked to reset a sleep planner password for this email address, but no account uses it.\n\n" +
			"If this was not you, you can ignore this email."}
}

// record stores the mail under the send limits, then sends it after the
// commit, so a slow SMTP server holds no connection or lock. Over a limit or
// a failed send: the caller's answer does not change. Logs never hold the
// address or the SMTP reply text (a reply can quote the address).
func (s *Server) record(ctx context.Context, row store.NewAuthEmail, m mail.Message) error {
	added, err := s.store.AuthEmails.Add(ctx, row)
	if err != nil {
		return err
	}
	if !added {
		slog.Warn("email limit reached", "kind", row.Kind)
		return nil
	}
	// Not cancelled when the caller hangs up: the row is in, so the limits
	// would block a retry. SMTP.Send has its own 20 s bound.
	if err := s.cfg.Mail.Send(context.WithoutCancel(ctx), m); err != nil {
		code := 0
		var te *textproto.Error
		if errors.As(err, &te) {
			code = te.Code
		}
		slog.Error("email send failed", "kind", row.Kind, "smtp_code", code)
	}
	return nil
}

// --- routes -----------------------------------------------------------------------

func (s *Server) authSignup(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeInput[store.SignupInput](w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	// Invite first, before the Mail check and the email lookup, so the answer
	// says nothing about the server or the address.
	var inviteID *string
	if s.cfg.SignupInvite {
		if in.InviteCode == "" {
			badInvite(w)
			return
		}
		id, err := s.store.Invites.Usable(ctx, auth.HashInviteCode(in.InviteCode))
		if errors.Is(err, store.ErrNotFound) {
			badInvite(w)
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}
		inviteID = &id
	}
	if s.cfg.Mail == nil {
		mailOff(w)
		return
	}
	var row store.NewAuthEmail
	var m mail.Message
	login, err := s.store.Logins.ByEmail(ctx, in.Email)
	switch {
	case err == nil: // taken: tell the owner, send no code, use no invite
		row = store.NewAuthEmail{Email: in.Email, Kind: "notice", UserID: &login.UserID}
		m = takenMail(in.Email)
	case errors.Is(err, store.ErrNotFound):
		code, salt, hash, err := auth.NewEmailCode()
		if err != nil {
			internalError(w, r, err)
			return
		}
		row = store.NewAuthEmail{Email: in.Email, Kind: "signup", DisplayName: &in.DisplayName, Timezone: &in.Timezone,
			CodeHash: hash, CodeSalt: salt, InviteID: inviteID}
		m = signupMail(in.Email, code)
	default:
		internalError(w, r, err)
		return
	}
	if err := s.record(ctx, row, m); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, accepted)
}

func (s *Server) authForgot(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeInput[store.ForgotInput](w, r)
	if !ok {
		return
	}
	if s.cfg.Mail == nil {
		mailOff(w)
		return
	}
	ctx := r.Context()
	var row store.NewAuthEmail
	var m mail.Message
	login, err := s.store.Logins.ByEmail(ctx, in.Email)
	switch {
	case err == nil:
		code, salt, hash, err := auth.NewEmailCode()
		if err != nil {
			internalError(w, r, err)
			return
		}
		row = store.NewAuthEmail{Email: in.Email, Kind: "reset", UserID: &login.UserID, CodeHash: hash, CodeSalt: salt}
		m = resetMail(in.Email, code)
	case errors.Is(err, store.ErrNotFound):
		row = store.NewAuthEmail{Email: in.Email, Kind: "notice"}
		m = noAccountMail(in.Email)
	default:
		internalError(w, r, err)
		return
	}
	if err := s.record(ctx, row, m); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, accepted)
}

// errBadCode rolls a verify or reset back; the caller answers the one 400.
var errBadCode = errors.New("bad code")

// checkCode takes the email's newest code FOR UPDATE and checks it. A wrong
// code counts a try. ok false: the caller answers the one 400 after commit,
// so the try is kept.
func checkCode(ctx context.Context, tx *store.Store, email, kind, code string) (store.AuthCode, bool, error) {
	c, err := tx.AuthEmails.NewestCode(ctx, email)
	if errors.Is(err, store.ErrNotFound) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	if c.Kind != kind || !c.Usable {
		return c, false, nil
	}
	if !auth.CheckEmailCode(code, c.CodeSalt, c.CodeHash) {
		return c, false, tx.AuthEmails.AddTry(ctx, c.ID)
	}
	return c, true, nil
}

// newToken makes an API token for the user inside tx.
func newToken(ctx context.Context, tx *store.Store, userID string) (tokenAnswer, error) {
	tok, hash, err := auth.NewAPIToken()
	if err != nil {
		return tokenAnswer{}, err
	}
	row, err := tx.APITokens.Create(ctx, store.APITokenInput{UserID: userID, Name: "email login"}, hash)
	if err != nil {
		return tokenAnswer{}, err
	}
	return tokenAnswer{Token: tok, UserID: userID, ExpiresAt: row.ExpiresAt.UTC().Format(time.RFC3339Nano)}, nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// authVerify ends a sign-up: the code proves the inbox, and the password
// comes with it, so whoever holds the inbox sets it. The user, the login and
// a token are made in one transaction (Users.Create, the CLI's path too). In
// invite mode the code row must carry an invite, and using it up must change
// one row; otherwise the one 400, so one invite makes at most one account.
func (s *Server) authVerify(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeInput[store.VerifyInput](w, r)
	if !ok || !s.takeSlot(w) {
		return
	}
	defer s.freeSlot()
	ctx := r.Context()
	ph, err := auth.HashPassword(in.Password)
	if err != nil {
		internalError(w, r, err)
		return
	}
	var out tokenAnswer
	good := false
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		c, ok, err := checkCode(ctx, tx, in.Email, "signup", in.Code)
		if err != nil || !ok {
			return err
		}
		u := store.UserInput{DisplayName: deref(c.DisplayName), Timezone: deref(c.Timezone)}
		if err := u.Normalize(); err != nil {
			return err
		}
		user, err := tx.Users.Create(ctx, u)
		if err != nil {
			return err
		}
		if s.cfg.SignupInvite {
			if c.InviteID == nil { // made in open mode
				return errBadCode
			}
			used, err := tx.Invites.Use(ctx, *c.InviteID, user.ID)
			if err != nil {
				return err
			}
			if !used { // used, expired or revoked since the sign-up
				return errBadCode
			}
		}
		// Taken since the sign-up (another verify, or user set-email): the one 400.
		if err := tx.Logins.Create(ctx, user.ID, in.Email, ph.Hash, ph.Salt, ph.Iter); err != nil {
			if errors.Is(err, store.ErrEmailTaken) {
				return errBadCode
			}
			return err
		}
		if err := tx.AuthEmails.Use(ctx, c.ID); err != nil {
			return err
		}
		if err := tx.AuthEmails.Claim(ctx, in.Email, user.ID); err != nil {
			return err
		}
		out, err = newToken(ctx, tx, user.ID)
		good = err == nil
		return err
	})
	switch {
	case errors.Is(err, errBadCode) || (err == nil && !good):
		badCode(w)
	case err != nil:
		internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

// authReset sets a new password with a reset code. It clears the login's
// lock and revokes every other token of the user (D5), then makes one.
func (s *Server) authReset(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeInput[store.ResetInput](w, r)
	if !ok || !s.takeSlot(w) {
		return
	}
	defer s.freeSlot()
	ctx := r.Context()
	ph, err := auth.HashPassword(in.Password)
	if err != nil {
		internalError(w, r, err)
		return
	}
	var out tokenAnswer
	good := false
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		c, ok, err := checkCode(ctx, tx, in.Email, "reset", in.Code)
		if err != nil || !ok {
			return err
		}
		// The address must still be this user's login.
		login, err := tx.Logins.ByEmail(ctx, in.Email)
		if errors.Is(err, store.ErrNotFound) || (err == nil && (c.UserID == nil || *c.UserID != login.UserID)) {
			return errBadCode
		}
		if err != nil {
			return err
		}
		if err := tx.Logins.SetPassword(ctx, login.UserID, ph.Hash, ph.Salt, ph.Iter); err != nil {
			return err
		}
		if err := tx.AuthEmails.Use(ctx, c.ID); err != nil {
			return err
		}
		if err := tx.APITokens.RevokeAll(ctx, login.UserID); err != nil {
			return err
		}
		out, err = newToken(ctx, tx, login.UserID)
		good = err == nil
		return err
	})
	switch {
	case errors.Is(err, errBadCode) || (err == nil && !good):
		badCode(w)
	case err != nil:
		internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

// authLogin checks a password and makes a token. The PBKDF2 check always
// runs, for unknown emails too, so time does not tell an account exists.
func (s *Server) authLogin(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeInput[store.LoginInput](w, r)
	if !ok || !s.takeSlot(w) {
		return
	}
	defer s.freeSlot()
	ctx := r.Context()
	var out tokenAnswer
	good := false
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		l, err := tx.Logins.ByEmail(ctx, in.Email)
		if errors.Is(err, store.ErrNotFound) {
			auth.DummyCheck(in.Password)
			return nil
		}
		if err != nil {
			return err
		}
		ph := auth.PasswordHash{Hash: l.PasswordHash, Salt: l.PasswordSalt}
		if l.PasswordIter != nil {
			ph.Iter = int(*l.PasswordIter)
		}
		right := auth.CheckPassword(in.Password, ph) // runs DummyCheck when there is no password
		switch {
		case l.Locked: // not counted
			return nil
		case !right:
			if l.PasswordHash == nil {
				return nil
			}
			return tx.Logins.Failed(ctx, l.UserID)
		}
		if err := tx.Logins.Succeeded(ctx, l.UserID); err != nil {
			return err
		}
		out, err = newToken(ctx, tx, l.UserID)
		good = err == nil
		return err
	})
	switch {
	case err != nil:
		internalError(w, r, err)
	case !good:
		badLogin(w)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}
