package normalize

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"sleepplanner/gateway/internal/store"
)

// G6 (plans/oura-ingest.md, "Mapping to typed tables"): pure mapping from
// Oura documents to store inputs. Fixtures use the spec's field names,
// including fields the typed tables don't keep. Every mapped field must equal
// its fixture value; a null or missing field must stay nil; times must be UTC
// with tz the offset of the start time.

func i32(v int32) *int32     { return &v }
func f64(v float64) *float64 { return &v }
func str(v string) *string   { return &v }
func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t.UTC()
}

// show prints a field value with pointers followed, so a failure reads plainly.
func show(v any) string {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return "nil"
		}
		return fmt.Sprintf("&%v", rv.Elem().Interface())
	}
	if t, ok := v.(time.Time); ok {
		return fmt.Sprintf("%s (location %q)", t.Format(time.RFC3339Nano), t.Location())
	}
	if b, ok := v.(json.RawMessage); ok {
		return string(b)
	}
	return fmt.Sprintf("%q", fmt.Sprint(v))
}

// sameJSON is true when a and b hold the same JSON value. Contributors are
// "as given": same keys and values, in any key order.
func sameJSON(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// diffFields reports every field of got that differs from want. Times must
// be equal and in UTC (reflect.DeepEqual tells a UTC time from the same
// instant in a fixed zone). JSON fields compare as values.
func diffFields(t *testing.T, got, want any) {
	t.Helper()
	gv, wv := reflect.ValueOf(got), reflect.ValueOf(want)
	for i := 0; i < gv.NumField(); i++ {
		name := gv.Type().Field(i).Name
		g, w := gv.Field(i).Interface(), wv.Field(i).Interface()
		if gj, ok := g.(json.RawMessage); ok {
			if !sameJSON(gj, w.(json.RawMessage)) {
				t.Errorf("%s = %s, want %s", name, show(g), show(w))
			}
			continue
		}
		if !reflect.DeepEqual(g, w) {
			t.Errorf("%s = %s, want %s", name, show(g), show(w))
		}
	}
}

// passesNormalize checks that a mapped input is valid for the store, so the
// sync would not reject a good document. Call it last: Normalize edits in place.
func passesNormalize(t *testing.T, n interface{ Normalize() error }) {
	t.Helper()
	if err := n.Normalize(); err != nil {
		t.Errorf("mapped input fails Normalize(): %v", err)
	}
}

const sleepFull = `{"id":"8f1c2a90-sleep-full","day":"2026-12-11","type":"long_sleep",` +
	`"bedtime_start":"2026-12-10T23:15:00+01:00","bedtime_end":"2026-12-11T07:03:30+01:00",` +
	`"total_sleep_duration":25740,"deep_sleep_duration":5130,"rem_sleep_duration":6270,"light_sleep_duration":14340,` +
	`"awake_time":2370,"latency":540,"efficiency":91,"average_hrv":47,"lowest_heart_rate":49,"average_heart_rate":53.625,` +
	`"time_in_bed":28110,"average_breath":14.875,"period":0,"readiness_score_delta":null,` +
	`"heart_rate":{"interval":300,"items":[55,54,null],"timestamp":"2026-12-10T23:15:00.000+01:00"}}`

// sleepNulls has every mapped optional field null, and two left out entirely.
const sleepNulls = `{"id":"sleep-nulls","day":"2026-12-11","type":"late_nap",` +
	`"bedtime_start":"2026-12-11T14:00:00Z","bedtime_end":"2026-12-11T14:40:00Z",` +
	`"total_sleep_duration":null,"deep_sleep_duration":null,"rem_sleep_duration":null,"light_sleep_duration":null,` +
	`"awake_time":null,"average_hrv":null,"lowest_heart_rate":null,"average_heart_rate":null}`

func TestNormalizeOuraSleep(t *testing.T) {
	t.Run("every mapped field", func(t *testing.T) {
		got, deleted, err := OuraSleep([]byte(sleepFull))
		if err != nil {
			t.Errorf("OuraSleep: %v", err)
		}
		if deleted {
			t.Errorf("deleted = true for type long_sleep, want false")
		}
		diffFields(t, got, store.SleepSessionInput{
			Source:            "oura",
			SourceID:          "8f1c2a90-sleep-full",
			Day:               "2026-12-11",
			StartAt:           utc("2026-12-10T22:15:00Z"),
			EndAt:             utc("2026-12-11T06:03:30Z"),
			TZ:                "+01:00",
			SleepType:         str("long_sleep"),
			TotalSleepSeconds: i32(25740),
			DeepSeconds:       i32(5130),
			RemSeconds:        i32(6270),
			LightSeconds:      i32(14340),
			AwakeSeconds:      i32(2370),
			LatencySeconds:    i32(540),
			Efficiency:        i32(91),
			AvgHRVMs:          f64(47),
			LowestHeartRate:   i32(49),
			AvgHeartRate:      f64(53.625),
		})
		passesNormalize(t, &got)
	})

	t.Run("null and missing stay null; Z gives +00:00", func(t *testing.T) {
		got, deleted, err := OuraSleep([]byte(sleepNulls))
		if err != nil {
			t.Errorf("OuraSleep: %v", err)
		}
		if deleted {
			t.Errorf("deleted = true for type late_nap, want false")
		}
		diffFields(t, got, store.SleepSessionInput{
			Source:    "oura",
			SourceID:  "sleep-nulls",
			Day:       "2026-12-11",
			StartAt:   utc("2026-12-11T14:00:00Z"),
			EndAt:     utc("2026-12-11T14:40:00Z"),
			TZ:        "+00:00",
			SleepType: str("late_nap"),
			// every other field nil: average_hrv null gives avg_hrv_ms null, and so on
		})
		passesNormalize(t, &got)
	})

	// tz is the offset of bedtime_start, whatever its sign or size.
	for _, c := range []struct {
		start, end         string
		wantStart, wantEnd string
		wantTZ             string
	}{
		{"2026-12-10T22:40:00-05:00", "2026-12-11T06:10:00-05:00", "2026-12-11T03:40:00Z", "2026-12-11T11:10:00Z", "-05:00"},
		{"2026-12-10T23:50:00+05:30", "2026-12-11T06:20:00+05:30", "2026-12-10T18:20:00Z", "2026-12-11T00:50:00Z", "+05:30"},
		// The end's offset differs (a zone change overnight); tz still follows the start.
		{"2026-12-10T23:00:00+01:00", "2026-12-11T07:00:00+02:00", "2026-12-10T22:00:00Z", "2026-12-11T05:00:00Z", "+01:00"},
	} {
		t.Run("offset "+c.wantTZ+" from "+c.start, func(t *testing.T) {
			doc := fmt.Sprintf(`{"id":"sleep-offset","day":"2026-12-11","type":"long_sleep","bedtime_start":%q,"bedtime_end":%q}`, c.start, c.end)
			got, _, err := OuraSleep([]byte(doc))
			if err != nil {
				t.Errorf("OuraSleep: %v", err)
			}
			if want := utc(c.wantStart); !reflect.DeepEqual(got.StartAt, want) {
				t.Errorf("StartAt = %s, want %s", show(got.StartAt), show(want))
			}
			if want := utc(c.wantEnd); !reflect.DeepEqual(got.EndAt, want) {
				t.Errorf("EndAt = %s, want %s", show(got.EndAt), show(want))
			}
			if got.TZ != c.wantTZ {
				t.Errorf("TZ = %q, want %q", got.TZ, c.wantTZ)
			}
		})
	}

	t.Run("type deleted", func(t *testing.T) {
		doc := `{"id":"sleep-gone","day":"2026-12-11","type":"deleted",` +
			`"bedtime_start":"2026-12-10T23:15:00+01:00","bedtime_end":"2026-12-11T07:00:00+01:00"}`
		got, deleted, err := OuraSleep([]byte(doc))
		if err != nil {
			t.Errorf("OuraSleep: %v", err)
		}
		if !deleted {
			t.Errorf("deleted = false for type deleted, want true")
		}
		if got.Source != "oura" || got.SourceID != "sleep-gone" {
			t.Errorf("Source, SourceID = %q, %q; want oura, sleep-gone (the row to delete)", got.Source, got.SourceID)
		}
	})
}

func TestNormalizeOuraWorkout(t *testing.T) {
	t.Run("every mapped field", func(t *testing.T) {
		doc := `{"id":"wk-1","activity":"cycling","calories":412.5,"day":"2026-12-09","distance":15230.0,` +
			`"end_datetime":"2026-12-09T18:47:00-08:00","intensity":"moderate","label":null,"source":"manual",` +
			`"start_datetime":"2026-12-09T17:32:00-08:00"}`
		got, err := OuraWorkout([]byte(doc))
		if err != nil {
			t.Errorf("OuraWorkout: %v", err)
		}
		diffFields(t, got, store.WorkoutInput{
			Source:     "oura",
			SourceID:   "wk-1",
			Sport:      "cycling",
			StartAt:    utc("2026-12-10T01:32:00Z"),
			EndAt:      utc("2026-12-10T02:47:00Z"),
			TZ:         "-08:00",
			Intensity:  str("moderate"),
			EnergyKcal: f64(412.5),
			// Oura gives no strain or heart rate here: Strain, AvgHeartRate, MaxHeartRate nil.
		})
		passesNormalize(t, &got)
	})

	t.Run("null calories stays null", func(t *testing.T) {
		doc := `{"id":"wk-2","activity":"walking","calories":null,"day":"2026-12-09",` +
			`"end_datetime":"2026-12-09T08:30:00Z","intensity":"easy","source":"autodetected",` +
			`"start_datetime":"2026-12-09T08:00:00Z"}`
		got, err := OuraWorkout([]byte(doc))
		if err != nil {
			t.Errorf("OuraWorkout: %v", err)
		}
		diffFields(t, got, store.WorkoutInput{
			Source:    "oura",
			SourceID:  "wk-2",
			Sport:     "walking",
			StartAt:   utc("2026-12-09T08:00:00Z"),
			EndAt:     utc("2026-12-09T08:30:00Z"),
			TZ:        "+00:00",
			Intensity: str("easy"),
		})
		passesNormalize(t, &got)
	})
}

func TestNormalizeOuraDailyScores(t *testing.T) {
	for _, c := range []struct {
		dataType     string
		doc          string
		want         store.DailyScoreInput
		contributors string
	}{
		{
			dataType: "daily_sleep",
			doc: `{"id":"dsl-1","contributors":{"deep_sleep":88,"efficiency":95,"latency":81,"rem_sleep":92,` +
				`"restfulness":70,"timing":84,"total_sleep":89},"day":"2026-12-11","score":86,"timestamp":"2026-12-11T00:00:00+01:00"}`,
			want:         store.DailyScoreInput{Source: "oura", SourceID: "dsl-1", Day: "2026-12-11", Kind: "sleep", Score: f64(86)},
			contributors: `{"deep_sleep":88,"efficiency":95,"latency":81,"rem_sleep":92,"restfulness":70,"timing":84,"total_sleep":89}`,
		},
		{
			// A null contributor stays null inside contributors.
			dataType: "daily_readiness",
			doc: `{"id":"drd-1","contributors":{"activity_balance":77,"body_temperature":98,"hrv_balance":null,` +
				`"previous_day_activity":81,"previous_night":74,"recovery_index":90,"resting_heart_rate":85,"sleep_balance":79},` +
				`"day":"2026-12-11","score":79,"temperature_deviation":-0.12,"temperature_trend_deviation":0.04,` +
				`"timestamp":"2026-12-11T00:00:00+01:00"}`,
			want: store.DailyScoreInput{Source: "oura", SourceID: "drd-1", Day: "2026-12-11", Kind: "readiness", Score: f64(79)},
			contributors: `{"activity_balance":77,"body_temperature":98,"hrv_balance":null,"previous_day_activity":81,` +
				`"previous_night":74,"recovery_index":90,"resting_heart_rate":85,"sleep_balance":79}`,
		},
		{
			// A null score stays null. Steps and calories stay in raw only.
			dataType: "daily_activity",
			doc: `{"id":"dac-1","score":null,"active_calories":412,"steps":9312,"total_calories":2534,` +
				`"contributors":{"meet_daily_targets":60,"move_every_hour":100,"recovery_time":95,"stay_active":82,` +
				`"training_frequency":71,"training_volume":64},"day":"2026-12-10","timestamp":"2026-12-10T04:00:00+01:00"}`,
			want: store.DailyScoreInput{Source: "oura", SourceID: "dac-1", Day: "2026-12-10", Kind: "activity"},
			contributors: `{"meet_daily_targets":60,"move_every_hour":100,"recovery_time":95,"stay_active":82,` +
				`"training_frequency":71,"training_volume":64}`,
		},
	} {
		t.Run(c.dataType, func(t *testing.T) {
			got, err := OuraDailyScore(c.dataType, []byte(c.doc))
			if err != nil {
				t.Errorf("OuraDailyScore: %v", err)
			}
			want := c.want
			want.Contributors = json.RawMessage(c.contributors)
			diffFields(t, got, want)
			passesNormalize(t, &got)
		})
	}
}
