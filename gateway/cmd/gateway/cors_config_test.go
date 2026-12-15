package main

import (
	"slices"
	"strings"
	"testing"
)

// G1 (plans/fe-ready.md): CORS_ORIGINS takes only exact local origins, and
// what it takes reaches the server's config.
func TestCORSOrigins(t *testing.T) {
	if got, err := loadCORSOrigins(""); err != nil || len(got) != 0 {
		t.Errorf(`loadCORSOrigins("") = %v, %v; want empty, nil`, got, err)
	}

	in := " http://localhost:5173 , http://127.0.0.1:3000,https://[::1]:8443,"
	want := []string{"http://localhost:5173", "http://127.0.0.1:3000", "https://[::1]:8443"}
	got, err := loadCORSOrigins(in)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("loadCORSOrigins(%q) = %q, %v; want %q, nil", in, got, err, want)
	}

	for _, bad := range []string{
		"*",
		"null",
		"http://localhost:5173/",
		"http://localhost.evil.com",
		"http://192.168.1.5:5173",
		"https://example.com",
		"ftp://localhost",
		"http://user@localhost:5173",
		"http://localhost:5173?x=1",
		"localhost:5173",
		"http://localhost:",
		"http://localhost:abc",
		"http://localhost:5173,https://example.com", // one bad entry spoils the list
	} {
		got, err := loadCORSOrigins(bad)
		if err == nil || !strings.Contains(err.Error(), "CORS_ORIGINS") {
			t.Errorf("loadCORSOrigins(%q) = %q, %v; want an error naming CORS_ORIGINS", bad, got, err)
		}
	}
}

func TestCORSOriginsConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("TOKEN_ENC_KEY", "")

	t.Setenv("CORS_ORIGINS", "*")
	if _, err := loadConfig(); err == nil || !strings.Contains(err.Error(), "CORS_ORIGINS") {
		t.Errorf("CORS_ORIGINS=*: loadConfig error = %v, want one naming CORS_ORIGINS", err)
	}

	t.Setenv("CORS_ORIGINS", "http://localhost:5173")
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"http://localhost:5173"}
	if !slices.Equal(c.corsOrigins, want) {
		t.Errorf("corsOrigins = %q, want %q", c.corsOrigins, want)
	}
	if got := apiConfig(c).CORSOrigins; !slices.Equal(got, want) {
		t.Errorf("apiConfig(c).CORSOrigins = %q, want %q", got, want)
	}
}
