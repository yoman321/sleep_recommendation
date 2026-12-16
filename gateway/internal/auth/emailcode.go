package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"math/big"
)

// NewEmailCode makes a 6-digit code to mail, a fresh 16-byte salt, and the
// hash to store: SHA-256(salt ‖ code). No hash hides a 6-digit code from
// offline guessing; the 15-minute life and 5 tries are the guard.
func NewEmailCode() (code string, salt, hash []byte, err error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", nil, nil, err
	}
	code = fmt.Sprintf("%06d", n.Int64())
	salt = make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", nil, nil, err
	}
	return code, salt, codeHash(code, salt), nil
}

// CheckEmailCode reports whether code matches the stored salt and hash.
func CheckEmailCode(code string, salt, hash []byte) bool {
	return len(hash) == sha256.Size && subtle.ConstantTimeCompare(codeHash(code, salt), hash) == 1
}

func codeHash(code string, salt []byte) []byte {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(code))
	return h.Sum(nil)
}
