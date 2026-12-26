package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sleepplanner/gateway/internal/store"
)

// G4 and G5 (plans/public-api.md, D3 and D4): security headers on every
// answer, and the body cap before routing, through NewServerWithConfig.

// edgeHeaders are the five D4 headers every answer carries, with exact values.
var edgeHeaders = map[string]string{
	"X-Content-Type-Options":  "nosniff",
	"Cache-Control":           "no-store",
	"Referrer-Policy":         "no-referrer",
	"X-Frame-Options":         "DENY",
	"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
}

func wantEdgeHeaders(t *testing.T, step string, w *httptest.ResponseRecorder) {
	t.Helper()
	h := w.Result().Header
	for k, want := range edgeHeaders {
		if got := h.Values(k); len(got) != 1 || got[0] != want {
			t.Errorf("%s: %s = %q, want exactly %q", step, k, got, want)
		}
	}
}

// tooLarge is a POST to /v1/auth/login that declares 2 MiB but sends two bytes.
func tooLarge() *http.Request {
	r := httptest.NewRequest("POST", "/v1/auth/login", strings.NewReader("{}"))
	r.ContentLength = 2 << 20
	return r
}

func errCode(t *testing.T, w *httptest.ResponseRecorder) (code, msg string) {
	t.Helper()
	var b errorBody
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Errorf("body %q is not an error body: %v", w.Body.Bytes(), err)
	}
	return b.Error.Code, b.Error.Message
}

func TestEdgeHeaders(t *testing.T) {
	logLines(t) // request lines are G8's; keep them out of the output
	h := NewServerWithConfig(store.New(nil), Config{})

	w := serve(h, httptest.NewRequest("GET", "/v1/demo", nil))
	if w.Code != http.StatusOK {
		t.Errorf("GET /v1/demo: status %d, want 200", w.Code)
	}
	wantEdgeHeaders(t, "200 GET /v1/demo", w)

	w = serve(h, httptest.NewRequest("GET", "/nope", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("GET /nope: status %d, want 404", w.Code)
	}
	wantEdgeHeaders(t, "404 GET /nope", w)

	for i := 0; i < 10; i++ {
		serve(h, fromEdge("POST", authRoutes[i%len(authRoutes)], "198.51.100.1", nil))
	}
	w = serve(h, fromEdge("POST", "/v1/auth/login", "198.51.100.1", nil))
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("auth call 11: status %d, want 429", w.Code)
	}
	wantEdgeHeaders(t, "auth call 11 (429)", w)

	w = serve(h, tooLarge())
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("POST declaring 2 MiB: status %d, want 413", w.Code)
	}
	wantEdgeHeaders(t, "413", w)

	cors := NewServerWithConfig(store.New(nil), Config{CORSOrigins: []string{"http://localhost:5173"}})
	r := httptest.NewRequest("OPTIONS", "/v1/users/x/nights", nil)
	r.Header.Set("Origin", "http://localhost:5173")
	r.Header.Set("Access-Control-Request-Method", "GET")
	w = serve(cors, r)
	if w.Code != http.StatusNoContent {
		t.Errorf("preflight: status %d, want 204", w.Code)
	}
	wantEdgeHeaders(t, "preflight 204", w)
}

// A recovered panic's 500 carries the headers too: withEdge sets them before
// next runs (TestPanicLogsNoID's pair).
func TestEdgeHeadersOnPanic(t *testing.T) {
	logLines(t) // keep the panic's stack out of the output
	h := withMiddleware(withEdge(Config{}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })))
	w := serve(h, httptest.NewRequest("GET", "/boom", nil))
	if w.Code != http.StatusInternalServerError {
		t.Errorf("panic: status %d, want 500", w.Code)
	}
	wantEdgeHeaders(t, "panic 500", w)
}

func TestEdgeHSTS(t *testing.T) {
	logLines(t) // request lines are G8's; keep them out of the output
	w := serve(NewServerWithConfig(store.New(nil), Config{PublicURL: "https://x.example"}), httptest.NewRequest("GET", "/v1/demo", nil))
	if got := w.Result().Header.Values("Strict-Transport-Security"); len(got) != 1 || got[0] != "max-age=31536000" {
		t.Errorf("PublicURL set: Strict-Transport-Security = %q, want exactly %q", got, "max-age=31536000")
	}
	w = serve(NewServerWithConfig(store.New(nil), Config{}), httptest.NewRequest("GET", "/v1/demo", nil))
	if got := w.Result().Header.Values("Strict-Transport-Security"); len(got) != 0 {
		t.Errorf("PublicURL unset: Strict-Transport-Security = %q, want none", got)
	}
}

// G5: a declared size over 1 MiB is a 413 before routing.
func TestEdgeBodyTooLarge(t *testing.T) {
	logLines(t) // request lines are G8's; keep them out of the output
	w := serve(NewServerWithConfig(store.New(nil), Config{}), tooLarge())
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("POST /v1/auth/login declaring 2097152 bytes: status %d, want 413 (body %s)", w.Code, w.Body)
	}
	if code, _ := errCode(t, w); code != "too_large" {
		t.Errorf("POST declaring 2097152 bytes: code %q, want too_large", code)
	}
}

// Guard: exactly 1 MiB declared is not too large; the JSON is just bad.
func TestEdgeBodyAtLimit(t *testing.T) {
	logLines(t) // request lines are G8's; keep them out of the output
	r := httptest.NewRequest("POST", "/v1/auth/login", strings.NewReader(strings.Repeat("{", 1<<20)))
	if r.ContentLength != 1<<20 {
		t.Fatalf("ContentLength %d, want %d", r.ContentLength, 1<<20)
	}
	w := serve(NewServerWithConfig(store.New(nil), Config{}), r)
	if w.Code != http.StatusBadRequest {
		t.Errorf("POST declaring 1048576 bytes of {: status %d, want 400 (body %.200s)", w.Code, w.Body)
	}
}

// Guard: a chunked body (no declared size) is still cut at 1 MiB. The body
// is a valid JSON prefix, so only the cap can stop it.
func TestEdgeChunkedBodyCapped(t *testing.T) {
	logLines(t) // request lines are G8's; keep them out of the output
	const prefix = `{"email":"`
	body := prefix + strings.Repeat("a", 1<<20+1-len(prefix))
	r := httptest.NewRequest("POST", "/v1/auth/login", strings.NewReader(body))
	r.ContentLength = -1
	w := serve(NewServerWithConfig(store.New(nil), Config{}), r)
	if w.Code != http.StatusBadRequest {
		t.Errorf("chunked 1 MiB + 1: status %d, want 400 (body %s)", w.Code, w.Body)
	}
	if code, msg := errCode(t, w); code != "invalid_json" || msg != "body is too large" {
		t.Errorf("chunked 1 MiB + 1: code %q message %q, want invalid_json, %q", code, msg, "body is too large")
	}
}
