package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RawPayloadInput is one provider document, as received.
type RawPayloadInput struct {
	Provider     string
	ResourceType string
	ExternalID   *string
	Body         json.RawMessage
}

func (in *RawPayloadInput) normalize() error {
	if err := required("provider", in.Provider); err != nil {
		return err
	}
	if err := required("resource_type", in.ResourceType); err != nil {
		return err
	}
	in.ExternalID = trimPtr(in.ExternalID)
	if len(in.Body) == 0 || !json.Valid(in.Body) {
		return invalid("body", "must be JSON")
	}
	return nil
}

// RawPayloads appends to raw_payloads. It never updates or deletes: the table is append-only.
type RawPayloads struct{ pool *pgxpool.Pool }

// rawLockClass keys the per-document advisory lock in Append. The two-key form
// never clashes with the migration runner's one-key lock.
const rawLockClass = 7_402_216

// Append adds a row unless the newest row for the same document has the same
// content hash. The bool is true when a row was added.
//
// The hash is hex SHA-256 of Body exactly as received, before jsonb rewrites it.
// A document is (user, provider, resource_type, external_id); documents with no
// external_id are compared with the newest id-less row of the same type.
func (r *RawPayloads) Append(ctx context.Context, userID string, in RawPayloadInput) (bool, error) {
	if err := in.normalize(); err != nil {
		return false, err
	}
	sum := sha256.Sum256(in.Body)
	args := pgx.NamedArgs{
		"user_id": userID, "provider": in.Provider, "resource_type": in.ResourceType,
		"external_id": in.ExternalID, "body": in.Body, "content_hash": hex.EncodeToString(sum[:]),
	}
	idMatch := "external_id = @external_id"
	if in.ExternalID == nil {
		idMatch = "external_id IS NULL"
	}

	var added bool
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// Two syncs of the same user at once must not both append the same new version.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(@class::int,
			hashtext(@user_id::text || '/' || @provider || '/' || @resource_type || '/' || coalesce(@external_id::text, '')))`,
			pgx.NamedArgs{
				"class": rawLockClass, "user_id": userID, "provider": in.Provider,
				"resource_type": in.ResourceType, "external_id": in.ExternalID,
			}); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO raw_payloads (user_id, provider, resource_type, external_id, body, content_hash)
			SELECT @user_id::uuid, @provider::text, @resource_type::text, @external_id::text, @body::jsonb, @content_hash::text
			WHERE @content_hash::text IS DISTINCT FROM (
				SELECT content_hash FROM raw_payloads
				WHERE user_id = @user_id AND provider = @provider AND resource_type = @resource_type AND `+idMatch+`
				ORDER BY fetched_at DESC, id DESC
				LIMIT 1)`, args)
		if err != nil {
			return err
		}
		added = tag.RowsAffected() == 1
		return nil
	})
	return added, err
}
