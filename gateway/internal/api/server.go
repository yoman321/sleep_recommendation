// Package api serves the gateway's HTTP API: basic CRUD over users and the
// tables that belong to them. Routes use Go's standard ServeMux patterns.
//
//	GET    /healthz
//	POST   /v1/users                       GET /v1/users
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
//	GET    /v1/users/{userID}/connections/oura/authorize   302 to Oura's allow screen
//	GET    /v1/oauth/oura/callback                         stores the connection and its sealed tokens
//	POST   /v1/users/{userID}/connections/oura/sync        fetches Oura data now, ?from=&to=&types=
//
//	Reads (reads.go, plans/oura-nights.md):
//	GET    /v1/users/{userID}/nights/{day}/detail          a night with its sessions and scores
//	GET    /v1/users/{userID}/time-series                  ?metric=&from=&to=&source=&context=, at most 7 days
//	GET    /v1/users/{userID}/provider-documents           ?type=&from=&to=&limit=, newest version of each
package api

import (
	"context"
	"net/http"
	"time"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

type Server struct {
	store *store.Store
	cfg   Config
	mux   *http.ServeMux
}

// Config is what the server needs beyond the store. The zero value serves
// everything except the Oura routes, which then answer 503 not_configured.
type Config struct {
	Sealer *auth.Sealer // nil when TOKEN_ENC_KEY is unset
	Oura   OuraConfig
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
	srv := &Server{store: s, cfg: cfg, mux: http.NewServeMux()}
	srv.routes()
	return withMiddleware(srv.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mountUsers()

	mount(s.mux, "connections", s.store.Connections)
	mount(s.mux, "sleep-sessions", s.store.SleepSessions)
	mount(s.mux, "workouts", s.store.Workouts)
	mount(s.mux, "busy-blocks", s.store.BusyBlocks)
	mount(s.mux, "daily-scores", s.store.DailyScores)
	mount(s.mux, "manual-logs", s.store.ManualLogs)
	mount(s.mux, "nights", s.store.Nights)
	mount(s.mux, "recommendations", s.store.Recommendations)
	s.mountOura()
	s.mountReads()

	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such route")
	})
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

// mount registers the five CRUD routes for one user-owned resource.
func mount[In store.Input, Out store.Row, PIn normalizer[In]](mux *http.ServeMux, name string, res *store.Resource[In, Out]) {
	coll := "/v1/users/{userID}/" + name
	item := coll + "/{id}"

	mux.HandleFunc("POST "+coll, func(w http.ResponseWriter, r *http.Request) {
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

	mux.HandleFunc("GET "+coll, func(w http.ResponseWriter, r *http.Request) {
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

	mux.HandleFunc("GET "+item, func(w http.ResponseWriter, r *http.Request) {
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

	mux.HandleFunc("PUT "+item, func(w http.ResponseWriter, r *http.Request) {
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

	mux.HandleFunc("DELETE "+item, func(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) mountUsers() {
	users := s.store.Users

	s.mux.HandleFunc("POST /v1/users", func(w http.ResponseWriter, r *http.Request) {
		in, ok := decodeInput[store.UserInput](w, r)
		if !ok {
			return
		}
		u, err := users.Create(r.Context(), in)
		if err != nil {
			writeStoreError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, u)
	})

	s.mux.HandleFunc("GET /v1/users", func(w http.ResponseWriter, r *http.Request) {
		f, ok := parseFilter(w, r)
		if !ok {
			return
		}
		list, err := users.List(r.Context(), f.Limit)
		if err != nil {
			writeStoreError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, listResponse[store.User]{Items: list})
	})

	s.mux.HandleFunc("GET /v1/users/{userID}", func(w http.ResponseWriter, r *http.Request) {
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

	s.mux.HandleFunc("PUT /v1/users/{userID}", func(w http.ResponseWriter, r *http.Request) {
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

	s.mux.HandleFunc("DELETE /v1/users/{userID}", func(w http.ResponseWriter, r *http.Request) {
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
