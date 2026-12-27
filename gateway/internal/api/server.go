// Package api serves the gateway's HTTP API: basic CRUD over users and the
// tables that belong to them. Routes use Go's standard ServeMux patterns.
//
// Every route but GET /healthz, the Oura and Google callbacks, the five
// sign-in routes and the two demo routes needs the owner's API token,
// "Authorization: Bearer <token>" (auth.go). The built web page, when there
// is one, needs none either (page.go). Users are made by email sign-up
// (email_auth.go), by the gateway's CLI, or as demo users (demo.go). The
// sign-in routes and demo start are limited per client IP (ratelimit.go,
// clientip.go); every answer carries the security headers and every body is
// capped at 1 MiB (edge.go).
//
//	GET    /healthz
//	GET    /, GET /assets/{file}           the built web page, only with WEB_DIR (page.go)
//	POST   /v1/auth/signup|verify|login|forgot|reset   email sign-in, no token (email_auth.go)
//	GET    /v1/demo, POST /v1/demo/start   the demo button, no token (demo.go)
//	GET    /v1/me                          the token's own user
//	GET    /v1/me/login, POST /v1/me/logout|password   the token's own login (self.go)
//	GET    /v1/users/{userID}              PUT, DELETE (delete cascades to all their data)
//
//	For each resource below:
//	POST   /v1/users/{userID}/{resource}       create, or update the row with the same natural key
//	GET    /v1/users/{userID}/{resource}       list, newest first, ?from=&to=&limit=
//	GET    /v1/users/{userID}/{resource}/{id}
//	PUT    /v1/users/{userID}/{resource}/{id}  replace
//	DELETE /v1/users/{userID}/{resource}/{id}
//
//	resources: connections, sleep-sessions, workouts, busy-blocks, daily-scores,
//	           manual-logs, nights, recommendations
//
//	Oura connect and sync (oura.go):
//	GET    /v1/users/{userID}/connections/oura/authorize   {"authorize_url"}: Oura's allow screen
//	GET    /v1/oauth/oura/callback                         stores the connection and its sealed tokens
//	POST   /v1/users/{userID}/connections/oura/sync        fetches Oura data now, ?from=&to=&types=
//	POST   /v1/users/{userID}/connections/oura/refresh     the page's short run, {"refreshed"}
//
//	Reads (reads.go, plans/oura-nights.md):
//	GET    /v1/users/{userID}/nights/{day}/detail          a night with its sessions and scores
//	GET    /v1/users/{userID}/time-series                  ?metric=&from=&to=&source=&context=, at most 7 days
//	GET    /v1/users/{userID}/provider-documents           ?type=&from=&to=&limit=, newest version of each
package api

import (
	"context"
	"net/http"
	"net/netip"
	"time"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/demo"
	"sleepplanner/gateway/internal/mail"
	"sleepplanner/gateway/internal/store"
)

type Server struct {
	store *store.Store
	cfg   Config
	mux   *http.ServeMux
	// hashSlots caps the password hashes running at once (email_auth.go).
	hashSlots chan struct{}
	// limiters are the per-IP limits by group (ratelimit.go). Nil: nothing
	// is limited.
	limiters map[string]*limiter
}

// Config is what the server needs beyond the store. The zero value serves
// everything except the Oura routes, which then answer 503 not_configured.
type Config struct {
	Sealer *auth.Sealer // nil when TOKEN_ENC_KEY is unset
	Oura   OuraConfig
	// CORSOrigins are the exact origins a browser page may call from
	// (CORS_ORIGINS). Empty: no CORS headers.
	CORSOrigins []string
	// Mail sends the sign-in codes (SMTP_*). Nil: sign-up and forgot answer
	// 503 not_configured; login, verify and reset still work.
	Mail mail.Sender
	// WebAppURL is the web app's origin (WEB_APP_URL). Set: the Oura and
	// Google callbacks send the browser back there. Empty: they answer JSON.
	WebAppURL string
	// GCal holds the Google Calendar OAuth settings (GCAL_*).
	GCal GCalConfig
	// Demo is the demo snapshot (DEMO_SNAPSHOT) that POST /v1/demo/start
	// fills each demo user from. Nil: the demo is off
	// (plans/demo-account.md, Design 4).
	Demo *demo.Snapshot
	// PublicURL is the gateway's https origin (PUBLIC_URL); set, every
	// answer carries HSTS (edge.go).
	PublicURL string
	// TrustedProxies are the peers whose X-Forwarded-For is read; nil means
	// DefaultTrustedProxies (clientip.go).
	TrustedProxies []netip.Prefix
	// SignupInvite: sign-up needs an invite code (SIGNUP=invite,
	// email_auth.go).
	SignupInvite bool
	// Page is the built web page (WEB_DIR, page.go). Nil: no page is served.
	Page *Page
	// RateLimitOff turns the per-IP limits off. Tests only; cmd/gateway never
	// sets it.
	RateLimitOff bool
}

// GCalConfig holds the Google Calendar settings (GCAL_* env vars). An empty
// ClientID or ClientSecret means Google Calendar is not configured.
type GCalConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string // where Google sends the person back: .../v1/oauth/gcal/callback
	AuthURL      string // full URL of Google's authorize endpoint
	TokenURL     string // full URL of Google's token endpoint
	APIURL       string // base of the Calendar API, e.g. https://www.googleapis.com/calendar/v3
}

// OuraConfig holds the Oura OAuth settings (OURA_* env vars). An empty
// ClientID or ClientSecret means Oura is not configured.
type OuraConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string // where Oura sends the person back: .../v1/oauth/oura/callback
	AuthURL      string // base of the authorize URL, e.g. https://cloud.ouraring.com
	APIURL       string // base of the token URL and the API, e.g. https://api.ouraring.com
	UseSandbox   bool   // OURA_USE_SANDBOX: the client calls /v2/sandbox/usercollection/...
}

// NewServer serves the API with no Oura settings and no token sealer.
func NewServer(s *store.Store) http.Handler {
	return NewServerWithConfig(s, Config{})
}

// NewServerWithConfig serves the API with the given settings.
func NewServerWithConfig(s *store.Store, cfg Config) http.Handler {
	srv := newServer(s, cfg)
	return withMiddleware(withEdge(cfg, withCORS(cfg.CORSOrigins, srv.mux)))
}

// newServer builds the server with its routes; tests in this package reach
// its hash slots through it.
func newServer(s *store.Store, cfg Config) *Server {
	srv := &Server{store: s, cfg: cfg, mux: http.NewServeMux(), hashSlots: make(chan struct{}, hashSlotCount)}
	if !cfg.RateLimitOff {
		srv.limiters = newLimiters() // before routes: limited reads them at registration
	}
	srv.routes()
	return srv
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mountUsers()

	mount(s.handle, "connections", s.store.Connections)
	mount(s.handle, "sleep-sessions", s.store.SleepSessions)
	mount(s.handle, "workouts", s.store.Workouts)
	mount(s.handle, "busy-blocks", s.store.BusyBlocks)
	mount(s.handle, "daily-scores", s.store.DailyScores)
	mount(s.handle, "manual-logs", s.store.ManualLogs)
	mount(s.handle, "nights", s.store.Nights)
	mount(s.handle, "recommendations", s.store.Recommendations)
	s.mountOura()
	s.mountGCal()
	s.mountReads()
	s.mountEmailAuth()
	s.mountSelf()
	s.mountDemo()
	s.mountPage()

	s.mux.HandleFunc("/", noRoute)
}

func noRoute(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "no such route")
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Pool.Ping(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "db_unavailable", "database is not reachable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type listResponse[T any] struct {
	Items []T `json:"items"`
}

// normalizer is satisfied by *XInput types: Normalize trims, fills defaults,
// converts times to UTC and validates, in place.
type normalizer[T any] interface {
	*T
	Normalize() error
}

// decodeInput reads and normalizes a request body into an input value.
func decodeInput[In any, PIn normalizer[In]](w http.ResponseWriter, r *http.Request) (In, bool) {
	var in In
	if !decodeJSON(w, r, &in) {
		return in, false
	}
	if err := PIn(&in).Normalize(); err != nil {
		writeStoreError(w, r, err)
		return in, false
	}
	return in, true
}

// mount registers the five CRUD routes for one user-owned resource, through
// handle, so each needs the owner's token.
func mount[In store.Input, Out store.Row, PIn normalizer[In]](handle func(string, http.HandlerFunc), name string, res *store.Resource[In, Out]) {
	coll := "/v1/users/{userID}/" + name
	item := coll + "/{id}"

	handle("POST "+coll, func(w http.ResponseWriter, r *http.Request) {
		userID, ok := pathUUID(w, r, "userID")
		if !ok {
			return
		}
		in, ok := decodeInput[In, PIn](w, r)
		if !ok {
			return
		}
		out, created, err := res.Create(r.Context(), userID, in)
		if err != nil {
			writeStoreError(w, r, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		writeJSON(w, status, out)
	})

	handle("GET "+coll, func(w http.ResponseWriter, r *http.Request) {
		userID, ok := pathUUID(w, r, "userID")
		if !ok {
			return
		}
		f, ok := parseFilter(w, r)
		if !ok {
			return
		}
		items, err := res.List(r.Context(), userID, f)
		if err != nil {
			writeStoreError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, listResponse[Out]{Items: items})
	})

	handle("GET "+item, func(w http.ResponseWriter, r *http.Request) {
		userID, ok := pathUUID(w, r, "userID")
		if !ok {
			return
		}
		id, ok := pathUUID(w, r, "id")
		if !ok {
			return
		}
		out, err := res.Get(r.Context(), userID, id)
		if err != nil {
			writeStoreError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})

	handle("PUT "+item, func(w http.ResponseWriter, r *http.Request) {
		userID, ok := pathUUID(w, r, "userID")
		if !ok {
			return
		}
		id, ok := pathUUID(w, r, "id")
		if !ok {
			return
		}
		in, ok := decodeInput[In, PIn](w, r)
		if !ok {
			return
		}
		out, err := res.Update(r.Context(), userID, id, in)
		if err != nil {
			writeStoreError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})

	handle("DELETE "+item, func(w http.ResponseWriter, r *http.Request) {
		userID, ok := pathUUID(w, r, "userID")
		if !ok {
			return
		}
		id, ok := pathUUID(w, r, "id")
		if !ok {
			return
		}
		if err := res.Delete(r.Context(), userID, id); err != nil {
			writeStoreError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// mountUsers serves a user's own record. Creating and listing users is the
// CLI's job (plans/api-auth.md, U2); the owner may still delete themself (U6).
func (s *Server) mountUsers() {
	users := s.store.Users

	// The token's own user, for a page that holds only a token (plans/fe-ready.md).
	s.handleSelf("GET /v1/me", func(w http.ResponseWriter, r *http.Request, userID string) {
		u, err := users.Get(r.Context(), userID)
		if err != nil {
			writeStoreError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, u)
	})

	s.handle("GET /v1/users/{userID}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathUUID(w, r, "userID")
		if !ok {
			return
		}
		u, err := users.Get(r.Context(), id)
		if err != nil {
			writeStoreError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, u)
	})

	s.handle("PUT /v1/users/{userID}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathUUID(w, r, "userID")
		if !ok {
			return
		}
		in, ok := decodeInput[store.UserInput](w, r)
		if !ok {
			return
		}
		u, err := users.Update(r.Context(), id, in)
		if err != nil {
			writeStoreError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, u)
	})

	s.handle("DELETE /v1/users/{userID}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathUUID(w, r, "userID")
		if !ok {
			return
		}
		if err := users.Delete(r.Context(), id); err != nil {
			writeStoreError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
