package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// inviteLife is how long an invite code works after it is made
// (plans/public-api.md, D7, A10). A constant spliced into SQL, never input.
const inviteLife = "7 days"

// Invite is one invite code as the CLI lists it. It never holds the code or its hash.
type Invite struct {
	ID        string     `db:"id"`
	ExpiresAt time.Time  `db:"expires_at"`
	UsedAt    *time.Time `db:"used_at"`
	UsedBy    *string    `db:"used_by"`
	CreatedAt time.Time  `db:"created_at"`
}

const inviteCols = `id, expires_at, used_at, used_by, created_at`

// Invites stores invite code hashes. Like APITokens it has no routes: only
// the CLI makes, lists and revokes codes, and sign-up only looks them up.
// Every check of life and use is by the database clock.
type Invites struct{ db dbtx }

// Create stores the hash of a new code, usable for inviteLife.
func (s *Invites) Create(ctx context.Context, hash []byte) (Invite, error) {
	return queryOne[Invite](ctx, s.db, `
		INSERT INTO invite_codes (code_hash, expires_at) VALUES (@hash, now() + interval '`+inviteLife+`')
		RETURNING `+inviteCols,
		pgx.NamedArgs{"hash": hash})
}

// Usable returns the id of an unused, unexpired code. Anything else gives ErrNotFound.
func (s *Invites) Usable(ctx context.Context, hash []byte) (string, error) {
	var id string
	err := s.db.QueryRow(ctx, `
		SELECT id::text FROM invite_codes
		WHERE code_hash = @hash AND used_at IS NULL AND expires_at > now()`,
		pgx.NamedArgs{"hash": hash}).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// Use spends an open code on a user. false: it was used, expired or revoked
// since it was checked, and nothing changed.
func (s *Invites) Use(ctx context.Context, id, userID string) (bool, error) {
	tag, err := s.db.Exec(ctx, `
		UPDATE invite_codes SET used_at = now(), used_by = @user_id
		WHERE id = @id AND used_at IS NULL AND expires_at > now()`,
		pgx.NamedArgs{"id": id, "user_id": userID})
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// List returns every code, oldest first, used and expired included.
func (s *Invites) List(ctx context.Context) ([]Invite, error) {
	return queryMany[Invite](ctx, s.db, `SELECT `+inviteCols+` FROM invite_codes ORDER BY created_at, id`, pgx.NamedArgs{})
}

// Revoke stops an open code by expiring it now. Unknown, used, expired or
// already revoked gives ErrNotFound, so it never claims a revoke that changed
// nothing.
func (s *Invites) Revoke(ctx context.Context, id string) error {
	if err := optionalUUID("id", &id); err != nil {
		return err
	}
	return execOne(ctx, s.db, `
		UPDATE invite_codes SET expires_at = now()
		WHERE id = @id AND used_at IS NULL AND expires_at > now()`,
		pgx.NamedArgs{"id": id})
}
