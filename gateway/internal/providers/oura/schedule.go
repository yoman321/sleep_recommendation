package oura

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"sleepplanner/gateway/internal/store"
)

// ImportDays is how far back an import reaches, and the hand route's default
// range: From = To minus this (plans/oura-scheduled-sync.md, D1).
const ImportDays = 180

// Kinds of scheduled run, as stored in sync_runs.kind.
const (
	KindImport = "import" // first run after a connect: ImportDays of history
	KindDaily  = "daily"  // once a day: the last 14 dates
	KindHourly = "hourly" // every hour: the last 3 dates
)

// Outcomes of a scheduled run, as stored in sync_runs.outcome. Kept runs are
// ok and partial; failed and discarded were undone.
const (
	OutcomeOK        = "ok"
	OutcomePartial   = "partial"
	OutcomeFailed    = "failed"
	OutcomeDiscarded = "discarded"
)

const (
	runEvery   = time.Hour      // at most one run per person per hour
	sweepEvery = 24 * time.Hour // a daily run when no kept sweep started in this long
	dailyDays  = 13             // From = To - 13: 14 dates
	hourlyDays = 2              // From = To - 2: 3 dates
	keepAfter  = 2              // failed runs in a row before a run keeps what worked
)

// PersonState is what NextRun needs about one person: their zone, their
// connection's imported_at, and a summary of their sync_runs rows.
type PersonState struct {
	TZ          string     // users.timezone
	ImportedAt  *time.Time // connections.imported_at; nil: the next run is an import
	LastStarted *time.Time // newest run, any outcome; nil: never run
	LastOutcome string     // that run's outcome; "" when there is none
	LastSweep   *time.Time // started_at of the newest kept import or daily run
	Anchor      *string    // to_day (YYYY-MM-DD) of the newest kept run
	FailStreak  int        // newest runs in a row that are failed
	// stub for the oura-fewer-calls gates
	SweepStarted *time.Time
	SweepOutcome string
}

// Run is one scheduled run: its kind, its range (YYYY-MM-DD, both ends
// included), and whether it keeps the types that finished when some fail.
type Run struct {
	Kind        string
	From        string
	To          string
	KeepPartial bool
}

// NextRun decides whether p is due at now and, if so, what to fetch
// (plans/oura-scheduled-sync.md, "Choosing the next run"). It does no I/O.
// stub for the oura-fewer-calls gates: morning is ignored.
func NextRun(p PersonState, now time.Time, morning time.Duration) (Run, bool) {
	// Rule 1. A failed run waits for the next hour. A discarded run means the
	// connection was lost; it is listed again only after a reconnect, so go now.
	due := p.LastStarted == nil || p.LastOutcome == OutcomeDiscarded || now.Sub(*p.LastStarted) >= runEvery
	if !due {
		return Run{}, false
	}

	// Rules 2 and 3.
	to := Today(p.TZ, now)
	oldest := to.AddDate(0, 0, -ImportDays)
	run := Run{Kind: KindImport}
	from := oldest
	switch {
	case p.ImportedAt == nil:
	case p.LastSweep == nil || now.Sub(*p.LastSweep) >= sweepEvery:
		run.Kind, from = KindDaily, to.AddDate(0, 0, -dailyDays)
	default:
		run.Kind, from = KindHourly, to.AddDate(0, 0, -hourlyDays)
	}

	// Rule 4: reach back to the newest kept run, its own day included, so
	// missed hours are fetched. The anchor comes from a date column, so a value
	// that does not parse cannot happen; it is ignored rather than guessed at.
	if run.Kind != KindImport && p.Anchor != nil {
		if anchor, err := time.Parse(time.DateOnly, *p.Anchor); err == nil && anchor.Before(from) {
			from = anchor
		}
	}

	// Rule 5.
	if from.Before(oldest) {
		from = oldest
	}

	run.From, run.To = from.Format(time.DateOnly), to.Format(time.DateOnly)
	run.KeepPartial = p.FailStreak >= keepAfter // rule 6: the 3rd try in a row
	return run, true
}

// MorningAt is a stub for the oura-fewer-calls gates.
func MorningAt(planAt string) (time.Duration, error) { return 0, nil } // stub for the oura-fewer-calls gates

// PageTypes is a stub for the oura-fewer-calls gates.
var PageTypes []string // stub for the oura-fewer-calls gates

// OpenRun is a stub for the oura-fewer-calls gates.
func OpenRun(p PersonState, now time.Time) (Run, bool) { return Run{}, false } // stub for the oura-fewer-calls gates

// Today is the date in zone tz at now, as midnight UTC, so day arithmetic on it
// is plain calendar arithmetic.
func Today(tz string, now time.Time) time.Time {
	y, m, d := now.In(Zone(tz)).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Zone turns a user's timezone (an IANA name, or an offset such as -05:00)
// into a location. Anything else gives UTC; users.timezone is checked on write.
func Zone(tz string) *time.Location {
	if loc, err := time.LoadLocation(tz); err == nil && tz != "Local" {
		return loc
	}
	if t, err := time.Parse("-07:00", tz); err == nil {
		_, off := t.Zone()
		return time.FixedZone(tz, off)
	}
	return time.UTC
}

// Scheduler defaults (plans/oura-scheduled-sync.md, "The scheduler").
const (
	defaultTick       = time.Minute
	defaultRunTimeout = 10 * time.Minute
)

// Scheduler runs every due person's Oura sync, one person at a time, inside
// the gateway (plans/oura-scheduled-sync.md, "The scheduler"). Who is due is
// read from the database on every pass, so a restart or a Mac that slept
// simply finds them.
type Scheduler struct {
	Store      *store.Store     // the pool's, never one from InTx
	Client     *Client          // its Config.Store must be the same pool store
	Now        func() time.Time // nil: time.Now
	Tick       time.Duration    // time between passes; 0: one minute
	RunTimeout time.Duration    // most one run may take; 0: ten minutes
	Morning    time.Duration    // stub for the oura-fewer-calls gates
}

// RunOpen is a stub for the oura-fewer-calls gates.
func (s *Scheduler) RunOpen(ctx context.Context, userID string) (bool, error) { return false, nil } // stub for the oura-fewer-calls gates

func (s *Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Run makes one pass at once, then one pass per Tick, until ctx ends.
func (s *Scheduler) Run(ctx context.Context) {
	tick := s.Tick
	if tick <= 0 {
		tick = defaultTick
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		if err := s.RunDue(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("oura scheduler pass failed", storeErrAttr(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RunDue makes one pass: every person whose connection is active and has
// tokens, oldest last run first (SyncRuns.Due's order), runs if NextRun says
// they are due. A run's own failure is recorded in sync_runs and logged, not
// returned. RunDue returns an error only when the list cannot be read, or
// ctx ended.
func (s *Scheduler) RunDue(ctx context.Context) error {
	people, err := s.Store.SyncRuns.Due(ctx, "oura")
	if err != nil {
		return fmt.Errorf("list oura connections to sync: %w", err)
	}
	for _, p := range people {
		if err := ctx.Err(); err != nil {
			return err
		}
		if run, due := NextRun(personState(p), s.now(), s.Morning); due {
			s.runOne(ctx, p.UserID, run)
		}
	}
	return ctx.Err()
}

// runOne runs one person's sync under RunTimeout and writes its sync_runs
// row: a kept run's inside the run's transaction, so data and log land
// together; an undone run's on the pool, after the rollback. A run cut by
// shutdown (ctx ended) leaves no row, so the person is still due next time.
func (s *Scheduler) runOne(ctx context.Context, userID string, run Run) {
	timeout := s.RunTimeout
	if timeout <= 0 {
		timeout = defaultRunTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	began := time.Now() // real time, for the log; s.now() may be a test clock
	row := store.SyncRun{UserID: userID, Provider: "oura", Kind: run.Kind,
		FromDay: run.From, ToDay: run.To, StartedAt: s.now()}
	locked, kept := false, false
	report, err := s.Client.SyncWith(runCtx, userID, run.From, run.To, nil, SyncOptions{
		KeepPartial: run.KeepPartial,
		// Another runner may have run this person since the list was read.
		// Under the lock its row, if kept, is committed: ask again.
		AfterLock: func(ctx context.Context, tx *store.Store) (bool, error) {
			locked = true
			p, err := tx.SyncRuns.State(ctx, userID, "oura")
			if errors.Is(err, store.ErrNotFound) {
				return false, nil // the connection was lost meanwhile
			}
			if err != nil {
				return false, err
			}
			again, due := NextRun(personState(p), row.StartedAt, s.Morning)
			return due && again == run, nil
		},
		BeforeCommit: func(ctx context.Context, tx *store.Store, report map[string]TypeReport) error {
			row.FailedTypes = failedTypes(report)
			row.Outcome = OutcomeOK
			if len(row.FailedTypes) > 0 {
				row.Outcome = OutcomePartial
			}
			row.FinishedAt = s.now()
			if err := tx.SyncRuns.Add(ctx, row); err != nil {
				return fmt.Errorf("add the kept run's sync_runs row: %w", err)
			}
			kept = true
			return nil
		},
	})
	kept = kept && err == nil // BeforeCommit ran, but the commit may still have failed

	switch {
	case errors.Is(err, ErrSyncStopped):
		slog.Debug("oura run skipped: another runner just ran it, or access was lost")
		return
	case kept:
		// Committed with its row.
	case ctx.Err() != nil:
		slog.Info("oura run cut by shutdown; nothing kept, no sync_runs row")
		return
	default:
		row.Outcome, row.FailedTypes = OutcomeFailed, nil
		switch {
		case errors.Is(err, ErrReconnectNeeded) || errors.Is(err, ErrNotConnected):
			// Start or the 401 path already set status, so the person is
			// not listed again until they connect again.
			row.Outcome = OutcomeDiscarded
		case err != nil:
			// A timeout, the lock, a savepoint, the commit: no type to blame.
			slog.Warn("oura run could not finish", storeErrAttr(err))
		case locked:
			row.FailedTypes = failedTypes(report)
		}
		// Not locked and no error: Start failed. Every type is reported
		// failed, but none was tried, so failed_types stays empty.
		row.FinishedAt = s.now()
		if err := s.Store.SyncRuns.Add(ctx, row); err != nil {
			slog.Warn("oura run: could not add its sync_runs row", storeErrAttr(err))
		}
	}

	if kept && run.Kind == KindImport {
		// The data is committed, so finish this even if shutdown began meanwhile.
		doneCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.Store.SyncState.ImportFinished(doneCtx, userID, "oura", row.FinishedAt); err != nil {
			// The next run is then an import again; its data is stored, so it adds nothing.
			slog.Warn("oura run: could not set imported_at", storeErrAttr(err))
		}
	}
	logRun(row, time.Since(began))
}

// logRun writes the one log line of a run: kind, outcome, failed type names
// and duration. Never the user id, a token, a body or a health value;
// sync_runs holds the per-person detail.
func logRun(r store.SyncRun, took time.Duration) {
	attrs := []any{"kind", r.Kind, "outcome", r.Outcome, "duration_ms", took.Milliseconds()}
	switch r.Outcome {
	case OutcomeOK:
		slog.Info("oura run", attrs...)
	case OutcomePartial:
		slog.Warn("oura run kept with failures", append(attrs, "failed_types", r.FailedTypes)...)
	case OutcomeDiscarded:
		slog.Warn("oura run undone: access lost", attrs...)
	default:
		slog.Warn("oura run undone", append(attrs, "failed_types", r.FailedTypes)...)
	}
}

// failedTypes lists the failed types of a report, in DataTypes order.
func failedTypes(report map[string]TypeReport) []string {
	var out []string
	for _, t := range DataTypes {
		if r, ok := report[t.Name]; ok && r.Status == StatusFailed {
			out = append(out, t.Name)
		}
	}
	return out
}

// personState is the store's summary of a person, minus their user id.
func personState(p store.SyncPerson) PersonState {
	return PersonState{
		TZ:          p.TZ,
		ImportedAt:  p.ImportedAt,
		LastStarted: p.LastStarted,
		LastOutcome: p.LastOutcome,
		LastSweep:   p.LastSweep,
		Anchor:      p.Anchor,
		FailStreak:  p.FailStreak,
	}
}
