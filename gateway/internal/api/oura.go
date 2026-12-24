package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/providers/oura"
	"sleepplanner/gateway/internal/store"
)

// Oura connect and sync (plans/oura-ingest.md, phases 2 and 4):
//
//	GET  /v1/users/{userID}/connections/oura/authorize          {"authorize_url"}: Oura's allow screen
//	GET  /v1/oauth/oura/callback?code=&state=                   Oura sends the person back here
//	POST /v1/users/{userID}/connections/oura/sync?from=&to=&types=   runs a sync now
//	POST /v1/users/{userID}/connections/oura/refresh            the page's short run, at most every 30 min

// ouraRequestedScopes is every Oura scope except email: an email address says
// nothing about sleep, and it identifies the person.
var ouraRequestedScopes = []string{"personal", "daily", "heartrate", "workout", "tag", "session", "spo2", "heart_health", "ring_configuration", "stress"}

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

// ouraMissingScopesNotice is the notice on a sync that worked while some
// Oura data is not shared: the code, and the message around the scope list.
var ouraMissingScopesNotice = struct{ code, before, after string }{"oura_missing_scopes",
	"Some Oura data is not shared: ", ". Connect again and allow all items to share it."}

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
	s.handle("GET /v1/users/{userID}/connections/oura/authorize", s.ouraAuthorize)
	// Public: Oura sends the person's browser here. The single-use state names the person.
	s.mux.HandleFunc("GET /v1/oauth/oura/callback", s.ouraCallback)
	s.handle("POST /v1/users/{userID}/connections/oura/sync", s.ouraSync)
	s.handle("POST /v1/users/{userID}/connections/oura/refresh", s.ouraRefresh)
}

// ouraRefreshTimeout is the most a page run may take: under the server's
// WriteTimeout (30 s), so the answer still gets out.
const ouraRefreshTimeout = 20 * time.Second

// ouraRefresh runs a page run (plans/oura-fewer-calls.md, Design 3) when the
// person is due one: the last 3 dates of oura.PageTypes, at most every 30
// minutes, all or nothing, never waiting on another run. It answers
// {"refreshed": true} only when a run was kept, so the page knows to read
// again. No body or query is read.
func (s *Server) ouraRefresh(w http.ResponseWriter, r *http.Request) {
	if s.demoAnswer(w, r, map[string]bool{"refreshed": false}) {
		return
	}
	if !s.ouraConfigured(w) {
		return
	}
	userID, ok := pathUUID(w, r, "userID")
	if !ok {
		return
	}
	if !s.requireOuraConnection(w, r, userID) {
		return
	}
	sched := &oura.Scheduler{Store: s.store, Client: NewOuraClient(s.store, s.cfg), RunTimeout: ouraRefreshTimeout}
	// A closed tab must not undo a run half-way and leave no row: the next
	// load would then fetch again.
	kept, err := sched.RunOpen(context.WithoutCancel(r.Context()), userID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"refreshed": kept})
}

// ouraConfigured is false without the client credentials or the token key:
// without the key the callback could not store tokens, so authorize would
// send the person to Oura for nothing.
func (s *Server) ouraConfigured(w http.ResponseWriter) bool {
	if !s.cfg.OuraConfigured() {
		writeError(w, http.StatusServiceUnavailable, "not_configured", "Oura is not set up on this server")
		return false
	}
	return true
}

// OuraConfigured reports whether Oura can run on this server: the client
// credentials and the token key are all set. Without them the Oura routes
// answer 503, and cmd/gateway does not start the scheduler.
func (c Config) OuraConfigured() bool {
	return c.Sealer != nil && c.Oura.ClientID != "" && c.Oura.ClientSecret != ""
}

// NewOuraClient builds the Oura sync client from cfg. The sync route and the
// scheduler in cmd/gateway share it, so both call Oura the same way. st must
// be the pool's store, never one from InTx.
func NewOuraClient(st *store.Store, cfg Config) *oura.Client {
	return oura.NewClient(oura.Config{
		APIURL:     cfg.Oura.APIURL,
		OAuth:      ouraOAuth(cfg.Oura),
		Sealer:     cfg.Sealer,
		Store:      st,
		UseSandbox: cfg.Oura.UseSandbox,
	})
}

func (s *Server) ouraClient() *auth.Client {
	return ouraOAuth(s.cfg.Oura)
}

func ouraOAuth(o OuraConfig) *auth.Client {
	return &auth.Client{
		ClientID:     o.ClientID,
		ClientSecret: o.ClientSecret,
		AuthorizeURL: strings.TrimRight(o.AuthURL, "/") + "/oauth/authorize",
		TokenURL:     strings.TrimRight(o.APIURL, "/") + "/oauth/token",
		RedirectURL:  o.RedirectURL,
		Scopes:       ouraRequestedScopes,
	}
}

// ouraAuthorize saves a single-use state with its PKCE verifier, then answers
// the URL of Oura's allow screen as JSON. Not a 302: the route needs a Bearer
// header, so its caller is a page's fetch or curl, and a page cannot read a
// cross-origin redirect (plans/fe-ready.md).
func (s *Server) ouraAuthorize(w http.ResponseWriter, r *http.Request) {
	// A demo user goes to the page's own "connected" banner; no outside URL.
	if s.demoAnswer(w, r, map[string]string{"authorize_url": "/?oura=connected"}) {
		return
	}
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

	w.Header().Set("Cache-Control", "no-store") // the URL holds a single-use state
	writeJSON(w, http.StatusOK, map[string]string{"authorize_url": loc})
}

// ouraCallback takes the state, exchanges the code, and stores the connection
// as active with its sealed tokens. Nothing from the query or from Oura's
// replies is logged. Every answer goes through ouraReturn.
func (s *Server) ouraCallback(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.OuraConfigured() {
		s.ouraReturn(w, http.StatusServiceUnavailable, "not_configured", "Oura is not set up on this server", nil)
		return
	}
	q := r.URL.Query()
	state := q.Get("state")
	if state == "" {
		s.ouraReturn(w, http.StatusBadRequest, "invalid_state", "this connect link is not valid; start again", nil)
		return
	}
	st, err := s.store.OAuthStates.Take(r.Context(), "oura", state)
	if errors.Is(err, store.ErrNotFound) {
		s.ouraReturn(w, http.StatusBadRequest, "invalid_state", "this connect link has expired or was already used; start again", nil)
		return
	}
	if err != nil {
		s.ouraInternal(w, r, err)
		return
	}
	if q.Get("error") != "" {
		s.ouraReturn(w, http.StatusBadRequest, "oauth_denied", "Oura access was not allowed. Connect again and allow access.", nil)
		return
	}
	code := q.Get("code")
	if code == "" {
		s.ouraReturn(w, http.StatusBadRequest, "invalid", "code is missing", nil)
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
		s.ouraReturn(w, http.StatusBadGateway, "oauth_exchange_failed", "Oura did not accept the connect. Start again.", nil)
		return
	}

	// Refused scopes: asked for, but not in the granted list. If Oura lists no
	// scopes, nothing is known to be missing, and nothing is guessed. Oura
	// names granted scopes "extapi:personal" (seen in phase 6, 2026-12-13), so
	// that prefix is ignored here; plain names still match.
	var missing []string
	if tok.Scopes != nil {
		for _, sc := range ouraRequestedScopes {
			if !slices.ContainsFunc(tok.Scopes, func(g string) bool { return strings.TrimPrefix(g, "extapi:") == sc }) {
				missing = append(missing, sc)
			}
		}
	}

	var sealed store.SealedTokens
	sealed.ExpiresAt = tok.ExpiresAt
	if sealed.AccessTokenEnc, err = s.cfg.Sealer.Seal([]byte(tok.AccessToken)); err != nil {
		s.ouraInternal(w, r, errors.New("seal access token"))
		return
	}
	if tok.RefreshToken != "" {
		if sealed.RefreshTokenEnc, err = s.cfg.Sealer.Seal([]byte(tok.RefreshToken)); err != nil {
			s.ouraInternal(w, r, errors.New("seal refresh token"))
			return
		}
	}

	conn, err := s.store.Tokens.Connect(r.Context(), st.UserID, "oura", tok.Scopes, missing, sealed)
	if err != nil {
		if s.cfg.WebAppURL == "" {
			writeStoreError(w, r, err)
		} else if errors.Is(err, store.ErrNotFound) {
			s.ouraReturn(w, http.StatusNotFound, "not_found", "", nil)
		} else {
			s.ouraInternal(w, r, err)
		}
		return
	}
	s.ouraReturn(w, http.StatusOK, "connected", "", conn)
}

// ouraReturn ends the callback. With WEB_APP_URL set, the browser goes back
// to the web app with one word saying how it went (plans/web-app.md, Design
// 5): never an id, code, state or token. Unset: the JSON answer as before,
// body when given, else the error.
func (s *Server) ouraReturn(w http.ResponseWriter, status int, code, message string, body any) {
	if s.cfg.WebAppURL == "" {
		if body != nil {
			writeJSON(w, status, body)
		} else {
			writeError(w, status, code, message)
		}
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", s.cfg.WebAppURL+"/?oura="+code)
	w.WriteHeader(http.StatusSeeOther)
}

// ouraInternal is a 500 from the callback: logged, then returned.
func (s *Server) ouraInternal(w http.ResponseWriter, r *http.Request, err error) {
	logInternal(r, err)
	s.ouraReturn(w, http.StatusInternalServerError, "internal", "internal error", nil)
}

// ouraNotice tells the person some Oura data is not shared, and how to fix it.
type ouraNotice struct {
	Code          string   `json:"code"`
	Message       string   `json:"message"`
	ActionURL     string   `json:"action_url"`
	MissingScopes []string `json:"missing_scopes"`
}

type ouraSyncResponse struct {
	Notice *ouraNotice                `json:"notice,omitempty"`
	Types  map[string]oura.TypeReport `json:"types"`
}

// ouraSync runs one sync and returns a report per type: 200, or 502 when any
// type failed. A missing scope alone is not a failure: the 200 then carries a
// notice, built from connections.missing_scopes.
func (s *Server) ouraSync(w http.ResponseWriter, r *http.Request) {
	if s.demoAnswer(w, r, ouraSyncResponse{Types: map[string]oura.TypeReport{}}) {
		return
	}
	if !s.ouraConfigured(w) {
		return
	}
	userID, ok := pathUUID(w, r, "userID")
	if !ok {
		return
	}
	user, err := s.store.Users.Get(r.Context(), userID)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	from, to, types, err := parseOuraSyncQuery(r.URL.Query(), user.Timezone, time.Now())
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	if !s.requireOuraConnection(w, r, userID) {
		return
	}

	report, err := NewOuraClient(s.store, s.cfg).Sync(r.Context(), userID, from, to, types)
	switch {
	case errors.Is(err, oura.ErrReconnectNeeded):
		writeOuraPermissionError(w, userID, ouraReconnectNeeded)
		return
	case errors.Is(err, oura.ErrNotConnected): // the row changed after the check above
		writeOuraPermissionError(w, userID, ouraNotConnected)
		return
	case err != nil:
		internalError(w, r, err)
		return
	}

	missing, err := s.store.SyncState.MissingScopes(r.Context(), userID, "oura")
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	body := ouraSyncResponse{Types: report}
	if len(missing) > 0 {
		n := ouraMissingScopesNotice
		body.Notice = &ouraNotice{
			Code:          n.code,
			Message:       n.before + strings.Join(missing, ", ") + n.after,
			ActionURL:     ouraAuthorizePath(userID),
			MissingScopes: missing,
		}
	}
	status := http.StatusOK
	for _, t := range report {
		if t.Status == oura.StatusFailed {
			status = http.StatusBadGateway
		}
	}
	writeJSON(w, status, body)
}

// parseOuraSyncQuery reads ?from=&to=&types=. Dates are YYYY-MM-DD. Defaults:
// to = today in the user's zone, from = to minus 180 days. types is a comma
// list of Oura type names; absent means every type. Errors are
// *store.ValidationError naming the parameter.
func parseOuraSyncQuery(q url.Values, userTZ string, now time.Time) (from, to string, types []string, err error) {
	toDay := oura.Today(userTZ, now)
	if v := q.Get("to"); v != "" {
		if toDay, err = time.Parse(time.DateOnly, v); err != nil {
			return "", "", nil, &store.ValidationError{Field: "to", Message: "must be a date in YYYY-MM-DD form"}
		}
	}
	fromDay := toDay.AddDate(0, 0, -oura.ImportDays)
	if v := q.Get("from"); v != "" {
		if fromDay, err = time.Parse(time.DateOnly, v); err != nil {
			return "", "", nil, &store.ValidationError{Field: "from", Message: "must be a date in YYYY-MM-DD form"}
		}
	}
	from, to = fromDay.Format(time.DateOnly), toDay.Format(time.DateOnly)
	if from > to {
		return "", "", nil, &store.ValidationError{Field: "from", Message: "must not be after to"}
	}

	if q.Has("types") {
		for _, name := range strings.Split(q.Get("types"), ",") {
			name = strings.TrimSpace(name)
			if name == "" || slices.Contains(types, name) {
				continue
			}
			if _, ok := oura.LookupType(name); !ok {
				return "", "", nil, &store.ValidationError{Field: "types", Message: "must be a comma list of: " + ouraTypeNames()}
			}
			types = append(types, name)
		}
		if len(types) == 0 {
			return "", "", nil, &store.ValidationError{Field: "types", Message: "must name at least one of: " + ouraTypeNames()}
		}
	}
	return from, to, types, nil
}

func ouraTypeNames() string {
	names := make([]string, len(oura.DataTypes))
	for i, t := range oura.DataTypes {
		names[i] = t.Name
	}
	return strings.Join(names, ", ")
}
