package main

import (
	"strings"
	"testing"
)

// G6 (plans/web-app.md): WEB_APP_URL is a local origin that is also in
// CORS_ORIGINS, and it reaches the server's config.
func TestWebAppURLConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("TOKEN_ENC_KEY", "")
	t.Setenv("CORS_ORIGINS", "http://localhost:5173")

	t.Setenv("WEB_APP_URL", "")
	c, err := loadConfig()
	if err != nil || c.webAppURL != "" {
		t.Errorf("unset: webAppURL %q, err %v; want \"\", nil", c.webAppURL, err)
	}

	t.Setenv("WEB_APP_URL", "http://localhost:5173")
	c, err = loadConfig()
	if err != nil || c.webAppURL != "http://localhost:5173" {
		t.Errorf("set: webAppURL %q, err %v; want http://localhost:5173, nil", c.webAppURL, err)
	}
	if got := apiConfig(c).WebAppURL; got != "http://localhost:5173" {
		t.Errorf("apiConfig WebAppURL = %q, want http://localhost:5173", got)
	}

	for _, bad := range []string{"http://localhost:5173/", "http://localhost:5173/app", "https://example.com", "*"} {
		t.Setenv("WEB_APP_URL", bad)
		if _, err := loadConfig(); err == nil || !strings.Contains(err.Error(), "WEB_APP_URL") {
			t.Errorf("WEB_APP_URL=%q: error %v, want one naming WEB_APP_URL", bad, err)
		}
	}

	t.Setenv("WEB_APP_URL", "http://127.0.0.1:5173")
	if _, err := loadConfig(); err == nil || !strings.Contains(err.Error(), "WEB_APP_URL") || !strings.Contains(err.Error(), "CORS_ORIGINS") {
		t.Errorf("not in CORS_ORIGINS: error %v, want one naming WEB_APP_URL and CORS_ORIGINS", err)
	}
}
