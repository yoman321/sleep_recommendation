package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/demo"
	"sleepplanner/gateway/internal/providers/gcal"
	"sleepplanner/gateway/internal/providers/oura"
	"sleepplanner/gateway/internal/store"
)

// Demo users (plans/demo-account.md, Design 4 and 5). Both routes need no
// token: the sign-in page's "Try the demo" button calls them.
//
//	GET  /v1/demo         {"available": bool}: whether a snapshot is loaded
//	POST /v1/demo/start   a fresh demo user filled from the snapshot, and its token

const (
	// demoCap is the most live demo users at once: the start route needs no
	// token and writes about 2,000 rows a click (plan, A4).
	demoCap = 20
	// demoLife is how long a demo user lives; the answer's expires_at is
	// created_at plus this. Clean-up uses the same span (store.demoLife).
	demoLife = 24 * time.Hour
	// demoDelay is how long a demo user's Connect, Refresh or Sync waits
	// before its fixed answer: it calls nothing outside, but should feel like
	// a call (the user: "just add delay instead").
	demoDelay = 1500 * time.Millisecond
)

func (s *Server) mountDemo() {
	// Plain HandleFunc, as /healthz: handle, handleSelf and handleAuth refuse
	// these patterns, and they need no token.
	s.mux.HandleFunc("GET /v1/demo", s.demoAvailable)
	s.mux.HandleFunc("POST /v1/demo/start", s.demoStart)
}

func (s *Server) demoAvailable(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"available": s.cfg.Demo != nil})
}

// demoStart makes one demo user in one transaction, under a lock so two
// starts cannot both pass the cap: expired demo users go first, then a full
// house answers 429, else the user is made and filled from the snapshot,
// shifted to today, with active connections that hold no tokens, and a
// token. No body is read.
func (s *Server) demoStart(w http.ResponseWriter, r *http.Request) {
	snap := s.cfg.Demo
	if snap == nil {
		writeError(w, http.StatusServiceUnavailable, "not_configured", "The demo is not set up on this server.")
		return
	}
	ctx := r.Context()
	var out tokenAnswer
	full := false
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		if err := tx.Users.LockDemo(ctx); err != nil {
			return err
		}
		if _, err := tx.Users.DeleteExpiredDemo(ctx); err != nil {
			return err
		}
		live, err := tx.Users.LiveDemo(ctx)
		if err != nil {
			return err
		}
		if live >= demoCap {
			full = true
			return nil
		}
		out, err = fillDemo(ctx, tx, snap)
		return err
	})
	switch {
	case err != nil:
		// The cause only: an error from a write can quote the value written.
		slog.Error("demo start failed", demoErrAttr(err))
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	case full:
		writeError(w, http.StatusTooManyRequests, "demo_full", "The demo is busy right now. Try again later.")
	default:
		w.Header().Set("Cache-Control", "no-store") // the answer holds a token
		writeJSON(w, http.StatusOK, out)
	}
}

// demoErrAttr describes a demo start's error for the log without its text.
func demoErrAttr(err error) slog.Attr {
	var pe *pgconn.PgError
	var ve *store.ValidationError
	switch {
	case errors.As(err, &pe):
		return slog.String("sqlstate", pe.Code)
	case errors.As(err, &ve):
		return slog.String("field", ve.Field)
	case errors.Is(err, errDemoMainSleep), errors.Is(err, errDemoSnapshot):
		return slog.String("err", err.Error())
	}
	return slog.String("err_type", fmt.Sprintf("%T", err))
}

var (
	errDemoMainSleep = errors.New("a night's main sleep is not in the snapshot")
	errDemoSnapshot  = errors.New("the snapshot does not read")
)

// fillDemo makes the demo user and writes every snapshot row through the
// writers a sync uses, each input normalized first (Resource.Create does
// not normalize).
func fillDemo(ctx context.Context, tx *store.Store, snap *demo.Snapshot) (tokenAnswer, error) {
	p := snap.Profile
	settings := map[string]any{"onboarding_step": "done"}
	if p.AIAdvice != nil {
		settings["ai_advice"] = *p.AIAdvice
	}
	rawSettings, err := json.Marshal(settings)
	if err != nil {
		return tokenAnswer{}, err
	}
	prep, need := p.PrepMinutes, p.DefaultSleepNeedMinutes
	in := store.UserInput{DisplayName: p.DisplayName, Timezone: p.Timezone, PrepMinutes: &prep,
		DefaultSleepNeedMinutes: &need, Settings: rawSettings}
	if err := in.Normalize(); err != nil {
		return tokenAnswer{}, err
	}
	u, err := tx.Users.CreateDemo(ctx, in)
	if err != nil {
		return tokenAnswer{}, err
	}
	zone, err := time.LoadLocation(snap.Meta.Timezone)
	if err != nil {
		return tokenAnswer{}, errDemoSnapshot
	}
	n, err := demoShift(u.CreatedAt, zone, snap.Meta.NewestNight)
	if err != nil {
		return tokenAnswer{}, err
	}
	shift := func(v string) string { return demo.Shift(v, zone, n).(string) }

	for _, d := range snap.Docs {
		doc, err := shiftJSON(d.Doc, zone, n)
		if err != nil {
			return tokenAnswer{}, err
		}
		// A document the checks refuse is left out, as a sync leaves it out.
		if _, err := oura.WriteDocument(ctx, tx, u.ID, d.Type, doc); err != nil {
			return tokenAnswer{}, err
		}
	}

	samples := make([]store.Sample, 0, len(snap.Samples))
	for _, x := range snap.Samples {
		ts, err := time.Parse(time.RFC3339Nano, shift(x.TS))
		if err != nil {
			return tokenAnswer{}, errDemoSnapshot
		}
		samples = append(samples, store.Sample{Source: "oura", Metric: x.Metric, TS: ts, Value: x.Value, Attrs: x.Attrs})
	}
	if len(samples) > 0 {
		if _, _, err := tx.TimeSeries.Upsert(ctx, u.ID, samples); err != nil {
			return tokenAnswer{}, err
		}
	}

	for _, b := range snap.Busy {
		start, err1 := time.Parse(time.RFC3339Nano, shift(b.Start))
		end, err2 := time.Parse(time.RFC3339Nano, shift(b.End))
		if err1 != nil || err2 != nil {
			return tokenAnswer{}, errDemoSnapshot
		}
		bb := gcal.BusyBlock(start, end)
		bb.TZ = u.Timezone // as the gcal sync does
		if err := bb.Normalize(); err != nil {
			return tokenAnswer{}, err
		}
		if _, _, err := tx.BusyBlocks.Create(ctx, u.ID, bb); err != nil {
			return tokenAnswer{}, err
		}
	}

	for _, nt := range snap.Nights {
		labels, err := shiftJSON(nt.Labels, zone, n)
		if err != nil {
			return tokenAnswer{}, err
		}
		flags, err := shiftJSON(nt.Flags, zone, n)
		if err != nil {
			return tokenAnswer{}, err
		}
		ni := store.NightInput{Day: shift(nt.Day), LabelVersion: nt.LabelVersion, Labels: labels, Flags: flags}
		if nt.MainSleepSourceID != nil {
			id, err := tx.Reads.SleepIDBySource(ctx, u.ID, "oura", *nt.MainSleepSourceID)
			if errors.Is(err, store.ErrNotFound) {
				return tokenAnswer{}, errDemoMainSleep // never a guess, never null for a value that exists
			}
			if err != nil {
				return tokenAnswer{}, err
			}
			ni.MainSleepID = &id
		}
		if err := ni.Normalize(); err != nil {
			return tokenAnswer{}, err
		}
		if _, _, err := tx.Nights.Create(ctx, u.ID, ni); err != nil {
			return tokenAnswer{}, err
		}
	}

	if pl := snap.Plan; pl != nil {
		plan, err := shiftJSON(pl.Plan, zone, n)
		if err != nil {
			return tokenAnswer{}, err
		}
		ri := store.RecommendationInput{Night: shift(pl.Night), EngineVersion: pl.EngineVersion, Plan: plan,
			Confidence: pl.Confidence, Explanation: pl.Explanation, ExplanationSource: pl.ExplanationSource}
		if err := ri.Normalize(); err != nil {
			return tokenAnswer{}, err
		}
		if _, _, err := tx.Recommendations.Create(ctx, u.ID, ri); err != nil {
			return tokenAnswer{}, err
		}
	}

	// Active, with no tokens: the page shows them connected because the user
	// is a demo user, and the schedulers list only connections with a token.
	for _, provider := range []string{"oura", "gcal"} {
		if _, err := tx.Tokens.Connect(ctx, u.ID, provider, nil, nil, store.SealedTokens{}); err != nil {
			return tokenAnswer{}, err
		}
	}

	tok, hash, err := auth.NewAPIToken()
	if err != nil {
		return tokenAnswer{}, err
	}
	if _, err := tx.APITokens.Create(ctx, store.APITokenInput{UserID: u.ID, Name: "demo"}, hash); err != nil {
		return tokenAnswer{}, err
	}
	// expires_at is advice for the page: clean-up deletes the user, and so
	// the token, at the first run after this.
	return tokenAnswer{Token: tok, UserID: u.ID,
		ExpiresAt: u.CreatedAt.Add(demoLife).UTC().Format(time.RFC3339Nano)}, nil
}

// demoShift is a demo user's N: the day created falls on in zone, minus the
// snapshot's newest night, in whole days. So last night is the newest night.
func demoShift(created time.Time, zone *time.Location, newest string) (int, error) {
	nn, err := time.Parse(time.DateOnly, newest)
	if err != nil {
		return 0, errDemoSnapshot
	}
	l := created.In(zone)
	today := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
	return int(today.Sub(nn).Round(time.Hour).Hours() / 24), nil
}

// shiftJSON shifts every date and time in a JSON value by n days. Numbers
// stay as written (UseNumber), so a document keeps its exact values.
func shiftJSON(raw json.RawMessage, zone *time.Location, n int) (json.RawMessage, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, errDemoSnapshot
	}
	return json.Marshal(demo.Shift(v, zone, n))
}

// demoUser reports whether userID is a demo user.
func (s *Server) demoUser(r *http.Request, userID string) (bool, error) {
	u, err := s.store.Users.Get(r.Context(), userID)
	if err != nil {
		return false, err
	}
	return u.IsDemo, nil
}

// demoAnswer answers a demo user's Connect, Refresh or Sync: it waits
// demoDelay, then writes body, and true. It writes nothing to the database
// and calls nothing outside: the rows and the active connections are there
// from the start. For any other user it writes nothing and returns false.
// It runs before the configured checks, so a server with no Oura or Google
// settings still answers a demo user. The route's owner check has run.
func (s *Server) demoAnswer(w http.ResponseWriter, r *http.Request, body any) bool {
	isDemo, err := s.demoUser(r, r.PathValue("userID"))
	if err != nil {
		writeStoreError(w, r, err)
		return true
	}
	if !isDemo {
		return false
	}
	t := time.NewTimer(demoDelay)
	defer t.Stop()
	select {
	case <-t.C:
	case <-r.Context().Done():
		return true
	}
	writeJSON(w, http.StatusOK, body)
	return true
}
