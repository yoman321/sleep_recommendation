package store_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"sleepplanner/gateway/internal/store"
)

// G9 (plans/api-auth.md): a token is stored only as its SHA-256 hash.

func TestAPITokenHashOnly(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	u := newUser(t, st, "g9")
	t.Cleanup(func() { _ = st.Users.Delete(ctx, u.ID) })

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	tok := "slp_" + base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(tok))

	got, err := st.APITokens.Create(ctx, store.APITokenInput{UserID: u.ID, Name: "g9"}, sum[:])
	if err != nil {
		t.Fatalf("APITokens.Create: %v", err)
	}

	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := st.Pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM api_tokens WHERE user_id = $1 AND token_hash = $2`, u.ID, sum[:]); n != 1 {
		t.Errorf("%d rows hold sha256(token) for the user, want 1", n)
	}
	if n := count(`SELECT count(*) FROM api_tokens WHERE strpos(api_tokens::text, $1) > 0`, tok); n != 0 {
		t.Errorf("%d rows hold the token itself, want 0", n)
	}

	rows, err := st.Pool.Query(ctx, `SELECT column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'api_tokens' ORDER BY column_name`)
	if err != nil {
		t.Fatal(err)
	}
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, c)
	}
	rows.Close()
	// last_used_at: plans/worker-scale.md, Design 1. A time, no form of the token.
	want := []string{"created_at", "id", "last_used_at", "name", "revoked_at", "token_hash", "updated_at", "user_id"}
	if !slices.Equal(cols, want) {
		t.Errorf("api_tokens columns = %v, want the 8 %v", cols, want)
	}

	// The model the store hands back carries no form of the token or its hash.
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{tok, hex.EncodeToString(sum[:]), base64.StdEncoding.EncodeToString(sum[:]),
		base64.RawStdEncoding.EncodeToString(sum[:]), base64.URLEncoding.EncodeToString(sum[:]),
		base64.RawURLEncoding.EncodeToString(sum[:])} {
		if strings.Contains(string(b), s) {
			t.Errorf("the APIToken model holds the token or a form of its hash: %s", b)
		}
	}
	if got.UserID != u.ID || got.Name != "g9" {
		t.Errorf("Create returned user %q name %q, want %q g9", got.UserID, got.Name, u.ID)
	}
}
