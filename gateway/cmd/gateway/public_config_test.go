package main

import (
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
)

// G7 (plans/public-api.md, D1, D5, D7): PUBLIC_URL, TRUSTED_PROXIES and
// SIGNUP, read through loadConfig and carried to the server's config.

// unsetEnv unsets name for the rest of the test; t.Setenv puts it back.
func unsetEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

// wantConfigError checks that loadConfig fails with an error naming name.
func wantConfigError(t *testing.T, what, name string) {
	t.Helper()
	if _, err := loadConfig(); err == nil || !strings.Contains(err.Error(), name) {
		t.Errorf("%s: loadConfig error = %v, want one naming %s", what, err, name)
	}
}

func TestPublicURLConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")

	t.Setenv("PUBLIC_URL", "https://sleep.example.net")
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := c.oura.RedirectURL, "https://sleep.example.net/v1/oauth/oura/callback"; got != want {
		t.Errorf("PUBLIC_URL set: Oura redirect %q, want %q", got, want)
	}
	if got, want := c.gcal.RedirectURL, "https://sleep.example.net/v1/oauth/gcal/callback"; got != want {
		t.Errorf("PUBLIC_URL set: Google redirect %q, want %q", got, want)
	}
	if got := apiConfig(c).PublicURL; got != "https://sleep.example.net" {
		t.Errorf("apiConfig(c).PublicURL = %q, want https://sleep.example.net", got)
	}

	for _, bad := range []string{
		"http://sleep.example.net",
		"https://sleep.example.net/",
		"https://sleep.example.net/x",
		"https://u@sleep.example.net",
		"https://sleep.example.net?q=1",
		"*",
		"https://",
	} {
		t.Setenv("PUBLIC_URL", bad)
		wantConfigError(t, "PUBLIC_URL="+bad, "PUBLIC_URL")
	}

	// A redirect set by hand must be on PUBLIC_URL's origin.
	t.Setenv("PUBLIC_URL", "https://sleep.example.net")
	t.Setenv("OURA_REDIRECT_URL", "http://localhost:8080/v1/oauth/oura/callback")
	wantConfigError(t, "OURA_REDIRECT_URL on another origin", "OURA_REDIRECT_URL")
	t.Setenv("OURA_REDIRECT_URL", "https://sleep.example.net/v1/oauth/oura/callback")
	t.Setenv("GCAL_REDIRECT_URL", "http://localhost:8080/v1/oauth/gcal/callback")
	wantConfigError(t, "GCAL_REDIRECT_URL on another origin", "GCAL_REDIRECT_URL")
	t.Setenv("GCAL_REDIRECT_URL", "https://sleep.example.net/v1/oauth/gcal/callback")
	if c, err = loadConfig(); err != nil {
		t.Errorf("both redirects on PUBLIC_URL's origin: %v, want no error", err)
	} else if c.oura.RedirectURL != "https://sleep.example.net/v1/oauth/oura/callback" ||
		c.gcal.RedirectURL != "https://sleep.example.net/v1/oauth/gcal/callback" {
		t.Errorf("redirects set by hand: %q, %q; want them kept", c.oura.RedirectURL, c.gcal.RedirectURL)
	}

	// Guard: with PUBLIC_URL unset, nothing changes.
	unsetEnv(t, "PUBLIC_URL")
	unsetEnv(t, "OURA_REDIRECT_URL")
	unsetEnv(t, "GCAL_REDIRECT_URL")
	if c, err = loadConfig(); err != nil {
		t.Fatal(err)
	}
	if c.oura.RedirectURL != "http://localhost:8080/v1/oauth/oura/callback" ||
		c.gcal.RedirectURL != "http://localhost:8080/v1/oauth/gcal/callback" {
		t.Errorf("PUBLIC_URL unset: redirects %q, %q; want the localhost defaults", c.oura.RedirectURL, c.gcal.RedirectURL)
	}
	if got := apiConfig(c).PublicURL; got != "" {
		t.Errorf("PUBLIC_URL unset: apiConfig(c).PublicURL = %q, want \"\"", got)
	}
}

func TestTrustedProxiesConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")

	t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8, 127.0.0.1/32")
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("127.0.0.1/32")}
	if got := apiConfig(c).TrustedProxies; len(got) != 2 || !slices.Equal(got, want) {
		t.Errorf("apiConfig(c).TrustedProxies = %v (len %d), want %v", got, len(got), want)
	}

	t.Setenv("TRUSTED_PROXIES", "bogus")
	wantConfigError(t, "TRUSTED_PROXIES=bogus", "TRUSTED_PROXIES")

	// Guard: unset or blank is nil, so the server's default list applies. An
	// empty non-nil list would trust nobody.
	unsetEnv(t, "TRUSTED_PROXIES")
	for _, v := range []*string{nil, ptr(""), ptr(" ")} {
		what := "unset"
		if v != nil {
			what = "TRUSTED_PROXIES=" + `"` + *v + `"`
			t.Setenv("TRUSTED_PROXIES", *v)
		}
		c, err := loadConfig()
		if err != nil {
			t.Errorf("%s: %v, want no error", what, err)
			continue
		}
		if got := apiConfig(c).TrustedProxies; got != nil {
			t.Errorf("%s: apiConfig(c).TrustedProxies = %#v, want nil", what, got)
		}
	}
}

func TestSignupConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")

	t.Setenv("SIGNUP", "invite")
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !apiConfig(c).SignupInvite {
		t.Error("SIGNUP=invite: apiConfig(c).SignupInvite = false, want true")
	}

	for _, bad := range []string{"closed", "maybe"} {
		t.Setenv("SIGNUP", bad)
		wantConfigError(t, "SIGNUP="+bad, "SIGNUP")
	}

	// Guard: unset or open is today's open sign-up.
	unsetEnv(t, "SIGNUP")
	for _, v := range []*string{nil, ptr("open")} {
		what := "unset"
		if v != nil {
			what = "SIGNUP=" + *v
			t.Setenv("SIGNUP", *v)
		}
		c, err := loadConfig()
		if err != nil {
			t.Errorf("%s: %v, want no error", what, err)
			continue
		}
		if apiConfig(c).SignupInvite {
			t.Errorf("%s: apiConfig(c).SignupInvite = true, want false", what)
		}
	}
}

// Guard: the gateway never turns the per-IP limits off.
func TestRateLimitNeverOff(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("PUBLIC_URL", "https://x.example")
	t.Setenv("SIGNUP", "invite")
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if apiConfig(c).RateLimitOff {
		t.Error("apiConfig(c).RateLimitOff = true, want false")
	}
}

func ptr(s string) *string { return &s }
