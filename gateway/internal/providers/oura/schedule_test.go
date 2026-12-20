package oura_test

import (
	"slices"
	"testing"
	"time"

	"sleepplanner/gateway/internal/providers/oura"
)

// Gates G1 to G4 of plans/oura-fewer-calls.md, moved to plans/oura-fetch-times.md
// ("Replaced, not relaxed"), and that plan's G3 to G6, G4b and G10. Fixed
// example: zone America/Toronto. The replaced tests use PLAN_AT_LOCAL 12:00,
// the latest morning time, so their morning run is a daily at 12:00 local
// (17:00Z in December), never a probe. The expected dates are copied from the
// plans, not computed here.

var schedNow = time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)

const schedTZ = "America/Toronto"

// schedMorning is MorningAt("12:00"), written out.
const schedMorning = 12 * time.Hour

// fetchMorning is MorningAt("05:00"), written out: the default PLAN_AT_LOCAL.
const fetchMorning = 5 * time.Hour

func schedAt(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func schedPtr(t time.Time) *time.Time { return &t }

func schedAgo(d time.Duration) *time.Time { return schedPtr(schedNow.Add(-d)) }

func schedDay(s string) *string { return &s }

// schedSwept is a person imported days ago whose last run was a kept daily
// that started at swept and ended on anchor.
func schedSwept(tz string, swept time.Time, anchor string) oura.PersonState {
	return oura.PersonState{
		TZ:           tz,
		ImportedAt:   schedPtr(schedAt("2026-12-10T15:00:00Z")),
		LastStarted:  schedPtr(swept),
		LastOutcome:  "ok",
		LastKept:     schedPtr(swept),
		LastFetch:    schedPtr(swept),
		LastSweep:    schedPtr(swept),
		SweepStarted: schedPtr(swept),
		SweepOutcome: "ok",
		Anchor:       schedDay(anchor),
	}
}

type schedCase struct {
	name    string
	p       oura.PersonState
	now     time.Time
	wantDue bool
	want    oura.Run // checked only when wantDue
}

func checkRun(t *testing.T, got oura.Run, due bool, tc schedCase) {
	t.Helper()
	if due != tc.wantDue {
		t.Fatalf("due = %v, want %v (run %+v)", due, tc.wantDue, got)
	}
	if !tc.wantDue {
		return
	}
	if got.Kind != tc.want.Kind {
		t.Errorf("Kind = %q, want %q", got.Kind, tc.want.Kind)
	}
	if got.From != tc.want.From {
		t.Errorf("From = %q, want %q", got.From, tc.want.From)
	}
	if got.To != tc.want.To {
		t.Errorf("To = %q, want %q", got.To, tc.want.To)
	}
	if got.KeepPartial != tc.want.KeepPartial {
		t.Errorf("KeepPartial = %v, want %v", got.KeepPartial, tc.want.KeepPartial)
	}
	if got.SleepOnly != tc.want.SleepOnly {
		t.Errorf("SleepOnly = %v, want %v", got.SleepOnly, tc.want.SleepOnly)
	}
}

func checkNextRun(t *testing.T, cases []schedCase) {
	t.Helper()
	checkNextRunAt(t, schedMorning, cases)
}

func checkNextRunAt(t *testing.T, morning time.Duration, cases []schedCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, due := oura.NextRun(tc.p, tc.now, morning)
			checkRun(t, got, due, tc)
		})
	}
}

// G3 (plans/oura-fetch-times.md): MorningAt is PLAN_AT_LOCAL itself, as time
// after local midnight.
func TestOuraMorningAt(t *testing.T) {
	for _, c := range []struct {
		in   string
		want time.Duration
	}{
		{"", 5 * time.Hour},
		{"05:00", 5 * time.Hour},
		{"5:00", 5 * time.Hour},
		{"07:15", 7*time.Hour + 15*time.Minute},
		{"01:00", time.Hour},
		{"00:00", 0},
	} {
		got, err := oura.MorningAt(c.in)
		if err != nil || got != c.want {
			t.Errorf("MorningAt(%q) = %v, %v; want %v, nil", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{"24:00", "12:60", "5", "ab:cd"} {
		if got, err := oura.MorningAt(in); err == nil {
			t.Errorf("MorningAt(%q) = %v, nil; want an error", in, got)
		}
	}
}

// One daily run a day, at the morning slot in the person's zone (12:00 local
// here, so never a probe).
func TestOuraNextRunMorning(t *testing.T) {
	yesterday := schedSwept(schedTZ, schedAt("2026-12-13T17:00:00Z"), "2026-12-13")
	utc := schedSwept("UTC", schedAt("2026-12-13T12:00:00Z"), "2026-12-13")
	fixed := schedSwept("-05:00", schedAt("2026-12-13T17:00:00Z"), "2026-12-13")
	dayBefore := schedSwept(schedTZ, schedAt("2026-12-12T17:00:00Z"), "2026-12-12")
	anchored := func(day string) oura.PersonState {
		p := dayBefore
		p.Anchor = schedDay(day)
		return p
	}
	afternoon := schedAt("2026-12-13T20:00:00Z") // 15:00 local: after the slot, before the evening

	checkNextRun(t, []schedCase{
		{
			name: "never run: import", p: oura.PersonState{TZ: schedTZ}, now: schedNow, wantDue: true,
			want: oura.Run{Kind: "import", From: "2026-06-16", To: "2026-12-13"},
		},
		{name: "swept at 17:00Z: not due at 22:00Z", p: yesterday, now: schedAt("2026-12-13T22:00:00Z")},
		{name: "swept at 17:00Z: not due next day at 16:59Z", p: yesterday, now: schedAt("2026-12-14T16:59:00Z")},
		{
			name: "swept at 17:00Z: due next day at 17:00Z", p: yesterday, now: schedAt("2026-12-14T17:00:00Z"), wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-12-01", To: "2026-12-14"},
		},
		{name: "UTC: not due at 11:59Z", p: utc, now: schedAt("2026-12-14T11:59:00Z")},
		{
			name: "UTC: due at 12:00Z", p: utc, now: schedAt("2026-12-14T12:00:00Z"), wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-12-01", To: "2026-12-14"},
		},
		{name: "-05:00: not due at 16:59Z", p: fixed, now: schedAt("2026-12-14T16:59:00Z")},
		{
			name: "-05:00: due at 17:00Z", p: fixed, now: schedAt("2026-12-14T17:00:00Z"), wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-12-01", To: "2026-12-14"},
		},
		{
			name: "swept the day before: daily now", p: dayBefore, now: afternoon, wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-11-30", To: "2026-12-13"},
		},
		{
			name: "anchor 2026-11-20: From is the anchor", p: anchored("2026-11-20"), now: afternoon, wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-11-20", To: "2026-12-13"},
		},
		{
			name: "anchor 2026-01-01: clamped to To - 180", p: anchored("2026-01-01"), now: afternoon, wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-06-16", To: "2026-12-13"},
		},
	})
}

// walkRun is one run a walk found due.
type walkRun struct {
	at  time.Time
	run oura.Run
}

// walk asks NextRun every minute from start to end, both included, and feeds
// each due run back as kept. A daily moves the sweep's fields; every run
// moves LastStarted and LastKept; a run that is not a probe (SleepOnly) moves
// LastFetch. sleepAt, when set, is called after each run is fed back, so a
// gate can make last night arrive.
func walk(t *testing.T, p oura.PersonState, morning time.Duration, start, end time.Time, sleepAt func(*oura.PersonState, time.Time)) []walkRun {
	t.Helper()
	var got []walkRun
	calls, want := 0, int(end.Sub(start)/time.Minute)+1
	for now := start; !now.After(end); now = now.Add(time.Minute) {
		calls++
		run, due := oura.NextRun(p, now, morning)
		if !due {
			continue
		}
		got = append(got, walkRun{now, run})
		at := now
		p.LastStarted, p.LastOutcome, p.LastKept = &at, "ok", &at
		if !run.SleepOnly {
			p.LastFetch = &at
		}
		if run.Kind == "daily" || run.Kind == "import" {
			p.LastSweep, p.SweepStarted, p.SweepOutcome = &at, &at, "ok"
			p.Anchor = schedDay(run.To)
			p.FailStreak = 0
		}
		if sleepAt != nil {
			sleepAt(&p, now)
		}
	}
	if calls != want {
		t.Fatalf("%d calls, want %d", calls, want)
	}
	return got
}

// walkTimes is the RFC 3339 start of every run of a kind: "probe" (SleepOnly),
// "evening" (hourly, not SleepOnly) or "daily".
func walkTimes(runs []walkRun, kind string) []string {
	var out []string
	for _, r := range runs {
		k := r.run.Kind
		switch {
		case r.run.SleepOnly:
			k = "probe"
		case k == "hourly":
			k = "evening"
		}
		if k == kind {
			out = append(out, r.at.UTC().Format(time.RFC3339))
		}
	}
	return out
}

// Walking every minute of one day, feeding each due run back as kept, gives
// exactly the evening run and the next morning's daily.
func TestOuraNextRunOncePerDay(t *testing.T) {
	p := schedSwept(schedTZ, schedAt("2026-12-13T17:00:00Z"), "2026-12-13")
	runs := walk(t, p, schedMorning, schedAt("2026-12-13T17:01:00Z"), schedAt("2026-12-14T17:00:00Z"), nil)
	if len(runs) != 2 {
		t.Fatalf("%d due runs in a day, want 2 (the evening run and the daily); runs %+v", len(runs), runs)
	}
	if got := walkTimes(runs, "evening"); !slices.Equal(got, []string{"2026-12-13T23:00:00Z"}) {
		t.Errorf("evening runs at %v, want [2026-12-13T23:00:00Z]", got)
	}
	if got := walkTimes(runs, "daily"); !slices.Equal(got, []string{"2026-12-14T17:00:00Z"}) {
		t.Errorf("dailies at %v, want [2026-12-14T17:00:00Z]", got)
	}
	if r := runs[0].run; r.From != "2026-12-11" || r.To != "2026-12-13" {
		t.Errorf("evening run %s..%s, want 2026-12-11..2026-12-13", r.From, r.To)
	}
}

// A failed sweep of today's slot retries after 10 minutes (1 h past
// keepAfter), and page runs neither end nor shorten that wait.
func TestOuraNextRunRetry(t *testing.T) {
	slot := schedAt("2026-12-14T17:00:00Z")
	failed := func(start time.Time, streak int) oura.PersonState {
		p := schedSwept(schedTZ, schedAt("2026-12-13T17:00:00Z"), "2026-12-13")
		p.LastStarted, p.LastOutcome = schedPtr(start), "failed"
		p.SweepStarted, p.SweepOutcome = schedPtr(start), "failed"
		p.FailStreak = streak
		return p
	}
	daily := oura.Run{Kind: "daily", From: "2026-12-01", To: "2026-12-14"}
	keep := daily
	keep.KeepPartial = true

	discarded := failed(slot.Add(25*time.Minute), 0)
	discarded.ImportedAt = nil
	discarded.LastOutcome, discarded.SweepOutcome = "discarded", "discarded"

	// Swept today; then a page run failed at 17:10Z.
	pageFailed := schedSwept(schedTZ, slot, "2026-12-14")
	pageFailed.LastStarted, pageFailed.LastOutcome = schedPtr(slot.Add(10*time.Minute)), "failed"

	// The sweep failed at 17:00Z; then a page run was kept at 17:05Z.
	interleaved := func(streak int) oura.PersonState {
		p := failed(slot, streak)
		p.LastStarted, p.LastOutcome = schedPtr(slot.Add(5*time.Minute)), "ok"
		p.LastKept, p.LastFetch = schedPtr(slot.Add(5*time.Minute)), schedPtr(slot.Add(5*time.Minute))
		return p
	}

	checkNextRun(t, []schedCase{
		{name: "streak 1: not due at +9m", p: failed(slot, 1), now: slot.Add(9 * time.Minute)},
		{name: "streak 1: due at +10m", p: failed(slot, 1), now: slot.Add(10 * time.Minute), wantDue: true, want: daily},
		{name: "streak 2: not due at +9m", p: failed(slot, 2), now: slot.Add(9 * time.Minute)},
		{name: "streak 2: due at +10m, keeps partial", p: failed(slot, 2), now: slot.Add(10 * time.Minute), wantDue: true, want: keep},
		{name: "streak 3: not due at +59m", p: failed(slot, 3), now: slot.Add(59 * time.Minute)},
		{name: "streak 3: due at +60m", p: failed(slot, 3), now: slot.Add(60 * time.Minute), wantDue: true, want: keep},
		{name: "failed at 16:30Z, before the slot: due at 17:00Z", p: failed(slot.Add(-30*time.Minute), 1), now: slot, wantDue: true, want: daily},
		{
			name: "discarded 5 min ago, not imported: import", p: discarded, now: slot.Add(30 * time.Minute), wantDue: true,
			want: oura.Run{Kind: "import", From: "2026-06-17", To: "2026-12-14"},
		},
		{name: "nothing owed, a page run failed 30 min ago: not due", p: pageFailed, now: slot.Add(40 * time.Minute)},
		{name: "interleaved page run: not due at 17:06Z", p: interleaved(1), now: slot.Add(6 * time.Minute)},
		{name: "interleaved page run: due at 17:10Z", p: interleaved(1), now: slot.Add(10 * time.Minute), wantDue: true, want: daily},
		{name: "interleaved page run, streak 2: due at 17:10Z, keeps partial", p: interleaved(2), now: slot.Add(10 * time.Minute), wantDue: true, want: keep},
	})
}

// A page run is due when the person was imported and no run but a probe
// started in the last 30 minutes. It never keeps partial and has no
// catch-up. G4b: a probe does not hold it back.
func TestOuraOpenRun(t *testing.T) {
	ran := func(ago time.Duration, outcome string, streak int) oura.PersonState {
		p := schedSwept(schedTZ, schedAt("2026-12-13T08:30:00Z"), "2026-12-13")
		p.LastStarted, p.LastOutcome, p.FailStreak = schedAgo(ago), outcome, streak
		p.LastFetch = schedAgo(ago)
		return p
	}
	notImported := oura.PersonState{TZ: schedTZ}
	anchored := ran(30*time.Minute, "ok", 0)
	anchored.Anchor = schedDay("2026-12-01")
	hourly := oura.Run{Kind: "hourly", From: "2026-12-11", To: "2026-12-13"}

	// G4b: a probe started at 14:50Z; the newest run that was not one, at 08:30Z.
	probed := ran(10*time.Minute, "ok", 0)
	probed.LastFetch = schedPtr(schedAt("2026-12-13T08:30:00Z"))
	// G4b guard: a page run at 14:50Z.
	paged := ran(10*time.Minute, "ok", 0)

	for _, tc := range []schedCase{
		{name: "not imported: not due", p: notImported, now: schedNow},
		{name: "last run 29 min ago: not due", p: ran(29*time.Minute, "ok", 0), now: schedNow},
		{name: "last run 30 min ago: due", p: ran(30*time.Minute, "ok", 0), now: schedNow, wantDue: true, want: hourly},
		{name: "failed, streak 2: never keeps partial", p: ran(30*time.Minute, "failed", 2), now: schedNow, wantDue: true, want: hourly},
		{name: "anchor 2026-12-01: From stays To - 2", p: anchored, now: schedNow, wantDue: true, want: hourly},
		{name: "G4b: probe at 14:50Z: due", p: probed, now: schedNow, wantDue: true, want: hourly},
		{name: "G4b: page run at 14:50Z: not due", p: paged, now: schedNow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, due := oura.OpenRun(tc.p, tc.now)
			checkRun(t, got, due, tc)
		})
	}

	want := []string{"daily_activity", "daily_readiness", "daily_sleep", "heartrate", "sleep", "workout"}
	got := slices.Sorted(slices.Values(oura.PageTypes))
	if !slices.Equal(got, want) {
		t.Errorf("PageTypes = %v (%d names), want exactly %v", oura.PageTypes, len(oura.PageTypes), want)
	}
	for _, name := range oura.PageTypes {
		if _, ok := oura.LookupType(name); !ok {
			t.Errorf("PageTypes has %q, which is not in DataTypes", name)
		}
	}
}
