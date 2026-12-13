// Package normalize maps provider documents to store inputs. Its functions
// are pure: no I/O, no clock (plans/oura-ingest.md, "Mapping to typed tables").
package normalize

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"sleepplanner/gateway/internal/store"
)

// Errors are *store.ValidationError naming the Oura field, so the sync can
// count the document as rejected and log the field name only. Messages never
// quote a value from the document.

func fieldError(field, msg string) error {
	return &store.ValidationError{Field: field, Message: msg}
}

// decode reads doc into v. A field of the wrong type is named; its value is not.
func decode(doc []byte, v any) error {
	err := json.Unmarshal(doc, v)
	if err == nil {
		return nil
	}
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) && te.Field != "" {
		return fieldError(te.Field, "has the wrong type")
	}
	return fieldError("body", "is not a JSON object")
}

// ouraTime parses an Oura LocalizedDateTime. It returns the time in UTC and
// its offset as ±HH:MM (Z gives +00:00).
func ouraTime(field string, v *string) (time.Time, string, error) {
	if v == nil {
		return time.Time{}, "", fieldError(field, "is required")
	}
	t, err := time.Parse(time.RFC3339, *v)
	if err != nil {
		return time.Time{}, "", fieldError(field, "must be RFC 3339 with an offset")
	}
	return t.UTC(), t.Format("-07:00"), nil
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// OuraSleep maps one Oura sleep document. Times become UTC, and tz is the
// offset of bedtime_start as ±HH:MM. A null or missing field stays nil.
// deleted is true for type=deleted; then only Source and SourceID are set,
// so the sync can delete that row.
func OuraSleep(doc []byte) (in store.SleepSessionInput, deleted bool, err error) {
	var d struct {
		ID                 *string  `json:"id"`
		Day                *string  `json:"day"`
		Type               *string  `json:"type"`
		BedtimeStart       *string  `json:"bedtime_start"`
		BedtimeEnd         *string  `json:"bedtime_end"`
		TotalSleepDuration *int32   `json:"total_sleep_duration"`
		DeepSleepDuration  *int32   `json:"deep_sleep_duration"`
		RemSleepDuration   *int32   `json:"rem_sleep_duration"`
		LightSleepDuration *int32   `json:"light_sleep_duration"`
		AwakeTime          *int32   `json:"awake_time"`
		Latency            *int32   `json:"latency"`
		Efficiency         *int32   `json:"efficiency"`
		AverageHRV         *float64 `json:"average_hrv"`
		LowestHeartRate    *int32   `json:"lowest_heart_rate"`
		AverageHeartRate   *float64 `json:"average_heart_rate"`
	}
	if err := decode(doc, &d); err != nil {
		return in, false, err
	}
	in.Source, in.SourceID = "oura", deref(d.ID)
	if d.Type != nil && *d.Type == "deleted" {
		return in, true, nil
	}

	if in.StartAt, in.TZ, err = ouraTime("bedtime_start", d.BedtimeStart); err != nil {
		return in, false, err
	}
	// tz follows the start, even across a zone change overnight.
	if in.EndAt, _, err = ouraTime("bedtime_end", d.BedtimeEnd); err != nil {
		return in, false, err
	}
	in.Day = deref(d.Day)
	in.SleepType = d.Type
	in.TotalSleepSeconds = d.TotalSleepDuration
	in.DeepSeconds = d.DeepSleepDuration
	in.RemSeconds = d.RemSleepDuration
	in.LightSeconds = d.LightSleepDuration
	in.AwakeSeconds = d.AwakeTime
	in.LatencySeconds = d.Latency
	in.Efficiency = d.Efficiency
	in.AvgHRVMs = d.AverageHRV
	in.LowestHeartRate = d.LowestHeartRate
	in.AvgHeartRate = d.AverageHeartRate
	return in, false, nil
}

// OuraWorkout maps one Oura workout document: activity → sport,
// calories → energy_kcal. Strain and heart rate stay nil.
func OuraWorkout(doc []byte) (store.WorkoutInput, error) {
	var d struct {
		ID            *string  `json:"id"`
		Activity      *string  `json:"activity"`
		StartDatetime *string  `json:"start_datetime"`
		EndDatetime   *string  `json:"end_datetime"`
		Intensity     *string  `json:"intensity"`
		Calories      *float64 `json:"calories"`
	}
	var in store.WorkoutInput
	if err := decode(doc, &d); err != nil {
		return in, err
	}
	var err error
	in.Source, in.SourceID, in.Sport = "oura", deref(d.ID), deref(d.Activity)
	if in.StartAt, in.TZ, err = ouraTime("start_datetime", d.StartDatetime); err != nil {
		return in, err
	}
	if in.EndAt, _, err = ouraTime("end_datetime", d.EndDatetime); err != nil {
		return in, err
	}
	in.Intensity = d.Intensity
	in.EnergyKcal = d.Calories
	return in, nil
}

// ouraScoreKinds maps an Oura daily type to its daily_scores kind.
var ouraScoreKinds = map[string]string{
	"daily_sleep":     "sleep",
	"daily_readiness": "readiness",
	"daily_activity":  "activity",
}

// OuraDailyScore maps one daily_sleep, daily_readiness or daily_activity
// document, named by its Oura type, to a daily score of kind sleep,
// readiness or activity.
func OuraDailyScore(dataType string, doc []byte) (store.DailyScoreInput, error) {
	var in store.DailyScoreInput
	kind, ok := ouraScoreKinds[dataType]
	if !ok {
		return in, fmt.Errorf("normalize: %q is not an Oura daily score type", dataType)
	}
	var d struct {
		ID           *string         `json:"id"`
		Day          *string         `json:"day"`
		Score        *float64        `json:"score"`
		Contributors json.RawMessage `json:"contributors"`
	}
	if err := decode(doc, &d); err != nil {
		return in, err
	}
	in.Source, in.SourceID, in.Day, in.Kind = "oura", deref(d.ID), deref(d.Day), kind
	in.Score = d.Score
	in.Contributors = d.Contributors
	return in, nil
}

// ouraSampleMetrics maps an Oura sample type to its time_series metric.
var ouraSampleMetrics = map[string]string{
	"heartrate":          "heart_rate",
	"ring_battery_level": "ring_battery",
}

// OuraSample maps one heartrate or ring_battery_level sample, named by its
// Oura type, to a time_series sample (plan, "Shape 3"): heart rate is bpm
// with attrs {"context": source}; ring battery is level with attrs
// {"charging", "in_charger"}. ts is the timestamp in UTC. A missing attrs
// field stays null in attrs; a missing value or timestamp rejects the sample,
// since value can't be null.
func OuraSample(dataType string, doc []byte) (store.Sample, error) {
	s := store.Sample{Source: "oura"}
	metric, ok := ouraSampleMetrics[dataType]
	if !ok {
		return s, fmt.Errorf("normalize: %q is not an Oura sample type", dataType)
	}
	s.Metric = metric
	var d struct {
		Timestamp *string          `json:"timestamp"`
		BPM       *float64         `json:"bpm"`
		Source    *json.RawMessage `json:"source"`
		Level     *float64         `json:"level"`
		Charging  *json.RawMessage `json:"charging"`
		InCharger *json.RawMessage `json:"in_charger"`
	}
	if err := decode(doc, &d); err != nil {
		return s, err
	}
	var err error
	if s.TS, _, err = ouraTime("timestamp", d.Timestamp); err != nil {
		return s, err
	}
	var value *float64
	var attrs map[string]*json.RawMessage
	switch dataType {
	case "heartrate":
		value, attrs = d.BPM, map[string]*json.RawMessage{"context": d.Source}
		if value == nil {
			return s, fieldError("bpm", "is required")
		}
	case "ring_battery_level":
		value, attrs = d.Level, map[string]*json.RawMessage{"charging": d.Charging, "in_charger": d.InCharger}
		if value == nil {
			return s, fieldError("level", "is required")
		}
	}
	s.Value = *value
	// A nil *json.RawMessage marshals as null; the values were valid JSON when decoded.
	if s.Attrs, err = json.Marshal(attrs); err != nil {
		return s, fieldError("body", "is not a JSON object")
	}
	return s, nil
}
