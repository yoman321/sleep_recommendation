package oura

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"sleepplanner/gateway/internal/normalize"
	"sleepplanner/gateway/internal/store"
)

// Per-type sync status (plans/oura-ingest.md, "Routes").
const (
	StatusOK           = "ok"
	StatusSkippedScope = "skipped_scope" // Oura refused the type for a missing scope
	StatusFailed       = "failed"        // any other refusal or error
)

// TypeReport is one type's result in a sync.
//
// fetched counts documents (or samples) received. inserted counts new typed
// rows. updated counts typed rows written again from a document whose raw
// version changed, so a repeat run reports 0. deleted counts typed rows
// removed by type=deleted. raw_appended counts new raw rows. rejected counts
// documents that failed Normalize() (their raw row is still written).
//
// Raw-only types (ShapeRaw) have no typed row: inserted and updated stay 0.
// Sample types (ShapeSamples) have no raw row: raw_appended stays 0, and
// inserted and updated count new and changed time_series rows.
type TypeReport struct {
	Status      string `json:"status"`
	Fetched     int    `json:"fetched"`
	Inserted    int    `json:"inserted"`
	Updated     int    `json:"updated"`
	Deleted     int    `json:"deleted"`
	RawAppended int    `json:"raw_appended"`
	Rejected    int    `json:"rejected"`
}

// Sync fetches the named types (every type in DataTypes when names is empty)
// for one user over from..to (YYYY-MM-DD), in DataTypes order, one type at a
// time. Each document goes to raw_payloads first, appended only when its hash
// changed, then to its typed table if it has one. Samples go to time_series
// only, fetched in windows of at most 7 days.
//
// All data is written in one transaction (plans/oura-scheduled-sync.md, "The
// sync writes in one transaction"). If any type fails, the whole run is
// undone: nothing it wrote stays, and the report's inserted, updated, deleted
// and raw_appended are 0 for every type.
//
// A type refused for a missing scope is skipped_scope, and its scopes (or its
// own name, when Oura names none) are added to connections.missing_scopes at
// once; that is not a failure and is not undone. Any other refusal or error
// marks that type failed. A sample type with a failed window stays failed
// even if a later window is refused for a scope. Either way the sync moves on
// to the next type, so the report is complete. last_synced_at is set when the
// run is kept and at least one type is ok.
//
// ErrReconnectNeeded and ErrNotConnected stop the whole sync, undo it, and
// are returned with no report; last_synced_at is then left alone.
func (c *Client) Sync(ctx context.Context, userID, from, to string, names []string) (map[string]TypeReport, error) {
	return c.SyncWith(ctx, userID, from, to, names, SyncOptions{})
}

// SyncOptions changes how SyncWith ends a run. The zero value is the hand
// route's: any failed type undoes the whole run.
type SyncOptions struct {
	// KeepPartial keeps the types that finished when some type failed
	// (plans/oura-scheduled-sync.md, D7): the run commits without the failed
	// types' rows, which are undone either way.
	KeepPartial bool
	// AfterLock runs inside the run's transaction right after the per-person
	// lock, before any fetch. false stops the run with ErrSyncStopped; an
	// error stops it with that error. Nothing is written either way.
	AfterLock func(ctx context.Context, tx *store.Store) (proceed bool, err error)
	// BeforeCommit runs inside the run's transaction just before it commits,
	// and only on a run that is kept, so what it writes lands with the data.
	// report is final and must not be changed. An error undoes the run and
	// is returned.
	BeforeCommit func(ctx context.Context, tx *store.Store, report map[string]TypeReport) error
	// TryLock: when another transaction holds the person's sync lock, stop at
	// once with ErrSyncStopped instead of waiting. Nothing is fetched or
	// written; Start, before the lock, may still have refreshed the token.
	TryLock bool
}

// ErrSyncStopped is returned by SyncWith when SyncOptions.AfterLock said not
// to go on, or SyncOptions.TryLock found the lock held. Nothing was fetched
// or written.
var ErrSyncStopped = errors.New("oura sync stopped after the lock")

// errUndo rolls back a savepoint or a run on purpose. It never leaves this package.
var errUndo = errors.New("oura sync: undo")

// SyncWith is Sync with options. Start runs first, on the pool, so a refresh
// commits on its own: refresh tokens are single-use, and a rolled-back one
// would lock the person out. Then one transaction takes the person's sync
// lock, so two syncs for one person never write at the same time, and runs
// each type in its own savepoint, rolled back when the type ends failed.
//
// Token and status writes, missing_scopes and last_synced_at go to the
// connections row through the pool, never the run's transaction: a refresh
// later in the run locks that row from another connection, and would wait
// on its own run for ever. The one exception is imported_at, which the
// scheduler's BeforeCommit writes after the last fetch, when no refresh can
// follow (plans/fix-flaky-second-runner.md).
//
// If Start fails with a plain error, there is no transaction and no hook
// runs: every type is reported failed, with nothing written.
func (c *Client) SyncWith(ctx context.Context, userID, from, to string, names []string, opts SyncOptions) (map[string]TypeReport, error) {
	var types []DataType
	for _, t := range DataTypes {
		if len(names) == 0 || slices.Contains(names, t.Name) {
			types = append(types, t)
		}
	}
	report := make(map[string]TypeReport, len(types))

	sess, err := c.Start(ctx, userID)
	if errors.Is(err, ErrReconnectNeeded) || errors.Is(err, ErrNotConnected) {
		return nil, err
	}
	if err != nil {
		// No token to use, so no type can sync. The client's errors carry no body or token.
		slog.Warn("oura sync could not start", "err", err)
		for _, t := range types {
			report[t.Name] = TypeReport{Status: StatusFailed}
		}
		return report, nil
	}

	err = c.cfg.Store.InTx(ctx, func(tx *store.Store) error {
		if opts.TryLock {
			ok, err := tx.SyncRuns.TryLockPerson(ctx, userID)
			if err != nil {
				return fmt.Errorf("try the oura sync lock: %w", err)
			}
			if !ok {
				return ErrSyncStopped
			}
		} else if err := tx.SyncRuns.LockPerson(ctx, userID); err != nil {
			return fmt.Errorf("take the oura sync lock: %w", err)
		}
		if opts.AfterLock != nil {
			proceed, err := opts.AfterLock(ctx, tx)
			if err != nil {
				return err
			}
			if !proceed {
				return ErrSyncStopped
			}
		}
		anyFailed := false
		for _, t := range types {
			r, err := c.syncTypeSaved(ctx, tx, sess, userID, t, from, to)
			if err != nil {
				return err
			}
			report[t.Name] = r
			anyFailed = anyFailed || r.Status == StatusFailed
		}
		if anyFailed && !opts.KeepPartial {
			return errUndo
		}
		if opts.BeforeCommit != nil {
			return opts.BeforeCommit(ctx, tx, report)
		}
		return nil
	})
	if errors.Is(err, errUndo) {
		for name, r := range report {
			report[name] = r.undone()
		}
		return report, nil
	}
	if err != nil {
		return nil, err
	}

	for _, r := range report {
		if r.Status == StatusOK {
			if err := c.cfg.Store.SyncState.MarkSynced(ctx, userID, "oura", c.cfg.Now()); err != nil {
				return nil, fmt.Errorf("set last_synced_at: %w", err)
			}
			break
		}
	}
	return report, nil
}

// undone is r after its writes were rolled back: nothing it counted was kept.
func (r TypeReport) undone() TypeReport {
	r.Inserted, r.Updated, r.Deleted, r.RawAppended = 0, 0, 0, 0
	return r
}

// syncTypeSaved runs one type inside its own savepoint of the run's
// transaction tx. A type that ends failed is rolled back to the savepoint, so
// its half-written rows go and the transaction can go on: after a store
// error, Postgres refuses every statement until then. It returns an error for
// ErrReconnectNeeded, ErrNotConnected, or a savepoint that could not be made
// or let go; the run is then undone.
func (c *Client) syncTypeSaved(ctx context.Context, tx *store.Store, s *Session, userID string, t DataType, from, to string) (TypeReport, error) {
	var r TypeReport
	err := tx.InTx(ctx, func(sp *store.Store) error {
		var err error
		if r, err = c.syncType(ctx, sp, s, userID, t, from, to); err != nil {
			return err
		}
		if r.Status == StatusFailed {
			return errUndo
		}
		return nil
	})
	if errors.Is(err, errUndo) {
		return r.undone(), nil
	}
	return r, err
}

// syncType fetches one type and writes it through data, the store of the
// type's savepoint. It returns an error only for ErrReconnectNeeded or
// ErrNotConnected; every other problem is in the report.
func (c *Client) syncType(ctx context.Context, data *store.Store, s *Session, userID string, t DataType, from, to string) (TypeReport, error) {
	if t.Shape == ShapeSamples {
		return c.syncSamples(ctx, data, s, userID, t, from, to)
	}
	var docs []json.RawMessage
	var err error
	if t.Single {
		var doc json.RawMessage
		if doc, err = s.One(ctx, t.Path); err == nil {
			docs = []json.RawMessage{doc}
		}
	} else {
		q := url.Values{}
		if t.Query == QueryDates {
			q.Set("start_date", from)
			q.Set("end_date", endDate(t, to))
		}
		docs, err = s.List(ctx, t.Path, q)
		if q.Get("end_date") != to && endRefused(err) {
			// The day after to was refused: ask once more with end_date = to,
			// as before. Last night then comes only after midnight.
			slog.Info("oura sync: end_date after to refused; asking to", "type", t.Name)
			q.Set("end_date", to)
			docs, err = s.List(ctx, t.Path, q)
		}
	}
	if err != nil {
		status, err := c.refused(ctx, userID, t, err)
		return TypeReport{Status: status}, err
	}

	r := TypeReport{Status: StatusOK, Fetched: len(docs)}
	for _, doc := range docs {
		if err := writeDoc(ctx, data, userID, t, doc, &r); err != nil {
			slog.Warn("oura sync: write failed", "type", t.Name, storeErrAttr(err))
			r.Status = StatusFailed
			return r, nil
		}
	}
	return r, nil
}

// endDate is the end_date a QueryDates type asks for a range ending on to:
// to itself, or the day after for an EndNextDay type. A to that does not
// parse is sent as it is; the route checks the dates, so it cannot happen.
func endDate(t DataType, to string) string {
	if !t.EndNextDay {
		return to
	}
	d, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return to
	}
	return d.AddDate(0, 0, 1).Format(time.DateOnly)
}

// endRefused reports whether err is Oura refusing the request itself (400 or
// 422), as it might an end_date in the future.
func endRefused(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && (se.Status == http.StatusBadRequest || se.Status == http.StatusUnprocessableEntity)
}

// refused turns a fetch error into the type's status: skipped_scope for a
// missing scope (recorded in connections.missing_scopes, on the pool, so it
// stays when the run is undone), failed for anything else.
// ErrReconnectNeeded and ErrNotConnected are returned, to stop the sync.
func (c *Client) refused(ctx context.Context, userID string, t DataType, err error) (string, error) {
	var se *ScopeError
	switch {
	case errors.Is(err, ErrReconnectNeeded) || errors.Is(err, ErrNotConnected):
		return "", err
	case errors.As(err, &se):
		missing := se.Scopes
		if len(missing) == 0 {
			missing = []string{t.Name} // plan, A9: Oura named no scope
		}
		if err := c.cfg.Store.SyncState.AddMissingScopes(ctx, userID, "oura", missing); err != nil {
			slog.Warn("oura sync: record missing scopes failed", "type", t.Name, storeErrAttr(err))
			return StatusFailed, nil
		}
		return StatusSkippedScope, nil
	default:
		// The client's errors name the type and status only, never a body.
		slog.Warn("oura sync: type failed", "type", t.Name, "err", err)
		return StatusFailed, nil
	}
}

// sampleWindow is the most one sample request asks for (plan, "Client").
const sampleWindow = 7 * 24 * time.Hour

// sampleWindows splits from..to (YYYY-MM-DD) into windows of at most
// sampleWindow that touch end to start. The dates are the person's days, but
// the sync does not know their zone, so the range runs from from's midnight
// in the earliest zone (UTC+14) to the midnight after to in the latest zone
// (UTC-12). That covers their days in any zone; the overlap is harmless,
// because samples are upserted on their instant.
func sampleWindows(from, to string) ([][2]time.Time, error) {
	f, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return nil, err
	}
	l, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return nil, err
	}
	start, end := f.Add(-14*time.Hour), l.AddDate(0, 0, 1).Add(12*time.Hour)
	var ws [][2]time.Time
	for s := start; s.Before(end); s = s.Add(sampleWindow) {
		e := s.Add(sampleWindow)
		if e.After(end) {
			e = end
		}
		ws = append(ws, [2]time.Time{s, e})
	}
	return ws, nil
}

// syncSamples fetches a sample type window by window and upserts each
// window's samples into time_series in one batch. Nothing goes to
// raw_payloads. A window that fails marks the type failed, and the next
// window is still fetched, so one bad window loses only itself. A missing
// scope stops the type at once; a database error stops it too. A type that
// already has a failed window stays failed when a scope is then refused, so
// the run is still undone (plans/oura-keep-failed.md).
func (c *Client) syncSamples(ctx context.Context, data *store.Store, s *Session, userID string, t DataType, from, to string) (TypeReport, error) {
	ws, err := sampleWindows(from, to)
	if err != nil {
		slog.Warn("oura sync: bad range", "type", t.Name) // the route checks the dates, so this is a bug
		return TypeReport{Status: StatusFailed}, nil
	}
	r := TypeReport{Status: StatusOK}
	for _, w := range ws {
		docs, err := s.List(ctx, t.Path, url.Values{
			"start_datetime": {w[0].Format(time.RFC3339)},
			"end_datetime":   {w[1].Format(time.RFC3339)},
		})
		if err != nil {
			status, err := c.refused(ctx, userID, t, err)
			if err != nil {
				return TypeReport{}, err
			}
			if status == StatusSkippedScope {
				if r.Status != StatusFailed {
					r.Status = status
				}
				return r, nil
			}
			r.Status = status
			continue
		}
		r.Fetched += len(docs)
		samples := make([]store.Sample, 0, len(docs))
		for _, doc := range docs {
			sample, err := normalize.OuraSample(t.Name, doc)
			if rejected(t.Name, err) {
				r.Rejected++
				continue
			}
			if err != nil {
				slog.Warn("oura sync: sample type unknown", "type", t.Name) // a bug in types.go
				r.Status = StatusFailed
				return r, nil
			}
			samples = append(samples, sample)
		}
		ins, upd, err := data.TimeSeries.Upsert(ctx, userID, samples)
		if err != nil {
			slog.Warn("oura sync: write failed", "type", t.Name, storeErrAttr(err))
			r.Status = StatusFailed
			return r, nil
		}
		r.Inserted += ins
		r.Updated += upd
	}
	return r, nil
}

// WriteDocument writes one Oura document of the named type through data, as
// a sync does: raw first, then typed. The demo start fills a demo user with
// it from the snapshot (plans/demo-account.md, Design 4), so its rows are
// the ones a sync would write. A document that fails the checks is left out,
// as a sync leaves it out: rejected is true and err is nil.
func WriteDocument(ctx context.Context, data *store.Store, userID, typeName string, doc json.RawMessage) (rejected bool, err error) {
	t, ok := LookupType(typeName)
	if !ok {
		return false, fmt.Errorf("oura: no document type %q", typeName)
	}
	var r TypeReport
	if err := writeDoc(ctx, data, userID, t, doc, &r); err != nil {
		return false, err
	}
	return r.Rejected > 0, nil
}

// writeDoc writes one document through data: raw first, then typed. A
// document that fails the checks is counted as rejected and is not an error.
func writeDoc(ctx context.Context, data *store.Store, userID string, t DataType, doc json.RawMessage, r *TypeReport) error {
	var head struct {
		ID *string `json:"id"`
	}
	_ = json.Unmarshal(doc, &head) // a document that is not an object is rejected by Append
	added, err := data.RawPayloads.Append(ctx, userID, store.RawPayloadInput{
		Provider: "oura", ResourceType: t.Name, ExternalID: head.ID, Body: doc,
	})
	if rejected(t.Name, err) {
		r.Rejected++
		return nil
	}
	if err != nil {
		return err
	}
	if added {
		r.RawAppended++
	}
	if t.Shape != ShapeTyped {
		return nil
	}

	res, err := t.typed(ctx, data, userID, doc)
	if rejected(t.Name, err) {
		r.Rejected++
		return nil
	}
	if err != nil {
		return err
	}
	switch res {
	case typedInserted:
		r.Inserted++
	case typedExisting:
		// Written every time, so a crash between raw and typed heals on the
		// next run; counted only when the document really changed.
		if added {
			r.Updated++
		}
	case typedDeleted:
		r.Deleted++
	}
	return nil
}

// rejected reports whether err is a document that failed the checks. It logs
// the type and the field name only, never a value.
func rejected(dataType string, err error) bool {
	var ve *store.ValidationError
	if !errors.As(err, &ve) {
		return false
	}
	slog.Info("oura document rejected", "type", dataType, "field", ve.Field)
	return true
}

// storeErrAttr describes a database error for the log without its text,
// which can quote a value being written.
func storeErrAttr(err error) slog.Attr {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return slog.String("sqlstate", pe.Code)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return slog.String("err", err.Error())
	}
	return slog.String("err_type", fmt.Sprintf("%T", err))
}
