package api

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"sleepplanner/gateway/internal/store"
)

// G3 (plans/public-api.md, D2): the limits through the server's routes, from
// the local edge (127.0.0.1) with X-Forwarded-For, Config{} (the default
// trusted list). The store has no pool and is never queried: every call here
// is answered before it.

// authRoutes are the five sign-in paths, which share one bucket per IP.
var authRoutes = []string{"/v1/auth/signup", "/v1/auth/verify", "/v1/auth/login", "/v1/auth/forgot", "/v1/auth/reset"}

// fromEdge is a request from the edge on 127.0.0.1 for client.
func fromEdge(method, path, client string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, path, body)
	r.RemoteAddr = "127.0.0.1:1"
	if client != "" {
		r.Header.Set("X-Forwarded-For", client)
	}
	return r
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// slotBody is what takeSlot writes when every hash slot is taken.
func slotBody(t *testing.T) []byte {
	t.Helper()
	full := &Server{hashSlots: make(chan struct{})}
	w := httptest.NewRecorder()
	if full.takeSlot(w) {
		t.Fatal("takeSlot on an unbuffered channel took a slot")
	}
	return w.Body.Bytes()
}

// wantRetryAfter checks Retry-After is a whole number of seconds in [1, max].
func wantRetryAfter(t *testing.T, step string, w *httptest.ResponseRecorder, max int) {
	t.Helper()
	v := w.Result().Header.Get("Retry-After")
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > max {
		t.Errorf("%s: Retry-After %q, want an integer from 1 to %d", step, v, max)
	}
}

func TestRateLimitAuthRoutes(t *testing.T) {
	h := newServer(store.New(nil), Config{}).mux
	n := 0
	for _, p := range authRoutes {
		for range 2 {
			n++
			if w := serve(h, fromEdge("POST", p, "198.51.100.1", nil)); w.Code != http.StatusBadRequest {
				t.Errorf("auth call %d, POST %s from 198.51.100.1: status %d, want 400 (body %s)", n, p, w.Code, w.Body)
			}
		}
	}
	w := serve(h, fromEdge("POST", "/v1/auth/login", "198.51.100.1", nil))
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("auth call 11 from 198.51.100.1: status %d, want 429 (body %s)", w.Code, w.Body)
	}
	if want := slotBody(t); !bytes.Equal(w.Body.Bytes(), want) {
		t.Errorf("auth call 11: body %q, want the takeSlot body %q", w.Body.Bytes(), want)
	}
	wantRetryAfter(t, "auth call 11", w, 30)

	if w := serve(h, fromEdge("POST", "/v1/auth/login", "198.51.100.2", nil)); w.Code != http.StatusBadRequest {
		t.Errorf("POST /v1/auth/login from 198.51.100.2: status %d, want 400 (body %s)", w.Code, w.Body)
	}
}

func TestRateLimitDemoStart(t *testing.T) {
	h := newServer(store.New(nil), Config{}).mux
	for i := 1; i <= 3; i++ {
		if w := serve(h, fromEdge("POST", "/v1/demo/start", "198.51.100.3", nil)); w.Code != http.StatusServiceUnavailable {
			t.Errorf("demo start %d with Demo nil: status %d, want 503 (body %s)", i, w.Code, w.Body)
		}
	}
	w := serve(h, fromEdge("POST", "/v1/demo/start", "198.51.100.3", nil))
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("demo start 4: status %d, want 429 (body %s)", w.Code, w.Body)
	}
	want := httptest.NewRecorder()
	writeError(want, http.StatusTooManyRequests, "rate_limited", "Too many demo starts from here. Try again later.")
	if !bytes.Equal(w.Body.Bytes(), want.Body.Bytes()) {
		t.Errorf("demo start 4: body %q, want %q", w.Body.Bytes(), want.Body.Bytes())
	}
	wantRetryAfter(t, "demo start 4", w, 1200)
}

// Guard: routes outside the two groups are never limited.
func TestRateLimitUnlimitedRoutes(t *testing.T) {
	h := newServer(store.New(nil), Config{}).mux
	for i := 1; i <= 20; i++ {
		if w := serve(h, fromEdge("GET", "/v1/demo", "198.51.100.4", nil)); w.Code != http.StatusOK {
			t.Errorf("GET /v1/demo call %d: status %d, want 200", i, w.Code)
		}
	}
	for i := 1; i <= 20; i++ {
		if w := serve(h, fromEdge("GET", "/v1/me", "198.51.100.4", nil)); w.Code != http.StatusUnauthorized {
			t.Errorf("GET /v1/me with no token, call %d: status %d, want 401", i, w.Code)
		}
	}
}

// Guard: RateLimitOff (tests only) limits nothing.
func TestRateLimitOff(t *testing.T) {
	h := newServer(store.New(nil), Config{RateLimitOff: true}).mux
	for i := 0; i < 12; i++ {
		p := authRoutes[i%len(authRoutes)]
		if w := serve(h, fromEdge("POST", p, "198.51.100.5", nil)); w.Code != http.StatusBadRequest {
			t.Errorf("RateLimitOff, auth call %d (POST %s): status %d, want 400", i+1, p, w.Code)
		}
	}
}
