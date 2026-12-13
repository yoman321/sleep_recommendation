package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Token is what a token endpoint hands back. It holds plain tokens: seal them
// before they are stored, and never log or return them.
type Token struct {
	AccessToken  string
	RefreshToken string     // "" when the provider sent none
	ExpiresAt    *time.Time // nil when the provider sent no expires_in
	Scopes       []string   // granted scopes; nil when the response did not list them
}

// TokenError is a refusal from the token endpoint. It keeps the HTTP status and
// the OAuth error code (such as invalid_grant), never the body, and Error()
// prints only the status: the body may echo what was sent.
type TokenError struct {
	Status int
	Code   string
}

func (e *TokenError) Error() string {
	return fmt.Sprintf("token endpoint answered HTTP %d", e.Status)
}

// maxTokenBody caps how much of a token response is read.
const maxTokenBody = 1 << 20

// Exchange trades an authorization code and its PKCE verifier for tokens.
func (c *Client) Exchange(ctx context.Context, code, verifier string) (Token, error) {
	return c.postToken(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {c.RedirectURL},
		"code_verifier": {verifier},
	})
}

// Refresh trades a refresh token for new tokens. Providers such as Oura make
// refresh tokens single-use: the caller must save the new pair before the old
// one could be sent again. A refused token gives a *TokenError with Code
// invalid_grant.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (Token, error) {
	return c.postToken(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
}

// postToken sends a form to the token URL, with the client credentials in the
// form, and reads the token response. Errors never carry the form or the reply.
func (c *Client) postToken(ctx context.Context, form url.Values) (Token, error) {
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}

	// Expiry counts from before the request, so it is never later than the provider's.
	sent := time.Now().UTC()
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return Token{}, fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenBody))
	if err != nil {
		return Token{}, fmt.Errorf("read token response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &e)
		return Token{}, &TokenError{Status: resp.StatusCode, Code: e.Error}
	}

	var r struct {
		AccessToken  string  `json:"access_token"`
		RefreshToken string  `json:"refresh_token"`
		ExpiresIn    int64   `json:"expires_in"`
		Scope        *string `json:"scope"`
	}
	// The decode error is dropped on purpose: it can quote the reply.
	if json.Unmarshal(body, &r) != nil {
		return Token{}, errors.New("token response is not valid JSON")
	}
	if r.AccessToken == "" {
		return Token{}, errors.New("token response has no access_token")
	}
	t := Token{AccessToken: r.AccessToken, RefreshToken: r.RefreshToken}
	if r.ExpiresIn > 0 {
		exp := sent.Add(time.Duration(r.ExpiresIn) * time.Second)
		t.ExpiresAt = &exp
	}
	if r.Scope != nil {
		t.Scopes = append([]string{}, strings.Fields(*r.Scope)...) // listed, even if empty: not nil
	}
	return t, nil
}
