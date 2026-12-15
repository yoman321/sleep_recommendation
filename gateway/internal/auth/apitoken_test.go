package auth

import (
	"bytes"
	"crypto/sha256"
	"regexp"
	"testing"
)

// G1 (plans/api-auth.md): the API token form and its hash.

var apiTokenForm = regexp.MustCompile(`^slp_[A-Za-z0-9_-]{43}$`)

func TestAPITokenForm(t *testing.T) {
	const n = 1000
	seen := make(map[string]bool, n)
	for i := 0; i < n; i++ {
		tok, hash, err := NewAPIToken()
		if err != nil {
			t.Fatalf("NewAPIToken: %v", err)
		}
		if len(tok) != 47 {
			t.Fatalf("token %d is %d chars, want 47", i, len(tok))
		}
		if !apiTokenForm.MatchString(tok) {
			t.Fatalf("token %d does not match %s", i, apiTokenForm)
		}
		if seen[tok] {
			t.Fatalf("token %d repeats an earlier one", i)
		}
		seen[tok] = true
		sum := sha256.Sum256([]byte(tok))
		if len(hash) != 32 || !bytes.Equal(hash, sum[:]) {
			t.Fatalf("token %d: hash is %d bytes and not sha256(token)", i, len(hash))
		}
		if got := HashAPIToken(tok); !bytes.Equal(got, sum[:]) {
			t.Fatalf("token %d: HashAPIToken gave %d bytes, not sha256(token)", i, len(got))
		}
	}
	if len(seen) != n {
		t.Fatalf("%d distinct tokens, want %d", len(seen), n)
	}
}
