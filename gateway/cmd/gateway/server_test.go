package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sleepplanner/gateway/internal/store"
)

// G6 (plans/public-api.md, D3): the gateway's http.Server caps header size
// and keeps its timeouts, and run()'s wiring carries the edge, the limits and
// invite sign-up into the served handler.

func TestHTTPServerLimits(t *testing.T) {
	h := http.NotFoundHandler()
	srv := newHTTPServer("127.0.0.1:1", h)
	if srv.Addr != "127.0.0.1:1" || srv.Handler == nil {
		t.Errorf("Addr %q, Handler nil %v; want 127.0.0.1:1 and the handler", srv.Addr, srv.Handler == nil)
	}
	if srv.MaxHeaderBytes != 32768 {
		t.Errorf("MaxHeaderBytes = %d, want 32768", srv.MaxHeaderBytes)
	}
	for _, c := range []struct {
		name      string
		got, want time.Duration
	}{
		{"ReadHeaderTimeout", srv.ReadHeaderTimeout, 5 * time.Second},
		{"ReadTimeout", srv.ReadTimeout, 15 * time.Second},
		{"WriteTimeout", srv.WriteTimeout, 30 * time.Second},
		{"IdleTimeout", srv.IdleTimeout, 60 * time.Second},
	} {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

// A 40 KiB header is just over 32 KiB plus Go's 4096 bytes of slack, so the
// server answers 431 with little left unread. A raw connection reads only the
// status line, so a reset after the answer cannot flake the test.
func TestHTTPServerHeaderTooLarge(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := newHTTPServer(ln.Addr().String(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	req := "GET / HTTP/1.1\r\nHost: x\r\nX-Big: " + strings.Repeat("a", 40<<10) + "\r\n\r\n"
	go func() { _, _ = io.WriteString(conn, req) }()
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("read status line: %v (got %q)", err, line)
	}
	if !strings.HasPrefix(line, "HTTP/1.1 431 ") {
		t.Errorf("40 KiB header: status line %q, want HTTP/1.1 431", strings.TrimSpace(line))
	}
}

// The wiring run() uses, from the real loadConfig, with a store that is never
// queried and no mail or demo.
func TestGatewayServerWiring(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("PUBLIC_URL", "https://x.example")
	t.Setenv("SIGNUP", "invite")
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	srv := newGatewayServer(c, store.New(nil), nil, nil)
	if srv.MaxHeaderBytes != 32768 {
		t.Errorf("MaxHeaderBytes = %d, want 32768", srv.MaxHeaderBytes)
	}

	rec := serve(srv.Handler, http.MethodGet, "/v1/demo", "", "")
	if got := rec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("GET /v1/demo: Strict-Transport-Security %q, want max-age=31536000 (status %d)", got, rec.Code)
	}

	var codes []int
	for range 11 {
		codes = append(codes, serve(srv.Handler, http.MethodPost, "/v1/auth/login", "198.51.100.1", "").Code)
	}
	if codes[10] != http.StatusTooManyRequests {
		t.Errorf("11 empty-body logins from one client: statuses %v, want the 11th to be 429", codes)
	}

	body := `{"email":"g6@example.com","display_name":"G6","timezone":"UTC"}`
	rec = serve(srv.Handler, http.MethodPost, "/v1/auth/signup", "198.51.100.2", body)
	if rec.Code != http.StatusForbidden || errorCode(rec) != "invalid_invite" {
		t.Errorf("signup with no invite_code: %d %s, want 403 invalid_invite", rec.Code, rec.Body.String())
	}
}

// serve sends one request from 127.0.0.1 (a trusted peer), with
// X-Forwarded-For set to client when it is not empty.
func serve(h http.Handler, method, path, client, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1"
	if client != "" {
		r.Header.Set("X-Forwarded-For", client)
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// errorCode is the "code" of an {"error": {...}} body, or "".
func errorCode(rec *httptest.ResponseRecorder) string {
	var b struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	return b.Error.Code
}
