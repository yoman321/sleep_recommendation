package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/store"
)

// G4 (plans/public-web.md, D2): with WEB_DIR set, consent returns to
// PUBLIC_URL, where the gateway serves the page. loadConfig never opens
// WEB_DIR, so a folder that does not exist is no error here.

const testPage = "<!doctype html><title>page</title>\n"

// builtPage makes a folder holding the smallest build LoadPage takes.
func builtPage(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"index.html": testPage, "assets/app-AbC12345.js": "export {};\n"} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestPageConfig(t *testing.T) {
	const public = "https://x.example"
	base := func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://unused")
		t.Setenv("PUBLIC_URL", public)
		t.Setenv("WEB_DIR", filepath.Join(t.TempDir(), "not-there"))
	}

	for _, set := range []string{"", public} {
		t.Run("WEB_APP_URL="+set, func(t *testing.T) {
			base(t)
			t.Setenv("WEB_APP_URL", set)
			c, err := loadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if got := apiConfig(c).WebAppURL; got != public {
				t.Errorf("WebAppURL = %q, want %q", got, public)
			}
			if c.page, err = api.LoadPage(builtPage(t)); err != nil {
				t.Fatal(err)
			}
			h := newGatewayServer(c, store.New(nil), nil, nil).Handler
			for path, want := range map[string]string{
				"/v1/oauth/oura/callback": public + "/?oura=not_configured",
				"/v1/oauth/gcal/callback": public + "/?gcal=not_configured",
			} {
				rec := serve(h, http.MethodGet, path, "", "")
				if got := rec.Header().Get("Location"); rec.Code != http.StatusSeeOther || got != want {
					t.Errorf("GET %s: %d to %q, want 303 to %q", path, rec.Code, got, want)
				}
			}
			if rec := serve(h, http.MethodGet, "/", "", ""); rec.Code != http.StatusOK || rec.Body.String() != testPage {
				t.Errorf("GET /: %d %q, want 200 and the page", rec.Code, rec.Body.String())
			}
		})
	}

	// Guards: any other public address is refused, and nothing changes
	// without both settings.
	for _, bad := range []string{"https://other.example", public + "/"} {
		t.Run("refuses "+bad, func(t *testing.T) {
			base(t)
			t.Setenv("WEB_APP_URL", bad)
			wantConfigError(t, "WEB_APP_URL="+bad, "WEB_APP_URL")
		})
	}
	t.Run("PUBLIC_URL without WEB_DIR", func(t *testing.T) {
		base(t)
		unsetEnv(t, "WEB_DIR")
		t.Setenv("WEB_APP_URL", public)
		wantConfigError(t, "WEB_DIR unset", "WEB_APP_URL")
	})
	for _, off := range []string{"WEB_DIR", "PUBLIC_URL"} {
		t.Run(off+" unset", func(t *testing.T) {
			base(t)
			unsetEnv(t, off)
			c, err := loadConfig()
			if err != nil || c.webAppURL != "" {
				t.Errorf("webAppURL %q, err %v; want \"\", nil", c.webAppURL, err)
			}
		})
	}
	t.Run("a local page is kept", func(t *testing.T) {
		base(t)
		t.Setenv("CORS_ORIGINS", "http://localhost:5173")
		t.Setenv("WEB_APP_URL", "http://localhost:5173")
		c, err := loadConfig()
		if err != nil || c.webAppURL != "http://localhost:5173" {
			t.Errorf("webAppURL %q, err %v; want http://localhost:5173, nil", c.webAppURL, err)
		}
	})
}
