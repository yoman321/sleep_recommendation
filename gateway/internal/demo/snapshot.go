package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Version is the snapshot format's version, in its meta line.
const Version = 1

// WriteSnapshot writes one person's snapshot to path as JSON lines, and
// returns the number of lines (plans/demo-account.md, Design 1). userID ""
// means the database's only user.
//
// It reads in one read-only transaction that is always rolled back; src
// should also be a db.OpenReadOnly pool. Each line kind has a fixed key set,
// and secrets (tokens, logins, codes, notes, other users) are never read.
// The file is 0600 in a 0700 folder. Without force an existing file is
// refused: the snapshot is fixed once made. With force it is replaced whole.
// Errors never hold a value from the database.
func WriteSnapshot(ctx context.Context, src *pgxpool.Pool, userID, path string, force bool) (int, error) {
	if path == "" {
		return 0, errors.New("demo snapshot: no output path")
	}
	tx, err := beginSource(ctx, src)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // read only: nothing to keep

	lines, err := readSnapshot(ctx, tx, userID)
	if err != nil {
		return 0, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, l := range lines {
		if err := enc.Encode(l); err != nil {
			return 0, err
		}
	}
	if err := writeFile(path, buf.Bytes(), force); err != nil {
		return 0, err
	}
	return len(lines), nil
}

// beginSource opens the snapshot's transaction: repeatable read, so every
// table is read at one instant while the real gateway and worker write, and
// read only, so no bug can write to the source.
func beginSource(ctx context.Context, src *pgxpool.Pool) (pgx.Tx, error) {
	return src.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
}

type line = map[string]any

func readSnapshot(ctx context.Context, tx pgx.Tx, userID string) ([]line, error) {
	uid, err := sourceUser(ctx, tx, userID)
	if err != nil {
		return nil, err
	}

	var (
		name, zone   string
		prep, need   int32
		aiAdvice     []byte
		newestNight  *time.Time
		missingIDDoc *string
	)
	if err := tx.QueryRow(ctx, `SELECT display_name, timezone, prep_minutes, default_sleep_need_minutes, settings->'ai_advice'
		FROM users WHERE id = $1`, uid).Scan(&name, &zone, &prep, &need, &aiAdvice); err != nil {
		return nil, err
	}
	// provider_documents drops a document with no id, so one would be lost
	// without a word: refuse instead.
	if err := tx.QueryRow(ctx, `SELECT min(resource_type) FROM raw_payloads
		WHERE user_id = $1 AND provider = 'oura' AND resource_type = ANY($2) AND external_id IS NULL`,
		uid, OuraTypes).Scan(&missingIDDoc); err != nil {
		return nil, err
	}
	if missingIDDoc != nil {
		return nil, fmt.Errorf("demo snapshot: a %s document has no id", *missingIDDoc)
	}
	if err := tx.QueryRow(ctx, `SELECT max(day) FROM provider_documents
		WHERE user_id = $1 AND provider = 'oura' AND resource_type = 'sleep'`, uid).Scan(&newestNight); err != nil {
		return nil, err
	}
	if newestNight == nil {
		return nil, errors.New("demo snapshot: the user has no Oura sleep documents")
	}
	newest := newestNight.Format(time.DateOnly)

	profile := line{"kind": "profile", "display_name": name, "timezone": zone,
		"prep_minutes": prep, "default_sleep_need_minutes": need}
	if aiAdvice != nil {
		profile["ai_advice"] = json.RawMessage(aiAdvice)
	}
	out := []line{
		{"kind": "meta", "version": Version, "made_at": time.Now().UTC().Format(time.RFC3339),
			"timezone": zone, "newest_night": newest},
		profile,
	}

	docs, err := collect(ctx, tx, `SELECT resource_type, body FROM provider_documents
		WHERE user_id = $1 AND provider = 'oura' AND resource_type = ANY($2)
		ORDER BY resource_type, day NULLS FIRST, external_id`, []any{uid, OuraTypes},
		func(r pgx.Rows) (line, error) {
			var typ string
			var body []byte
			if err := r.Scan(&typ, &body); err != nil {
				return nil, err
			}
			doc := json.RawMessage(body)
			if typ == "personal_info" {
				// The user: "remove the email, the rest is ok".
				var m map[string]json.RawMessage
				if err := json.Unmarshal(body, &m); err != nil {
					return nil, err
				}
				delete(m, "email")
				b, err := json.Marshal(m)
				if err != nil {
					return nil, err
				}
				doc = b
			}
			return line{"kind": "oura_doc", "type": typ, "doc": doc}, nil
		})
	if err != nil {
		return nil, err
	}
	out = append(out, docs...)

	// Ring battery only: the worker's night flags read it. Heart-rate samples
	// are left out; the worker takes heart rate from the sleep documents.
	samples, err := collect(ctx, tx, `SELECT metric, ts, value, attrs FROM time_series
		WHERE user_id = $1 AND source = 'oura' AND metric = 'ring_battery' ORDER BY ts`, []any{uid},
		func(r pgx.Rows) (line, error) {
			var metric string
			var ts time.Time
			var value float64
			var attrs []byte
			if err := r.Scan(&metric, &ts, &value, &attrs); err != nil {
				return nil, err
			}
			return line{"kind": "sample", "metric": metric, "ts": ts.UTC().Format(time.RFC3339Nano),
				"value": value, "attrs": json.RawMessage(attrs)}, nil
		})
	if err != nil {
		return nil, err
	}
	out = append(out, samples...)

	// Calendar busy times: start and end only, as stored.
	busy, err := collect(ctx, tx, `SELECT start_at, end_at FROM busy_blocks
		WHERE user_id = $1 AND source = 'gcal' ORDER BY start_at, end_at`, []any{uid},
		func(r pgx.Rows) (line, error) {
			var start, end time.Time
			if err := r.Scan(&start, &end); err != nil {
				return nil, err
			}
			return line{"kind": "busy", "start": start.UTC().Format(time.RFC3339), "end": end.UTC().Format(time.RFC3339)}, nil
		})
	if err != nil {
		return nil, err
	}
	out = append(out, busy...)

	// Nights, so the page is full at once. labels.refs are this user's row
	// ids: dropped, the worker's rebuild writes the demo user's own.
	nights, err := collect(ctx, tx, `SELECT n.day, n.label_version, n.labels - 'refs', n.flags, s.source_id
		FROM nights n LEFT JOIN sleep_sessions s ON s.id = n.main_sleep_id
		WHERE n.user_id = $1 ORDER BY n.day`, []any{uid},
		func(r pgx.Rows) (line, error) {
			var day time.Time
			var version string
			var labels, flags []byte
			var main *string
			if err := r.Scan(&day, &version, &labels, &flags, &main); err != nil {
				return nil, err
			}
			return line{"kind": "night", "day": day.Format(time.DateOnly), "label_version": version,
				"labels": json.RawMessage(labels), "flags": json.RawMessage(flags), "main_sleep_source_id": main}, nil
		})
	if err != nil {
		return nil, err
	}
	out = append(out, nights...)

	// The plan for the night after the newest night only, so after the shift
	// it is tonight's. None: demo users get the worker's rule plan.
	plans, err := collect(ctx, tx, `SELECT night, engine_version, plan, confidence, explanation, explanation_source
		FROM recommendations WHERE user_id = $1 AND night = $2::date + 1
		ORDER BY created_at DESC, id DESC LIMIT 1`, []any{uid, newest},
		func(r pgx.Rows) (line, error) {
			var night time.Time
			var engine string
			var plan []byte
			var confidence, explanation, source *string
			if err := r.Scan(&night, &engine, &plan, &confidence, &explanation, &source); err != nil {
				return nil, err
			}
			return line{"kind": "plan", "night": night.Format(time.DateOnly), "engine_version": engine,
				"plan": json.RawMessage(plan), "confidence": confidence, "explanation": explanation,
				"explanation_source": source}, nil
		})
	if err != nil {
		return nil, err
	}
	return append(out, plans...), nil
}

// sourceUser is userID, checked, or the database's only user.
func sourceUser(ctx context.Context, tx pgx.Tx, userID string) (string, error) {
	if userID == "" {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
			return "", err
		}
		if n != 1 {
			return "", fmt.Errorf("database has %d users; pass FROM=<id> (make admin ARGS='user list')", n)
		}
		err := tx.QueryRow(ctx, `SELECT id::text FROM users`).Scan(&userID)
		return userID, err
	}
	id, err := uuid.Parse(userID)
	if err != nil {
		return "", errors.New("--from-user is not a user id")
	}
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, id).Scan(&ok); err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("no user with id %s", id)
	}
	return id.String(), nil
}

func collect(ctx context.Context, tx pgx.Tx, sql string, args []any, scan func(pgx.Rows) (line, error)) ([]line, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []line
	for rows.Next() {
		l, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// writeFile writes b to path as 0600. A missing folder is made 0700; an
// existing one keeps its mode, since --out may name a folder the person
// owns for other things (the file is 0600 either way). Without force
// an existing file is an error and is left as it was; with force the new
// file is written beside it and renamed over it, so it is never half there.
func writeFile(path string, b []byte, force bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	target := path
	if force {
		target = path + ".tmp"
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists: the snapshot is fixed once made (FORCE=1 replaces it)", path)
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(target)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(target)
		return err
	}
	if force {
		return os.Rename(target, path)
	}
	return nil
}
