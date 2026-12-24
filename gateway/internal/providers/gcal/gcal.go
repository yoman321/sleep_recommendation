// Package gcal reads a person's busy times from Google Calendar's free/busy
// API into busy_blocks (plans/day-plan.md, phase 1). Only start and end ever
// reach us: never a title, attendee or location.
package gcal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

// Scope is the one Google scope asked for: free/busy only.
const Scope = "https://www.googleapis.com/auth/calendar.freebusy"

// KindWindow is the sync_runs.kind of a calendar run.
const KindWindow = "window"

// ErrReconnectNeeded means Google access is lost: a refresh was refused with
// invalid_grant (status=error), or Google answered 401 straight after a good
// refresh (status=revoked). The person must connect again.
var ErrReconnectNeeded = errors.New("google calendar access lost; the person must connect again")

// ErrNotConnected means the user has no usable Google Calendar connection.
var ErrNotConnected = errors.New("google calendar is not connected")

// ErrBadReply means Google's answer was refused: an unknown key, a non-empty
// groups, an error entry, a bad interval, or a non-200. Nothing was written.
var ErrBadReply = errors.New("google calendar reply refused")

const (
	refreshAhead = 5 * time.Minute // refresh before a sync when less than this is left
	maxReply     = 4 << 20         // cap on a free/busy reply
	idLayout     = "2006-01-02T15:04:05Z"
)

// Config is what a Client needs. Now is injected so tests fix the clock.
type Config struct {
	APIURL string       // base of the API, e.g. https://www.googleapis.com/calendar/v3
	OAuth  *auth.Client // Google's OAuth app; its TokenURL is used for refresh
	Sealer *auth.Sealer
	Store  *store.Store // the pool's, never one from InTx: token writes commit on their own
	HTTP   *http.Client // nil: a default with a timeout
	Now    func() time.Time
}

// Client reads busy times for any user whose connection is stored.
type Client struct {
	cfg   Config
	oauth auth.Client
}

// NewClient returns a Client for cfg.
func NewClient(cfg Config) *Client {
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 30 * time.Second}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	c := &Client{cfg: cfg}
	if cfg.OAuth != nil {
		c.oauth = *cfg.OAuth
	}
	return c
}

// Window is the sync window: local midnight of yesterday to local midnight
// of the day after tomorrow, in zone tz, as UTC.
func Window(tz string, now time.Time) (from, to time.Time) {
	loc := zone(tz)
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d-1, 0, 0, 0, 0, loc).UTC(), time.Date(y, m, d+2, 0, 0, 0, 0, loc).UTC()
}

// WindowDays is the window as the local days it covers (YYYY-MM-DD, both
// ends included), for sync_runs.
func WindowDays(tz string, now time.Time) (from, to string) {
	y, m, d := now.In(zone(tz)).Date()
	return time.Date(y, m, d-1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly),
		time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

// zone turns users.timezone (an IANA name or an offset such as -05:00) into
// a location; anything else is UTC (the column is checked on write).
func zone(tz string) *time.Location {
	if loc, err := time.LoadLocation(tz); err == nil && tz != "Local" {
		return loc
	}
	if t, err := time.Parse("-07:00", tz); err == nil {
		_, off := t.Zone()
		return time.FixedZone(tz, off)
	}
	return time.UTC
}

// Sync reads the user's busy times in the window and stores them, in one
// transaction: the raw reply, a row per new interval, and the deletion of
// this user's gcal rows in the window that Google no longer lists. It
// returns how many intervals Google listed.
func (c *Client) Sync(ctx context.Context, userID string) (int, error) {
	user, err := c.cfg.Store.Users.Get(ctx, userID)
	if err != nil {
		return 0, err
	}
	now := c.cfg.Now()
	from, to := Window(user.Timezone, now)

	access, refreshed, err := c.token(ctx, userID, "")
	if err != nil {
		return 0, err
	}
	body, err := c.freeBusy(ctx, userID, access, refreshed, from, to)
	if err != nil {
		return 0, err
	}
	busy, err := checkBody(body)
	if err != nil {
		return 0, err
	}

	err = c.cfg.Store.InTx(ctx, func(tx *store.Store) error {
		if err := tx.SyncRuns.LockPerson(ctx, userID); err != nil {
			return err
		}
		if _, err := tx.RawPayloads.Append(ctx, userID, store.RawPayloadInput{
			Provider: "gcal", ResourceType: "freebusy", Body: body,
		}); err != nil {
			return fmt.Errorf("store the free/busy reply: %w", err)
		}
		have, err := tx.BusyBlocks.List(ctx, userID, store.ListFilter{To: &to, Limit: store.MaxLimit})
		if err != nil {
			return err
		}
		listed := map[string]bool{}
		for _, b := range busy {
			listed[b.SourceID] = true
		}
		stored := map[string]bool{}
		for _, h := range have {
			if h.Source != "gcal" {
				continue
			}
			stored[h.SourceID] = true
			// Overlaps the window and gone from Google's list: a cancelled or moved meeting.
			if h.EndAt.After(from) && !listed[h.SourceID] {
				if _, err := tx.BusyBlocks.DeleteBySource(ctx, userID, "gcal", h.SourceID); err != nil {
					return err
				}
			}
		}
		for _, b := range busy {
			// The key is start/end, so a stored row is already right; an
			// upsert would only move its updated_at.
			if stored[b.SourceID] {
				continue
			}
			b.TZ = user.Timezone
			if err := b.Normalize(); err != nil {
				return err
			}
			if _, _, err := tx.BusyBlocks.Create(ctx, userID, b); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(busy), nil
}

// freeBusy asks Google for the primary calendar's busy times in [from, to).
// A 401 refreshes once (under the lock) and asks again; a 401 straight
// after a good refresh sets status=revoked. Any other non-200 is ErrBadReply.
func (c *Client) freeBusy(ctx context.Context, userID, access string, fresh bool, from, to time.Time) ([]byte, error) {
	req, _ := json.Marshal(map[string]any{
		"timeMin": from.UTC().Format(time.RFC3339),
		"timeMax": to.UTC().Format(time.RFC3339),
		"items":   []map[string]string{{"id": "primary"}},
	})
	for {
		status, body, err := c.post(ctx, access, req)
		if err != nil {
			return nil, err
		}
		switch {
		case status == http.StatusOK:
			return body, nil
		case status == http.StatusUnauthorized && fresh:
			return nil, c.revoke(ctx, userID)
		case status == http.StatusUnauthorized:
			if access, _, err = c.token(ctx, userID, access); err != nil {
				return nil, err
			}
			fresh = true
		default:
			return nil, fmt.Errorf("%w: HTTP %d", ErrBadReply, status)
		}
	}
}

// post sends one free/busy request. Errors never carry the body or the URL.
func (c *Client) post(ctx context.Context, access string, payload []byte) (int, []byte, error) {
	u := strings.TrimRight(c.cfg.APIURL, "/") + "/freeBusy"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, errors.New("google calendar: bad API URL")
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.cfg.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, ctx.Err()
		}
		return 0, nil, errors.New("google calendar: request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil {
		return 0, nil, errors.New("google calendar: read reply failed")
	}
	if len(body) > maxReply {
		return 0, nil, fmt.Errorf("%w: reply larger than the cap", ErrBadReply)
	}
	return resp.StatusCode, body, nil
}

// checkBody accepts only a free/busy reply with the keys kind
// ("calendar#freeBusy"), timeMin and timeMax (RFC 3339), an empty groups,
// and calendars.primary.busy[] of start and end.
// Anything else (a title, an error entry, a zero-length or reversed
// interval) refuses the whole reply, so nothing else is ever stored.
func checkBody(body []byte) ([]store.BusyBlockInput, error) {
	bad := func(why string) ([]store.BusyBlockInput, error) { return nil, fmt.Errorf("%w: %s", ErrBadReply, why) }
	var top map[string]json.RawMessage
	if json.Unmarshal(body, &top) != nil {
		return bad("not a JSON object")
	}
	for k, v := range top {
		switch k {
		case "kind", "timeMin", "timeMax", "calendars":
		case "groups":
			var g map[string]json.RawMessage
			if json.Unmarshal(v, &g) != nil || len(g) != 0 {
				return bad("groups is not empty")
			}
		default:
			return bad("unknown key")
		}
	}
	out, err := checkPrimary(top["calendars"])
	if err != nil {
		return nil, err
	}
	// The other values are stored raw too, so each must be what Google
	// documents: the kind, and two times. No free text gets through.
	var kind, tmin, tmax string
	if json.Unmarshal(top["kind"], &kind) != nil || kind != "calendar#freeBusy" {
		return bad("kind is not calendar#freeBusy")
	}
	if json.Unmarshal(top["timeMin"], &tmin) != nil || json.Unmarshal(top["timeMax"], &tmax) != nil {
		return bad("timeMin or timeMax is not text")
	}
	if _, err := time.Parse(time.RFC3339, tmin); err != nil {
		return bad("timeMin is not RFC 3339")
	}
	if _, err := time.Parse(time.RFC3339, tmax); err != nil {
		return bad("timeMax is not RFC 3339")
	}
	return out, nil
}

// BusyBlock is the busy block a sync stores for one busy time: source gcal,
// the times in UTC, and start/end as its id. The demo start writes the
// snapshot's busy times with it (plans/demo-account.md, Design 4). TZ is
// left for the caller to set.
func BusyBlock(start, end time.Time) store.BusyBlockInput {
	start, end = start.UTC(), end.UTC()
	return store.BusyBlockInput{Source: "gcal", SourceID: start.Format(idLayout) + "/" + end.Format(idLayout), StartAt: start, EndAt: end}
}

// checkPrimary reads calendars.primary.busy[]: start and end only.
func checkPrimary(calendars json.RawMessage) ([]store.BusyBlockInput, error) {
	bad := func(why string) ([]store.BusyBlockInput, error) { return nil, fmt.Errorf("%w: %s", ErrBadReply, why) }
	var cals map[string]json.RawMessage
	if json.Unmarshal(calendars, &cals) != nil || len(cals) != 1 || cals["primary"] == nil {
		return bad("calendars is not just primary")
	}
	var primary map[string]json.RawMessage
	if json.Unmarshal(cals["primary"], &primary) != nil {
		return bad("primary is not an object")
	}
	for k := range primary {
		if k != "busy" {
			return bad("primary holds more than busy") // errors included
		}
	}
	var items []map[string]json.RawMessage
	if json.Unmarshal(primary["busy"], &items) != nil {
		return bad("busy is not a list")
	}
	out := make([]store.BusyBlockInput, 0, len(items))
	seen := map[string]bool{}
	for _, it := range items {
		if len(it) != 2 || it["start"] == nil || it["end"] == nil {
			return bad("busy item is not just start and end")
		}
		var s, e string
		if json.Unmarshal(it["start"], &s) != nil || json.Unmarshal(it["end"], &e) != nil {
			return bad("start or end is not text")
		}
		start, err1 := time.Parse(time.RFC3339, s)
		end, err2 := time.Parse(time.RFC3339, e)
		if err1 != nil || err2 != nil {
			return bad("start or end is not RFC 3339")
		}
		if !end.After(start) {
			return bad("interval does not end after it starts")
		}
		b := BusyBlock(start, end)
		if seen[b.SourceID] {
			continue
		}
		seen[b.SourceID] = true
		out = append(out, b)
	}
	return out, nil
}

// token returns the access token to use, under the row lock, as
// oura.Client.token does. With refused empty it refreshes only when the
// stored token expires within refreshAhead; with refused set (after a 401)
// it refreshes unless another refresh already replaced that token.
func (c *Client) token(ctx context.Context, userID, refused string) (access string, refreshed bool, err error) {
	err = c.cfg.Store.Tokens.Locked(ctx, userID, "gcal", func(row store.TokenRow) (store.TokenUpdate, error) {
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
			return store.TokenUpdate{}, errors.New("open stored gcal access token")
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
			return store.TokenUpdate{}, errors.New("open stored gcal refresh token")
		}
		tok, err := c.oauth.Refresh(ctx, string(rt))
		var te *auth.TokenError
		if errors.As(err, &te) && te.Code == "invalid_grant" {
			return store.TokenUpdate{Status: "error"}, ErrReconnectNeeded
		}
		if err != nil {
			return store.TokenUpdate{}, fmt.Errorf("gcal refresh: %w", err)
		}
		next := store.SealedTokens{RefreshTokenEnc: row.RefreshTokenEnc, ExpiresAt: tok.ExpiresAt}
		if next.AccessTokenEnc, err = c.cfg.Sealer.Seal([]byte(tok.AccessToken)); err != nil {
			return store.TokenUpdate{}, errors.New("seal gcal access token")
		}
		// Google usually sends no new refresh token: keep the stored one.
		if tok.RefreshToken != "" {
			if next.RefreshTokenEnc, err = c.cfg.Sealer.Seal([]byte(tok.RefreshToken)); err != nil {
				return store.TokenUpdate{}, errors.New("seal gcal refresh token")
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

// revoke records that Google refused a token straight after a good refresh.
func (c *Client) revoke(ctx context.Context, userID string) error {
	err := c.cfg.Store.Tokens.Locked(ctx, userID, "gcal", func(store.TokenRow) (store.TokenUpdate, error) {
		return store.TokenUpdate{Status: "revoked"}, nil
	})
	if err != nil {
		return fmt.Errorf("set gcal status revoked: %w", err)
	}
	return ErrReconnectNeeded
}
