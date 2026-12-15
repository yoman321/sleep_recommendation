package auth

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/sha256"
	"fmt"
	"regexp"
	"testing"
)

// G1 (plans/email-auth.md): passwords are PBKDF2-HMAC-SHA256, 600000 rounds,
// a 32-byte key and a 16-byte salt; email codes are 6 digits, stored as
// SHA-256(salt ‖ code). The expected values are worked out here, not trusted
// from the code under test.

func TestPasswordHash(t *testing.T) {
	const pw = "correct horse battery"
	ph, err := HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if len(ph.Hash) != 32 || len(ph.Salt) != 16 || ph.Iter != 600000 {
		t.Fatalf("hash %d bytes, salt %d bytes, iter %d; want 32, 16, 600000", len(ph.Hash), len(ph.Salt), ph.Iter)
	}
	want, err := pbkdf2.Key(sha256.New, pw, ph.Salt, 600000, 32)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ph.Hash, want) {
		t.Errorf("hash = %x, want pbkdf2.Key(sha256, pw, salt, 600000, 32) = %x", ph.Hash, want)
	}

	again, err := HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(again.Salt, ph.Salt) || bytes.Equal(again.Hash, ph.Hash) {
		t.Errorf("one password hashed twice gave the same salt or hash: salts %x, %x", ph.Salt, again.Salt)
	}

	if !CheckPassword(pw, ph) {
		t.Errorf("CheckPassword(right password) = false, want true")
	}
	if CheckPassword("correct horse batterY", ph) {
		t.Errorf("CheckPassword(one character changed) = true, want false")
	}
	if CheckPassword(pw, again) != true {
		t.Errorf("CheckPassword(right password, second hash) = false, want true")
	}
}

func TestEmailCode(t *testing.T) {
	six := regexp.MustCompile(`^[0-9]{6}$`)
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		code, salt, hash, err := NewEmailCode()
		if err != nil {
			t.Fatalf("NewEmailCode: %v", err)
		}
		if !six.MatchString(code) {
			t.Fatalf("code %q is not 6 digits", code)
		}
		if len(salt) != 16 || len(hash) != 32 {
			t.Fatalf("salt %d bytes, hash %d bytes; want 16, 32", len(salt), len(hash))
		}
		sum := sha256.Sum256(append(append([]byte{}, salt...), code...))
		if !bytes.Equal(hash, sum[:]) {
			t.Fatalf("hash = %x, want SHA-256(salt ‖ code) = %x", hash, sum)
		}
		if !CheckEmailCode(code, salt, hash) {
			t.Fatalf("CheckEmailCode(right code) = false")
		}
		var n int
		fmt.Sscanf(code, "%d", &n)
		wrong := fmt.Sprintf("%06d", (n+1)%1000000)
		if CheckEmailCode(wrong, salt, hash) {
			t.Fatalf("CheckEmailCode(%q, code %q) = true, want false", wrong, code)
		}
		seen[code] = true
	}
	// 1000 draws from a million: more than 990 distinct, or the codes are not random.
	if len(seen) < 990 {
		t.Errorf("%d distinct codes in 1000, want at least 990", len(seen))
	}
}
