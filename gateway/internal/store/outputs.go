package store

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Labels and output layers. In the full system the Python worker writes these;
// the CRUD endpoints exist so the dashboard can read them and so they can be
// seeded by hand before the worker exists.

// ---------------------------------------------------------------------------
// nights: one labelled row per user per night, upserted on (user_id, day).
// ---------------------------------------------------------------------------

type Night struct {
	UpsertMeta
	ID           string          `db:"id" json:"id"`
	UserID       string          `db:"user_id" json:"user_id"`
	Day          string          `db:"day" json:"day"`
	MainSleepID  *string         `db:"main_sleep_id" json:"main_sleep_id"`
	LabelVersion string          `db:"label_version" json:"label_version"`
	Labels       json.RawMessage `db:"labels" json:"labels"`
	Flags        json.RawMessage `db:"flags" json:"flags"`
	ComputedAt   time.Time       `db:"computed_at" json:"computed_at"`
	CreatedAt    time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time       `db:"updated_at" json:"updated_at"`
}

type NightInput struct {
	Day          string          `json:"day"`
	MainSleepID  *string         `json:"main_sleep_id"`
	LabelVersion string          `json:"label_version"`
	Labels       json.RawMessage `json:"labels"`
	Flags        json.RawMessage `json:"flags"`
}

func (in *NightInput) Normalize() error {
	if err := validDay("day", in.Day); err != nil {
		return err
	}
	if err := optionalUUID("main_sleep_id", in.MainSleepID); err != nil {
		return err
	}
	in.LabelVersion = strings.TrimSpace(in.LabelVersion)
	if err := required("label_version", in.LabelVersion); err != nil {
		return err
	}
	if err := jsonObject("labels", &in.Labels); err != nil {
		return err
	}
	return jsonObject("flags", &in.Flags)
}

func (in NightInput) Args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"day": in.Day, "main_sleep_id": in.MainSleepID, "label_version": in.LabelVersion,
		"labels": jsonOrEmpty(in.Labels), "flags": jsonOrEmpty(in.Flags),
	}
}

var nightsSpec = tableSpec{
	table: "nights",
	selectCols: `id, user_id, day::text AS day, main_sleep_id::text AS main_sleep_id, label_version,
		labels, flags, computed_at, created_at, updated_at`,
	writeCols: []column{
		colCast("day", "date"), colCast("main_sleep_id", "uuid"), col("label_version"),
		colCast("labels", "jsonb"), colCast("flags", "jsonb"),
		{name: "computed_at", param: "now()"}, // every write is a recompute
	},
	conflict: "user_id, day",
	timeCol:  "day",
	timeCast: "date",
}

// ---------------------------------------------------------------------------
// recommendations: one row per plan run. Creating always inserts.
// ---------------------------------------------------------------------------

type Recommendation struct {
	UpsertMeta
	ID                string          `db:"id" json:"id"`
	UserID            string          `db:"user_id" json:"user_id"`
	Night             string          `db:"night" json:"night"`
	EngineVersion     string          `db:"engine_version" json:"engine_version"`
	Plan              json.RawMessage `db:"plan" json:"plan"`
	Confidence        *string         `db:"confidence" json:"confidence"`
	Explanation       *string         `db:"explanation" json:"explanation"`
	ExplanationSource *string         `db:"explanation_source" json:"explanation_source"`
	CreatedAt         time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt         time.Time       `db:"updated_at" json:"updated_at"`
}

type RecommendationInput struct {
	Night             string          `json:"night"`
	EngineVersion     string          `json:"engine_version"`
	Plan              json.RawMessage `json:"plan"`
	Confidence        *string         `json:"confidence"`
	Explanation       *string         `json:"explanation"`
	ExplanationSource *string         `json:"explanation_source"`
}

func (in *RecommendationInput) Normalize() error {
	if err := validDay("night", in.Night); err != nil {
		return err
	}
	in.EngineVersion = strings.TrimSpace(in.EngineVersion)
	if err := required("engine_version", in.EngineVersion); err != nil {
		return err
	}
	if err := jsonObject("plan", &in.Plan); err != nil {
		return err
	}
	if in.Plan == nil {
		return invalid("plan", "is required (the structured plan object)")
	}
	if err := optionalOneOf("confidence", in.Confidence, "low", "moderate", "high"); err != nil {
		return err
	}
	in.Explanation = trimPtr(in.Explanation)
	return optionalOneOf("explanation_source", in.ExplanationSource, "llm", "template")
}

func (in RecommendationInput) Args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"night": in.Night, "engine_version": in.EngineVersion, "plan": in.Plan,
		"confidence": in.Confidence, "explanation": in.Explanation,
		"explanation_source": in.ExplanationSource,
	}
}

var recommendationsSpec = tableSpec{
	table: "recommendations",
	selectCols: `id, user_id, night::text AS night, engine_version, plan, confidence, explanation,
		explanation_source, created_at, updated_at`,
	writeCols: []column{
		colCast("night", "date"), col("engine_version"), colCast("plan", "jsonb"),
		col("confidence"), col("explanation"), col("explanation_source"),
	},
	timeCol:  "night",
	timeCast: "date",
}
