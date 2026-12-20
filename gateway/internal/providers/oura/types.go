package oura

import (
	"context"

	"sleepplanner/gateway/internal/normalize"
	"sleepplanner/gateway/internal/store"
)

// Shape says what the sync does with a type's documents
// (plans/oura-ingest.md, "Data types").
type Shape int

const (
	// ShapeTyped: documents with an id, written to raw_payloads and to a typed table.
	ShapeTyped Shape = iota + 1
	// ShapeRaw: documents with an id, written to raw_payloads only. They are
	// read through the provider_documents view.
	ShapeRaw
	// ShapeSamples: samples with no id, written to time_series only, never to
	// raw_payloads (page edges shift, so raw pages could not be de-duplicated).
	ShapeSamples
)

// QueryStyle says how a type's endpoint takes the sync's range.
type QueryStyle int

const (
	// QueryDates: start_date and end_date, as YYYY-MM-DD.
	QueryDates QueryStyle = iota + 1
	// QueryDatetimes: start_datetime and end_datetime, as RFC 3339, asked
	// in windows of at most 7 days so one failed window loses only itself.
	QueryDatetimes
	// QueryNone: no range; the endpoint gives everything at once.
	QueryNone
)

// DataType is one Oura data type: where to fetch it, how to ask for a range,
// and where its documents go.
type DataType struct {
	Name  string // Oura's name; also resource_type in raw_payloads
	Path  string // list endpoint under /v2/usercollection/
	Query QueryStyle
	Shape Shape
	// Single: the endpoint answers with one bare document, not a
	// {"data": [...]} list (personal_info).
	Single bool
	// EndNextDay: end_date is asked one day after the range's last day. Oura
	// gives a sleep only to a request whose end_date is after the sleep's
	// day, and last night's day is today (plans/oura-fetch-times.md, Design 1).
	EndNextDay bool
	// typed writes one document of a ShapeTyped type to its typed table.
	typed func(ctx context.Context, st *store.Store, userID string, doc []byte) (typedResult, error)
}

// DataTypes is every type the sync knows, in the order it fetches them:
// personal_info, ring_configuration, the date-based types, then the time
// series (plan, "Sync"). The sync loops over this table only, so a type
// can't be fetched in one place and forgotten in another. Paths are the type
// names, as in Oura's spec.
var DataTypes = []DataType{
	{Name: "personal_info", Path: "personal_info", Query: QueryNone, Shape: ShapeRaw, Single: true},
	{Name: "ring_configuration", Path: "ring_configuration", Query: QueryNone, Shape: ShapeRaw},
	{Name: "sleep", Path: "sleep", Query: QueryDates, Shape: ShapeTyped, EndNextDay: true, typed: writeSleep},
	{Name: "workout", Path: "workout", Query: QueryDates, Shape: ShapeTyped, typed: writeWorkout},
	{Name: "daily_sleep", Path: "daily_sleep", Query: QueryDates, Shape: ShapeTyped, typed: writeDailyScore("daily_sleep")},
	{Name: "daily_readiness", Path: "daily_readiness", Query: QueryDates, Shape: ShapeTyped, typed: writeDailyScore("daily_readiness")},
	{Name: "daily_activity", Path: "daily_activity", Query: QueryDates, Shape: ShapeTyped, typed: writeDailyScore("daily_activity")},
	{Name: "daily_spo2", Path: "daily_spo2", Query: QueryDates, Shape: ShapeRaw},
	{Name: "daily_stress", Path: "daily_stress", Query: QueryDates, Shape: ShapeRaw},
	{Name: "daily_resilience", Path: "daily_resilience", Query: QueryDates, Shape: ShapeRaw},
	{Name: "daily_cardiovascular_age", Path: "daily_cardiovascular_age", Query: QueryDates, Shape: ShapeRaw},
	{Name: "vO2_max", Path: "vO2_max", Query: QueryDates, Shape: ShapeRaw},
	{Name: "session", Path: "session", Query: QueryDates, Shape: ShapeRaw},
	{Name: "tag", Path: "tag", Query: QueryDates, Shape: ShapeRaw},
	{Name: "enhanced_tag", Path: "enhanced_tag", Query: QueryDates, Shape: ShapeRaw},
	{Name: "rest_mode_period", Path: "rest_mode_period", Query: QueryDates, Shape: ShapeRaw},
	{Name: "sleep_time", Path: "sleep_time", Query: QueryDates, Shape: ShapeRaw},
	{Name: "heartrate", Path: "heartrate", Query: QueryDatetimes, Shape: ShapeSamples},
	{Name: "ring_battery_level", Path: "ring_battery_level", Query: QueryDatetimes, Shape: ShapeSamples},
}

// LookupType returns the type with this name.
func LookupType(name string) (DataType, bool) {
	for _, t := range DataTypes {
		if t.Name == name {
			return t, true
		}
	}
	return DataType{}, false
}

// typedResult is what writing one document did to its typed row.
type typedResult int

const (
	typedInserted typedResult = iota + 1 // a new row
	typedExisting                        // the row was there and was written again
	typedDeleted                         // type=deleted removed the row
	typedNone                            // type=deleted, and there was no row
)

// normalizer is a *XInput with its checks.
type normalizer[T any] interface {
	*T
	Normalize() error
}

// create runs Normalize() and then the upsert, as the API's POST would. A
// Normalize() failure is a *store.ValidationError: the document is rejected.
func create[In store.Input, Out store.Row, PIn normalizer[In]](ctx context.Context, res *store.Resource[In, Out], userID string, in In) (typedResult, error) {
	if err := PIn(&in).Normalize(); err != nil {
		return 0, err
	}
	_, inserted, err := res.Create(ctx, userID, in)
	if err != nil {
		return 0, err
	}
	if inserted {
		return typedInserted, nil
	}
	return typedExisting, nil
}

func writeSleep(ctx context.Context, st *store.Store, userID string, doc []byte) (typedResult, error) {
	in, deleted, err := normalize.OuraSleep(doc)
	if err != nil {
		return 0, err
	}
	if deleted {
		if in.SourceID == "" {
			return 0, &store.ValidationError{Field: "id", Message: "is required"}
		}
		// nights.main_sleep_id becomes null through ON DELETE SET NULL.
		gone, err := st.SleepSessions.DeleteBySource(ctx, userID, in.Source, in.SourceID)
		if err != nil || !gone {
			return typedNone, err
		}
		return typedDeleted, nil
	}
	return create(ctx, st.SleepSessions, userID, in)
}

func writeWorkout(ctx context.Context, st *store.Store, userID string, doc []byte) (typedResult, error) {
	in, err := normalize.OuraWorkout(doc)
	if err != nil {
		return 0, err
	}
	return create(ctx, st.Workouts, userID, in)
}

func writeDailyScore(dataType string) func(context.Context, *store.Store, string, []byte) (typedResult, error) {
	return func(ctx context.Context, st *store.Store, userID string, doc []byte) (typedResult, error) {
		in, err := normalize.OuraDailyScore(dataType, doc)
		if err != nil {
			return 0, err
		}
		return create(ctx, st.DailyScores, userID, in)
	}
}
