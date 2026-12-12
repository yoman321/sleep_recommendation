package store

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Core layer: one row per real-world event, each keyed by (user_id, source, source_id).
// Creating a row that already exists updates it, so fetchers can safely run twice.

// ---------------------------------------------------------------------------
// sleep_sessions
// ---------------------------------------------------------------------------

type SleepSession struct {
	UpsertMeta
	ID                string    `db:"id" json:"id"`
	UserID            string    `db:"user_id" json:"user_id"`
	Source            string    `db:"source" json:"source"`
	SourceID          string    `db:"source_id" json:"source_id"`
	Day               string    `db:"day" json:"day"`
	StartAt           time.Time `db:"start_at" json:"start_at"`
	EndAt             time.Time `db:"end_at" json:"end_at"`
	TZ                string    `db:"tz" json:"tz"`
	SleepType         *string   `db:"sleep_type" json:"sleep_type"`
	TotalSleepSeconds *int32    `db:"total_sleep_seconds" json:"total_sleep_seconds"`
	DeepSeconds       *int32    `db:"deep_seconds" json:"deep_seconds"`
	RemSeconds        *int32    `db:"rem_seconds" json:"rem_seconds"`
	LightSeconds      *int32    `db:"light_seconds" json:"light_seconds"`
	AwakeSeconds      *int32    `db:"awake_seconds" json:"awake_seconds"`
	LatencySeconds    *int32    `db:"latency_seconds" json:"latency_seconds"`
	Efficiency        *int32    `db:"efficiency" json:"efficiency"`
	AvgHRVMs          *float64  `db:"avg_hrv_ms" json:"avg_hrv_ms"`
	LowestHeartRate   *int32    `db:"lowest_heart_rate" json:"lowest_heart_rate"`
	AvgHeartRate      *float64  `db:"avg_heart_rate" json:"avg_heart_rate"`
	CreatedAt         time.Time `db:"created_at" json:"created_at"`
	UpdatedAt         time.Time `db:"updated_at" json:"updated_at"`
}

type SleepSessionInput struct {
	Source            string    `json:"source"`
	SourceID          string    `json:"source_id"`
	Day               string    `json:"day"`
	StartAt           time.Time `json:"start_at"`
	EndAt             time.Time `json:"end_at"`
	TZ                string    `json:"tz"`
	SleepType         *string   `json:"sleep_type"`
	TotalSleepSeconds *int32    `json:"total_sleep_seconds"`
	DeepSeconds       *int32    `json:"deep_seconds"`
	RemSeconds        *int32    `json:"rem_seconds"`
	LightSeconds      *int32    `json:"light_seconds"`
	AwakeSeconds      *int32    `json:"awake_seconds"`
	LatencySeconds    *int32    `json:"latency_seconds"`
	Efficiency        *int32    `json:"efficiency"`
	AvgHRVMs          *float64  `json:"avg_hrv_ms"`
	LowestHeartRate   *int32    `json:"lowest_heart_rate"`
	AvgHeartRate      *float64  `json:"avg_heart_rate"`
}

func (in *SleepSessionInput) Normalize() error {
	if err := oneOf("source", in.Source, "oura", "whoop", "manual"); err != nil {
		return err
	}
	if err := required("source_id", in.SourceID); err != nil {
		return err
	}
	if err := validDay("day", in.Day); err != nil {
		return err
	}
	if err := utcRange("start_at", &in.StartAt, "end_at", &in.EndAt); err != nil {
		return err
	}
	if err := validTZ("tz", in.TZ); err != nil {
		return err
	}
	in.SleepType = trimPtr(in.SleepType)
	for name, v := range map[string]*int32{
		"total_sleep_seconds": in.TotalSleepSeconds, "deep_seconds": in.DeepSeconds,
		"rem_seconds": in.RemSeconds, "light_seconds": in.LightSeconds,
		"awake_seconds": in.AwakeSeconds, "latency_seconds": in.LatencySeconds,
	} {
		if err := nonNegative(name, v); err != nil {
			return err
		}
	}
	if in.Efficiency != nil && (*in.Efficiency < 0 || *in.Efficiency > 100) {
		return invalid("efficiency", "must be between 0 and 100")
	}
	return nonNegativeF("avg_hrv_ms", in.AvgHRVMs)
}

func (in SleepSessionInput) Args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"source": in.Source, "source_id": in.SourceID, "day": in.Day,
		"start_at": in.StartAt, "end_at": in.EndAt, "tz": in.TZ, "sleep_type": in.SleepType,
		"total_sleep_seconds": in.TotalSleepSeconds, "deep_seconds": in.DeepSeconds,
		"rem_seconds": in.RemSeconds, "light_seconds": in.LightSeconds,
		"awake_seconds": in.AwakeSeconds, "latency_seconds": in.LatencySeconds,
		"efficiency": in.Efficiency, "avg_hrv_ms": in.AvgHRVMs,
		"lowest_heart_rate": in.LowestHeartRate, "avg_heart_rate": in.AvgHeartRate,
	}
}

var sleepSessionsSpec = tableSpec{
	table: "sleep_sessions",
	selectCols: `id, user_id, source, source_id, day::text AS day, start_at, end_at, tz, sleep_type,
		total_sleep_seconds, deep_seconds, rem_seconds, light_seconds, awake_seconds, latency_seconds,
		efficiency, avg_hrv_ms, lowest_heart_rate, avg_heart_rate, created_at, updated_at`,
	writeCols: []column{
		col("source"), col("source_id"), colCast("day", "date"),
		colCast("start_at", "timestamptz"), colCast("end_at", "timestamptz"), col("tz"), col("sleep_type"),
		col("total_sleep_seconds"), col("deep_seconds"), col("rem_seconds"), col("light_seconds"),
		col("awake_seconds"), col("latency_seconds"), col("efficiency"), col("avg_hrv_ms"),
		col("lowest_heart_rate"), col("avg_heart_rate"),
	},
	conflict: "user_id, source, source_id",
	timeCol:  "start_at",
	timeCast: "timestamptz",
}

// ---------------------------------------------------------------------------
// workouts
// ---------------------------------------------------------------------------

type Workout struct {
	UpsertMeta
	ID           string    `db:"id" json:"id"`
	UserID       string    `db:"user_id" json:"user_id"`
	Source       string    `db:"source" json:"source"`
	SourceID     string    `db:"source_id" json:"source_id"`
	Sport        string    `db:"sport" json:"sport"`
	StartAt      time.Time `db:"start_at" json:"start_at"`
	EndAt        time.Time `db:"end_at" json:"end_at"`
	TZ           string    `db:"tz" json:"tz"`
	Intensity    *string   `db:"intensity" json:"intensity"`
	Strain       *float64  `db:"strain" json:"strain"`
	AvgHeartRate *int32    `db:"avg_heart_rate" json:"avg_heart_rate"`
	MaxHeartRate *int32    `db:"max_heart_rate" json:"max_heart_rate"`
	EnergyKcal   *float64  `db:"energy_kcal" json:"energy_kcal"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time `db:"updated_at" json:"updated_at"`
}

type WorkoutInput struct {
	Source       string    `json:"source"`
	SourceID     string    `json:"source_id"`
	Sport        string    `json:"sport"`
	StartAt      time.Time `json:"start_at"`
	EndAt        time.Time `json:"end_at"`
	TZ           string    `json:"tz"`
	Intensity    *string   `json:"intensity"`
	Strain       *float64  `json:"strain"`
	AvgHeartRate *int32    `json:"avg_heart_rate"`
	MaxHeartRate *int32    `json:"max_heart_rate"`
	EnergyKcal   *float64  `json:"energy_kcal"`
}

func (in *WorkoutInput) Normalize() error {
	if err := oneOf("source", in.Source, "oura", "whoop", "strava", "manual"); err != nil {
		return err
	}
	if err := required("source_id", in.SourceID); err != nil {
		return err
	}
	in.Sport = strings.TrimSpace(in.Sport)
	if err := required("sport", in.Sport); err != nil {
		return err
	}
	if err := utcRange("start_at", &in.StartAt, "end_at", &in.EndAt); err != nil {
		return err
	}
	if err := validTZ("tz", in.TZ); err != nil {
		return err
	}
	in.Intensity = trimPtr(in.Intensity)
	if err := nonNegativeF("strain", in.Strain); err != nil {
		return err
	}
	return nonNegativeF("energy_kcal", in.EnergyKcal)
}

func (in WorkoutInput) Args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"source": in.Source, "source_id": in.SourceID, "sport": in.Sport,
		"start_at": in.StartAt, "end_at": in.EndAt, "tz": in.TZ, "intensity": in.Intensity,
		"strain": in.Strain, "avg_heart_rate": in.AvgHeartRate, "max_heart_rate": in.MaxHeartRate,
		"energy_kcal": in.EnergyKcal,
	}
}

var workoutsSpec = tableSpec{
	table: "workouts",
	selectCols: `id, user_id, source, source_id, sport, start_at, end_at, tz, intensity, strain,
		avg_heart_rate, max_heart_rate, energy_kcal, created_at, updated_at`,
	writeCols: []column{
		col("source"), col("source_id"), col("sport"),
		colCast("start_at", "timestamptz"), colCast("end_at", "timestamptz"), col("tz"), col("intensity"),
		col("strain"), col("avg_heart_rate"), col("max_heart_rate"), col("energy_kcal"),
	},
	conflict: "user_id, source, source_id",
	timeCol:  "start_at",
	timeCast: "timestamptz",
}

// ---------------------------------------------------------------------------
// busy_blocks: start and end only. No titles, attendees or locations, by design.
// ---------------------------------------------------------------------------

type BusyBlock struct {
	UpsertMeta
	ID        string    `db:"id" json:"id"`
	UserID    string    `db:"user_id" json:"user_id"`
	Source    string    `db:"source" json:"source"`
	SourceID  string    `db:"source_id" json:"source_id"`
	StartAt   time.Time `db:"start_at" json:"start_at"`
	EndAt     time.Time `db:"end_at" json:"end_at"`
	TZ        string    `db:"tz" json:"tz"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

type BusyBlockInput struct {
	Source   string    `json:"source"`
	SourceID string    `json:"source_id"`
	StartAt  time.Time `json:"start_at"`
	EndAt    time.Time `json:"end_at"`
	TZ       string    `json:"tz"`
}

func (in *BusyBlockInput) Normalize() error {
	if err := oneOf("source", in.Source, "gcal", "msgraph", "manual"); err != nil {
		return err
	}
	if err := required("source_id", in.SourceID); err != nil {
		return err
	}
	if err := utcRange("start_at", &in.StartAt, "end_at", &in.EndAt); err != nil {
		return err
	}
	return validTZ("tz", in.TZ)
}

func (in BusyBlockInput) Args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"source": in.Source, "source_id": in.SourceID,
		"start_at": in.StartAt, "end_at": in.EndAt, "tz": in.TZ,
	}
}

var busyBlocksSpec = tableSpec{
	table:      "busy_blocks",
	selectCols: `id, user_id, source, source_id, start_at, end_at, tz, created_at, updated_at`,
	writeCols: []column{
		col("source"), col("source_id"),
		colCast("start_at", "timestamptz"), colCast("end_at", "timestamptz"), col("tz"),
	},
	conflict: "user_id, source, source_id",
	timeCol:  "start_at",
	timeCast: "timestamptz",
}

// ---------------------------------------------------------------------------
// daily_scores
// ---------------------------------------------------------------------------

type DailyScore struct {
	UpsertMeta
	ID           string          `db:"id" json:"id"`
	UserID       string          `db:"user_id" json:"user_id"`
	Source       string          `db:"source" json:"source"`
	SourceID     string          `db:"source_id" json:"source_id"`
	Day          string          `db:"day" json:"day"`
	Kind         string          `db:"kind" json:"kind"`
	Score        *float64        `db:"score" json:"score"`
	Contributors json.RawMessage `db:"contributors" json:"contributors"`
	CreatedAt    time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time       `db:"updated_at" json:"updated_at"`
}

type DailyScoreInput struct {
	Source       string          `json:"source"`
	SourceID     string          `json:"source_id"`
	Day          string          `json:"day"`
	Kind         string          `json:"kind"`
	Score        *float64        `json:"score"`
	Contributors json.RawMessage `json:"contributors"`
}

func (in *DailyScoreInput) Normalize() error {
	if err := oneOf("source", in.Source, "oura", "whoop"); err != nil {
		return err
	}
	if err := required("source_id", in.SourceID); err != nil {
		return err
	}
	if err := validDay("day", in.Day); err != nil {
		return err
	}
	if err := oneOf("kind", in.Kind, "sleep", "readiness", "activity", "recovery", "strain"); err != nil {
		return err
	}
	return jsonObject("contributors", &in.Contributors)
}

func (in DailyScoreInput) Args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"source": in.Source, "source_id": in.SourceID, "day": in.Day, "kind": in.Kind,
		"score": in.Score, "contributors": jsonOrEmpty(in.Contributors),
	}
}

var dailyScoresSpec = tableSpec{
	table:      "daily_scores",
	selectCols: `id, user_id, source, source_id, day::text AS day, kind, score, contributors, created_at, updated_at`,
	writeCols: []column{
		col("source"), col("source_id"), colCast("day", "date"), col("kind"), col("score"),
		colCast("contributors", "jsonb"),
	},
	conflict: "user_id, source, source_id",
	timeCol:  "day",
	timeCast: "date",
}

// ---------------------------------------------------------------------------
// manual_logs
// ---------------------------------------------------------------------------

type ManualLog struct {
	UpsertMeta
	ID         string    `db:"id" json:"id"`
	UserID     string    `db:"user_id" json:"user_id"`
	Source     string    `db:"source" json:"source"`
	SourceID   string    `db:"source_id" json:"source_id"`
	Kind       string    `db:"kind" json:"kind"`
	OccurredAt time.Time `db:"occurred_at" json:"occurred_at"`
	TZ         string    `db:"tz" json:"tz"`
	Value      *float64  `db:"value" json:"value"`
	Note       *string   `db:"note" json:"note"`
	CreatedAt  time.Time `db:"created_at" json:"created_at"`
	UpdatedAt  time.Time `db:"updated_at" json:"updated_at"`
}

// ManualLogInput: source_id is optional. Send one (for example a UUID made on the
// client) to make retries safe; leave it out and the server makes a new one.
type ManualLogInput struct {
	Source     string    `json:"source"`
	SourceID   string    `json:"source_id"`
	Kind       string    `json:"kind"`
	OccurredAt time.Time `json:"occurred_at"`
	TZ         string    `json:"tz"`
	Value      *float64  `json:"value"`
	Note       *string   `json:"note"`
}

func (in *ManualLogInput) Normalize() error {
	if in.Source == "" {
		in.Source = "api"
	}
	if err := oneOf("source", in.Source, "dashboard", "notification", "api"); err != nil {
		return err
	}
	in.SourceID = strings.TrimSpace(in.SourceID)
	if in.SourceID == "" {
		in.SourceID = uuid.NewString()
	}
	if err := oneOf("kind", in.Kind, "caffeine", "alcohol", "rested_rating", "screen_cutoff", "note"); err != nil {
		return err
	}
	if in.OccurredAt.IsZero() {
		return invalid("occurred_at", "is required (RFC 3339, e.g. 2026-12-14T15:00:00-05:00)")
	}
	in.OccurredAt = in.OccurredAt.UTC()
	if err := validTZ("tz", in.TZ); err != nil {
		return err
	}
	in.Note = trimPtr(in.Note)
	switch in.Kind {
	case "rested_rating":
		if in.Value == nil || *in.Value < 1 || *in.Value > 5 || *in.Value != math.Trunc(*in.Value) {
			return invalid("value", "a rested_rating needs a whole number from 1 to 5")
		}
	case "alcohol":
		if in.Value == nil || *in.Value < 0 {
			return invalid("value", "an alcohol log needs the number of units (0 or more)")
		}
	case "caffeine":
		if err := nonNegativeF("value", in.Value); err != nil {
			return err
		}
	case "note":
		if in.Note == nil {
			return invalid("note", "is required for a note")
		}
	}
	return nil
}

func (in ManualLogInput) Args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"source": in.Source, "source_id": in.SourceID, "kind": in.Kind,
		"occurred_at": in.OccurredAt, "tz": in.TZ, "value": in.Value, "note": in.Note,
	}
}

var manualLogsSpec = tableSpec{
	table:      "manual_logs",
	selectCols: `id, user_id, source, source_id, kind, occurred_at, tz, value, note, created_at, updated_at`,
	writeCols: []column{
		col("source"), col("source_id"), col("kind"), colCast("occurred_at", "timestamptz"),
		col("tz"), col("value"), col("note"),
	},
	conflict: "user_id, source, source_id",
	timeCol:  "occurred_at",
	timeCast: "timestamptz",
}
