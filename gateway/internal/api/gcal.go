package api

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/providers/gcal"
	"sleepplanner/gateway/internal/store"
)

// Google Calendar connect and sync (plans/day-plan.md, phase 1). Free/busy
// only: start and end, never a title.
//
//	GET  /v1/users/{userID}/connections/gcal/authorize   {"authorize_url"}: Google's allow screen
//	GET  /v1/oauth/gcal/callback?code=&state=            Google sends the person back here
//	POST /v1/users/{userID}/connections/gcal/sync        reads the busy times now

// gcalStateLife is how long a connect link works.
const gcalStateLife = 10 * time.Minute

// gcalReconnectMessage is the 409 text when Google access is lost. Google
// ends a "Testing" app's refresh tokens after 7 days (plans/day-plan.md, A3).
const gcalReconnectMessage = "Google Calendar needs you to connect again. While this app is in testing, Google ends the connection every 7 days."

// GCalConfigured reports whether Google Calendar can run on this server: the
// client credentials and the token key are all set. Without them the gcal
// routes answer 503, and cmd/gateway does not start the scheduler.
func (c Config) GCalConfigured() bool {
	return c.Sealer != nil && c.GCal.ClientID != "" && c.GCal.ClientSecret != ""
}

// NewGCalClient builds the Google Calendar sync client from cfg. now is the
// clock (nil: time.Now); the sync route and the scheduler share this.
func NewGCalClient(st *store.Store, cfg Config, now func() time.Time) *gcal.Client {
	return gcal.NewClient(gcal.Config{
		APIURL: cfg.GCal.APIURL,
		OAuth:  gcalOAuth(cfg.GCal),
		Sealer: cfg.Sealer,
		Store:  st,
		Now:    now,
	})
}

func gcalOAuth(g GCalConfig) *auth.Client {
	return &auth.Client{
		ClientID:     g.ClientID,
		ClientSecret: g.ClientSecret,
		AuthorizeURL: g.AuthURL,
		TokenURL:     g.TokenURL,
		RedirectURL:  g.RedirectURL,
		Scopes:       []string{gcal.Scope},
		// Without these Google sends no refresh token (plans/day-plan.md, A1).
		ExtraParams: url.Values{"access_type": {"offline"}, "prompt": {"consent"}},
	}
}

func (s *Server) mountGCal() {
	s.handle("GET /v1/users/{userID}/connections/gcal/authorize", s.gcalAuthorize)
	// Public: Google sends the person's browser here. The single-use state names the person.
	s.mux.HandleFunc("GET /v1/oauth/gcal/callback", s.gcalCallback)
	s.handle("POST /v1/users/{userID}/connections/gcal/sync", s.gcalSync)
}

func (s *Server) gcalConfigured(w http.ResponseWriter) bool {
	if !s.cfg.GCalConfigured() {
		writeError(w, http.StatusServiceUnavailable, "not_configured", "Google Calendar is not set up on this server")
		return false
	}
	return true
}

// gcalAuthorize saves a single-use state with its PKCE verifier and answers
// the URL of Google's allow screen as JSON, as ouraAuthorize does.
func (s *Server) gcalAuthorize(w http.ResponseWriter, r *http.Request) {
	if s.demoAnswer(w, r, map[string]string{"authorize_url": "/?gcal=connected"}) {
		return
	}
	if !s.gcalConfigured(w) {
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
	loc, err := gcalOAuth(s.cfg.GCal).AuthCodeURL(state, auth.Challenge(verifier))
	if err != nil {
		internalError(w, r, errors.New("GCAL_AUTH_URL does not parse"))
		return
	}
	if err := s.store.OAuthStates.Save(r.Context(), store.OAuthState{
		State: state, UserID: userID, Provider: "gcal", CodeVerifier: verifier,
		ExpiresAt: time.Now().Add(gcalStateLife),
	}); err != nil {
		writeStoreError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"authorize_url": loc})
}

// gcalCallback takes the state, exchanges the code, and stores the
// connection as active with its sealed tokens. Nothing from the query or
// from Google's replies is logged.
func (s *Server) gcalCallback(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.GCalConfigured() {
		s.gcalReturn(w, http.StatusServiceUnavailable, "not_configured", "Google Calendar is not set up on this server", nil)
		return
	}
	q := r.URL.Query()
	state := q.Get("state")
	if state == "" {
		s.gcalReturn(w, http.StatusBadRequest, "invalid_state", "this connect link is not valid; start again", nil)
		return
	}
	st, err := s.store.OAuthStates.Take(r.Context(), "gcal", state)
	if errors.Is(err, store.ErrNotFound) {
		s.gcalReturn(w, http.StatusBadRequest, "invalid_state", "this connect link has expired or was already used; start again", nil)
		return
	}
	if err != nil {
		s.gcalInternal(w, r, err)
		return
	}
	if q.Get("error") != "" {
		s.gcalReturn(w, http.StatusBadRequest, "oauth_denied", "Google Calendar access was not allowed. Connect again and allow access.", nil)
		return
	}
	code := q.Get("code")
	if code == "" {
		s.gcalReturn(w, http.StatusBadRequest, "invalid", "code is missing", nil)
		return
	}

	tok, err := gcalOAuth(s.cfg.GCal).Exchange(r.Context(), code, st.CodeVerifier)
	if err != nil {
		var te *auth.TokenError
		if errors.As(err, &te) {
			slog.Warn("gcal code exchange refused", "status", te.Status)
		} else {
			slog.Warn("gcal code exchange failed")
		}
		s.gcalReturn(w, http.StatusBadGateway, "oauth_exchange_failed", "Google did not accept the connect. Start again.", nil)
		return
	}

	// Google lists granted scopes as full URLs; compare them whole. No list:
	// nothing is known to be missing, and nothing is guessed.
	var missing []string
	if tok.Scopes != nil && !slices.Contains(tok.Scopes, gcal.Scope) {
		missing = []string{gcal.Scope}
	}

	var sealed store.SealedTokens
	sealed.ExpiresAt = tok.ExpiresAt
	if sealed.AccessTokenEnc, err = s.cfg.Sealer.Seal([]byte(tok.AccessToken)); err != nil {
		s.gcalInternal(w, r, errors.New("seal access token"))
		return
	}
	if tok.RefreshToken != "" {
		if sealed.RefreshTokenEnc, err = s.cfg.Sealer.Seal([]byte(tok.RefreshToken)); err != nil {
			s.gcalInternal(w, r, errors.New("seal refresh token"))
			return
		}
	}
	conn, err := s.store.Tokens.Connect(r.Context(), st.UserID, "gcal", tok.Scopes, missing, sealed)
	if err != nil {
		if s.cfg.WebAppURL == "" {
			writeStoreError(w, r, err)
		} else if errors.Is(err, store.ErrNotFound) {
			s.gcalReturn(w, http.StatusNotFound, "not_found", "", nil)
		} else {
			s.gcalInternal(w, r, err)
		}
		return
	}
	s.gcalReturn(w, http.StatusOK, "connected", "", conn)
}

// gcalReturn ends the callback as ouraReturn does, with ?gcal=<word>.
func (s *Server) gcalReturn(w http.ResponseWriter, status int, code, message string, body any) {
	if s.cfg.WebAppURL == "" {
		if body != nil {
			writeJSON(w, status, body)
		} else {
			writeError(w, status, code, message)
		}
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", s.cfg.WebAppURL+"/?gcal="+code)
	w.WriteHeader(http.StatusSeeOther)
}

func (s *Server) gcalInternal(w http.ResponseWriter, r *http.Request, err error) {
	logInternal(r, err)
	s.gcalReturn(w, http.StatusInternalServerError, "internal", "internal error", nil)
}

// writeGCalReconnect is the 409 that asks the person to connect Google
// Calendar again, with an action_url to that user's authorize route.
func writeGCalReconnect(w http.ResponseWriter, userID string) {
	writeJSON(w, http.StatusConflict, errorBody{Error: errorDetail{
		Code: "gcal_reconnect_needed", Message: gcalReconnectMessage,
		ActionURL: "/v1/users/" + userID + "/connections/gcal/authorize"}})
}

// gcalSync reads the busy times now: 200 {"busy_blocks": n}; 409 when there
// is no usable connection; 502 when Google's reply is refused.
func (s *Server) gcalSync(w http.ResponseWriter, r *http.Request) {
	if s.demoAnswer(w, r, map[string]int{"busy_blocks": 0}) {
		return
	}
	if !s.gcalConfigured(w) {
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
	n, err := NewGCalClient(s.store, s.cfg, nil).Sync(r.Context(), userID)
	switch {
	case errors.Is(err, gcal.ErrReconnectNeeded):
		writeGCalReconnect(w, userID)
	case errors.Is(err, gcal.ErrNotConnected):
		writeJSON(w, http.StatusConflict, errorBody{Error: errorDetail{
			Code: "gcal_not_connected", Message: "Connect your Google Calendar so we can read your busy times.",
			ActionURL: "/v1/users/" + userID + "/connections/gcal/authorize"}})
	case errors.Is(err, gcal.ErrBadReply):
		writeError(w, http.StatusBadGateway, "gcal_failed", "Google Calendar did not answer as expected. Try again later.")
	case err != nil:
		internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int{"busy_blocks": n})
	}
}
