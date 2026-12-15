package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// APITokenPrefix starts every API token, so people and secret scanners can spot one.
const APITokenPrefix = "slp_"

// APITokenLen is the length of an API token: the prefix and 43 base64url characters (32 bytes).
const APITokenLen = len(APITokenPrefix) + 43

// NewAPIToken makes a new API token from 32 random bytes, and the hash to store for it.
func NewAPIToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = APITokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	return token, HashAPIToken(token), nil
}

// HashAPIToken is the SHA-256 of the whole token. A fast hash is enough: 256
// random bits cannot be guessed back, and the hash must be stable to look it up.
func HashAPIToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
