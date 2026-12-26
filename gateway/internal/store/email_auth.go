package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Email and password sign-in (plans/email-auth.md). user_logins and
// auth_emails are hand-written like api_tokens, never mounted: their rows hold
// password and code hashes, which no route returns.

// --- inputs of the /v1/auth/ routes ----------------------------------------------

type SignupInput struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Timezone    string `json:"timezone"`
	// InviteCode is optional; only SIGNUP=invite reads it (plans/public-api.md, D7).
	InviteCode string `json:"invite_code"`
}

// maxInviteCodeLen bounds what Normalize reads; a code is 19 characters shown.
const maxInviteCodeLen = 64

// inviteReading reads a typed invite code the Crockford way: spaces and
// dashes dropped, O as 0, I and L as 1 (after upper-casing).
var inviteReading = strings.NewReplacer(" ", "", "-", "", "O", "0", "I", "1", "L", "1")

// Normalize checks the email, then the name and zone as UserInput does, since
// verify makes the user from them. The invite code has no format rule: a
// wrong one is the signup 403, not a 400.
func (in *SignupInput) Normalize() error {
	if err := validEmail("email", &in.Email); err != nil {
		return err
	}
	u := UserInput{DisplayName: in.DisplayName, Timezone: in.Timezone}
	if err := u.Normalize(); err != nil {
		return err
	}
	in.DisplayName, in.Timezone = u.DisplayName, u.Timezone
	if utf8.RuneCountInString(in.InviteCode) > maxInviteCodeLen {
		return invalid("invite_code", "must be at most %d characters", maxInviteCodeLen)
	}
	in.InviteCode = inviteReading.Replace(strings.ToUpper(in.InviteCode))
	return nil
}

type VerifyInput struct {
	Email    string `json:"email"`
	Code     string `json:"code"`
	Password string `json:"password"`
}

func (in *VerifyInput) Normalize() error {
	if err := validEmail("email", &in.Email); err != nil {
		return err
	}
	if err := validCode("code", in.Code); err != nil {
		return err
	}
	return validPassword("password", in.Password)
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (in *LoginInput) Normalize() error {
	if err := validEmail("email", &in.Email); err != nil {
		return err
	}
	// No length rule here: a wrong password is the one 401, whatever its length.
	if in.Password == "" {
		return invalid("password", "is required")
	}
	return nil
}

// ChangePasswordInput changes the password of a logged-in user
// (plans/web-app.md, Design 3). The current one has no length rule, like
// LoginInput: a wrong one is the one 400, whatever its length.
type ChangePasswordInput struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (in *ChangePasswordInput) Normalize() error {
	if in.CurrentPassword == "" {
		return invalid("current_password", "is required")
	}
	return validPassword("new_password", in.NewPassword)
}

type ForgotInput struct {
	Email string `json:"email"`
}

func (in *ForgotInput) Normalize() error { return validEmail("email", &in.Email) }

type ResetInput struct {
	Email    string `json:"email"`
	Code     string `json:"code"`
	Password string `json:"password"`
}

func (in *ResetInput) Normalize() error {
	if err := validEmail("email", &in.Email); err != nil {
		return err
	}
	if err := validCode("code", in.Code); err != nil {
		return err
	}
	return validPassword("password", in.Password)
}

// --- user_logins ------------------------------------------------------------------

// ErrEmailTaken: another user already logs in with this email.
var ErrEmailTaken = errors.New("email is taken")

// Login is one user's sign-in row. Locked is judged by the database clock.
type Login struct {
	UserID       string `db:"user_id"`
	Email        string `db:"email"`
	PasswordHash []byte `db:"password_hash"`
	PasswordSalt []byte `db:"password_salt"`
	PasswordIter *int32 `db:"password_iter"`
	FailedLogins int32  `db:"failed_logins"`
	Locked       bool   `db:"locked"`
}

const loginCols = `user_id, email, password_hash, password_salt, password_iter, failed_logins,
	coalesce(locked_until > now(), false) AS locked`

// Lock time and tries are constants spliced into SQL, never input.
const (
	maxFailedLogins = "5"
	lockFor         = "15 minutes"
)

type Logins struct{ db dbtx }

// ByEmail returns the login for an email, locked FOR UPDATE: call it in a transaction.
func (s *Logins) ByEmail(ctx context.Context, email string) (Login, error) {
	return queryOne[Login](ctx, s.db, `SELECT `+loginCols+` FROM user_logins WHERE email = @email FOR UPDATE`,
		pgx.NamedArgs{"email": email})
}

// ByUser returns a user's login, with no row lock: for reads only.
func (s *Logins) ByUser(ctx context.Context, userID string) (Login, error) {
	return queryOne[Login](ctx, s.db, `SELECT `+loginCols+` FROM user_logins WHERE user_id = @user_id`,
		pgx.NamedArgs{"user_id": userID})
}

// ByUserForUpdate is ByUser locked FOR UPDATE: call it in a transaction.
func (s *Logins) ByUserForUpdate(ctx context.Context, userID string) (Login, error) {
	return queryOne[Login](ctx, s.db, `SELECT `+loginCols+` FROM user_logins WHERE user_id = @user_id FOR UPDATE`,
		pgx.NamedArgs{"user_id": userID})
}

// Create adds a login with a password. ErrEmailTaken if the email has one.
func (s *Logins) Create(ctx context.Context, userID, email string, hash, salt []byte, iter int) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO user_logins (user_id, email, password_hash, password_salt, password_iter)
		VALUES (@user_id, @email, @hash, @salt, @iter)`,
		pgx.NamedArgs{"user_id": userID, "email": email, "hash": hash, "salt": salt, "iter": iter})
	return loginErr(err)
}

// SetEmail gives a user a login email, or changes it; a password is kept.
// Mail rows already sent to that address become the user's, so they go when
// the user does. ErrEmailTaken if another user has it; ErrNotFound for an
// unknown user.
func (s *Logins) SetEmail(ctx context.Context, userID, email string) error {
	if err := optionalUUID("user", &userID); err != nil {
		return err
	}
	if err := validEmail("email", &email); err != nil {
		return err
	}
	args := pgx.NamedArgs{"user_id": userID, "email": email}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_logins (user_id, email) VALUES (@user_id, @email)
			ON CONFLICT (user_id) DO UPDATE SET email = EXCLUDED.email`, args); err != nil {
			return loginErr(err)
		}
		_, err := tx.Exec(ctx, `UPDATE auth_emails SET user_id = @user_id WHERE email = @email`, args)
		return err
	})
}

// SetPassword sets a new password and clears the failure count and lock.
func (s *Logins) SetPassword(ctx context.Context, userID string, hash, salt []byte, iter int) error {
	return execOne(ctx, s.db, `
		UPDATE user_logins SET password_hash = @hash, password_salt = @salt, password_iter = @iter,
			failed_logins = 0, locked_until = NULL
		WHERE user_id = @user_id`,
		pgx.NamedArgs{"user_id": userID, "hash": hash, "salt": salt, "iter": iter})
}

// Failed counts a wrong password. The 5th locks the login for 15 minutes and
// starts the count again.
func (s *Logins) Failed(ctx context.Context, userID string) error {
	return execOne(ctx, s.db, `
		UPDATE user_logins SET
			locked_until  = CASE WHEN failed_logins + 1 >= `+maxFailedLogins+` THEN now() + interval '`+lockFor+`' ELSE locked_until END,
			failed_logins = CASE WHEN failed_logins + 1 >= `+maxFailedLogins+` THEN 0 ELSE failed_logins + 1 END
		WHERE user_id = @user_id`,
		pgx.NamedArgs{"user_id": userID})
}

// Succeeded clears the failure count and any old lock.
func (s *Logins) Succeeded(ctx context.Context, userID string) error {
	return execOne(ctx, s.db, `UPDATE user_logins SET failed_logins = 0, locked_until = NULL WHERE user_id = @user_id`,
		pgx.NamedArgs{"user_id": userID})
}

func loginErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation: the email
			return ErrEmailTaken
		case "23503": // foreign_key_violation: no such user
			return ErrNotFound
		}
	}
	return err
}

// --- auth_emails ------------------------------------------------------------------

// NewAuthEmail is one mail to record before it is sent.
type NewAuthEmail struct {
	Email       string
	Kind        string // signup, reset or notice
	UserID      *string
	DisplayName *string // signup only
	Timezone    *string
	CodeHash    []byte // nil for a notice
	CodeSalt    []byte
	InviteID    *string // signup in invite mode: the invite verify uses up
}

// AuthCode is the newest code row of an email. Usable: not used, not
// expired, fewer than 5 tries, by the database clock.
type AuthCode struct {
	ID          string  `db:"id"`
	Kind        string  `db:"kind"`
	UserID      *string `db:"user_id"`
	DisplayName *string `db:"display_name"`
	Timezone    *string `db:"timezone"`
	CodeHash    []byte  `db:"code_hash"`
	CodeSalt    []byte  `db:"code_salt"`
	Tries       int32   `db:"tries"`
	Usable      bool    `db:"usable"`
	InviteID    *string `db:"invite_id"`
}

// Send limits and code life: constants spliced into SQL, never input.
const (
	codeLife        = "15 minutes"
	maxCodeTries    = "5"
	perEmailPerHour = 5
	allPerHour      = 100
	keepAuthEmails  = "24 hours"
)

type AuthEmails struct{ db dbtx }

// Add records one mail, under the send limits: none if this email got one in
// the last 60 s or 5 in the last hour, or all emails got 100 in the last
// hour. false: over a limit, nothing stored. Rows over 24 hours old go first.
func (s *AuthEmails) Add(ctx context.Context, m NewAuthEmail) (bool, error) {
	if err := oneOf("kind", m.Kind, "signup", "reset", "notice"); err != nil {
		return false, err
	}
	added := false
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// One email at a time, so two calls cannot both pass its limits.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext(@email))`, pgx.NamedArgs{"email": m.Email}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM auth_emails WHERE created_at < now() - interval '`+keepAuthEmails+`'`); err != nil {
			return err
		}
		var minute, hour, all int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE email = @email AND created_at > now() - interval '60 seconds'),
			       count(*) FILTER (WHERE email = @email),
			       count(*)
			FROM auth_emails WHERE created_at > now() - interval '1 hour'`,
			pgx.NamedArgs{"email": m.Email}).Scan(&minute, &hour, &all); err != nil {
			return err
		}
		if minute > 0 || hour >= perEmailPerHour || all >= allPerHour {
			return nil
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO auth_emails (email, kind, user_id, display_name, timezone, code_hash, code_salt, invite_id, expires_at)
			VALUES (@email, @kind, @user_id, @display_name, @timezone, @code_hash, @code_salt, @invite_id,
				CASE WHEN @code_hash::bytea IS NULL THEN NULL ELSE now() + interval '`+codeLife+`' END)`,
			pgx.NamedArgs{"email": m.Email, "kind": m.Kind, "user_id": m.UserID, "display_name": m.DisplayName,
				"timezone": m.Timezone, "code_hash": m.CodeHash, "code_salt": m.CodeSalt, "invite_id": m.InviteID})
		added = err == nil
		return err
	})
	return added, err
}

// NewestCode returns the newest sign-up or reset code of an email, locked FOR
// UPDATE: call it in a transaction. ErrNotFound when there is none.
func (s *AuthEmails) NewestCode(ctx context.Context, email string) (AuthCode, error) {
	return queryOne[AuthCode](ctx, s.db, `
		SELECT id, kind, user_id, display_name, timezone, code_hash, code_salt, tries, invite_id,
			(used_at IS NULL AND expires_at > now() AND tries < `+maxCodeTries+`) AS usable
		FROM auth_emails
		WHERE email = @email AND kind IN ('signup', 'reset')
		ORDER BY created_at DESC, id DESC
		LIMIT 1
		FOR UPDATE`,
		pgx.NamedArgs{"email": email})
}

// AddTry counts one wrong code.
func (s *AuthEmails) AddTry(ctx context.Context, id string) error {
	return execOne(ctx, s.db, `UPDATE auth_emails SET tries = tries + 1 WHERE id = @id AND tries < `+maxCodeTries,
		pgx.NamedArgs{"id": id})
}

// Use marks a code used, so it never works again.
func (s *AuthEmails) Use(ctx context.Context, id string) error {
	return execOne(ctx, s.db, `UPDATE auth_emails SET used_at = now() WHERE id = @id`, pgx.NamedArgs{"id": id})
}

// Claim sets user_id on every row of an email, so they go when the user does.
func (s *AuthEmails) Claim(ctx context.Context, email, userID string) error {
	_, err := s.db.Exec(ctx, `UPDATE auth_emails SET user_id = @user_id WHERE email = @email`,
		pgx.NamedArgs{"email": email, "user_id": userID})
	return err
}
