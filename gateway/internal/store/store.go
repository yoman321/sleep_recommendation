// Package store is the gateway's Postgres access layer.
//
// Each user-owned table is described by a tableSpec, and Resource turns that spec
// into create (upsert), list, get, update and delete queries. Models (the rows the
// API returns) and inputs (what clients send) live next to their spec in this package.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a row does not exist (or belongs to another user).
var ErrNotFound = errors.New("not found")

// dbtx is what the tables run their SQL on: the pool, or one transaction.
// Both *pgxpool.Pool and pgx.Tx have these methods. Begin on a transaction
// opens a savepoint, so pgx.BeginFunc works the same on either.
type dbtx interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var (
	_ dbtx = (*pgxpool.Pool)(nil)
	_ dbtx = pgx.Tx(nil)
)

// Store holds one Resource per user-owned table, plus users.
type Store struct {
	// Pool is always the pool, even in a Store from InTx. Its tables use db.
	Pool *pgxpool.Pool
	db   dbtx

	Users           *Users
	Connections     *Resource[ConnectionInput, Connection]
	SleepSessions   *Resource[SleepSessionInput, SleepSession]
	Workouts        *Resource[WorkoutInput, Workout]
	BusyBlocks      *Resource[BusyBlockInput, BusyBlock]
	DailyScores     *Resource[DailyScoreInput, DailyScore]
	ManualLogs      *Resource[ManualLogInput, ManualLog]
	Nights          *Resource[NightInput, Night]
	Recommendations *Resource[RecommendationInput, Recommendation]

	RawPayloads *RawPayloads
	OAuthStates *OAuthStates
	APITokens   *APITokens
	Logins      *Logins
	AuthEmails  *AuthEmails
	TimeSeries  *TimeSeries
	Tokens      *Tokens
	SyncState   *SyncState
	SyncRuns    *SyncRuns
	Reads       *Reads
	Invites     *Invites
}

func New(pool *pgxpool.Pool) *Store {
	return newStore(pool, pool)
}

func newStore(pool *pgxpool.Pool, db dbtx) *Store {
	return &Store{
		Pool:            pool,
		db:              db,
		Users:           &Users{db: db},
		Connections:     newResource[ConnectionInput, Connection](db, connectionsSpec),
		SleepSessions:   newResource[SleepSessionInput, SleepSession](db, sleepSessionsSpec),
		Workouts:        newResource[WorkoutInput, Workout](db, workoutsSpec),
		BusyBlocks:      newResource[BusyBlockInput, BusyBlock](db, busyBlocksSpec),
		DailyScores:     newResource[DailyScoreInput, DailyScore](db, dailyScoresSpec),
		ManualLogs:      newResource[ManualLogInput, ManualLog](db, manualLogsSpec),
		Nights:          newResource[NightInput, Night](db, nightsSpec),
		Recommendations: newResource[RecommendationInput, Recommendation](db, recommendationsSpec),

		RawPayloads: &RawPayloads{db: db},
		OAuthStates: &OAuthStates{db: db},
		APITokens:   &APITokens{db: db},
		Logins:      &Logins{db: db},
		AuthEmails:  &AuthEmails{db: db},
		TimeSeries:  &TimeSeries{db: db},
		Tokens:      &Tokens{db: db},
		SyncState:   &SyncState{db: db},
		SyncRuns:    &SyncRuns{db: db},
		Reads:       &Reads{db: db},
		Invites:     &Invites{db: db},
	}
}

// InTx runs fn with a Store whose tables all write inside one transaction.
// fn returning an error, or a panic, rolls it all back; otherwise it commits.
// Called on a Store that is already in a transaction, it opens a savepoint.
func (s *Store) InTx(ctx context.Context, fn func(tx *Store) error) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		return fn(newStore(s.Pool, tx))
	})
}

// ListFilter narrows a list to a half-open time range [From, To) on the table's
// time column (start_at, day, ...). Nil bounds are open.
type ListFilter struct {
	From  *time.Time
	To    *time.Time
	Limit int
}

const (
	DefaultLimit = 100
	MaxLimit     = 1000
)

// Input is what a client sends to create or replace a row. Args returns the
// named query arguments for the table's writable columns.
type Input interface {
	Args() pgx.NamedArgs
}

// Row is a model the store returns. Upserts report whether the row was new.
type Row interface {
	WasInserted() bool
}

// UpsertMeta is embedded in every model so an upsert can say whether it inserted
// or updated. It is not part of the JSON the API returns.
type UpsertMeta struct {
	Inserted bool `db:"inserted" json:"-"`
}

func (m UpsertMeta) WasInserted() bool { return m.Inserted }

// column is one writable column and the SQL expression that binds its argument,
// for example {"day", "@day::date"}.
type column struct {
	name  string
	param string
}

func col(name string) column           { return column{name, "@" + name} }
func colCast(name, cast string) column { return column{name, "@" + name + "::" + cast} }

// tableSpec describes a table owned by a user.
type tableSpec struct {
	table      string
	selectCols string   // columns returned to the API, in model order
	writeCols  []column // columns a client may set (user_id is added automatically)
	// conflict lists the natural key used for upserts, e.g. "user_id, source, source_id".
	// Empty means create always inserts a new row.
	conflict string
	// timeCol and timeCast drive the list filter and ordering, e.g. "start_at", "timestamptz".
	timeCol  string
	timeCast string
}

// Resource implements CRUD for one user-owned table.
type Resource[In Input, Out Row] struct {
	db        dbtx
	spec      tableSpec
	createSQL string
	listSQL   string
	getSQL    string
	updateSQL string
	deleteSQL string
	// deleteBySourceSQL is set only for tables keyed by (user_id, source, source_id).
	deleteBySourceSQL string
}

func newResource[In Input, Out Row](db dbtx, s tableSpec) *Resource[In, Out] {
	names := make([]string, len(s.writeCols))
	params := make([]string, len(s.writeCols))
	sets := make([]string, len(s.writeCols))
	excluded := make([]string, len(s.writeCols))
	for i, c := range s.writeCols {
		names[i] = c.name
		params[i] = c.param
		sets[i] = fmt.Sprintf("%s = %s", c.name, c.param)
		excluded[i] = fmt.Sprintf("%s = EXCLUDED.%s", c.name, c.name)
	}

	create := fmt.Sprintf("INSERT INTO %s (user_id, %s) VALUES (@user_id, %s)",
		s.table, strings.Join(names, ", "), strings.Join(params, ", "))
	if s.conflict != "" {
		create += fmt.Sprintf(" ON CONFLICT (%s) DO UPDATE SET %s", s.conflict, strings.Join(excluded, ", "))
	}
	// xmax is 0 for a freshly inserted row and non-zero for one updated by ON CONFLICT.
	create += fmt.Sprintf(" RETURNING %s, (xmax = 0) AS inserted", s.selectCols)

	deleteBySource := ""
	if s.conflict == "user_id, source, source_id" {
		deleteBySource = fmt.Sprintf("DELETE FROM %s WHERE user_id = @user_id AND source = @source AND source_id = @source_id", s.table)
	}

	return &Resource[In, Out]{
		db:        db,
		spec:      s,
		createSQL: create,
		listSQL: fmt.Sprintf(`SELECT %[1]s FROM %[2]s
			WHERE user_id = @user_id
			  AND (@from::%[4]s IS NULL OR %[3]s >= @from::%[4]s)
			  AND (@to::%[4]s IS NULL OR %[3]s < @to::%[4]s)
			ORDER BY %[3]s DESC, created_at DESC
			LIMIT @limit`, s.selectCols, s.table, s.timeCol, s.timeCast),
		getSQL: fmt.Sprintf("SELECT %s FROM %s WHERE user_id = @user_id AND id = @id",
			s.selectCols, s.table),
		updateSQL: fmt.Sprintf("UPDATE %s SET %s WHERE user_id = @user_id AND id = @id RETURNING %s",
			s.table, strings.Join(sets, ", "), s.selectCols),
		deleteSQL: fmt.Sprintf("DELETE FROM %s WHERE user_id = @user_id AND id = @id", s.table),

		deleteBySourceSQL: deleteBySource,
	}
}

// Create inserts a row, or updates the existing one with the same natural key.
// The bool is true when a new row was inserted.
func (r *Resource[In, Out]) Create(ctx context.Context, userID string, in In) (Out, bool, error) {
	args := in.Args()
	args["user_id"] = userID
	out, err := queryOne[Out](ctx, r.db, r.createSQL, args)
	if err != nil {
		return out, false, err
	}
	return out, out.WasInserted(), nil
}

func (r *Resource[In, Out]) List(ctx context.Context, userID string, f ListFilter) ([]Out, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	return queryMany[Out](ctx, r.db, r.listSQL, pgx.NamedArgs{
		"user_id": userID, "from": f.From, "to": f.To, "limit": limit,
	})
}

func (r *Resource[In, Out]) Get(ctx context.Context, userID, id string) (Out, error) {
	return queryOne[Out](ctx, r.db, r.getSQL, pgx.NamedArgs{"user_id": userID, "id": id})
}

// Update replaces every writable column of the row with the given input.
func (r *Resource[In, Out]) Update(ctx context.Context, userID, id string, in In) (Out, error) {
	args := in.Args()
	args["user_id"] = userID
	args["id"] = id
	return queryOne[Out](ctx, r.db, r.updateSQL, args)
}

func (r *Resource[In, Out]) Delete(ctx context.Context, userID, id string) error {
	return execOne(ctx, r.db, r.deleteSQL, pgx.NamedArgs{"user_id": userID, "id": id})
}

// DeleteBySource deletes the row with this natural key, for a provider that
// reports a document as deleted. The bool is true when a row was deleted.
// Only for tables keyed by (user_id, source, source_id).
func (r *Resource[In, Out]) DeleteBySource(ctx context.Context, userID, source, sourceID string) (bool, error) {
	if r.deleteBySourceSQL == "" {
		return false, fmt.Errorf("%s is not keyed by source and source_id", r.spec.table)
	}
	tag, err := r.db.Exec(ctx, r.deleteBySourceSQL, pgx.NamedArgs{"user_id": userID, "source": source, "source_id": sourceID})
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// --- query helpers ---------------------------------------------------------

func queryOne[T any](ctx context.Context, db dbtx, sql string, args pgx.NamedArgs) (T, error) {
	rows, err := db.Query(ctx, sql, args)
	if err != nil {
		var zero T
		return zero, err
	}
	out, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[T])
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrNotFound
	}
	return out, err
}

func queryMany[T any](ctx context.Context, db dbtx, sql string, args pgx.NamedArgs) ([]T, error) {
	rows, err := db.Query(ctx, sql, args)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[T])
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []T{} // encode as [] rather than null
	}
	return out, nil
}

func execOne(ctx context.Context, db dbtx, sql string, args pgx.NamedArgs) error {
	tag, err := db.Exec(ctx, sql, args)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
