package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type User struct {
	UpsertMeta
	ID                      string          `db:"id" json:"id"`
	DisplayName             string          `db:"display_name" json:"display_name"`
	Timezone                string          `db:"timezone" json:"timezone"`
	PrepMinutes             int32           `db:"prep_minutes" json:"prep_minutes"`
	DefaultSleepNeedMinutes int32           `db:"default_sleep_need_minutes" json:"default_sleep_need_minutes"`
	Settings                json.RawMessage `db:"settings" json:"settings"`
	// IsDemo marks a demo user (plans/demo-account.md, Design 3). Only
	// CreateDemo writes true; it is in no input.
	IsDemo    bool      `db:"is_demo" json:"is_demo"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// UserInput creates or replaces a user. Omitted optional fields take their defaults.
type UserInput struct {
	DisplayName             string          `json:"display_name"`
	Timezone                string          `json:"timezone"`
	PrepMinutes             *int32          `json:"prep_minutes"`
	DefaultSleepNeedMinutes *int32          `json:"default_sleep_need_minutes"`
	Settings                json.RawMessage `json:"settings"`
}

func (in *UserInput) Normalize() error {
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if in.Timezone == "" {
		in.Timezone = "UTC"
	}
	if err := validTZ("timezone", in.Timezone); err != nil {
		return err
	}
	if in.PrepMinutes == nil {
		in.PrepMinutes = ptr[int32](60)
	} else if *in.PrepMinutes < 0 || *in.PrepMinutes > 600 {
		return invalid("prep_minutes", "must be between 0 and 600")
	}
	if in.DefaultSleepNeedMinutes == nil {
		in.DefaultSleepNeedMinutes = ptr[int32](480)
	} else if *in.DefaultSleepNeedMinutes < 180 || *in.DefaultSleepNeedMinutes > 900 {
		return invalid("default_sleep_need_minutes", "must be between 180 and 900")
	}
	if err := jsonObject("settings", &in.Settings); err != nil {
		return err
	}
	// The worker reads anything but absent or true as off (plans/recap-advice.md), so a bad
	// value would turn AI advice off without the person knowing: refuse it here.
	return jsonBoolKey("settings", in.Settings, "ai_advice")
}

func (in UserInput) args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"display_name":               in.DisplayName,
		"timezone":                   in.Timezone,
		"prep_minutes":               in.PrepMinutes,
		"default_sleep_need_minutes": in.DefaultSleepNeedMinutes,
		"settings":                   jsonOrEmpty(in.Settings),
	}
}

const userCols = `id, display_name, timezone, prep_minutes, default_sleep_need_minutes, settings, is_demo, created_at, updated_at`

// Users is the one table not scoped under a user, so it has its own small store.
type Users struct{ db dbtx }

func (u *Users) Create(ctx context.Context, in UserInput) (User, error) {
	return queryOne[User](ctx, u.db, `
		INSERT INTO users (display_name, timezone, prep_minutes, default_sleep_need_minutes, settings)
		VALUES (@display_name, @timezone, @prep_minutes, @default_sleep_need_minutes, @settings::jsonb)
		RETURNING `+userCols, in.args())
}

func (u *Users) List(ctx context.Context, limit int) ([]User, error) {
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	return queryMany[User](ctx, u.db,
		`SELECT `+userCols+` FROM users ORDER BY created_at LIMIT @limit`, pgx.NamedArgs{"limit": limit})
}

func (u *Users) Get(ctx context.Context, id string) (User, error) {
	return queryOne[User](ctx, u.db, `SELECT `+userCols+` FROM users WHERE id = @id`, pgx.NamedArgs{"id": id})
}

func (u *Users) Update(ctx context.Context, id string, in UserInput) (User, error) {
	args := in.args()
	args["id"] = id
	return queryOne[User](ctx, u.db, `
		UPDATE users SET display_name = @display_name, timezone = @timezone, prep_minutes = @prep_minutes,
			default_sleep_need_minutes = @default_sleep_need_minutes, settings = @settings::jsonb
		WHERE id = @id
		RETURNING `+userCols, args)
}

// Delete removes the user and, through ON DELETE CASCADE, every row that belongs to them.
func (u *Users) Delete(ctx context.Context, id string) error {
	return execOne(ctx, u.db, `DELETE FROM users WHERE id = @id`, pgx.NamedArgs{"id": id})
}

// CreateDemo makes a demo user (plans/demo-account.md, Design 3): the only
// writer of is_demo true. in must be normalized first.
func (u *Users) CreateDemo(ctx context.Context, in UserInput) (User, error) {
	return queryOne[User](ctx, u.db, `
		INSERT INTO users (display_name, timezone, prep_minutes, default_sleep_need_minutes, settings, is_demo)
		VALUES (@display_name, @timezone, @prep_minutes, @default_sleep_need_minutes, @settings::jsonb, true)
		RETURNING `+userCols, in.args())
}

// DemoLife is how long a demo user lives before clean-up deletes it. The
// API's expires_at uses it too, so both read one number.
const DemoLife = 24 * time.Hour

// demoLifeArgs passes DemoLife to SQL as seconds, for make_interval.
func demoLifeArgs() pgx.NamedArgs { return pgx.NamedArgs{"secs": DemoLife.Seconds()} }

// DeleteExpiredDemo deletes every demo user made over DemoLife ago, and
// through ON DELETE CASCADE every row they own. It never deletes a user
// that is not a demo user. Returns how many went.
func (u *Users) DeleteExpiredDemo(ctx context.Context) (int64, error) {
	tag, err := u.db.Exec(ctx, `DELETE FROM users WHERE is_demo AND created_at < now() - make_interval(secs => @secs::float8)`, demoLifeArgs())
	return tag.RowsAffected(), err
}

// LiveDemo counts the demo users made in the last DemoLife.
func (u *Users) LiveDemo(ctx context.Context) (int, error) {
	var n int
	err := u.db.QueryRow(ctx, `SELECT count(*) FROM users WHERE is_demo AND created_at >= now() - make_interval(secs => @secs::float8)`, demoLifeArgs()).Scan(&n)
	return n, err
}

// demoLockClass keys the lock that makes demo starts one at a time, so two
// starts cannot both pass the cap. The two-key form, with a class no other
// lock uses (sync_runs.go, raw.go), never clashes with the one-key locks.
const demoLockClass = 7_402_301

// LockDemo waits for, then takes, the demo start lock. Call it first in a
// Store from InTx; it is held until that transaction ends.
func (u *Users) LockDemo(ctx context.Context) error {
	_, err := u.db.Exec(ctx, `SELECT pg_advisory_xact_lock(@class::int, 0)`, pgx.NamedArgs{"class": demoLockClass})
	return err
}

func ptr[T any](v T) *T { return &v }
