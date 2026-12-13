// Package normalize maps provider documents to store inputs. Its functions
// are pure: no I/O, no clock (plans/oura-ingest.md, "Mapping to typed tables").
package normalize

import (
	"errors"

	"sleepplanner/gateway/internal/store"
)

// OuraSleep maps one Oura sleep document. Times become UTC, and tz is the
// offset of bedtime_start as ±HH:MM. A null or missing field stays nil.
// deleted is true for type=deleted; then only Source and SourceID are set,
// so the sync can delete that row.
func OuraSleep(doc []byte) (in store.SleepSessionInput, deleted bool, err error) {
	return store.SleepSessionInput{}, false, errors.New("not implemented")
}

// OuraWorkout maps one Oura workout document: activity → sport,
// calories → energy_kcal. Strain and heart rate stay nil.
func OuraWorkout(doc []byte) (store.WorkoutInput, error) {
	return store.WorkoutInput{}, errors.New("not implemented")
}

// OuraDailyScore maps one daily_sleep, daily_readiness or daily_activity
// document, named by its Oura type, to a daily score of kind sleep,
// readiness or activity.
func OuraDailyScore(dataType string, doc []byte) (store.DailyScoreInput, error) {
	return store.DailyScoreInput{}, errors.New("not implemented")
}
