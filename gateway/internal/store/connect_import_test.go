package store_test

import (
	"context"
	"testing"
	"time"

	"sleepplanner/gateway/internal/store"
)

// G22 (plans/oura-scheduled-sync.md, invariant 12): every connect sets
// connections.imported_at to null, so a reconnect makes the next scheduled run
// an import. imported_at is set with plain SQL, so this gate does not lean on
// SyncState.ImportFinished.
func TestConnectClearsImportedAt(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()

	u := newUser(t, st, "g22-reconnect")
	t.Cleanup(func() { _ = st.Users.Delete(context.Background(), u.ID) })

	exp := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	tokens := store.SealedTokens{AccessTokenEnc: []byte("sealed-access-1"), RefreshTokenEnc: []byte("sealed-refresh-1"), ExpiresAt: &exp}
	if _, err := st.Tokens.Connect(ctx, u.ID, "oura", []string{"daily"}, nil, tokens); err != nil {
		t.Fatalf("first Tokens.Connect: %v", err)
	}

	importedAt := func() *time.Time {
		t.Helper()
		var at *time.Time
		if err := st.Pool.QueryRow(ctx,
			`SELECT imported_at FROM connections WHERE user_id = $1 AND provider = 'oura'`, u.ID).Scan(&at); err != nil {
			t.Fatalf("read imported_at: %v", err)
		}
		return at
	}

	if at := importedAt(); at != nil {
		t.Errorf("after first connect: imported_at = %s, want null", at.Format(time.RFC3339))
	}

	want := time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)
	tag, err := st.Pool.Exec(ctx,
		`UPDATE connections SET imported_at = $2 WHERE user_id = $1 AND provider = 'oura'`, u.ID, want)
	if err != nil {
		t.Fatalf("set imported_at: %v", err)
	}
	if n := tag.RowsAffected(); n != 1 {
		t.Fatalf("set imported_at: %d rows updated, want 1", n)
	}
	if at := importedAt(); at == nil || !at.Equal(want) {
		t.Fatalf("before reconnect: imported_at = %v, want %s", at, want.Format(time.RFC3339))
	}

	tokens.AccessTokenEnc, tokens.RefreshTokenEnc = []byte("sealed-access-2"), []byte("sealed-refresh-2")
	if _, err := st.Tokens.Connect(ctx, u.ID, "oura", []string{"daily"}, nil, tokens); err != nil {
		t.Fatalf("second Tokens.Connect: %v", err)
	}
	if at := importedAt(); at != nil {
		t.Errorf("after reconnect: imported_at = %s, want null", at.Format(time.RFC3339))
	}
}
