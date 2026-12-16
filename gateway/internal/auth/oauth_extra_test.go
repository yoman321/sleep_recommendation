package auth

import (
	"net/url"
	"testing"
)

// C1 (plans/day-plan.md): ExtraParams add keys to the authorize URL, but
// never override or repeat one of AuthCodeURL's own.
func TestAuthCodeURLExtraParams(t *testing.T) {
	c := &Client{
		ClientID: "id", AuthorizeURL: "https://auth.example.test/o/oauth2/v2/auth",
		RedirectURL: "http://localhost:8080/cb", Scopes: []string{"https://scope.example.test/a"},
		ExtraParams: url.Values{
			"access_type": {"offline"}, "prompt": {"consent"},
			"scope": {"https://scope.example.test/evil"}, "state": {"forged"},
		},
	}
	raw, err := c.AuthCodeURL("the-state", "the-challenge")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if len(q) != 9 {
		t.Errorf("query has %d keys, want 9 (the 7 fixed plus access_type and prompt): %v", len(q), q)
	}
	for k, want := range map[string]string{
		"access_type": "offline", "prompt": "consent",
		"scope": "https://scope.example.test/a", "state": "the-state", "code_challenge_method": "S256",
	} {
		if got := q[k]; len(got) != 1 || got[0] != want {
			t.Errorf("%s = %q, want exactly [%q]", k, got, want)
		}
	}
}
