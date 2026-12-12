package store

import (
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
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at" json:"updated_at"`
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
	if err := oneOf("status", in.Status, "pending", "active", "error", "revoked"); err != nil {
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
	selectCols: `id, user_id, provider, status, external_user_id, scopes, token_expires_at, last_synced_at,
		(access_token_enc IS NOT NULL) AS has_tokens, created_at, updated_at`,
	writeCols: []column{
		col("provider"), col("status"), col("external_user_id"), colCast("scopes", "text[]"),
		colCast("token_expires_at", "timestamptz"), colCast("last_synced_at", "timestamptz"),
	},
	conflict: "user_id, provider",
	timeCol:  "created_at",
	timeCast: "timestamptz",
}
