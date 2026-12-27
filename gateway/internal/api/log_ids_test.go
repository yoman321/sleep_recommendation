package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"sleepplanner/gateway/internal/store"
)

// G1 and G2 (plans/log-ids-localhost.md): error and panic log lines carry the
// route pattern, never the path, so no user id reaches the logs.

const (
	logUserID  = "6f1c2a7e-0b4d-4c55-9a3e-1d2f3a4b5c6d"
	logOtherID = "a0b1c2d3-e4f5-4a6b-8c7d-9e0f1a2b3c4d"
)

// lockedBuffer is written from handler goroutines, hence the lock.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// logLines points slog's default logger at a buffer until the test ends
// (the captureLogs idiom; that helper lives in package api_test).
func logLines(t *testing.T) func() []string {
	t.Helper()
	b := &lockedBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(b, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return func() []string {
		b.mu.Lock()
		defer b.mu.Unlock()
		s := strings.TrimSpace(b.buf.String())
		if s == "" {
			return nil
		}
		return strings.Split(s, "\n")
	}
}

func logField(t *testing.T, line, key string) any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatalf("log line is not JSON: %v: %s", err, line)
	}
	return m[key]
}

func TestInternalErrorLogsNoID(t *testing.T) {
	lines := logLines(t)
	const pattern = "GET /v1/users/{userID}/sleep"
	r := httptest.NewRequest(http.MethodGet, "/v1/users/"+logUserID+"/sleep?x="+logOtherID, nil)
	r.Pattern = pattern
	w := httptest.NewRecorder()

	internalError(w, r, errors.New("boom"))

	if w.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", w.Code)
	}
	got := lines()
	if len(got) != 1 {
		t.Fatalf("%d log lines, want 1: %q", len(got), got)
	}
	for _, id := range []string{logUserID, logOtherID} {
		if strings.Contains(got[0], id) {
			t.Errorf("log line holds id %s: %s", id, got[0])
		}
	}
	if p := logField(t, got[0], "pattern"); p != pattern {
		t.Errorf("pattern = %v, want %q", p, pattern)
	}
}

func TestPanicLogsNoID(t *testing.T) {
	lines := logLines(t)
	const pattern = "GET /v1/users/{userID}/boom"
	mux := http.NewServeMux()
	mux.HandleFunc(pattern, func(http.ResponseWriter, *http.Request) { panic("boom") })
	h := withMiddleware(mux)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/users/"+logUserID+"/boom", nil))

	if w.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", w.Code)
	}
	got := lines()
	if len(got) != 2 {
		t.Fatalf("%d log lines, want 2 (panic, request): %q", len(got), got)
	}
	for _, l := range got {
		if strings.Contains(l, logUserID) {
			t.Errorf("log line holds the user id: %s", l)
		}
	}
	if m := logField(t, got[0], "msg"); m != "panic" {
		t.Fatalf("first line msg = %v, want panic", m)
	}
	if p := logField(t, got[0], "pattern"); p != pattern {
		t.Errorf("panic line pattern = %v, want %q", p, pattern)
	}
}

// G8 (plans/public-api.md, D1 and D2): request lines stay method, pattern,
// status and duration behind the edge. No client IP, forwarded or peer.
func TestRequestLogsNoClientIP(t *testing.T) {
	const client = "203.0.113.77"
	lines := logLines(t)
	h := NewServerWithConfig(store.New(nil), Config{})

	want := []int{http.StatusOK, http.StatusNotFound, http.StatusRequestEntityTooLarge}
	reqs := []*http.Request{
		fromEdge("GET", "/v1/demo", client, nil),
		fromEdge("GET", "/nope", client, nil),
		fromEdge("POST", "/v1/auth/login", client, strings.NewReader("{}")),
	}
	reqs[2].ContentLength = 2 << 20
	for i := 0; i < 11; i++ {
		reqs = append(reqs, fromEdge("POST", authRoutes[i%len(authRoutes)], client, nil))
		if i < 10 {
			want = append(want, http.StatusBadRequest)
		} else {
			want = append(want, http.StatusTooManyRequests)
		}
	}
	for i, r := range reqs {
		if w := serve(h, r); w.Code != want[i] {
			t.Errorf("request %d (%s %s): status %d, want %d", i+1, r.Method, r.URL.Path, w.Code, want[i])
		}
	}

	var requests, limited int
	for _, l := range lines() {
		for _, ip := range []string{client, "127.0.0.1"} {
			if strings.Contains(l, ip) {
				t.Errorf("log line holds %s: %s", ip, l)
			}
		}
		if logField(t, l, "msg") != "request" {
			continue
		}
		requests++
		if logField(t, l, "status") == float64(http.StatusTooManyRequests) {
			limited++
		}
	}
	if requests != 14 {
		t.Errorf("%d request lines, want 14", requests)
	}
	if limited != 1 {
		t.Errorf("%d request lines with status 429, want 1", limited)
	}
}

// G8: a full key map warns at most once a minute per group, naming the group
// and never a key.
func TestRateLimitKeysFullWarnsOncePerMinute(t *testing.T) {
	lines := logLines(t)
	clock := newFakeClock()
	l := newLimiter("auth", 10, 30*time.Second, 1, clock.now)
	for i := 0; i < 10; i++ {
		if ok, _ := l.allow("203.0.113.200"); !ok {
			t.Fatalf("key a, call %d: denied, want allowed", i+1)
		}
	}
	keys := []string{"203.0.113.200"}
	for i := 1; i <= 50; i++ {
		k := "203.0.113." + strconv.Itoa(i)
		keys = append(keys, k)
		if ok, _ := l.allow(k); !ok {
			t.Errorf("new key %d on a full map: denied, want allowed (fail open)", i)
		}
		if i < 50 {
			clock.advance(time.Second) // 50 keys within one minute
		}
	}
	full := func() []string {
		var out []string
		for _, line := range lines() {
			if logField(t, line, "msg") == "rate limit keys full" {
				out = append(out, line)
			}
		}
		return out
	}
	got := full()
	if len(got) != 1 {
		t.Fatalf("after 50 new keys in one minute: %d %q lines, want 1: %q", len(got), "rate limit keys full", got)
	}
	if g := logField(t, got[0], "group"); g != "auth" {
		t.Errorf("warning group = %v, want auth", g)
	}

	clock.advance(12 * time.Second) // +61 s: the first warning came with key 1, at +0 s
	keys = append(keys, "203.0.113.99")
	if ok, _ := l.allow("203.0.113.99"); !ok {
		t.Errorf("new key at +61 s: denied, want allowed")
	}
	got = full()
	if len(got) != 2 {
		t.Errorf("at +61 s: %d %q lines, want 2: %q", len(got), "rate limit keys full", got)
	}
	for _, line := range got {
		for _, k := range keys {
			if strings.Contains(line, k) {
				t.Errorf("warning holds key %s: %s", k, line)
			}
		}
	}
}

// G3 (plans/public-web.md, D1): the page's request lines hold the pattern,
// never the query or the file name asked for.
func TestPageLogsPatternOnly(t *testing.T) {
	page := mustLoadPage(t, pageDir(t))
	lines := logLines(t)
	h := NewServerWithConfig(store.New(nil), Config{Page: page})
	for _, p := range []string{"/?oura=connected", "/assets/app-AbC12345.js", "/assets/secret-name.js"} {
		serve(h, httptest.NewRequest("GET", p, nil))
	}
	got := lines()
	want := []string{"GET /{$}", "GET /assets/{file}", "GET /assets/{file}"}
	if len(got) != len(want) {
		t.Fatalf("%d log lines, want %d: %q", len(got), len(want), got)
	}
	for i, l := range got {
		if m, p := logField(t, l, "msg"), logField(t, l, "pattern"); m != "request" || p != want[i] {
			t.Errorf("line %d: msg %v, pattern %v; want request, %s", i+1, m, p, want[i])
		}
		for _, bad := range []string{"connected", "AbC12345", "secret-name"} {
			if strings.Contains(l, bad) {
				t.Errorf("line %d holds %q: %s", i+1, bad, l)
			}
		}
	}
}
