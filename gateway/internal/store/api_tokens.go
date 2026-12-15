package store

import (
	"context"
	"errors"
	"time"
)

// errNotBuilt marks the stubs of plans/api-auth.md until they are built.
var errNotBuilt = errors.New("api tokens: not built")

// APIToken is one API token as the CLI lists it. It never holds the token or its hash.
type APIToken struct {
	ID        string
	UserID    string
	Name      string
	CreatedAt time.Time
	ExpiresAt time.Time
	RevokedAt *time.Time
}

// APITokenInput makes a token for a user.
type APITokenInput struct {
	UserID string
	Name   string
}

func (in *APITokenInput) Normalize() error { return nil }

// APITokens stores API token hashes. No route reads or writes it.
type APITokens struct{ db dbtx }

func (s *APITokens) Create(ctx context.Context, in APITokenInput, hash []byte) (APIToken, error) {
	return APIToken{}, errNotBuilt
}

func (s *APITokens) Lookup(ctx context.Context, hash []byte) (string, error) {
	return "", errNotBuilt
}

func (s *APITokens) List(ctx context.Context, userID string) ([]APIToken, error) {
	return nil, errNotBuilt
}

func (s *APITokens) Revoke(ctx context.Context, tokenID string) error {
	return errNotBuilt
}
