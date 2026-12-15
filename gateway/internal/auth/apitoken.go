package auth

import "errors"

// NewAPIToken makes a new API token and its hash (plans/api-auth.md).
// Stub: not built yet.
func NewAPIToken() (token string, hash []byte, err error) {
	return "", nil, errors.New("api tokens: not built")
}

// HashAPIToken returns the hash stored for token. Stub: not built yet.
func HashAPIToken(token string) []byte {
	return nil
}
