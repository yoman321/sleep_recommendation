package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"sleepplanner/gateway/internal/store"
)

// G1 and G2 (plans/public-web.md, D1): the gateway serves the built web page
// from memory on two routes, with the page's own CSP; every other answer
// keeps its bytes and headers.

const (
	pageHTML = "<!doctype html><title>page</title>\n"
	pageJS   = "export const a = 1;\n"
	pageCSS  = "body{margin:0}\n"

	pageCSP   = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	routeGone = `{"error":{"code":"not_found","message":"no such route"}}`
)

// pageDir is a small build: a page, a script, a style sheet and a dotfile.
func pageDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"index.html":              pageHTML,
		"assets/app-AbC12345.js":  pageJS,
		"assets/app-AbC12345.css": pageCSS,
		"assets/.DS_Store":        "secret-dotfile",
	})
	return dir
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func mustLoadPage(t *testing.T, dir string) *Page {
	t.Helper()
	p, err := LoadPage(dir)
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	return p
}

// wantHeader checks one header has exactly one value.
func wantHeader(t *testing.T, step string, h http.Header, name, want string) {
	t.Helper()
	if got := h.Values(name); len(got) != 1 || got[0] != want {
		t.Errorf("%s: %s = %q, want exactly %q", step, name, got, want)
	}
}

func TestPageServed(t *testing.T) {
	logLines(t)
	dir := pageDir(t)
	h := NewServerWithConfig(store.New(nil), Config{PublicURL: "https://x.example", Page: mustLoadPage(t, dir)})

	check := func(when string) {
		for _, c := range []struct{ path, body, ctype, cache string }{
			{"/", pageHTML, "text/html; charset=utf-8", "no-store"},
			{"/?oura=connected", pageHTML, "text/html; charset=utf-8", "no-store"},
			{"/assets/app-AbC12345.js", pageJS, "text/javascript; charset=utf-8", "public, max-age=31536000, immutable"},
			{"/assets/app-AbC12345.css", pageCSS, "text/css; charset=utf-8", "public, max-age=31536000, immutable"},
		} {
			step := when + " GET " + c.path
			w := serve(h, httptest.NewRequest("GET", c.path, nil))
			if w.Code != http.StatusOK || w.Body.String() != c.body {
				t.Errorf("%s: %d %q, want 200 %q", step, w.Code, w.Body.String(), c.body)
				continue
			}
			hd := w.Result().Header
			wantHeader(t, step, hd, "Content-Type", c.ctype)
			wantHeader(t, step, hd, "Cache-Control", c.cache)
			wantHeader(t, step, hd, "Content-Security-Policy", pageCSP)
			wantHeader(t, step, hd, "X-Content-Type-Options", "nosniff")
			wantHeader(t, step, hd, "Referrer-Policy", "no-referrer")
			wantHeader(t, step, hd, "X-Frame-Options", "DENY")
			wantHeader(t, step, hd, "Strict-Transport-Security", "max-age=31536000")
		}
	}
	check("loaded")

	srv := httptest.NewServer(h)
	defer srv.Close()
	res, err := http.Head(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if got := res.Header.Get("Content-Length"); res.StatusCode != 200 || got != strconv.Itoa(len(pageHTML)) || len(body) != 0 {
		t.Errorf("HEAD /: %d, Content-Length %q, %d body bytes; want 200, %d, 0", res.StatusCode, got, len(body), len(pageHTML))
	}

	// Read at start: no request touches the disk.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	check("folder deleted")
}

// Guard: everything that is not the page or one of its files is the same JSON
// 404 as without a page, and an API answer does not change.
func TestPageElseUnchanged(t *testing.T) {
	logLines(t)
	with := NewServerWithConfig(store.New(nil), Config{Page: mustLoadPage(t, pageDir(t))})
	without := NewServerWithConfig(store.New(nil), Config{})

	gone := func(name string, h http.Handler, method, path string) {
		w := serve(h, httptest.NewRequest(method, path, nil))
		step := name + " " + method + " " + path
		if w.Code != http.StatusNotFound || strings.TrimSpace(w.Body.String()) != routeGone {
			t.Errorf("%s: %d %q, want 404 %s", step, w.Code, w.Body.String(), routeGone)
		}
		wantEdgeHeaders(t, step, w)
	}
	for _, p := range []string{"/v1/nope", "/index.html", "/login", "/favicon.ico", "/assets/", "/assets/nope.js",
		"/assets/.DS_Store", "/assets/%2e%2e%2findex.html"} {
		gone("page", with, "GET", p)
	}
	gone("page", with, "POST", "/")
	gone("no page", without, "GET", "/")

	a, b := serve(with, httptest.NewRequest("GET", "/v1/demo", nil)), serve(without, httptest.NewRequest("GET", "/v1/demo", nil))
	if a.Code != 200 || a.Code != b.Code || a.Body.String() != b.Body.String() {
		t.Errorf("GET /v1/demo: %d %q with the page, %d %q without; want the same 200", a.Code, a.Body.String(), b.Code, b.Body.String())
	}
	wantEdgeHeaders(t, "page GET /v1/demo", a)
}

func TestLoadPageRefuses(t *testing.T) {
	if p, err := LoadPage(""); p != nil || err != nil {
		t.Errorf(`LoadPage(""): %v, %v; want nil, nil`, p, err)
	}
	ok := map[string]string{"index.html": pageHTML, "assets/a.js": pageJS}
	link := func(t *testing.T, dir, name string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		_ = os.Remove(p)
		target := filepath.Join(t.TempDir(), "target")
		if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, p); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name  string
		files map[string]string
		after func(t *testing.T, dir string)
		want  string
	}{
		{"missing folder", nil, func(t *testing.T, dir string) { _ = os.RemoveAll(dir) }, "index.html"},
		{"no index.html", map[string]string{"assets/a.js": pageJS}, nil, "index.html"},
		{"index.html a symlink", ok, func(t *testing.T, dir string) { link(t, dir, "index.html") }, "index.html"},
		{"no assets", map[string]string{"index.html": pageHTML}, nil, "assets"},
		{"only a dotfile", map[string]string{"index.html": pageHTML, "assets/.DS_Store": "x"}, nil, "assets"},
		{"a source map", map[string]string{"index.html": pageHTML, "assets/a.js": pageJS, "assets/a.js.map": "{}"}, nil, "a.js.map"},
		{"an asset symlink", ok, func(t *testing.T, dir string) { link(t, dir, "assets/x.js") }, "x.js"},
		{"assets a symlink", ok, func(t *testing.T, dir string) {
			real := filepath.Join(t.TempDir(), "elsewhere")
			if err := os.Rename(filepath.Join(dir, "assets"), real); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(real, filepath.Join(dir, "assets")); err != nil {
				t.Fatal(err)
			}
		}, "assets"},
		{"a sub-folder", map[string]string{"index.html": pageHTML, "assets/a.js": pageJS, "assets/sub/b.js": pageJS}, nil, "sub"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "dist")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			writeFiles(t, dir, c.files)
			if c.after != nil {
				c.after(t, dir)
			}
			p, err := LoadPage(dir)
			if p != nil || err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("LoadPage = %v, %v; want nil and an error naming %s", p, err, c.want)
			}
		})
	}
}
