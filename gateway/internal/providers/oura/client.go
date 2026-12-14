// Package oura reads a person's data from the Oura API v2: HTTP calls,
// pagination, retries, and token refresh under a row lock, and the sync that
// stores it (plans/oura-ingest.md, "Client", "Token refresh" and "Sync").
package oura

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

// ErrReconnectNeeded means Oura access is lost: a refresh was refused with
// invalid_grant (status=error), or Oura answered 401 straight after a good
// refresh (status=revoked). The person has to connect again.
var ErrReconnectNeeded = errors.New("oura access lost; the person must connect again")

// ErrNotConnected means the user has no usable Oura connection to start
// from: no row, status pending, or no stored access token.
var ErrNotConnected = errors.New("oura is not connected")

// ScopeError is a refusal of one data type for lack of permission: a 401
// whose detail says "Missing Scopes", or a 403. The sync skips that type
// (skipped_scope) and keeps the connection active. Scopes holds the known
// Oura scope names found in the reply's detail; it may be empty.
type ScopeError struct {
	DataType string
	Status   int
	Scopes   []string
}

func (e *ScopeError) Error() string {
	return fmt.Sprintf("oura %s: HTTP %d, scope not granted", e.DataType, e.Status)
}

// StatusError is any other answer that ends a request: a 4xx, or a 429 or
// 5xx still there after the last try. It never carries the reply body.
type StatusError struct {
	DataType string
	Status   int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("oura %s: HTTP %d", e.DataType, e.Status)
}

// Version goes into the User-Agent of every request to Oura.
const Version = "0.1.0"

const (
	userAgent    = "sleep-planner-gateway/" + Version
	refreshAhead = 5 * time.Minute  // refresh before a sync when less than this is left
	maxTries     = 3                // per request, across 429, 5xx and network errors
	defaultRetry = 60 * time.Second // 429 with no usable Retry-After
	maxPageBytes = 64 << 20         // cap on one list page
	maxErrBytes  = 64 << 10         // cap on an error reply, read only to spot "Missing Scopes"
)

// knownScopes are the Oura scope names a "Missing Scopes" detail may name.
var knownScopes = []string{"email", "personal", "daily", "heartrate", "workout", "tag", "session", "spo2", "heart_health", "ring_configuration", "stress"}

// Config is what a Client needs. Sleep and Now are injected so tests count
// waits and move the clock without really waiting.
type Config struct {
	APIURL string       // base of the API, e.g. https://api.ouraring.com
	OAuth  *auth.Client // Oura's OAuth app; its TokenURL is used for refresh
	Sealer *auth.Sealer
	Store  *store.Store                                     // the pool's, never one from InTx: token writes commit on their own
	HTTP   *http.Client                                     // nil: a default with a timeout
	Sleep  func(ctx context.Context, d time.Duration) error // nil: a real wait that ends early if ctx ends
	Now    func() time.Time                                 // nil: time.Now
	// UseSandbox calls /v2/sandbox/usercollection/... (OURA_USE_SANDBOX),
	// which answers with Oura's sample data.
	UseSandbox bool
}

// Client calls Oura for any user whose connection is stored.
type Client struct {
	cfg   Config
	oauth auth.Client // cfg.OAuth with our User-Agent
	base  string      // API URL up to and including .../usercollection/
}

// NewClient returns a Client for cfg.
func NewClient(cfg Config) *Client {
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 60 * time.Second}
	}
	if cfg.Sleep == nil {
		cfg.Sleep = sleepCtx
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	c := &Client{cfg: cfg}
	if cfg.OAuth != nil {
		c.oauth = *cfg.OAuth
	}
	if c.oauth.UserAgent == "" {
		c.oauth.UserAgent = userAgent
	}
	path := "/v2/usercollection/"
	if cfg.UseSandbox {
		path = "/v2/sandbox/usercollection/"
	}
	c.base = strings.TrimRight(cfg.APIURL, "/") + path
	return c
}

// sleepCtx waits d, or less if ctx ends first.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Session is one sync's use of a user's token. It is not safe for
// concurrent use; two syncs use two sessions.
type Session struct {
	c      *Client
	userID string
	access string
	// fresh is true while the access token comes from a refresh and Oura has
	// not yet accepted it. A 401 then means access is lost, not expired.
	fresh bool
}

// Start readies the user's Oura token for one sync. If token_expires_at is
// less than 5 minutes away (by cfg.Now), it refreshes first, inside a
// transaction that holds SELECT ... FOR UPDATE on the connection row, and
// saves the new tokens before returning. If another refresh ran meanwhile,
// it uses that token and does not refresh. A refresh refused with
// invalid_grant sets status=error and returns ErrReconnectNeeded.
// A connection in status error or revoked gives ErrReconnectNeeded with no
// call to Oura; no row, status pending, or no access token gives ErrNotConnected.
func (c *Client) Start(ctx context.Context, userID string) (*Session, error) {
	access, refreshed, err := c.token(ctx, userID, "")
	if err != nil {
		return nil, err
	}
	return &Session{c: c, userID: userID, access: access, fresh: refreshed}, nil
}

// token returns the access token to use, under the row lock. With refused
// empty (before a sync) it refreshes only when the stored token expires within
// refreshAhead; a null expiry is left alone and handled by the 401 path. With
// refused set (after a 401) it refreshes unless the stored token already
// differs from refused, which means another refresh ran: that token is used.
// refreshed is true when the token came from a refresh, here or elsewhere.
func (c *Client) token(ctx context.Context, userID, refused string) (access string, refreshed bool, err error) {
	err = c.cfg.Store.Tokens.Locked(ctx, userID, "oura", func(row store.TokenRow) (store.TokenUpdate, error) {
		switch row.Status {
		case "active":
		case "error", "revoked":
			return store.TokenUpdate{}, ErrReconnectNeeded
		default:
			return store.TokenUpdate{}, ErrNotConnected
		}
		if row.AccessTokenEnc == nil {
			return store.TokenUpdate{}, ErrNotConnected
		}
		cur, err := c.cfg.Sealer.Open(row.AccessTokenEnc)
		if err != nil {
			return store.TokenUpdate{}, errors.New("open stored oura access token")
		}
		if refused == "" {
			if row.ExpiresAt == nil || row.ExpiresAt.Sub(c.cfg.Now()) >= refreshAhead {
				access = string(cur)
				return store.TokenUpdate{}, nil
			}
		} else if string(cur) != refused {
			access, refreshed = string(cur), true
			return store.TokenUpdate{}, nil
		}

		if row.RefreshTokenEnc == nil {
			return store.TokenUpdate{Status: "error"}, ErrReconnectNeeded
		}
		rt, err := c.cfg.Sealer.Open(row.RefreshTokenEnc)
		if err != nil {
			return store.TokenUpdate{}, errors.New("open stored oura refresh token")
		}
		tok, err := c.oauth.Refresh(ctx, string(rt))
		var te *auth.TokenError
		if errors.As(err, &te) && te.Code == "invalid_grant" {
			// User decision 2026-12-12: status=error, no retry.
			return store.TokenUpdate{Status: "error"}, ErrReconnectNeeded
		}
		if err != nil {
			return store.TokenUpdate{}, fmt.Errorf("oura refresh: %w", err)
		}

		next := store.SealedTokens{RefreshTokenEnc: row.RefreshTokenEnc, ExpiresAt: tok.ExpiresAt}
		if next.AccessTokenEnc, err = c.cfg.Sealer.Seal([]byte(tok.AccessToken)); err != nil {
			return store.TokenUpdate{}, errors.New("seal oura access token")
		}
		// No refresh_token in the reply: keep the stored one, as OAuth says to.
		if tok.RefreshToken != "" {
			if next.RefreshTokenEnc, err = c.cfg.Sealer.Seal([]byte(tok.RefreshToken)); err != nil {
				return store.TokenUpdate{}, errors.New("seal oura refresh token")
			}
		}
		access, refreshed = tok.AccessToken, true
		return store.TokenUpdate{Tokens: &next}, nil
	})
	if errors.Is(err, store.ErrNotFound) {
		return "", false, ErrNotConnected
	}
	return access, refreshed, err
}

// revoke records that Oura refused a token straight after a good refresh.
func (c *Client) revoke(ctx context.Context, userID string) error {
	err := c.cfg.Store.Tokens.Locked(ctx, userID, "oura", func(store.TokenRow) (store.TokenUpdate, error) {
		return store.TokenUpdate{Status: "revoked"}, nil
	})
	if err != nil {
		return fmt.Errorf("set oura status revoked: %w", err)
	}
	return ErrReconnectNeeded
}

// List fetches every page of one Oura list endpoint,
// /v2/usercollection/{dataType}, with query, following next_token until it is
// null. It returns the items of every page's "data", in order. 429 waits
// Retry-After (default 60s); 5xx and network errors back off 1s, then 2s; at
// most 3 tries per request. A 401 refreshes once (under the row lock) and
// retries that request once; a 401 straight after a good refresh sets
// status=revoked and returns ErrReconnectNeeded. A 401 "Missing Scopes" or a
// 403 gives *ScopeError; any other refusal gives *StatusError.
func (s *Session) List(ctx context.Context, dataType string, query url.Values) ([]json.RawMessage, error) {
	var out []json.RawMessage
	next := ""
	for {
		q := url.Values{}
		for k, v := range query {
			q[k] = append([]string(nil), v...)
		}
		if next != "" {
			q.Set("next_token", next)
		}
		body, err := s.fetch(ctx, dataType, q)
		if err != nil {
			return nil, err
		}

		var p struct {
			Data      []json.RawMessage `json:"data"`
			NextToken *string           `json:"next_token"`
		}
		// The decode error is dropped: it can quote the reply.
		if json.Unmarshal(body, &p) != nil {
			return nil, fmt.Errorf("oura %s: page is not a list response", dataType)
		}
		out = append(out, p.Data...)
		if p.NextToken == nil || *p.NextToken == "" {
			return out, nil
		}
		if *p.NextToken == next {
			return nil, fmt.Errorf("oura %s: next_token repeats", dataType)
		}
		next = *p.NextToken
	}
}

// One fetches an endpoint that answers with one bare document rather than a
// list (personal_info), with no query. It returns the body as received, and
// handles errors, retries and refresh as List does.
func (s *Session) One(ctx context.Context, dataType string) (json.RawMessage, error) {
	body, err := s.fetch(ctx, dataType, nil)
	if err != nil {
		return nil, err
	}
	if !json.Valid(body) {
		return nil, fmt.Errorf("oura %s: reply is not JSON", dataType)
	}
	return body, nil
}

// fetch sends one request for /v2/usercollection/{dataType}?q and returns
// the 200 body. It refreshes once on a token 401 and asks again.
func (s *Session) fetch(ctx context.Context, dataType string, q url.Values) ([]byte, error) {
	u := s.c.base + url.PathEscape(dataType)
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	for {
		status, body, err := s.get(ctx, dataType, u)
		if err != nil {
			return nil, err
		}
		if status == http.StatusUnauthorized && !missingScopes(body) {
			if s.fresh {
				return nil, s.c.revoke(ctx, s.userID)
			}
			access, _, err := s.c.token(ctx, s.userID, s.access)
			if err != nil {
				return nil, err
			}
			s.access, s.fresh = access, true
			continue // the same request, once more
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return nil, &ScopeError{DataType: dataType, Status: status, Scopes: scopesIn(body)}
		}
		if status != http.StatusOK {
			return nil, &StatusError{DataType: dataType, Status: status}
		}
		s.fresh = false
		return body, nil
	}
}

// get sends one GET, with up to maxTries tries for 429, 5xx and network
// errors. It returns the last status and body. The body is read only for a
// 200 (the page) or a 401/403 (to spot "Missing Scopes").
func (s *Session) get(ctx context.Context, dataType, u string) (int, []byte, error) {
	for try := 1; ; try++ {
		status, body, wait, err := s.try(ctx, u)
		if err != nil && ctx.Err() != nil {
			return 0, nil, ctx.Err()
		}
		retry := err != nil || status == http.StatusTooManyRequests || status >= 500
		if !retry {
			return status, body, nil
		}
		if try == maxTries {
			if err != nil {
				// Drop the URL: its query (dates, next_token) must not reach a log.
				var ue *url.Error
				if errors.As(err, &ue) {
					err = ue.Err
				}
				return 0, nil, fmt.Errorf("oura %s: %w", dataType, err)
			}
			return 0, nil, &StatusError{DataType: dataType, Status: status}
		}
		if status != http.StatusTooManyRequests {
			wait = time.Second << (try - 1) // 1s, then 2s
		}
		if err := s.c.cfg.Sleep(ctx, wait); err != nil {
			return 0, nil, err
		}
	}
}

// try sends the request once. wait is the Retry-After of a 429.
func (s *Session) try(ctx context.Context, u string) (status int, body []byte, wait time.Duration, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+s.access)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := s.c.cfg.HTTP.Do(req)
	if err != nil {
		return 0, nil, 0, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		body, err = io.ReadAll(io.LimitReader(resp.Body, maxPageBytes+1))
		if err != nil {
			return 0, nil, 0, err
		}
		if len(body) > maxPageBytes {
			return 0, nil, 0, errors.New("page is larger than the cap")
		}
	case http.StatusUnauthorized, http.StatusForbidden:
		body, _ = io.ReadAll(io.LimitReader(resp.Body, maxErrBytes))
	case http.StatusTooManyRequests:
		wait = defaultRetry
		if n, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && n >= 0 {
			wait = time.Duration(n) * time.Second
		}
	}
	return resp.StatusCode, body, wait, nil
}

// detail reads the "detail" of an Oura error reply, as text.
func detail(body []byte) string {
	var e struct {
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(body, &e) != nil || e.Detail == nil {
		return ""
	}
	var s string
	if json.Unmarshal(e.Detail, &s) == nil {
		return s
	}
	return string(e.Detail)
}

// missingScopes tells a 401 "Missing Scopes" (a refused type) from a 401 for
// a bad or expired token.
func missingScopes(body []byte) bool {
	return strings.Contains(strings.ToLower(detail(body)), "missing scope")
}

// scopesIn returns the known Oura scope names that appear as words in the
// reply's detail, in knownScopes order.
func scopesIn(body []byte) []string {
	words := strings.FieldsFunc(strings.ToLower(detail(body)), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_')
	})
	var out []string
	for _, sc := range knownScopes {
		if slices.Contains(words, sc) {
			out = append(out, sc)
		}
	}
	return out
}
