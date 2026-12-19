package oura_test

import (
	"slices"
	"testing"
	"time"

	"sleepplanner/gateway/internal/providers/oura"
)

// Gates G1 to G4 of plans/oura-fewer-calls.md. They replace G1 to G4 of
// plans/oura-scheduled-sync.md, which asserted the hourly rule this plan
// removes. Fixed example from the plan: zone America/Toronto, PLAN_AT_LOCAL
// 05:00, so the morning run is at 03:30 local (08:30Z in December). The
// expected dates are copied from the plan, not computed here.

var schedNow = time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)

const schedTZ = "America/Toronto"

// schedMorning is MorningAt("05:00"), written out.
const schedMorning = 3*time.Hour + 30*time.Minute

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
}

func checkNextRun(t *testing.T, cases []schedCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, due := oura.NextRun(tc.p, tc.now, schedMorning)
			checkRun(t, got, due, tc)
		})
	}
}

// G1: PLAN_AT_LOCAL minus 90 minutes, as time after local midnight.
func TestOuraMorningAt(t *testing.T) {
	for _, c := range []struct {
		in   string
		want time.Duration
	}{
		{"", 3*time.Hour + 30*time.Minute},
		{"05:00", 3*time.Hour + 30*time.Minute},
		{"5:00", 3*time.Hour + 30*time.Minute},
		{"07:15", 5*time.Hour + 45*time.Minute},
		{"01:00", 23*time.Hour + 30*time.Minute},
		{"00:00", 22*time.Hour + 30*time.Minute},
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

// G2: one daily run a day, at the morning slot in the person's zone.
func TestOuraNextRunMorning(t *testing.T) {
	yesterday := schedSwept(schedTZ, schedAt("2026-12-13T08:30:00Z"), "2026-12-13")
	utc := schedSwept("UTC", schedAt("2026-12-13T03:30:00Z"), "2026-12-13")
	fixed := schedSwept("-05:00", schedAt("2026-12-13T08:30:00Z"), "2026-12-13")
	dayBefore := schedSwept(schedTZ, schedAt("2026-12-12T08:30:00Z"), "2026-12-12")
	anchored := func(day string) oura.PersonState {
		p := dayBefore
		p.Anchor = schedDay(day)
		return p
	}

	checkNextRun(t, []schedCase{
		{
			name: "never run: import", p: oura.PersonState{TZ: schedTZ}, now: schedNow, wantDue: true,
			want: oura.Run{Kind: "import", From: "2026-06-16", To: "2026-12-13"},
		},
		{name: "swept at 08:30Z: not due at 15:00Z", p: yesterday, now: schedNow},
		{name: "swept at 08:30Z: not due next day at 08:29Z", p: yesterday, now: schedAt("2026-12-14T08:29:00Z")},
		{
			name: "swept at 08:30Z: due next day at 08:30Z", p: yesterday, now: schedAt("2026-12-14T08:30:00Z"), wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-12-01", To: "2026-12-14"},
		},
		{name: "UTC: not due at 03:29Z", p: utc, now: schedAt("2026-12-14T03:29:00Z")},
		{
			name: "UTC: due at 03:30Z", p: utc, now: schedAt("2026-12-14T03:30:00Z"), wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-12-01", To: "2026-12-14"},
		},
		{name: "-05:00: not due at 08:29Z", p: fixed, now: schedAt("2026-12-14T08:29:00Z")},
		{
			name: "-05:00: due at 08:30Z", p: fixed, now: schedAt("2026-12-14T08:30:00Z"), wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-12-01", To: "2026-12-14"},
		},
		{
			name: "swept the day before: daily now", p: dayBefore, now: schedNow, wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-11-30", To: "2026-12-13"},
		},
		{
			name: "anchor 2026-11-20: From is the anchor", p: anchored("2026-11-20"), now: schedNow, wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-11-20", To: "2026-12-13"},
		},
		{
			name: "anchor 2026-01-01: clamped to To - 180", p: anchored("2026-01-01"), now: schedNow, wantDue: true,
			want: oura.Run{Kind: "daily", From: "2026-06-16", To: "2026-12-13"},
		},
	})
}

// G2: walking every minute of one day, feeding each due run back as kept,
// gives exactly one run.
func TestOuraNextRunOncePerDay(t *testing.T) {
	p := schedSwept(schedTZ, schedAt("2026-12-13T08:30:00Z"), "2026-12-13")
	start := schedAt("2026-12-13T08:31:00Z")
	var dueAt []time.Time
	calls := 0
	for now := start; !now.After(schedAt("2026-12-14T08:30:00Z")); now = now.Add(time.Minute) {
		calls++
		run, due := oura.NextRun(p, now, schedMorning)
		if !due {
			continue
		}
		dueAt = append(dueAt, now)
		at := now
		p.LastStarted, p.LastOutcome = &at, "ok"
		p.LastSweep, p.SweepStarted, p.SweepOutcome = &at, &at, "ok"
		p.Anchor = schedDay(run.To)
		p.FailStreak = 0
	}
	if calls != 1440 {
		t.Fatalf("%d calls, want 1440", calls)
	}
	if len(dueAt) != 1 {
		t.Errorf("%d due runs in a day, want 1 (due at %v)", len(dueAt), dueAt)
	} else if !dueAt[0].Equal(schedAt("2026-12-14T08:30:00Z")) {
		t.Errorf("due at %s, want 2026-12-14T08:30:00Z", dueAt[0].Format(time.RFC3339))
	}
}

// G3: a failed sweep retries after 30 minutes (1 h past keepAfter), and
// page runs neither end nor shorten that wait.
func TestOuraNextRunRetry(t *testing.T) {
	slot := schedAt("2026-12-14T08:30:00Z")
	failed := func(start time.Time, streak int) oura.PersonState {
		p := schedSwept(schedTZ, schedAt("2026-12-13T08:30:00Z"), "2026-12-13")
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

	// Swept today; then a page run failed at 08:40Z.
	pageFailed := schedSwept(schedTZ, slot, "2026-12-14")
	pageFailed.LastStarted, pageFailed.LastOutcome = schedPtr(slot.Add(10*time.Minute)), "failed"

	// The sweep failed at 08:30Z; then a page run was kept at 08:40Z.
	interleaved := func(streak int) oura.PersonState {
		p := failed(slot, streak)
		p.LastStarted, p.LastOutcome = schedPtr(slot.Add(10*time.Minute)), "ok"
		return p
	}

	checkNextRun(t, []schedCase{
		{name: "streak 1: not due at +29m", p: failed(slot, 1), now: slot.Add(29 * time.Minute)},
		{name: "streak 1: due at +30m", p: failed(slot, 1), now: slot.Add(30 * time.Minute), wantDue: true, want: daily},
		{name: "streak 2: due at +30m, keeps partial", p: failed(slot, 2), now: slot.Add(30 * time.Minute), wantDue: true, want: keep},
		{name: "streak 3: not due at +59m", p: failed(slot, 3), now: slot.Add(59 * time.Minute)},
		{name: "streak 3: due at +60m", p: failed(slot, 3), now: slot.Add(60 * time.Minute), wantDue: true, want: keep},
		{name: "failed at 08:00Z, before the slot: due at 08:30Z", p: failed(slot.Add(-30*time.Minute), 1), now: slot, wantDue: true, want: daily},
		{
			name: "discarded 5 min ago, not imported: import", p: discarded, now: slot.Add(30 * time.Minute), wantDue: true,
			want: oura.Run{Kind: "import", From: "2026-06-17", To: "2026-12-14"},
		},
		{name: "nothing owed, a page run failed 30 min ago: not due", p: pageFailed, now: slot.Add(40 * time.Minute)},
		{name: "interleaved page run: not due at 08:41Z", p: interleaved(1), now: slot.Add(11 * time.Minute)},
		{name: "interleaved page run: due at 09:00Z", p: interleaved(1), now: slot.Add(30 * time.Minute), wantDue: true, want: daily},
		{name: "interleaved page run, streak 2: due at 09:00Z, keeps partial", p: interleaved(2), now: slot.Add(30 * time.Minute), wantDue: true, want: keep},
	})
}

// G4: a page run is due when the person was imported and no run of any kind
// started in the last 30 minutes. It never keeps partial and has no catch-up.
func TestOuraOpenRun(t *testing.T) {
	ran := func(ago time.Duration, outcome string, streak int) oura.PersonState {
		p := schedSwept(schedTZ, schedAt("2026-12-13T08:30:00Z"), "2026-12-13")
		p.LastStarted, p.LastOutcome, p.FailStreak = schedAgo(ago), outcome, streak
		return p
	}
	notImported := oura.PersonState{TZ: schedTZ}
	anchored := ran(30*time.Minute, "ok", 0)
	anchored.Anchor = schedDay("2026-12-01")
	hourly := oura.Run{Kind: "hourly", From: "2026-12-11", To: "2026-12-13"}

	for _, tc := range []schedCase{
		{name: "not imported: not due", p: notImported, now: schedNow},
		{name: "last run 29 min ago: not due", p: ran(29*time.Minute, "ok", 0), now: schedNow},
		{name: "last run 30 min ago: due", p: ran(30*time.Minute, "ok", 0), now: schedNow, wantDue: true, want: hourly},
		{name: "failed, streak 2: never keeps partial", p: ran(30*time.Minute, "failed", 2), now: schedNow, wantDue: true, want: hourly},
		{name: "anchor 2026-12-01: From stays To - 2", p: anchored, now: schedNow, wantDue: true, want: hourly},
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
