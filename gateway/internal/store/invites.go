package store

import (
	"context"
	"errors"
	"time"
)

// Invite: stub for the public-api gates.
type Invite struct {
	ID        string     `db:"id"`
	ExpiresAt time.Time  `db:"expires_at"`
	UsedAt    *time.Time `db:"used_at"`
	UsedBy    *string    `db:"used_by"`
	CreatedAt time.Time  `db:"created_at"`
}

// Invites: stub for the public-api gates.
type Invites struct{ db dbtx }

var errInviteStub = errors.New("stub for the public-api gates")

func (s *Invites) Create(ctx context.Context, hash []byte) (Invite, error) { return Invite{}, errInviteStub }
func (s *Invites) Usable(ctx context.Context, hash []byte) (string, error) { return "", errInviteStub }
func (s *Invites) Use(ctx context.Context, id, userID string) (bool, error) { return false, errInviteStub }
func (s *Invites) List(ctx context.Context) ([]Invite, error)               { return nil, errInviteStub }
func (s *Invites) Revoke(ctx context.Context, id string) error              { return errInviteStub }
