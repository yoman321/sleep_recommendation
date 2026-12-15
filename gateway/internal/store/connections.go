package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Connection is a user's link to one provider. Tokens are never part of it:
// internal/auth will write them, encrypted, and has_tokens only says whether they exist.
type Connection struct {
	UpsertMeta
	ID             string     `db:"id" json:"id"`
	UserID         string     `db:"user_id" json:"user_id"`
	Provider       string     `db:"provider" json:"provider"`
	Status         string     `db:"status" json:"status"`
	ExternalUserID *string    `db:"external_user_id" json:"external_user_id"`
	Scopes         []string   `db:"scopes" json:"scopes"`
	TokenExpiresAt *time.Time `db:"token_expires_at" json:"token_expires_at"`
	LastSyncedAt   *time.Time `db:"last_synced_at" json:"last_synced_at"`
	HasTokens      bool       `db:"has_tokens" json:"has_tokens"`
	// MissingScopes are the scopes the person refused, so a page can ask
	// them to allow them. Written only by a connect or a sync.
	MissingScopes []string  `db:"missing_scopes" json:"missing_scopes"`
	CreatedAt     time.Time `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time `db:"updated_at" json:"updated_at"`
}

// ConnectionInput upserts on (user_id, provider): one connection per provider.
type ConnectionInput struct {
	Provider       string     `json:"provider"`
	Status         string     `json:"status"`
	ExternalUserID *string    `json:"external_user_id"`
	Scopes         []string   `json:"scopes"`
	TokenExpiresAt *time.Time `json:"token_expires_at"`
	LastSyncedAt   *time.Time `json:"last_synced_at"`
}

func (in *ConnectionInput) Normalize() error {
	if err := oneOf("provider", in.Provider, "oura", "whoop", "gcal", "msgraph"); err != nil {
		return err
	}
	if in.Status == "" {
		in.Status = "pending"
	}
	if in.Status == "active" {
		// A generic write carries no tokens, so it cannot make a real
		// connection. Only a provider's connect (Tokens.Connect) sets active.
		return invalid("status", "active is set only by connecting the provider")
	}
	if err := oneOf("status", in.Status, "pending", "error", "revoked"); err != nil {
		return err
	}
	if in.Scopes == nil {
		in.Scopes = []string{}
	}
	in.ExternalUserID = trimPtr(in.ExternalUserID)
	in.TokenExpiresAt = utcPtr(in.TokenExpiresAt)
	in.LastSyncedAt = utcPtr(in.LastSyncedAt)
	return nil
}

func (in ConnectionInput) Args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"provider":         in.Provider,
		"status":           in.Status,
		"external_user_id": in.ExternalUserID,
		"scopes":           in.Scopes,
		"token_expires_at": in.TokenExpiresAt,
		"last_synced_at":   in.LastSyncedAt,
	}
}

var connectionsSpec = tableSpec{
	table: "connections",
	selectCols: `id, user_id, provider, status, external_user_id, scopes, missing_scopes, token_expires_at, last_synced_at,
		(access_token_enc IS NOT NULL) AS has_tokens, created_at, updated_at`,
	writeCols: []column{
		col("provider"), col("status"), col("external_user_id"), colCast("scopes", "text[]"),
		colCast("token_expires_at", "timestamptz"), colCast("last_synced_at", "timestamptz"),
	},
	conflict: "user_id, provider",
	timeCol:  "created_at",
	timeCast: "timestamptz",
}

// SyncState reads and writes what a provider sync records on a connection:
// the scopes found refused, when it last finished, and when the scheduler's
// import was kept. The public Connection shows missing_scopes, never tokens.
type SyncState struct{ db dbtx }

// MissingScopes returns the scopes recorded as refused on the user's
// connection to provider, in the order they were found.
// ErrNotFound when there is no such connection.
func (s *SyncState) MissingScopes(ctx context.Context, userID, provider string) ([]string, error) {
	var out []string
	err := s.db.QueryRow(ctx, `SELECT missing_scopes FROM connections WHERE user_id = @user_id AND provider = @provider`,
		pgx.NamedArgs{"user_id": userID, "provider": provider}).Scan(&out)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return out, err
}

// AddMissingScopes appends the scopes not yet recorded, keeping their order.
// ErrNotFound when there is no such connection.
func (s *SyncState) AddMissingScopes(ctx context.Context, userID, provider string, scopes []string) error {
	return execOne(ctx, s.db, `
		UPDATE connections SET missing_scopes = missing_scopes || ARRAY(
			SELECT sc FROM unnest(@scopes::text[]) WITH ORDINALITY AS u(sc, i)
			WHERE NOT sc = ANY(missing_scopes)
			GROUP BY sc ORDER BY min(i))
		WHERE user_id = @user_id AND provider = @provider`,
		pgx.NamedArgs{"user_id": userID, "provider": provider, "scopes": scopes})
}

// ImportFinished sets imported_at: the scheduler's import was kept.
// ErrNotFound when there is no such connection.
func (s *SyncState) ImportFinished(ctx context.Context, userID, provider string, at time.Time) error {
	return execOne(ctx, s.db, `UPDATE connections SET imported_at = @at WHERE user_id = @user_id AND provider = @provider`,
		pgx.NamedArgs{"user_id": userID, "provider": provider, "at": at.UTC()})
}

// MarkSynced sets last_synced_at. ErrNotFound when there is no such connection.
func (s *SyncState) MarkSynced(ctx context.Context, userID, provider string, at time.Time) error {
	return execOne(ctx, s.db, `UPDATE connections SET last_synced_at = @at WHERE user_id = @user_id AND provider = @provider`,
		pgx.NamedArgs{"user_id": userID, "provider": provider, "at": at.UTC()})
}
