// Package gcal reads a person's busy times from Google Calendar's free/busy
// API into busy_blocks (plans/day-plan.md, phase 1). Only start and end ever
// reach us: never a title, attendee or location.
package gcal

import (
	"context"
	"errors"
	"net/http"
	"time"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

// Scope is the one Google scope asked for: free/busy only.
const Scope = "https://www.googleapis.com/auth/calendar.freebusy"

// KindWindow is the sync_runs.kind of a calendar run.
const KindWindow = "window"

// ErrReconnectNeeded means Google access is lost; the person must connect again.
var ErrReconnectNeeded = errors.New("google calendar access lost; the person must connect again")

// ErrNotConnected means the user has no usable Google Calendar connection.
var ErrNotConnected = errors.New("google calendar is not connected")

// ErrBadReply means Google's answer was refused: an unknown key, an error
// entry, a bad interval, or a non-200. Nothing was written.
var ErrBadReply = errors.New("google calendar reply refused")

// Config is what a Client needs. Now is injected so tests fix the clock.
type Config struct {
	APIURL string       // base of the API, e.g. https://www.googleapis.com/calendar/v3
	OAuth  *auth.Client // Google's OAuth app; its TokenURL is used for refresh
	Sealer *auth.Sealer
	Store  *store.Store // the pool's, never one from InTx
	HTTP   *http.Client // nil: a default with a timeout
	Now    func() time.Time
}

// Client reads busy times for any user whose connection is stored.
type Client struct{ cfg Config }

// NewClient returns a Client for cfg.
func NewClient(cfg Config) *Client { return &Client{cfg: cfg} } // stub for the day-plan gates

// Sync reads the user's busy times in the window and stores them. It returns
// how many intervals Google listed.
func (c *Client) Sync(ctx context.Context, userID string) (int, error) {
	return 0, errors.New("stub for the day-plan gates")
}

// Window is the sync window: local midnight of yesterday to local midnight
// of the day after tomorrow, in zone tz, as UTC.
func Window(tz string, now time.Time) (from, to time.Time) {
	return time.Time{}, time.Time{} // stub for the day-plan gates
}

// Scheduler syncs every connected person's calendar every 15 minutes.
type Scheduler struct {
	Store  *store.Store
	Client *Client
	Now    func() time.Time
	Tick   time.Duration
}

// RunDue makes one pass over the connected people.
func (s *Scheduler) RunDue(ctx context.Context) error { return nil } // stub for the day-plan gates

// Run makes one pass at once, then one per Tick, until ctx ends.
func (s *Scheduler) Run(ctx context.Context) { <-ctx.Done() } // stub for the day-plan gates
