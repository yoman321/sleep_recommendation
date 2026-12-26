package auth

import (
	"bytes"
	"crypto/sha256"
	"regexp"
	"strings"
	"testing"
)

// G11 (plans/public-api.md, D7): invite codes are 80 random bits as 16
// Crockford base32 characters, shown as XXXX-XXXX-XXXX-XXXX, stored only as
// the SHA-256 of the 16 characters.

var inviteForm = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{4}){3}$`)

func TestInviteCodeForm(t *testing.T) {
	const n = 100
	seen := make(map[string]bool, n)
	for i := 0; i < n; i++ {
		code, hash, err := NewInviteCode()
		if err != nil {
			t.Fatalf("NewInviteCode: %v", err)
		}
		if len(code) != 19 || !inviteForm.MatchString(code) {
			t.Fatalf("code %q: %d characters, want 19 matching %s", code, len(code), inviteForm)
		}
		if seen[code] {
			t.Fatalf("code %q came twice in %d", code, i+1)
		}
		seen[code] = true
		canon := strings.ReplaceAll(code, "-", "")
		if len(hash) != 32 {
			t.Fatalf("hash of %q: %d bytes, want 32", code, len(hash))
		}
		if got := HashInviteCode(canon); !bytes.Equal(got, hash) {
			t.Fatalf("HashInviteCode(%q) = %x, want the hash NewInviteCode gave, %x", canon, got, hash)
		}
		if sum := sha256.Sum256([]byte(canon)); !bytes.Equal(hash, sum[:]) {
			t.Fatalf("hash of %q is not the SHA-256 of its 16 characters", code)
		}
	}
}
