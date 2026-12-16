package gcal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"sleepplanner/gateway/internal/store"
)

const (
	runEvery          = 15 * time.Minute // a person is due when their newest run started this long ago
	defaultTick       = time.Minute
	defaultRunTimeout = 2 * time.Minute
)

// Due reports whether a person whose newest calendar run started at last
// (nil: never) is due at now.
func Due(last *time.Time, now time.Time) bool {
	return last == nil || now.Sub(*last) >= runEvery
}

// Scheduler syncs every connected person's calendar every 15 minutes, one
// person at a time, inside the gateway. Who is due is read from sync_runs on
// every pass, so a restart simply finds them.
type Scheduler struct {
	Store      *store.Store     // the pool's, never one from InTx
	Client     *Client          // its Config.Store must be the same pool store
	Now        func() time.Time // nil: time.Now
	Tick       time.Duration    // time between passes; 0: one minute
	RunTimeout time.Duration    // most one run may take; 0: two minutes
}

func (s *Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Run makes one pass at once, then one per Tick, until ctx ends.
func (s *Scheduler) Run(ctx context.Context) {
	tick := s.Tick
	if tick <= 0 {
		tick = defaultTick
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		if err := s.RunDue(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("gcal scheduler pass failed", errAttr(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RunDue makes one pass: every person whose gcal connection is active and
// has tokens runs if Due. A run's own failure is recorded in sync_runs and
// logged, not returned.
func (s *Scheduler) RunDue(ctx context.Context) error {
	people, err := s.Store.SyncRuns.Due(ctx, "gcal")
	if err != nil {
		return fmt.Errorf("list gcal connections to sync: %w", err)
	}
	for _, p := range people {
		if err := ctx.Err(); err != nil {
			return err
		}
		if Due(p.LastStarted, s.now()) {
			s.runOne(ctx, p.UserID, p.TZ)
		}
	}
	return ctx.Err()
}

// runOne syncs one person and writes their sync_runs row. A run cut by
// shutdown leaves no row, so the person is still due next time.
func (s *Scheduler) runOne(ctx context.Context, userID, tz string) {
	timeout := s.RunTimeout
	if timeout <= 0 {
		timeout = defaultRunTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	began := time.Now() // real time, for the log; s.now() may be a test clock
	started := s.now()
	from, to := WindowDays(tz, started)
	row := store.SyncRun{UserID: userID, Provider: "gcal", Kind: KindWindow,
		FromDay: from, ToDay: to, Outcome: "ok", StartedAt: started}
	_, err := s.Client.Sync(runCtx, userID)
	if err != nil && ctx.Err() != nil {
		slog.Info("gcal run cut by shutdown; no sync_runs row")
		return
	}
	if err != nil {
		row.Outcome = "failed"
	}
	row.FinishedAt = s.now()
	if err := s.Store.SyncRuns.Add(ctx, row); err != nil {
		slog.Warn("gcal run: could not add its sync_runs row", errAttr(err))
	}
	attrs := []any{"outcome", row.Outcome, "duration_ms", time.Since(began).Milliseconds()}
	if err != nil {
		slog.Warn("gcal run", append(attrs, errAttr(err))...)
		return
	}
	slog.Info("gcal run", attrs...)
}

// errAttr names an error without its text, which could quote a value: the
// SQL state, a refused reply, lost access, or the Go type.
func errAttr(err error) slog.Attr {
	var pe *pgconn.PgError
	switch {
	case errors.As(err, &pe):
		return slog.String("sqlstate", pe.Code)
	case errors.Is(err, ErrBadReply):
		return slog.String("err", "reply refused")
	case errors.Is(err, ErrReconnectNeeded):
		return slog.String("err", "access lost")
	case errors.Is(err, ErrNotConnected):
		return slog.String("err", "not connected")
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		return slog.String("err", err.Error())
	}
	return slog.String("err_type", fmt.Sprintf("%T", err))
}
