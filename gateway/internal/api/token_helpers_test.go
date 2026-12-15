package api_test

import (
	"sync"
	"testing"

	"sleepplanner/gateway/internal/store"
)

// userTokens maps a user id to an API token for it, for helpers that are
// given only the id (the Oura envs' sync and authorize calls).
var userTokens sync.Map

// addToken makes a token for the user and keeps it in userTokens.
func addToken(t *testing.T, st *store.Store, userID string) {
	t.Helper()
	tok, _ := newToken(t, st, userID)
	userTokens.Store(userID, tok)
}

// tokenOf is the token addToken kept for the user, or "".
func tokenOf(userID string) string {
	tok, _ := userTokens.Load(userID)
	s, _ := tok.(string)
	return s
}
