package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sample is one time-series point with no provider id (heart rate, ring battery).
type Sample struct {
	Source string
	Metric string
	TS     time.Time
	Value  float64
	Attrs  json.RawMessage
}

func (s *Sample) normalize(i int) error {
	field := func(name string) string { return fmt.Sprintf("samples[%d].%s", i, name) }
	if err := oneOf(field("source"), s.Source, "oura", "whoop"); err != nil {
		return err
	}
	if err := oneOf(field("metric"), s.Metric, "heart_rate", "ring_battery"); err != nil {
		return err
	}
	if s.TS.IsZero() {
		return invalid(field("ts"), "is required")
	}
	s.TS = s.TS.UTC()
	return jsonObject(field("attrs"), &s.Attrs)
}

// TimeSeries writes samples.
type TimeSeries struct{ pool *pgxpool.Pool }

type sampleKey struct {
	source, metric string
	ts             time.Time
}

// Upsert writes samples on (user_id, source, metric, ts) in one statement and
// counts new and changed rows. A sample equal to its stored row is left alone and
// counted in neither, so a repeated sync reports 0 and 0.
func (t *TimeSeries) Upsert(ctx context.Context, userID string, samples []Sample) (inserted, updated int, err error) {
	// One row per key: ON CONFLICT cannot touch the same row twice in one
	// statement, and page edges can repeat a sample. The later copy wins.
	at := map[sampleKey]int{}
	var sources, metrics, attrs []string
	var tss []time.Time
	var vals []float64
	for i := range samples {
		s := samples[i]
		if err := s.normalize(i); err != nil {
			return 0, 0, err
		}
		k := sampleKey{s.Source, s.Metric, s.TS}
		a := string(jsonOrEmpty(s.Attrs))
		if j, ok := at[k]; ok {
			vals[j], attrs[j] = s.Value, a
			continue
		}
		at[k] = len(sources)
		sources = append(sources, s.Source)
		metrics = append(metrics, s.Metric)
		tss = append(tss, s.TS)
		vals = append(vals, s.Value)
		attrs = append(attrs, a)
	}
	if len(sources) == 0 {
		return 0, 0, nil
	}

	rows, err := t.pool.Query(ctx, `
		INSERT INTO time_series (user_id, source, metric, ts, value, attrs)
		SELECT @user_id::uuid, s.source, s.metric, s.ts, s.value, s.attrs::jsonb
		FROM unnest(@sources::text[], @metrics::text[], @tss::timestamptz[], @vals::float8[], @attrs::text[])
			AS s(source, metric, ts, value, attrs)
		ON CONFLICT (user_id, source, metric, ts) DO UPDATE
			SET value = EXCLUDED.value, attrs = EXCLUDED.attrs
			WHERE (time_series.value, time_series.attrs) IS DISTINCT FROM (EXCLUDED.value, EXCLUDED.attrs)
		RETURNING (xmax = 0) AS inserted`,
		pgx.NamedArgs{
			"user_id": userID, "sources": sources, "metrics": metrics,
			"tss": tss, "vals": vals, "attrs": attrs,
		})
	if err != nil {
		return 0, 0, err
	}
	news, err := pgx.CollectRows(rows, pgx.RowTo[bool])
	if err != nil {
		return 0, 0, err
	}
	for _, isNew := range news {
		if isNew {
			inserted++
		} else {
			updated++
		}
	}
	return inserted, updated, nil
}
