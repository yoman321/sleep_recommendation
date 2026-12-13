package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OAuthState is one pending OAuth connect: the state value and its PKCE verifier.
type OAuthState struct {
	State        string
	UserID       string
	Provider     string
	CodeVerifier string
	ExpiresAt    time.Time
}

func (st *OAuthState) normalize() error {
	if err := required("state", st.State); err != nil {
		return err
	}
	if err := required("user_id", st.UserID); err != nil {
		return err
	}
	if err := oneOf("provider", st.Provider, "oura", "whoop", "gcal", "msgraph"); err != nil {
		return err
	}
	if err := required("code_verifier", st.CodeVerifier); err != nil {
		return err
	}
	if st.ExpiresAt.IsZero() {
		return invalid("expires_at", "is required")
	}
	st.ExpiresAt = st.ExpiresAt.UTC()
	return nil
}

// OAuthStates saves and takes OAuth states. A state is single use: Take deletes it.
type OAuthStates struct{ pool *pgxpool.Pool }

// Save stores a new state and deletes expired ones, so abandoned connects don't pile up.
func (s *OAuthStates) Save(ctx context.Context, st OAuthState) error {
	if err := st.normalize(); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM oauth_states WHERE expires_at <= now()`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO oauth_states (state, user_id, provider, code_verifier, expires_at)
			VALUES (@state, @user_id, @provider, @code_verifier, @expires_at)`,
			pgx.NamedArgs{
				"state": st.State, "user_id": st.UserID, "provider": st.Provider,
				"code_verifier": st.CodeVerifier, "expires_at": st.ExpiresAt,
			})
		return err
	})
}

// Take deletes the state and returns it. An unknown state, one for another
// provider, or an expired one gives ErrNotFound; the caller can't tell them apart,
// and an expired row is deleted all the same.
func (s *OAuthStates) Take(ctx context.Context, provider, state string) (OAuthState, error) {
	var st OAuthState
	var live bool
	// Expiry is judged by the database clock, the same one Save uses to clean up.
	err := s.pool.QueryRow(ctx, `
		DELETE FROM oauth_states WHERE state = @state AND provider = @provider
		RETURNING state, user_id, provider, code_verifier, expires_at, expires_at > now()`,
		pgx.NamedArgs{"state": state, "provider": provider},
	).Scan(&st.State, &st.UserID, &st.Provider, &st.CodeVerifier, &st.ExpiresAt, &live)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !live) {
		return OAuthState{}, ErrNotFound
	}
	if err != nil {
		return OAuthState{}, err
	}
	return st, nil
}
