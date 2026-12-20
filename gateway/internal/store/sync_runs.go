package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// SyncRun is one scheduled sync run, as logged in sync_runs. Days are YYYY-MM-DD.
// FailedTypes holds provider type names only, never values.
type SyncRun struct {
	UserID      string
	Provider    string
	Kind        string // import, daily, hourly (Oura); window (Google Calendar)
	FromDay     string
	ToDay       string
	Outcome     string // ok, partial, failed, discarded
	FailedTypes []string
	StartedAt   time.Time
	FinishedAt  time.Time
}

func (r *SyncRun) normalize() error {
	if err := required("user_id", r.UserID); err != nil {
		return err
	}
	if err := oneOf("provider", r.Provider, "oura", "whoop", "gcal", "msgraph"); err != nil {
		return err
	}
	if err := oneOf("kind", r.Kind, "import", "daily", "hourly", "window"); err != nil {
		return err
	}
	if err := oneOf("outcome", r.Outcome, "ok", "partial", "failed", "discarded"); err != nil {
		return err
	}
	if err := validDay("from_day", r.FromDay); err != nil {
		return err
	}
	if err := validDay("to_day", r.ToDay); err != nil {
		return err
	}
	if r.FromDay > r.ToDay { // YYYY-MM-DD sorts as text
		return invalid("from_day", "must not be after to_day")
	}
	if r.StartedAt.IsZero() {
		return invalid("started_at", "is required")
	}
	if r.FinishedAt.IsZero() {
		return invalid("finished_at", "is required")
	}
	r.StartedAt, r.FinishedAt = r.StartedAt.UTC(), r.FinishedAt.UTC()
	if r.FailedTypes == nil {
		r.FailedTypes = []string{}
	}
	return nil
}

// SyncPerson is what the scheduler needs to pick one person's next run: their
// zone, their connection's imported_at, and a summary of their sync_runs rows.
// "Kept" runs are those with outcome ok or partial. Sweeps are import and
// daily runs; a page run (hourly) never moves the sweep's fields
// (plans/oura-fewer-calls.md, Design 2).
type SyncPerson struct {
	UserID      string     `db:"user_id"`
	TZ          string     `db:"tz"`           // users.timezone
	ImportedAt  *time.Time `db:"imported_at"`  // connections.imported_at
	LastStarted *time.Time `db:"last_started"` // newest run, any outcome
	LastOutcome string     `db:"last_outcome"` // "" when there is no run
	LastSweep   *time.Time `db:"last_sweep"`   // newest kept import or daily run
	Anchor      *string    `db:"anchor"`       // to_day of the newest kept sweep
	FailStreak  int        `db:"fail_streak"`  // newest sweeps in a row that are failed
	// SweepStarted and SweepOutcome are the newest sweep, any outcome;
	// nil and "" when there is none.
	SweepStarted *time.Time `db:"sweep_started"`
	SweepOutcome string     `db:"sweep_outcome"`
	// SleepDay is the newest day of an Oura long_sleep: last night is in when
	// it is today. LastKept is the newest kept run, any kind. LastFetch is the
	// newest run that is not a probe, any outcome (plans/oura-fetch-times.md).
	SleepDay  *string    `db:"sleep_day"`
	LastKept  *time.Time `db:"last_kept"`
	LastFetch *time.Time `db:"last_fetch"`
}

// SyncRuns writes and reads sync_runs. Rows are written once, never updated.
type SyncRuns struct{ db dbtx }

// syncLockClass keys the per-person sync lock. It differs from rawLockClass,
// and the two-key form never clashes with the migration runner's one-key lock.
const syncLockClass = 7_402_217

// TryLockPerson is LockPerson without the wait: false, at once, when another
// transaction holds the lock. Call it first in a Store from InTx.
func (s *SyncRuns) TryLockPerson(ctx context.Context, userID string) (bool, error) {
	var ok bool
	err := s.db.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(@class::int, hashtext(@user_id::text))`,
		pgx.NamedArgs{"class": syncLockClass, "user_id": userID}).Scan(&ok)
	return ok, err
}

// LockPerson waits for, then takes, the user's sync lock: a second sync for
// the same person waits until the first one's transaction ends. Call it first
// in a Store from InTx; the lock is held until that transaction commits or
// rolls back. On the pool it would be let go at once.
func (s *SyncRuns) LockPerson(ctx context.Context, userID string) error {
	_, err := s.db.Exec(ctx, `SELECT pg_advisory_xact_lock(@class::int, hashtext(@user_id::text))`,
		pgx.NamedArgs{"class": syncLockClass, "user_id": userID})
	return err
}

// Add inserts one run.
func (s *SyncRuns) Add(ctx context.Context, r SyncRun) error {
	if err := r.normalize(); err != nil {
		return err
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO sync_runs (user_id, provider, kind, from_day, to_day, outcome, failed_types, started_at, finished_at)
		VALUES (@user_id, @provider, @kind, @from_day::date, @to_day::date, @outcome, @failed_types::text[], @started_at, @finished_at)`,
		pgx.NamedArgs{
			"user_id": r.UserID, "provider": r.Provider, "kind": r.Kind,
			"from_day": r.FromDay, "to_day": r.ToDay, "outcome": r.Outcome, "failed_types": r.FailedTypes,
			"started_at": r.StartedAt, "finished_at": r.FinishedAt,
		})
	return err
}

// inactiveAfter is how long a person may leave every token unused before the
// schedulers stop fetching for them (plans/worker-scale.md, Design 1). The
// worker uses the same span (runner.INACTIVE_AFTER). A constant spliced into SQL.
const inactiveAfter = "14 days"

// syncPersonSQL lists connections to @provider that are active and hold an
// access token, of people who used a token (revoked or not) in the last
// inactiveAfter, each with its SyncPerson summary. Runs are ordered by
// (started_at, id) so two runs with the same start still have one newest.
// FailStreak counts the newest sweeps before the first one that is not
// failed. last_started, last_outcome, last_kept and last_fetch read every
// kind, but last_fetch skips probes: hourly runs over 2 dates (page and
// evening runs span 3; plans/oura-fetch-times.md, A3). The sweep fields read
// sweeps (import, daily) only. sleep_day reads the main sleeps (long_sleep),
// as the worker's nights do.
const syncPersonSQL = `
	SELECT c.user_id, u.timezone AS tz, c.imported_at,
		last.started_at AS last_started, coalesce(last.outcome, '') AS last_outcome,
		(SELECT max(s.day)::text FROM sleep_sessions s
		 WHERE s.user_id = c.user_id AND s.source = c.provider AND s.sleep_type = 'long_sleep') AS sleep_day,
		(SELECT max(r.started_at) FROM sync_runs r
		 WHERE r.user_id = c.user_id AND r.provider = c.provider AND r.outcome IN ('ok', 'partial')) AS last_kept,
		(SELECT max(r.started_at) FROM sync_runs r
		 WHERE r.user_id = c.user_id AND r.provider = c.provider
		   AND NOT (r.kind = 'hourly' AND r.to_day - r.from_day = 1)) AS last_fetch,
		(SELECT max(r.started_at) FROM sync_runs r
		 WHERE r.user_id = c.user_id AND r.provider = c.provider
		   AND r.kind IN ('import', 'daily') AND r.outcome IN ('ok', 'partial')) AS last_sweep,
		(SELECT r.to_day::text FROM sync_runs r
		 WHERE r.user_id = c.user_id AND r.provider = c.provider
		   AND r.kind IN ('import', 'daily') AND r.outcome IN ('ok', 'partial')
		 ORDER BY r.started_at DESC, r.id DESC LIMIT 1) AS anchor,
		(SELECT count(*) FROM (
			SELECT count(*) FILTER (WHERE r.outcome <> 'failed')
				OVER (ORDER BY r.started_at DESC, r.id DESC) AS not_failed_so_far
			FROM sync_runs r WHERE r.user_id = c.user_id AND r.provider = c.provider
			  AND r.kind IN ('import', 'daily')) w
		 WHERE w.not_failed_so_far = 0) AS fail_streak,
		sweep.started_at AS sweep_started, coalesce(sweep.outcome, '') AS sweep_outcome
	FROM connections c
	JOIN users u ON u.id = c.user_id
	LEFT JOIN LATERAL (
		SELECT r.started_at, r.outcome FROM sync_runs r
		WHERE r.user_id = c.user_id AND r.provider = c.provider
		ORDER BY r.started_at DESC, r.id DESC LIMIT 1) last ON true
	LEFT JOIN LATERAL (
		SELECT r.started_at, r.outcome FROM sync_runs r
		WHERE r.user_id = c.user_id AND r.provider = c.provider AND r.kind IN ('import', 'daily')
		ORDER BY r.started_at DESC, r.id DESC LIMIT 1) sweep ON true
	WHERE c.provider = @provider AND c.status = 'active' AND c.access_token_enc IS NOT NULL
	  AND EXISTS (SELECT 1 FROM api_tokens k
	              WHERE k.user_id = c.user_id AND k.last_used_at > now() - interval '` + inactiveAfter + `')`

// Due lists every active person whose connection to provider is active and holds an
// access token, oldest last run first (never run first). Connections that are
// pending, error or revoked, or have no token, are not listed.
func (s *SyncRuns) Due(ctx context.Context, provider string) ([]SyncPerson, error) {
	return queryMany[SyncPerson](ctx, s.db, syncPersonSQL+`
		ORDER BY last_started ASC NULLS FIRST, c.user_id`,
		pgx.NamedArgs{"provider": provider})
}

// State is Due for one person. ErrNotFound when their connection to provider
// is missing, not active, or has no access token, or the person is inactive.
func (s *SyncRuns) State(ctx context.Context, userID, provider string) (SyncPerson, error) {
	return queryOne[SyncPerson](ctx, s.db, syncPersonSQL+` AND c.user_id = @user_id`,
		pgx.NamedArgs{"provider": provider, "user_id": userID})
}
