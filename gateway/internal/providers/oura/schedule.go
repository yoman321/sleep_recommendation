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
const (
	KindImport = "import" // first run after a connect: ImportDays of history
	KindDaily  = "daily"  // once a day, before the plan: the last 14 dates
	KindHourly = "hourly" // a short run of PageTypes, on page open: the last 3 dates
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
	// morningLead is how long before PLAN_AT_LOCAL the morning run starts: the
	// worker builds nights at most an hour after a fetch, plus the run, plus a
	// minute's tick on each side (plans/oura-fewer-calls.md, Design 1).
	morningLead = 90 * time.Minute
	retryAfter  = 30 * time.Minute // a failed sweep's next try, until keepAfter
	openEvery   = 30 * time.Minute // at most one page run per person this often
	dailyDays   = 13               // From = To - 13: 14 dates
	hourlyDays  = 2                // From = To - 2: 3 dates
	keepAfter   = 2                // failed sweeps in a row before a sweep keeps what worked
)

// PageTypes are the types a page run fetches: what the page shows (steps,
// workouts, heart rate) and last night, once the worker builds it.
var PageTypes = []string{"sleep", "workout", "daily_sleep", "daily_readiness", "daily_activity", "heartrate"}

// PersonState is what NextRun and OpenRun need about one person: their zone,
// their connection's imported_at, and a summary of their sync_runs rows.
// Sweeps are import and daily runs; page runs move only LastStarted and
// LastOutcome.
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
	SleepDay     *string    // stub for the oura-fetch-times gates
	LastKept     *time.Time // stub for the oura-fetch-times gates
	LastFetch    *time.Time // stub for the oura-fetch-times gates
}

// Run is one scheduled run: its kind, its range (YYYY-MM-DD, both ends
// included), and whether it keeps the types that finished when some fail.
type Run struct {
	Kind        string
	From        string
	To          string
	KeepPartial bool
	SleepOnly   bool // stub for the oura-fetch-times gates
}

// MorningAt turns PLAN_AT_LOCAL (H:MM or HH:MM, as the worker reads it; empty
// is 05:00) into the morning run's time after local midnight: morningLead
// earlier, wrapped into one day.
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
	day := 24 * time.Hour
	at := time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
	return ((at-morningLead)%day + day) % day, nil
}

// morningSlot is the newest time at or before now that is morning after a
// local midnight in tz. time.Date works in the zone, so DST is handled.
func morningSlot(tz string, now time.Time, morning time.Duration) time.Time {
	loc := Zone(tz)
	y, m, d := now.In(loc).Date()
	h, mi := int(morning/time.Hour), int(morning%time.Hour/time.Minute)
	slot := time.Date(y, m, d, h, mi, 0, 0, loc)
	if slot.After(now) {
		slot = time.Date(y, m, d-1, h, mi, 0, 0, loc)
	}
	return slot
}

// NextRun decides whether the scheduler owes p a sweep at now and, if so,
// what to fetch (plans/oura-fewer-calls.md, Design 1). morning is MorningAt's
// answer. It does no I/O.
func NextRun(p PersonState, now time.Time, morning time.Duration) (Run, bool) {
	slot := morningSlot(p.TZ, now, morning)

	// Rule 1: an import until one is kept, then one daily per slot.
	if p.ImportedAt != nil && p.LastSweep != nil && !p.LastSweep.Before(slot) {
		return Run{}, false
	}

	// Rule 2. A sweep that failed since the slot waits; page runs do not
	// count. A discarded run means the connection was lost; it is listed again
	// only after a reconnect, so go now.
	if p.SweepOutcome == OutcomeFailed && p.SweepStarted != nil && !p.SweepStarted.Before(slot) {
		wait := retryAfter
		if p.FailStreak > keepAfter {
			wait = time.Hour
		}
		if now.Sub(*p.SweepStarted) < wait {
			return Run{}, false
		}
	}

	// Rules 2 and 3 of plans/oura-scheduled-sync.md.
	to := Today(p.TZ, now)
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

// OpenRun decides whether a page open may fetch for p at now: only after the
// import, and when no run of any kind or outcome started in the last
// openEvery. A page run fetches the last 3 dates of PageTypes, with no
// catch-up, and is all or nothing (plans/oura-fewer-calls.md, Design 3).
func OpenRun(p PersonState, now time.Time) (Run, bool) {
	if p.ImportedAt == nil || (p.LastStarted != nil && now.Sub(*p.LastStarted) < openEvery) {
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
	Morning    time.Duration    // the morning run's time after local midnight (MorningAt)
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
// together; an undone run's on the pool, after the rollback. A run cut by
// shutdown (ctx ended) leaves no row, so the person is still due next time.
// decide is asked again under the lock. tryLock: when another run holds the
// lock, stop at once with no row instead of waiting. A page run (KindHourly)
// fetches PageTypes only. It returns whether the run was kept.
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
	if run.Kind == KindHourly {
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
	}
}
