package store_test

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"sleepplanner/gateway/internal/store"
)

// G7 of plans/oura-fewer-calls.md: the sweep's anchor, fail streak and last
// sweep run read import and daily rows only, so a page run (kind hourly)
// cannot move them. last_started still reads every kind.

// syncUser is an active person with an active Oura connection that holds a token.
func syncUser(t *testing.T, st *store.Store, name string) string {
	t.Helper()
	ctx := context.Background()
	u := newUser(t, st, name)
	t.Cleanup(func() { _ = st.Users.Delete(context.Background(), u.ID) })
	hash := make([]byte, 32)
	if _, err := rand.Read(hash); err != nil {
		t.Fatal(err)
	}
	if _, err := st.APITokens.Create(ctx, store.APITokenInput{UserID: u.ID, Name: "g7"}, hash); err != nil {
		t.Fatalf("APITokens.Create: %v", err)
	}
	if _, err := st.Tokens.Connect(ctx, u.ID, "oura", []string{"daily"}, nil,
		store.SealedTokens{AccessTokenEnc: []byte("sealed-access"), RefreshTokenEnc: []byte("sealed-refresh")}); err != nil {
		t.Fatalf("Tokens.Connect: %v", err)
	}
	return u.ID
}

func addRun(t *testing.T, st *store.Store, uid, kind, from, to, outcome string, started time.Time) {
	t.Helper()
	if err := st.SyncRuns.Add(context.Background(), store.SyncRun{UserID: uid, Provider: "oura", Kind: kind,
		FromDay: from, ToDay: to, Outcome: outcome, StartedAt: started, FinishedAt: started.Add(time.Minute)}); err != nil {
		t.Fatalf("SyncRuns.Add %s %s: %v", kind, outcome, err)
	}
}

func fmtTime(p *time.Time) string {
	if p == nil {
		return "null"
	}
	return p.UTC().Format(time.RFC3339)
}

func TestSyncRunsStateSweepOnly(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	a := syncUser(t, st, "g7-anchor")
	addRun(t, st, a, "daily", "2026-11-07", "2026-11-20", "ok", at("2026-11-20T08:30:00Z"))
	addRun(t, st, a, "hourly", "2026-12-11", "2026-12-13", "ok", at("2026-12-13T15:00:00Z"))
	pa, err := st.SyncRuns.State(ctx, a, "oura")
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	if pa.Anchor == nil || *pa.Anchor != "2026-11-20" {
		got := "null"
		if pa.Anchor != nil {
			got = *pa.Anchor
		}
		t.Errorf("Anchor = %s, want 2026-11-20 (the daily's to_day; a page run never moves it)", got)
	}

	b := syncUser(t, st, "g7-streak")
	addRun(t, st, b, "daily", "2026-12-01", "2026-12-14", "failed", at("2026-12-14T08:00:00Z"))
	addRun(t, st, b, "daily", "2026-12-01", "2026-12-14", "failed", at("2026-12-14T08:30:00Z"))
	addRun(t, st, b, "hourly", "2026-12-12", "2026-12-14", "ok", at("2026-12-14T08:40:00Z"))
	addRun(t, st, b, "hourly", "2026-12-12", "2026-12-14", "failed", at("2026-12-14T08:50:00Z"))
	pb, err := st.SyncRuns.State(ctx, b, "oura")
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	if pb.FailStreak != 2 {
		t.Errorf("FailStreak = %d, want 2 (two failed dailies; page runs not counted)", pb.FailStreak)
	}
	if got := fmtTime(pb.SweepStarted); got != "2026-12-14T08:30:00Z" {
		t.Errorf("SweepStarted = %s, want 2026-12-14T08:30:00Z", got)
	}
	if pb.SweepOutcome != "failed" {
		t.Errorf("SweepOutcome = %q, want \"failed\"", pb.SweepOutcome)
	}
	if got := fmtTime(pb.LastStarted); got != "2026-12-14T08:50:00Z" {
		t.Errorf("LastStarted = %s, want 2026-12-14T08:50:00Z (any kind)", got)
	}
}

// addSleep adds an Oura sleep_sessions row of sleepType for day.
func addSleep(t *testing.T, st *store.Store, uid, day, sleepType string) {
	t.Helper()
	if _, err := st.Pool.Exec(context.Background(), `INSERT INTO sleep_sessions
		(user_id, source, source_id, day, start_at, end_at, tz, sleep_type)
		VALUES ($1, 'oura', $2, $3::date, $3::date - interval '2 hours', $3::date + interval '6 hours', '-05:00', $4)`,
		uid, "g7-"+day+"-"+sleepType, day, sleepType); err != nil {
		t.Fatalf("add sleep %s %s: %v", day, sleepType, err)
	}
}

// G7 of plans/oura-fetch-times.md: SleepDay is the newest Oura long_sleep's
// day; LastKept the newest kept run of any kind; LastFetch the newest run that
// is not a probe (an hourly run over 2 dates), any outcome.
func TestSyncRunsStateFetchTimes(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	state := func(uid string) store.SyncPerson {
		t.Helper()
		p, err := st.SyncRuns.State(ctx, uid, "oura")
		if err != nil {
			t.Fatalf("State: %v", err)
		}
		return p
	}

	a := syncUser(t, st, "g7-sleep-day")
	addSleep(t, st, a, "2026-12-13", "long_sleep")
	addSleep(t, st, a, "2026-12-14", "sleep")
	if p := state(a); p.SleepDay == nil || *p.SleepDay != "2026-12-13" {
		got := "null"
		if p.SleepDay != nil {
			got = *p.SleepDay
		}
		t.Errorf("SleepDay = %s, want 2026-12-13 (the newest long_sleep; a short sleep never counts)", got)
	}

	b := syncUser(t, st, "g7-last-kept")
	addRun(t, st, b, "hourly", "2026-12-12", "2026-12-14", "ok", at("2026-12-14T09:00:00Z"))
	addRun(t, st, b, "daily", "2026-12-01", "2026-12-14", "failed", at("2026-12-14T10:00:00Z"))
	if got := fmtTime(state(b).LastKept); got != "2026-12-14T09:00:00Z" {
		t.Errorf("LastKept = %s, want 2026-12-14T09:00:00Z (a failed run is not kept)", got)
	}

	c := syncUser(t, st, "g7-last-fetch")
	addRun(t, st, c, "hourly", "2026-12-12", "2026-12-14", "ok", at("2026-12-14T09:00:00Z"))
	addRun(t, st, c, "hourly", "2026-12-13", "2026-12-14", "ok", at("2026-12-14T10:00:00Z"))
	pc := state(c)
	if got := fmtTime(pc.LastFetch); got != "2026-12-14T09:00:00Z" {
		t.Errorf("LastFetch = %s, want 2026-12-14T09:00:00Z (the page run; a probe never counts)", got)
	}
	if got := fmtTime(pc.LastStarted); got != "2026-12-14T10:00:00Z" {
		t.Errorf("LastStarted = %s, want 2026-12-14T10:00:00Z (any kind)", got)
	}
}
