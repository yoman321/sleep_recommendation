package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

// API auth (plans/api-auth.md). Every route but GET /healthz, the Oura
// callback, the five sign-in routes (handleAuth) and the 404 catch-all goes
// through handle: the caller sends "Authorization: Bearer <token>", and a
// token reaches only its own user's /v1/users/{userID}/... routes. Tokens are
// made by the CLI (internal/cli) or by sign-in (email_auth.go).

// handle registers a route that needs the owner's API token. A pattern with no
// /v1/users/{userID} has no owner to check, so it panics: such a route cannot start.
func (s *Server) handle(pattern string, h http.HandlerFunc) {
	if !strings.Contains(pattern, "/v1/users/{userID}") {
		panic("api: protected route " + pattern + " has no /v1/users/{userID}")
	}
	s.mux.HandleFunc(pattern, s.requireOwner(h))
}

// selfPatterns are the only routes handleSelf takes (plans/fe-ready.md,
// plans/web-app.md).
var selfPatterns = map[string]bool{
	"GET /v1/me":           true,
	"GET /v1/me/login":     true,
	"POST /v1/me/logout":   true,
	"POST /v1/me/password": true,
}

// handleSelf registers a route with no user id in its path: h gets the
// token's own user. Only the four /v1/me routes may use it, so no other
// route can skip the owner check by mistake.
func (s *Server) handleSelf(pattern string, h func(w http.ResponseWriter, r *http.Request, userID string)) {
	if !selfPatterns[pattern] {
		panic("api: " + pattern + " may not skip the owner check")
	}
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if owner, ok := s.tokenOwner(w, r); ok {
			h(w, r, owner)
		}
	})
}

// requireOwner runs h only for the owner's live token. Order: token (401),
// then the path id (400), then owner (404). A token for someone else gets the
// same 404 as an unknown id, so a token holder cannot tell which ids exist.
func (s *Server) requireOwner(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		owner, ok := s.tokenOwner(w, r)
		if !ok {
			return
		}
		id, err := uuid.Parse(r.PathValue("userID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid", "userID must be a UUID")
			return
		}
		if id.String() != owner { // both lowercase, so an upper-case own id still matches
			writeError(w, http.StatusNotFound, "not_found", "no such record")
			return
		}
		h(w, r)
	}
}

// tokenOwner returns the user id of the request's live token. Otherwise it
// writes the 401 (or a 500) and returns false.
func (s *Server) tokenOwner(w http.ResponseWriter, r *http.Request) (string, bool) {
	hash, ok := bearerHash(r)
	if !ok {
		unauthorized(w)
		return "", false
	}
	owner, err := s.store.APITokens.Lookup(r.Context(), hash)
	if errors.Is(err, store.ErrNotFound) {
		unauthorized(w)
		return "", false
	}
	if err != nil {
		// No path here: it holds the user id. The token is never logged.
		slog.Error("token check failed", "method", r.Method, "pattern", r.Pattern, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
		return "", false
	}
	return owner, true
}

// bearerHash reads "Authorization: Bearer <token>" and returns the token's
// hash. A header in any other shape, or a token not in the slp_ form, is
// refused before any database query. The query string is never read.
func bearerHash(r *http.Request) ([]byte, bool) {
	f := strings.Fields(r.Header.Get("Authorization"))
	if len(f) != 2 || !strings.EqualFold(f[0], "Bearer") {
		return nil, false
	}
	tok := f[1]
	if len(tok) != auth.APITokenLen || !strings.HasPrefix(tok, auth.APITokenPrefix) {
		return nil, false
	}
	for _, c := range tok[len(auth.APITokenPrefix):] {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return nil, false
		}
	}
	return auth.HashAPIToken(tok), true
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, "unauthorized", "send your API token as: Authorization: Bearer <token>")
}
