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
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a row does not exist (or belongs to another user).
var ErrNotFound = errors.New("not found")

// Store holds one Resource per user-owned table, plus users.
type Store struct {
	Pool *pgxpool.Pool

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
	TimeSeries  *TimeSeries
	Tokens      *Tokens
	SyncState   *SyncState
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{
		Pool:            pool,
		Users:           &Users{pool: pool},
		Connections:     newResource[ConnectionInput, Connection](pool, connectionsSpec),
		SleepSessions:   newResource[SleepSessionInput, SleepSession](pool, sleepSessionsSpec),
		Workouts:        newResource[WorkoutInput, Workout](pool, workoutsSpec),
		BusyBlocks:      newResource[BusyBlockInput, BusyBlock](pool, busyBlocksSpec),
		DailyScores:     newResource[DailyScoreInput, DailyScore](pool, dailyScoresSpec),
		ManualLogs:      newResource[ManualLogInput, ManualLog](pool, manualLogsSpec),
		Nights:          newResource[NightInput, Night](pool, nightsSpec),
		Recommendations: newResource[RecommendationInput, Recommendation](pool, recommendationsSpec),

		RawPayloads: &RawPayloads{pool: pool},
		OAuthStates: &OAuthStates{pool: pool},
		TimeSeries:  &TimeSeries{pool: pool},
		Tokens:      &Tokens{pool: pool},
		SyncState:   &SyncState{pool: pool},
	}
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
	pool      *pgxpool.Pool
	spec      tableSpec
	createSQL string
	listSQL   string
	getSQL    string
	updateSQL string
	deleteSQL string
	// deleteBySourceSQL is set only for tables keyed by (user_id, source, source_id).
	deleteBySourceSQL string
}

func newResource[In Input, Out Row](pool *pgxpool.Pool, s tableSpec) *Resource[In, Out] {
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
		pool:      pool,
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
	out, err := queryOne[Out](ctx, r.pool, r.createSQL, args)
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
	return queryMany[Out](ctx, r.pool, r.listSQL, pgx.NamedArgs{
		"user_id": userID, "from": f.From, "to": f.To, "limit": limit,
	})
}

func (r *Resource[In, Out]) Get(ctx context.Context, userID, id string) (Out, error) {
	return queryOne[Out](ctx, r.pool, r.getSQL, pgx.NamedArgs{"user_id": userID, "id": id})
}

// Update replaces every writable column of the row with the given input.
func (r *Resource[In, Out]) Update(ctx context.Context, userID, id string, in In) (Out, error) {
	args := in.Args()
	args["user_id"] = userID
	args["id"] = id
	return queryOne[Out](ctx, r.pool, r.updateSQL, args)
}

func (r *Resource[In, Out]) Delete(ctx context.Context, userID, id string) error {
	return execOne(ctx, r.pool, r.deleteSQL, pgx.NamedArgs{"user_id": userID, "id": id})
}

// DeleteBySource deletes the row with this natural key, for a provider that
// reports a document as deleted. The bool is true when a row was deleted.
// Only for tables keyed by (user_id, source, source_id).
func (r *Resource[In, Out]) DeleteBySource(ctx context.Context, userID, source, sourceID string) (bool, error) {
	if r.deleteBySourceSQL == "" {
		return false, fmt.Errorf("%s is not keyed by source and source_id", r.spec.table)
	}
	tag, err := r.pool.Exec(ctx, r.deleteBySourceSQL, pgx.NamedArgs{"user_id": userID, "source": source, "source_id": sourceID})
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// --- query helpers ---------------------------------------------------------

func queryOne[T any](ctx context.Context, pool *pgxpool.Pool, sql string, args pgx.NamedArgs) (T, error) {
	rows, err := pool.Query(ctx, sql, args)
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

func queryMany[T any](ctx context.Context, pool *pgxpool.Pool, sql string, args pgx.NamedArgs) ([]T, error) {
	rows, err := pool.Query(ctx, sql, args)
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

func execOne(ctx context.Context, pool *pgxpool.Pool, sql string, args pgx.NamedArgs) error {
	tag, err := pool.Exec(ctx, sql, args)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
