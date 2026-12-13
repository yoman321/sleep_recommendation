package api

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

// Oura connect (plans/oura-ingest.md, phase 2):
//
//	GET /v1/users/{userID}/connections/oura/authorize   302 to Oura's allow screen
//	GET /v1/oauth/oura/callback?code=&state=            Oura sends the person back here

// ouraRequestedScopes is every Oura scope except email: an email address says
// nothing about sleep, and it identifies the person.
var ouraRequestedScopes = []string{"personal", "daily", "heartrate", "workout", "tag", "session", "spo2", "heart_health"}

// ouraStateLife is how long a connect link works.
const ouraStateLife = 10 * time.Minute

// ouraPermission names an Oura permission error (plans/oura-ingest.md,
// "Permission errors"): the person must connect Oura, or connect it again.
type ouraPermission int

const (
	ouraNotConnected    ouraPermission = iota // 409 oura_not_connected
	ouraReconnectNeeded                       // 409 oura_reconnect_needed
)

// ouraPermissionErrors holds the code and the person-facing message of each
// permission error, all in one place. Messages name no data values and no tokens.
var ouraPermissionErrors = map[ouraPermission]struct{ code, message string }{
	ouraNotConnected: {"oura_not_connected",
		"Connect your Oura ring so we can read your sleep data."},
	// The user's text (2026-12-12), in place of the plan's.
	ouraReconnectNeeded: {"oura_reconnect_needed",
		"Something went wrong with your Oura connection. Check that this app still has access in your Oura account, then connect again."},
}

// ouraAuthorizePath is the action_url of every Oura permission error.
func ouraAuthorizePath(userID string) string {
	return "/v1/users/" + userID + "/connections/oura/authorize"
}

// writeOuraPermissionError writes the 409 that asks the person to connect
// Oura, with an action_url to that user's authorize route.
func writeOuraPermissionError(w http.ResponseWriter, userID string, p ouraPermission) {
	e := ouraPermissionErrors[p]
	writeJSON(w, http.StatusConflict, errorBody{Error: errorDetail{
		Code: e.code, Message: e.message, ActionURL: ouraAuthorizePath(userID)}})
}

// requireOuraConnection is the check before an Oura sync. It returns true when
// the user's oura connection is active and has tokens. Otherwise it writes the
// 409 permission error (oura_not_connected, or oura_reconnect_needed for
// status revoked or error) and returns false.
// An active row with no tokens counts as not connected (BACKLOG.md: the
// generic connections route can make one by hand).
func (s *Server) requireOuraConnection(w http.ResponseWriter, r *http.Request, userID string) bool {
	// At most one row per provider, so the user's few connections are read whole.
	conns, err := s.store.Connections.List(r.Context(), userID, store.ListFilter{})
	if err != nil {
		writeStoreError(w, r, err)
		return false
	}
	for _, c := range conns {
		if c.Provider != "oura" {
			continue
		}
		switch {
		case c.Status == "active" && c.HasTokens:
			return true
		case c.Status == "error" || c.Status == "revoked":
			writeOuraPermissionError(w, userID, ouraReconnectNeeded)
			return false
		}
	}
	writeOuraPermissionError(w, userID, ouraNotConnected)
	return false
}

func (s *Server) mountOura() {
	s.mux.HandleFunc("GET /v1/users/{userID}/connections/oura/authorize", s.ouraAuthorize)
	s.mux.HandleFunc("GET /v1/oauth/oura/callback", s.ouraCallback)
}

// ouraConfigured is false without the client credentials or the token key:
// without the key the callback could not store tokens, so authorize would
// send the person to Oura for nothing.
func (s *Server) ouraConfigured(w http.ResponseWriter) bool {
	o := s.cfg.Oura
	if s.cfg.Sealer == nil || o.ClientID == "" || o.ClientSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "not_configured", "Oura is not set up on this server")
		return false
	}
	return true
}

func (s *Server) ouraClient() *auth.Client {
	o := s.cfg.Oura
	return &auth.Client{
		ClientID:     o.ClientID,
		ClientSecret: o.ClientSecret,
		AuthorizeURL: strings.TrimRight(o.AuthURL, "/") + "/oauth/authorize",
		TokenURL:     strings.TrimRight(o.APIURL, "/") + "/oauth/token",
		RedirectURL:  o.RedirectURL,
		Scopes:       ouraRequestedScopes,
	}
}

// ouraAuthorize saves a single-use state with its PKCE verifier, then sends
// the person to Oura's allow screen.
func (s *Server) ouraAuthorize(w http.ResponseWriter, r *http.Request) {
	if !s.ouraConfigured(w) {
		return
	}
	userID, ok := pathUUID(w, r, "userID")
	if !ok {
		return
	}
	if _, err := s.store.Users.Get(r.Context(), userID); err != nil {
		writeStoreError(w, r, err)
		return
	}

	state, err := auth.NewState()
	if err != nil {
		internalError(w, r, err)
		return
	}
	verifier, err := auth.NewVerifier()
	if err != nil {
		internalError(w, r, err)
		return
	}
	// Built before the state is saved, so a bad OURA_AUTH_URL leaves no state behind.
	loc, err := s.ouraClient().AuthCodeURL(state, auth.Challenge(verifier))
	if err != nil {
		internalError(w, r, errors.New("OURA_AUTH_URL does not parse"))
		return
	}
	if err := s.store.OAuthStates.Save(r.Context(), store.OAuthState{
		State: state, UserID: userID, Provider: "oura", CodeVerifier: verifier,
		ExpiresAt: time.Now().Add(ouraStateLife),
	}); err != nil {
		writeStoreError(w, r, err)
		return
	}

	w.Header().Set("Location", loc)
	w.Header().Set("Cache-Control", "no-store") // the URL holds a single-use state
	w.WriteHeader(http.StatusFound)
}

// ouraCallback takes the state, exchanges the code, and stores the connection
// as active with its sealed tokens. Nothing from the query or from Oura's
// replies is logged.
func (s *Server) ouraCallback(w http.ResponseWriter, r *http.Request) {
	if !s.ouraConfigured(w) {
		return
	}
	q := r.URL.Query()
	state := q.Get("state")
	if state == "" {
		writeError(w, http.StatusBadRequest, "invalid_state", "this connect link is not valid; start again")
		return
	}
	st, err := s.store.OAuthStates.Take(r.Context(), "oura", state)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "invalid_state", "this connect link has expired or was already used; start again")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if q.Get("error") != "" {
		writeError(w, http.StatusBadRequest, "oauth_denied", "Oura access was not allowed. Connect again and allow access.")
		return
	}
	code := q.Get("code")
	if code == "" {
		writeError(w, http.StatusBadRequest, "invalid", "code is missing")
		return
	}

	tok, err := s.ouraClient().Exchange(r.Context(), code, st.CodeVerifier)
	if err != nil {
		// Status only: Oura's reply body and the code stay out of the logs.
		var te *auth.TokenError
		if errors.As(err, &te) {
			slog.Warn("oura code exchange refused", "status", te.Status)
		} else {
			slog.Warn("oura code exchange failed", "err", err)
		}
		writeError(w, http.StatusBadGateway, "oauth_exchange_failed", "Oura did not accept the connect. Start again.")
		return
	}

	// Refused scopes: asked for, but not in the granted list. If Oura lists no
	// scopes, nothing is known to be missing, and nothing is guessed.
	var missing []string
	if tok.Scopes != nil {
		for _, sc := range ouraRequestedScopes {
			if !slices.Contains(tok.Scopes, sc) {
				missing = append(missing, sc)
			}
		}
	}

	var sealed store.SealedTokens
	sealed.ExpiresAt = tok.ExpiresAt
	if sealed.AccessTokenEnc, err = s.cfg.Sealer.Seal([]byte(tok.AccessToken)); err != nil {
		internalError(w, r, errors.New("seal access token"))
		return
	}
	if tok.RefreshToken != "" {
		if sealed.RefreshTokenEnc, err = s.cfg.Sealer.Seal([]byte(tok.RefreshToken)); err != nil {
			internalError(w, r, errors.New("seal refresh token"))
			return
		}
	}

	conn, err := s.store.Tokens.Connect(r.Context(), st.UserID, "oura", tok.Scopes, missing, sealed)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, conn)
}
