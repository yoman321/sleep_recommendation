package store

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// tokenLife is how long an API token works after it is made (plans/api-auth.md, U5).
// A constant spliced into SQL, never input.
const tokenLife = "90 days"

// APIToken is one API token as the CLI lists it. It never holds the token or its hash.
type APIToken struct {
	ID        string     `db:"id"`
	UserID    string     `db:"user_id"`
	Name      string     `db:"name"`
	CreatedAt time.Time  `db:"created_at"`
	ExpiresAt time.Time  `db:"expires_at"`
	RevokedAt *time.Time `db:"revoked_at"`
}

// APITokenInput makes a token for a user.
type APITokenInput struct {
	UserID string
	Name   string
}

func (in *APITokenInput) Normalize() error {
	if err := required("user_id", in.UserID); err != nil {
		return err
	}
	if err := optionalUUID("user_id", &in.UserID); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(in.Name) > 100 {
		return invalid("name", "must be at most 100 characters")
	}
	return nil
}

const apiTokenCols = `id, user_id, name, created_at, created_at + interval '` + tokenLife + `' AS expires_at, revoked_at`

// APITokens stores API token hashes. Like OAuthStates it has no routes:
// only the CLI makes, lists and revokes tokens, and the API only looks them up.
type APITokens struct{ db dbtx }

// Create stores the hash of a new token. An unknown user gives ErrNotFound.
func (s *APITokens) Create(ctx context.Context, in APITokenInput, hash []byte) (APIToken, error) {
	if err := in.Normalize(); err != nil {
		return APIToken{}, err
	}
	tok, err := queryOne[APIToken](ctx, s.db, `
		INSERT INTO api_tokens (user_id, name, token_hash) VALUES (@user_id, @name, @hash)
		RETURNING `+apiTokenCols,
		pgx.NamedArgs{"user_id": in.UserID, "name": in.Name, "hash": hash})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" { // foreign_key_violation: no such user
		return APIToken{}, ErrNotFound
	}
	return tok, err
}

// lastUsedEvery is how stale last_used_at may get before a lookup stamps it
// again (plans/worker-scale.md, Design 1). Activity is judged in days, so an
// hour is nothing, and the page's many requests write at most once an hour.
// A constant spliced into SQL, never input.
const lastUsedEvery = "1 hour"

// Lookup returns the user of a live token: not revoked, not expired. Anything
// else gives ErrNotFound. Expiry is judged by the database clock. A live token
// whose last_used_at is over lastUsedEvery old is stamped now; under the row
// lock a second request in the same hour re-checks that and writes nothing.
func (s *APITokens) Lookup(ctx context.Context, hash []byte) (string, error) {
	var userID string
	err := s.db.QueryRow(ctx, `
		WITH t AS (
			SELECT id, user_id FROM api_tokens
			WHERE token_hash = @hash AND revoked_at IS NULL AND created_at > now() - interval '`+tokenLife+`'),
		     u AS (
			UPDATE api_tokens a SET last_used_at = now() FROM t
			WHERE a.id = t.id AND a.last_used_at < now() - interval '`+lastUsedEvery+`')
		SELECT user_id::text FROM t`,
		pgx.NamedArgs{"hash": hash}).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return userID, err
}

// List returns all of a user's tokens, oldest first, revoked and expired included.
func (s *APITokens) List(ctx context.Context, userID string) ([]APIToken, error) {
	if err := optionalUUID("user_id", &userID); err != nil {
		return nil, err
	}
	return queryMany[APIToken](ctx, s.db,
		`SELECT `+apiTokenCols+` FROM api_tokens WHERE user_id = @user_id ORDER BY created_at, id`,
		pgx.NamedArgs{"user_id": userID})
}

// Revoke stops a token. An unknown id gives ErrNotFound; revoking twice changes nothing.
func (s *APITokens) Revoke(ctx context.Context, tokenID string) error {
	if err := optionalUUID("id", &tokenID); err != nil {
		return err
	}
	var found bool
	err := s.db.QueryRow(ctx, `
		WITH t AS (SELECT id FROM api_tokens WHERE id = @id),
		     u AS (UPDATE api_tokens SET revoked_at = now() WHERE id = @id AND revoked_at IS NULL)
		SELECT EXISTS (SELECT 1 FROM t)`,
		pgx.NamedArgs{"id": tokenID}).Scan(&found)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	return nil
}

// RevokeHash stops the one live token with this hash (a logout,
// plans/web-app.md). The row is kept, as Revoke keeps it.
func (s *APITokens) RevokeHash(ctx context.Context, hash []byte) error {
	_, err := s.db.Exec(ctx, `UPDATE api_tokens SET revoked_at = now() WHERE token_hash = @hash AND revoked_at IS NULL`,
		pgx.NamedArgs{"hash": hash})
	return err
}

// RevokeAll stops every live token of a user (a password reset, plans/email-auth.md D5).
// Rows are kept, as Revoke keeps them.
func (s *APITokens) RevokeAll(ctx context.Context, userID string) error {
	_, err := s.db.Exec(ctx, `UPDATE api_tokens SET revoked_at = now() WHERE user_id = @user_id AND revoked_at IS NULL`,
		pgx.NamedArgs{"user_id": userID})
	return err
}
