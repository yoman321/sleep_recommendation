package oura

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"sleepplanner/gateway/internal/store"
)

// ImportDays is how far back an import reaches, and the hand route's default
// range: From = To minus this (plans/oura-scheduled-sync.md, D1).
const ImportDays = 180

// Kinds of scheduled run, as stored in sync_runs.kind. Import and daily runs
// are sweeps; the scheduler makes them. Page runs are stored as hourly, the
// old 3-date kind, so no migration touches the CHECK (plans/oura-fewer-calls.md, A3).
// So are the evening run (3 dates) and the morning probe (sleep only, 2
// dates: plans/oura-fetch-times.md, A3).
const (
	KindImport = "import" // first run after a connect: ImportDays of history
	KindDaily  = "daily"  // once a day, once last night is in: the last 14 dates
	KindHourly = "hourly" // a short run: page open, 18:00, or the morning probe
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
	// morningLatest is the latest the daily waits for last night, local; the
	// worker plans at 12:30 at the latest. eveningAt is the evening run's time
	// (plans/oura-fetch-times.md, Answers Q1, Q2). Both are wall-clock.
	morningLatest = 12 * time.Hour
	eveningAt     = 18 * time.Hour
	retryAfter    = 30 * time.Minute // a failed sweep's next try, until keepAfter
	// latestRetry is a failed daily's next try on its own day, so a daily that
	// fails at 12:00 keeps what works at 12:20, before the 12:30 plan.
	latestRetry = 10 * time.Minute
	openEvery   = 30 * time.Minute // at most one page run per person this often; also probes and evening tries
	dailyDays   = 13               // From = To - 13: 14 dates
	hourlyDays  = 2                // From = To - 2: 3 dates
	keepAfter   = 2                // failed sweeps in a row before a sweep keeps what worked
)

// PageTypes are the types a page run fetches: what the page shows (steps,
// workouts, heart rate) and last night, once the worker builds it.
var PageTypes = []string{"sleep", "workout", "daily_sleep", "daily_readiness", "daily_activity", "heartrate"}

// PersonState is what NextRun and OpenRun need about one person: their zone,
// their connection's imported_at, the day of their newest main sleep, and a
// summary of their sync_runs rows. Sweeps are import and daily runs; hourly
// runs (page, evening, probe) move only LastStarted, LastOutcome, LastKept,
// and, but for a probe, LastFetch.
type PersonState struct {
	TZ           string     // users.timezone
	ImportedAt   *time.Time // connections.imported_at; nil: the next run is an import
	LastStarted  *time.Time // newest run, any kind or outcome; nil: never run
	LastOutcome  string     // that run's outcome; "" when there is none
	LastSweep    *time.Time // started_at of the newest kept sweep
	Anchor       *string    // to_day (YYYY-MM-DD) of the newest kept sweep
	FailStreak   int        // newest sweeps in a row that are failed
	SweepStarted *time.Time // newest sweep, any outcome; nil: none
	SweepOutcome string     // that sweep's outcome; "" when there is none
	SleepDay     *string    // day (YYYY-MM-DD) of the newest Oura long_sleep; nil: none
	LastKept     *time.Time // newest kept run, any kind
	LastFetch    *time.Time // newest run that is not a probe, any outcome
}

// Run is one scheduled run: its kind, its range (YYYY-MM-DD, both ends
// included), whether it keeps the types that finished when some fail, and
// whether it fetches sleep only (the morning probe).
type Run struct {
	Kind        string
	From        string
	To          string
	KeepPartial bool
	SleepOnly   bool
}

// MorningAt turns PLAN_AT_LOCAL (H:MM or HH:MM, as the worker reads it; empty
// is 05:00) into the morning run's time after local midnight: from then the
// scheduler waits for last night, and the worker's plan with it
// (plans/oura-fetch-times.md, Design 2).
func MorningAt(planAt string) (time.Duration, error) {
	planAt = strings.TrimSpace(planAt)
	if planAt == "" {
		planAt = "05:00"
	}
	bad := errors.New("PLAN_AT_LOCAL must be HH:MM")
	hs, ms, ok := strings.Cut(planAt, ":")
	digits := func(s string) bool { return strings.Trim(s, "0123456789") == "" }
	if !ok || len(hs) < 1 || len(hs) > 2 || len(ms) != 2 || !digits(hs) || !digits(ms) {
		return 0, bad
	}
	h, _ := strconv.Atoi(hs) // digits only, so it parses
	m, _ := strconv.Atoi(ms)
	if h > 23 || m > 59 {
		return 0, bad
	}
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute, nil
}

// localAt is the wall-clock time at (after local midnight) on now's date in
// tz, back days days. time.Date works in the zone, so DST is handled.
func localAt(tz string, now time.Time, at time.Duration, back int) time.Time {
	loc := Zone(tz)
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d-back, int(at/time.Hour), int(at%time.Hour/time.Minute), 0, 0, loc)
}

// morningSlot is the newest time at or before now that is morning after a
// local midnight in tz.
func morningSlot(tz string, now time.Time, morning time.Duration) time.Time {
	if slot := localAt(tz, now, morning, 0); !slot.After(now) {
		return slot
	}
	return localAt(tz, now, morning, 1)
}

// NextRun decides whether the scheduler owes p a run at now and, if so, what
// to fetch: a sweep (plans/oura-fewer-calls.md, Design 1), the morning probe
// that stands in for today's daily until last night is in, or the evening
// run (plans/oura-fetch-times.md, Designs 2 and 3). morning is MorningAt's
// answer. It does no I/O.
func NextRun(p PersonState, now time.Time, morning time.Duration) (Run, bool) {
	slot := morningSlot(p.TZ, now, morning)
	to := Today(p.TZ, now)
	todaySlot := slot.Equal(localAt(p.TZ, now, morning, 0)) // not a past day's slot
	imported := p.ImportedAt != nil

	// Rule 1: an import until one is kept, then one daily per slot. With no
	// sweep owed, the evening run may be.
	if imported && p.LastSweep != nil && !p.LastSweep.Before(slot) {
		return eveningRun(p, now, to)
	}

	// Rule 2. A sweep that failed since the slot waits; page runs do not
	// count. A discarded run means the connection was lost; it is listed again
	// only after a reconnect, so go now.
	if p.SweepOutcome == OutcomeFailed && p.SweepStarted != nil && !p.SweepStarted.Before(slot) {
		wait := retryAfter
		if imported && todaySlot {
			wait = latestRetry
		}
		if p.FailStreak > keepAfter {
			wait = time.Hour
		}
		if now.Sub(*p.SweepStarted) < wait {
			return Run{}, false
		}
	}

	// Today's daily waits for last night until the latest time; meanwhile a
	// probe asks for sleep only, at most every openEvery.
	latest := localAt(p.TZ, now, max(morning, morningLatest), 0)
	if imported && todaySlot && now.Before(latest) && !nightIn(p, to) {
		if p.LastStarted != nil && now.Sub(*p.LastStarted) < openEvery {
			return Run{}, false
		}
		return Run{Kind: KindHourly, From: to.AddDate(0, 0, -1).Format(time.DateOnly),
			To: to.Format(time.DateOnly), SleepOnly: true}, true
	}

	// Rules 2 and 3 of plans/oura-scheduled-sync.md.
	oldest := to.AddDate(0, 0, -ImportDays)
	run := Run{Kind: KindImport}
	from := oldest
	if p.ImportedAt != nil {
		run.Kind, from = KindDaily, to.AddDate(0, 0, -dailyDays)
	}

	// Rule 4: reach back to the newest kept sweep, its own day included, so
	// missed days are fetched. The anchor comes from a date column, so a value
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

// nightIn reports whether last night's main sleep is stored: its day is today.
func nightIn(p PersonState, today time.Time) bool {
	return p.SleepDay != nil && *p.SleepDay >= today.Format(time.DateOnly)
}

// eveningRun decides whether p owes the evening run at now: from eveningAt
// local, until midnight, while no run was kept since eveningAt and none
// started in the last openEvery. A try that starts at eveningAt + openEvery
// or later is the last one, so there are at most 2 (plans/oura-fetch-times.md,
// Design 3). It is a page run of today's last 3 dates.
func eveningRun(p PersonState, now, today time.Time) (Run, bool) {
	at := localAt(p.TZ, now, eveningAt, 0)
	switch {
	case now.Before(at),
		p.LastKept != nil && !p.LastKept.Before(at),
		p.LastStarted != nil && now.Sub(*p.LastStarted) < openEvery,
		p.LastStarted != nil && !p.LastStarted.Before(at.Add(openEvery)):
		return Run{}, false
	}
	return Run{Kind: KindHourly, From: today.AddDate(0, 0, -hourlyDays).Format(time.DateOnly),
		To: today.Format(time.DateOnly)}, true
}

// OpenRun decides whether a page open may fetch for p at now: only after the
// import, and when no run but a probe started in the last openEvery
// (plans/oura-fetch-times.md, Design 2). A page run fetches the last 3 dates
// of PageTypes, with no catch-up, and is all or nothing
// (plans/oura-fewer-calls.md, Design 3).
func OpenRun(p PersonState, now time.Time) (Run, bool) {
	if p.ImportedAt == nil || (p.LastFetch != nil && now.Sub(*p.LastFetch) < openEvery) {
		return Run{}, false
	}
	to := Today(p.TZ, now)
	return Run{Kind: KindHourly, From: to.AddDate(0, 0, -hourlyDays).Format(time.DateOnly), To: to.Format(time.DateOnly)}, true
}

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
	Morning    time.Duration    // the morning fetch's time after local midnight (MorningAt)
}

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
			s.runOne(ctx, p.UserID, run, s.nextRun, false)
		}
	}
	return ctx.Err()
}

func (s *Scheduler) nextRun(p PersonState, now time.Time) (Run, bool) {
	return NextRun(p, now, s.Morning)
}

// RunOpen makes a page run for one person if OpenRun says they are due
// (plans/oura-fewer-calls.md, Design 3). It does not wait for the person's
// lock: while another run holds it, nothing is fetched. kept is true only
// when the run was kept. err is a failure to read the person's state; a
// run's own failure is recorded in sync_runs and logged, as in RunDue.
func (s *Scheduler) RunOpen(ctx context.Context, userID string) (kept bool, err error) {
	p, err := s.Store.SyncRuns.State(ctx, userID, "oura")
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read the oura sync state: %w", err)
	}
	run, due := OpenRun(personState(p), s.now())
	if !due {
		return false, nil
	}
	return s.runOne(ctx, userID, run, OpenRun, true), nil
}

// runOne runs one person's sync under RunTimeout and writes its sync_runs
// row: a kept run's inside the run's transaction, so data and log land
// together, and for an import imported_at with them, after the last fetch, so
// no refresh can follow; an undone run's on the pool, after the rollback. A run cut by
// shutdown (ctx ended) leaves no row, so the person is still due next time.
// decide is asked again under the lock. tryLock: when another run holds the
// lock, stop at once with no row instead of waiting. A probe fetches sleep
// only; any other hourly run, PageTypes only. It returns whether the run was
// kept.
func (s *Scheduler) runOne(ctx context.Context, userID string, run Run, decide func(PersonState, time.Time) (Run, bool), tryLock bool) bool {
	timeout := s.RunTimeout
	if timeout <= 0 {
		timeout = defaultRunTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	began := time.Now() // real time, for the log; s.now() may be a test clock
	row := store.SyncRun{UserID: userID, Provider: "oura", Kind: run.Kind,
		FromDay: run.From, ToDay: run.To, StartedAt: s.now()}
	var names []string
	switch {
	case run.SleepOnly:
		names = []string{"sleep"}
	case run.Kind == KindHourly:
		names = PageTypes
	}
	locked, kept := false, false
	report, err := s.Client.SyncWith(runCtx, userID, run.From, run.To, names, SyncOptions{
		KeepPartial: run.KeepPartial,
		TryLock:     tryLock,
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
			again, due := decide(personState(p), row.StartedAt)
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
			// imported_at commits with the import's row and data: set after
			// the commit, a runner waiting on the lock would find the import
			// kept but not finished, and import again
			// (plans/fix-flaky-second-runner.md).
			if run.Kind == KindImport {
				if err := tx.SyncState.ImportFinished(ctx, userID, "oura", row.FinishedAt); err != nil {
					return fmt.Errorf("set imported_at: %w", err)
				}
			}
			kept = true
			return nil
		},
	})
	kept = kept && err == nil // BeforeCommit ran, but the commit may still have failed

	switch {
	case errors.Is(err, ErrSyncStopped):
		slog.Debug("oura run skipped: another runner holds or just ran it, or access was lost")
		return false
	case kept:
		// Committed with its row.
	case ctx.Err() != nil:
		slog.Info("oura run cut by shutdown; nothing kept, no sync_runs row")
		return false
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

	logRun(row, time.Since(began))
	return kept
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
		TZ:           p.TZ,
		ImportedAt:   p.ImportedAt,
		LastStarted:  p.LastStarted,
		LastOutcome:  p.LastOutcome,
		LastSweep:    p.LastSweep,
		Anchor:       p.Anchor,
		FailStreak:   p.FailStreak,
		SweepStarted: p.SweepStarted,
		SweepOutcome: p.SweepOutcome,
		SleepDay:     p.SleepDay,
		LastKept:     p.LastKept,
		LastFetch:    p.LastFetch,
	}
}
