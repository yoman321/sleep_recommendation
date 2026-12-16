package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client is one provider's OAuth app: the authorization-code flow with PKCE
// (RFC 7636, S256). Nothing here is tied to one provider.
type Client struct {
	ClientID     string
	ClientSecret string
	AuthorizeURL string // full URL of the provider's authorize endpoint
	TokenURL     string // full URL of the provider's token endpoint
	RedirectURL  string
	Scopes       []string
	HTTP         *http.Client // nil uses defaultHTTP
	UserAgent    string       // sent on token requests when set; some providers refuse an empty one
	// ExtraParams are added to the authorize URL, only for keys not already
	// set (Google: access_type=offline, prompt=consent).
	ExtraParams url.Values
}

// defaultHTTP bounds a token call, so a stuck provider can't hold a request open.
var defaultHTTP = &http.Client{Timeout: 15 * time.Second}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return defaultHTTP
}

// randomToken returns n random bytes as base64url without padding.
func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// NewState returns a fresh OAuth state: 32 random bytes, base64url (43 chars).
func NewState() (string, error) { return randomToken(32) }

// NewVerifier returns a fresh PKCE code verifier: 32 random bytes, base64url
// (43 chars, inside the 43 to 128 that RFC 7636 allows).
func NewVerifier() (string, error) { return randomToken(32) }

// Challenge is the S256 code challenge for a verifier: base64url(SHA-256(verifier)), no padding.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// AuthCodeURL builds the URL that sends the person to the provider's allow screen.
func (c *Client) AuthCodeURL(state, challenge string) (string, error) {
	u, err := url.Parse(c.AuthorizeURL)
	if err != nil {
		return "", err
	}
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {c.ClientID},
		"redirect_uri":          {c.RedirectURL},
		"scope":                 {strings.Join(c.Scopes, " ")},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	// Extras only add keys: one could never swap the state or the scope.
	for k, v := range c.ExtraParams {
		if _, taken := q[k]; !taken && len(v) > 0 {
			q[k] = []string{v[0]}
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
