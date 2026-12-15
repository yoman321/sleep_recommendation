package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// G2 (plans/fe-ready.md): CORS headers, unit, no database.

const listedOrigin = "http://localhost:5173"

// corsCall sends one request through withCORS and returns the answer and how
// many times next ran.
func corsCall(t *testing.T, origins []string, method string, hdr map[string]string) (*httptest.ResponseRecorder, int) {
	t.Helper()
	calls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(method, "/v1/users/x/nights", nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	withCORS(origins, next).ServeHTTP(rec, req)
	return rec, calls
}

// corsHeaders lists every Access-Control-* header name in the answer.
func corsHeaders(h http.Header) []string {
	var out []string
	for k := range h {
		if strings.HasPrefix(strings.ToLower(k), "access-control-") {
			out = append(out, k)
		}
	}
	return out
}

func noCredentialsNoStar(t *testing.T, what string, h http.Header) {
	t.Helper()
	if v := h.Get("Access-Control-Allow-Credentials"); v != "" {
		t.Errorf("%s: Access-Control-Allow-Credentials = %q, want none", what, v)
	}
	if h.Get("Access-Control-Allow-Origin") == "*" {
		t.Errorf("%s: Access-Control-Allow-Origin is *", what)
	}
}

func TestCORSHeaders(t *testing.T) {
	list := []string{listedOrigin}

	t.Run("listed origin", func(t *testing.T) {
		rec, calls := corsCall(t, list, "GET", map[string]string{"Origin": listedOrigin})
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != listedOrigin {
			t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, listedOrigin)
		}
		if !slices.Contains(rec.Header().Values("Vary"), "Origin") {
			t.Errorf("Vary = %q, want it to hold Origin", rec.Header().Values("Vary"))
		}
		if calls != 1 {
			t.Errorf("next ran %d times, want 1", calls)
		}
		noCredentialsNoStar(t, "listed GET", rec.Header())
	})

	t.Run("preflight from listed origin", func(t *testing.T) {
		rec, calls := corsCall(t, list, "OPTIONS", map[string]string{
			"Origin":                         listedOrigin,
			"Access-Control-Request-Method":  "GET",
			"Access-Control-Request-Headers": "authorization",
		})
		if rec.Code != http.StatusNoContent {
			t.Errorf("status %d, want 204", rec.Code)
		}
		if calls != 0 {
			t.Errorf("next ran %d times, want 0 (a preflight is answered before auth)", calls)
		}
		h := rec.Header()
		if got := h.Get("Access-Control-Allow-Origin"); got != listedOrigin {
			t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, listedOrigin)
		}
		var methods []string
		for _, m := range strings.Split(h.Get("Access-Control-Allow-Methods"), ",") {
			if m = strings.TrimSpace(m); m != "" {
				methods = append(methods, m)
			}
		}
		slices.Sort(methods)
		if want := []string{"DELETE", "GET", "POST", "PUT"}; !slices.Equal(methods, want) {
			t.Errorf("Access-Control-Allow-Methods = %q, want exactly %q", h.Get("Access-Control-Allow-Methods"), want)
		}
		allowHeaders := strings.ToLower(h.Get("Access-Control-Allow-Headers"))
		for _, want := range []string{"authorization", "content-type"} {
			if !strings.Contains(allowHeaders, want) {
				t.Errorf("Access-Control-Allow-Headers = %q, want it to hold %s", h.Get("Access-Control-Allow-Headers"), want)
			}
		}
		noCredentialsNoStar(t, "preflight", h)
	})

	t.Run("unlisted origin", func(t *testing.T) {
		rec, calls := corsCall(t, list, "GET", map[string]string{"Origin": "http://localhost:3000"})
		if got := corsHeaders(rec.Header()); len(got) != 0 {
			t.Errorf("CORS headers %q for an unlisted origin, want none", got)
		}
		if calls != 1 {
			t.Errorf("next ran %d times, want 1", calls)
		}
		rec, calls = corsCall(t, list, "OPTIONS", map[string]string{
			"Origin": "http://localhost:3000", "Access-Control-Request-Method": "GET"})
		if got := corsHeaders(rec.Header()); len(got) != 0 {
			t.Errorf("CORS headers %q on an unlisted preflight, want none", got)
		}
		if calls != 1 {
			t.Errorf("unlisted preflight: next ran %d times, want 1", calls)
		}
	})

	t.Run("no origin", func(t *testing.T) {
		rec, _ := corsCall(t, list, "GET", nil)
		if got := corsHeaders(rec.Header()); len(got) != 0 {
			t.Errorf("CORS headers %q with no Origin, want none", got)
		}
	})

	t.Run("empty list", func(t *testing.T) {
		rec, calls := corsCall(t, nil, "GET", map[string]string{"Origin": listedOrigin})
		if got := corsHeaders(rec.Header()); len(got) != 0 {
			t.Errorf("CORS headers %q with no list, want none", got)
		}
		if v := rec.Header().Values("Vary"); len(v) != 0 {
			t.Errorf("Vary = %q with no list, want none", v)
		}
		if calls != 1 {
			t.Errorf("next ran %d times, want 1", calls)
		}
	})
}

// G5b: handleSelf takes only GET /v1/me, and handle still refuses it.
func TestHandleSelfGuard(t *testing.T) {
	h := func(http.ResponseWriter, *http.Request, string) {}
	for _, p := range []string{"GET /v1/other", "POST /v1/me", "GET /v1/me/x"} {
		s := &Server{mux: http.NewServeMux()}
		if !panics(func() { s.handleSelf(p, h) }) {
			t.Errorf("handleSelf(%q) did not panic", p)
		}
	}
	s := &Server{mux: http.NewServeMux()}
	if panics(func() { s.handleSelf("GET /v1/me", h) }) {
		t.Errorf(`handleSelf("GET /v1/me") panicked`)
	}
	s = &Server{mux: http.NewServeMux()}
	if !panics(func() { s.handle("GET /v1/me", func(http.ResponseWriter, *http.Request) {}) }) {
		t.Errorf(`handle("GET /v1/me") did not panic`)
	}
}

func panics(f func()) (p bool) {
	defer func() { p = recover() != nil }()
	f()
	return false
}
