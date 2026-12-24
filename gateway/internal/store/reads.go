package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Reads holds the hand-written read queries behind the night detail, time
// series and provider document routes (plans/oura-nights.md, R1 to R3). They
// are not CRUD: they join or filter in ways a tableSpec does not.
type Reads struct{ db dbtx }

// MaxSeriesRange bounds one time-series read, so a response stays small.
const MaxSeriesRange = 7 * 24 * time.Hour

// --- R1: night detail ---------------------------------------------------------

// NightDetail is a night with the rows it was built from. Rows come only by the
// ids the night stores; Go chooses and sorts nothing (the worker did).
type NightDetail struct {
	Night     Night          `json:"night"`
	MainSleep *SleepSession  `json:"main_sleep"`
	Naps      []SleepSession `json:"naps"`
	Fragments []SleepSession `json:"fragments"`
	Scores    NightScores    `json:"scores"`
}

type NightScores struct {
	OuraSleepScore             *DailyScore `json:"oura_sleep_score"`
	OuraReadinessScore         *DailyScore `json:"oura_readiness_score"`
	OuraActivityScoreDayBefore *DailyScore `json:"oura_activity_score_day_before"`
}

// nightRefs is labels.refs as the worker writes it (docs/label-spec.md). A
// hand-written night may hold anything there, so every entry is checked.
type nightRefs struct {
	NapSleepIDs                  []any `json:"nap_sleep_ids"`
	FragmentSleepIDs             []any `json:"fragment_sleep_ids"`
	OuraSleepScoreID             any   `json:"oura_sleep_score_id"`
	OuraReadinessScoreID         any   `json:"oura_readiness_score_id"`
	OuraActivityScoreDayBeforeID any   `json:"oura_activity_score_day_before_id"`
}

// refID returns v as a UUID string, or "" when it is not one.
func refID(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return ""
	}
	return id.String()
}

func refIDs(vs []any) []string {
	out := []string{}
	for _, v := range vs {
		if id := refID(v); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// NightDetail returns the user's night for day. ErrNotFound when there is none.
// An id whose row is gone, belongs to someone else, or is not a UUID is left out
// of a list, or null.
func (r *Reads) NightDetail(ctx context.Context, userID, day string) (NightDetail, error) {
	var out NightDetail
	if err := validDay("day", day); err != nil {
		return out, err
	}
	night, err := queryOne[Night](ctx, r.db,
		fmt.Sprintf("SELECT %s FROM nights WHERE user_id = @user_id AND day = @day::date", nightsSpec.selectCols),
		pgx.NamedArgs{"user_id": userID, "day": day})
	if err != nil {
		return out, err
	}
	out.Night = night

	var labels struct {
		Refs nightRefs `json:"refs"`
	}
	_ = json.Unmarshal(night.Labels, &labels) // labels is a JSON object; a refs of the wrong shape reads as empty
	refs := labels.Refs

	mainID := ""
	if night.MainSleepID != nil {
		mainID = *night.MainSleepID
	}
	naps, frags := refIDs(refs.NapSleepIDs), refIDs(refs.FragmentSleepIDs)
	sessions, err := byID[SleepSession](ctx, r.db, sleepSessionsSpec, userID,
		append(append([]string{mainID}, naps...), frags...), func(s SleepSession) string { return s.ID })
	if err != nil {
		return out, err
	}
	if s, ok := sessions[mainID]; ok {
		out.MainSleep = &s
	}
	out.Naps, out.Fragments = pick(sessions, naps), pick(sessions, frags)

	sleepID, readyID, actID := refID(refs.OuraSleepScoreID), refID(refs.OuraReadinessScoreID), refID(refs.OuraActivityScoreDayBeforeID)
	scores, err := byID[DailyScore](ctx, r.db, dailyScoresSpec, userID,
		[]string{sleepID, readyID, actID}, func(s DailyScore) string { return s.ID })
	if err != nil {
		return out, err
	}
	out.Scores = NightScores{pickOne(scores, sleepID), pickOne(scores, readyID), pickOne(scores, actID)}
	return out, nil
}

// byID reads the user's rows of one table whose ids are in ids ("" entries skipped).
func byID[T any](ctx context.Context, db dbtx, spec tableSpec, userID string, ids []string, key func(T) string) (map[string]T, error) {
	want := []string{}
	for _, id := range ids {
		if id != "" {
			want = append(want, id)
		}
	}
	out := map[string]T{}
	if len(want) == 0 {
		return out, nil
	}
	rows, err := queryMany[T](ctx, db,
		fmt.Sprintf("SELECT %s FROM %s WHERE user_id = @user_id AND id = ANY(@ids::uuid[])", spec.selectCols, spec.table),
		pgx.NamedArgs{"user_id": userID, "ids": want})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[key(row)] = row
	}
	return out, nil
}

// pick keeps the order of ids, leaving out those with no row.
func pick[T any](rows map[string]T, ids []string) []T {
	out := []T{}
	for _, id := range ids {
		if row, ok := rows[id]; ok {
			out = append(out, row)
		}
	}
	return out
}

func pickOne[T any](rows map[string]T, id string) *T {
	if row, ok := rows[id]; ok {
		return &row
	}
	return nil
}

// --- R2: time series ----------------------------------------------------------

// SeriesQuery is one time-series read: a metric over [From, To), at most 7 days.
type SeriesQuery struct {
	Metric  string
	Source  string // "" for every source
	Context string // heart_rate only; "" for every context
	From    *time.Time
	To      *time.Time
}

func (q *SeriesQuery) Normalize() error {
	if err := oneOf("metric", q.Metric, "heart_rate", "ring_battery"); err != nil {
		return err
	}
	if q.Source != "" {
		if err := oneOf("source", q.Source, "oura", "whoop"); err != nil {
			return err
		}
	}
	if q.Context != "" && q.Metric != "heart_rate" {
		return invalid("context", "applies to heart_rate only")
	}
	if q.From == nil {
		return invalid("from", "is required (YYYY-MM-DD or RFC 3339)")
	}
	if q.To == nil {
		return invalid("to", "is required (YYYY-MM-DD or RFC 3339)")
	}
	q.From, q.To = utcPtr(q.From), utcPtr(q.To)
	if !q.To.After(*q.From) {
		return invalid("to", "must be after from")
	}
	if q.To.Sub(*q.From) > MaxSeriesRange {
		return invalid("to", "must be at most 7 days after from")
	}
	return nil
}

// SeriesPoint is one sample, as the API returns it.
type SeriesPoint struct {
	Source string          `db:"source" json:"source"`
	Metric string          `db:"metric" json:"metric"`
	TS     time.Time       `db:"ts" json:"ts"`
	Value  float64         `db:"value" json:"value"`
	Attrs  json.RawMessage `db:"attrs" json:"attrs"`
}

// Series returns the user's samples for q, oldest first. q must be normalized.
func (r *Reads) Series(ctx context.Context, userID string, q SeriesQuery) ([]SeriesPoint, error) {
	return queryMany[SeriesPoint](ctx, r.db, `
		SELECT source, metric, ts, value, attrs FROM time_series
		WHERE user_id = @user_id AND metric = @metric AND ts >= @from AND ts < @to
		  AND (@source::text = '' OR source = @source::text)
		  AND (@context::text = '' OR attrs->>'context' = @context::text)
		ORDER BY ts, source`,
		pgx.NamedArgs{"user_id": userID, "metric": q.Metric, "from": *q.From, "to": *q.To,
			"source": q.Source, "context": q.Context})
}

// --- R3: provider documents ---------------------------------------------------

// DocumentQuery is one provider document read. Types lists the types that may be
// asked for (the provider's document types, set by the caller).
type DocumentQuery struct {
	Type   string
	Types  []string
	Filter ListFilter
}

func (q *DocumentQuery) Normalize() error {
	return oneOf("type", q.Type, q.Types...)
}

// Document is the newest version of one provider document.
type Document struct {
	ResourceType string          `db:"resource_type" json:"resource_type"`
	ExternalID   string          `db:"external_id" json:"external_id"`
	Day          *string         `db:"day" json:"day"`
	Body         json.RawMessage `db:"body" json:"body"`
	FetchedAt    time.Time       `db:"fetched_at" json:"fetched_at"`
}

// OuraDocuments returns the user's newest Oura documents of q.Type, newest day
// first. With From or To set, documents with no day are left out.
func (r *Reads) OuraDocuments(ctx context.Context, userID string, q DocumentQuery) ([]Document, error) {
	limit := q.Filter.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	return queryMany[Document](ctx, r.db, `
		SELECT resource_type, external_id, day::text AS day, body, fetched_at FROM provider_documents
		WHERE user_id = @user_id AND provider = 'oura' AND resource_type = @type
		  AND (@from::timestamptz IS NULL OR day >= (@from::timestamptz)::date)
		  AND (@to::timestamptz IS NULL OR day < (@to::timestamptz)::date)
		ORDER BY day DESC NULLS LAST, external_id
		LIMIT @limit`,
		pgx.NamedArgs{"user_id": userID, "type": q.Type, "from": q.Filter.From, "to": q.Filter.To, "limit": limit})
}

// --- Demo start ---------------------------------------------------------------

// SleepIDBySource is the id of the user's sleep session with that source and
// source_id, for the demo start's nights (plans/demo-account.md, Design 4).
// ErrNotFound when there is none: a night's main sleep is never guessed.
func (r *Reads) SleepIDBySource(ctx context.Context, userID, source, sourceID string) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `SELECT id::text FROM sleep_sessions WHERE user_id = @user_id AND source = @source AND source_id = @source_id`,
		pgx.NamedArgs{"user_id": userID, "source": source, "source_id": sourceID}).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}
