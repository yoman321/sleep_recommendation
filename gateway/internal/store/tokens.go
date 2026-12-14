package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// SealedTokens are a connection's OAuth tokens as stored: already sealed by
// internal/auth. They are kept out of Connection so the API can never return them.
type SealedTokens struct {
	AccessTokenEnc  []byte
	RefreshTokenEnc []byte
	ExpiresAt       *time.Time
}

// Tokens reads and writes the token columns of connections. It only ever sees
// sealed bytes, so nothing here can put a plain-text token in the database.
type Tokens struct{ db dbtx }

// Get returns the sealed tokens of the user's connection to provider.
// ErrNotFound when there is no such connection. Nil fields mean no token is stored.
func (t *Tokens) Get(ctx context.Context, userID, provider string) (SealedTokens, error) {
	var out SealedTokens
	err := t.db.QueryRow(ctx, `
		SELECT access_token_enc, refresh_token_enc, token_expires_at
		FROM connections WHERE user_id = @user_id AND provider = @provider`,
		pgx.NamedArgs{"user_id": userID, "provider": provider},
	).Scan(&out.AccessTokenEnc, &out.RefreshTokenEnc, &out.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SealedTokens{}, ErrNotFound
	}
	return out, err
}

// Connect records a finished OAuth connect in one statement, so a connection
// never ends up active without its tokens. It creates or updates the user's
// connection to provider with status active, the granted scopes, the refused
// ones (replacing any earlier list), and the sealed tokens. external_user_id
// and last_synced_at are kept on a reconnect. imported_at is null afterwards,
// so the scheduler's next run is a full import. Returns the public Connection.
func (t *Tokens) Connect(ctx context.Context, userID, provider string, scopes, missingScopes []string, in SealedTokens) (Connection, error) {
	if err := oneOf("provider", provider, "oura", "whoop", "gcal", "msgraph"); err != nil {
		return Connection{}, err
	}
	if scopes == nil {
		scopes = []string{}
	}
	if missingScopes == nil {
		missingScopes = []string{}
	}
	return queryOne[Connection](ctx, t.db, `
		INSERT INTO connections (user_id, provider, status, scopes, missing_scopes,
			access_token_enc, refresh_token_enc, token_expires_at)
		VALUES (@user_id, @provider, 'active', @scopes::text[], @missing_scopes::text[],
			@access, @refresh, @expires_at::timestamptz)
		ON CONFLICT (user_id, provider) DO UPDATE SET
			status = EXCLUDED.status, scopes = EXCLUDED.scopes, missing_scopes = EXCLUDED.missing_scopes,
			access_token_enc = EXCLUDED.access_token_enc, refresh_token_enc = EXCLUDED.refresh_token_enc,
			token_expires_at = EXCLUDED.token_expires_at, imported_at = NULL
		RETURNING `+connectionsSpec.selectCols+`, (xmax = 0) AS inserted`,
		pgx.NamedArgs{
			"user_id": userID, "provider": provider, "scopes": scopes, "missing_scopes": missingScopes,
			"access": in.AccessTokenEnc, "refresh": in.RefreshTokenEnc, "expires_at": utcPtr(in.ExpiresAt),
		})
}

// Save replaces the sealed tokens and their expiry on an existing connection.
// ErrNotFound when the user has no connection to provider.
func (t *Tokens) Save(ctx context.Context, userID, provider string, in SealedTokens) error {
	return execOne(ctx, t.db, `
		UPDATE connections
		SET access_token_enc = @access, refresh_token_enc = @refresh, token_expires_at = @expires_at
		WHERE user_id = @user_id AND provider = @provider`,
		pgx.NamedArgs{
			"user_id": userID, "provider": provider,
			"access": in.AccessTokenEnc, "refresh": in.RefreshTokenEnc, "expires_at": utcPtr(in.ExpiresAt),
		})
}

// TokenRow is a connection's status and sealed tokens, as read under the row lock.
type TokenRow struct {
	Status string
	SealedTokens
}

// TokenUpdate is what Locked writes before it commits. Nil Tokens keeps the
// stored tokens; an empty Status keeps the status.
type TokenUpdate struct {
	Tokens *SealedTokens
	Status string
}

// Locked runs fn inside one transaction that holds SELECT ... FOR UPDATE on
// the user's connection to provider, so two refreshes can never run at once:
// refresh tokens are single-use. fn sees the row as it is after the lock is
// taken. Its update is written and committed even when fn also returns an
// error (so a refused refresh can still set status=error); Locked then returns
// fn's error. ErrNotFound when there is no such connection.
func (t *Tokens) Locked(ctx context.Context, userID, provider string, fn func(TokenRow) (TokenUpdate, error)) error {
	var fnErr error
	err := pgx.BeginFunc(ctx, t.db, func(tx pgx.Tx) error {
		var row TokenRow
		err := tx.QueryRow(ctx, `
			SELECT status, access_token_enc, refresh_token_enc, token_expires_at
			FROM connections WHERE user_id = @user_id AND provider = @provider
			FOR UPDATE`,
			pgx.NamedArgs{"user_id": userID, "provider": provider},
		).Scan(&row.Status, &row.AccessTokenEnc, &row.RefreshTokenEnc, &row.ExpiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		var up TokenUpdate
		up, fnErr = fn(row)
		if up.Tokens != nil {
			if _, err := tx.Exec(ctx, `
				UPDATE connections
				SET access_token_enc = @access, refresh_token_enc = @refresh, token_expires_at = @expires_at
				WHERE user_id = @user_id AND provider = @provider`,
				pgx.NamedArgs{
					"user_id": userID, "provider": provider, "access": up.Tokens.AccessTokenEnc,
					"refresh": up.Tokens.RefreshTokenEnc, "expires_at": utcPtr(up.Tokens.ExpiresAt),
				}); err != nil {
				return err
			}
		}
		if up.Status != "" {
			if _, err := tx.Exec(ctx, `UPDATE connections SET status = @status WHERE user_id = @user_id AND provider = @provider`,
				pgx.NamedArgs{"user_id": userID, "provider": provider, "status": up.Status}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return fnErr
}
