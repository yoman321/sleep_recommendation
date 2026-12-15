package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
)

// PasswordIter is the PBKDF2-HMAC-SHA256 round count for new passwords
// (plans/email-auth.md). It is stored per row, so it can rise later.
const PasswordIter = 600000

// PasswordHash is a stored password: the PBKDF2 key, its salt and round count.
type PasswordHash struct {
	Hash []byte
	Salt []byte
	Iter int
}

// HashPassword makes a 32-byte PBKDF2-HMAC-SHA256 key with a fresh 16-byte salt.
func HashPassword(pw string) (PasswordHash, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return PasswordHash{}, err
	}
	key, err := pbkdf2.Key(sha256.New, pw, salt, PasswordIter, 32)
	if err != nil {
		return PasswordHash{}, err
	}
	return PasswordHash{Hash: key, Salt: salt, Iter: PasswordIter}, nil
}

// CheckPassword reports whether pw matches ph, comparing in constant time.
func CheckPassword(pw string, ph PasswordHash) bool {
	if len(ph.Hash) == 0 || len(ph.Salt) == 0 || ph.Iter <= 0 {
		DummyCheck(pw)
		return false
	}
	key, err := pbkdf2.Key(sha256.New, pw, ph.Salt, ph.Iter, len(ph.Hash))
	return err == nil && subtle.ConstantTimeCompare(key, ph.Hash) == 1
}

// dummySalt is fixed: DummyCheck only spends the time a real check would.
var dummySalt = make([]byte, 16)

// DummyCheck runs one PBKDF2 and throws it away, so a login for an unknown
// email, or one with no password yet, takes as long as a wrong password.
func DummyCheck(pw string) {
	_, _ = pbkdf2.Key(sha256.New, pw, dummySalt, PasswordIter, 32)
}
