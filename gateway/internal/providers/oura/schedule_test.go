package oura_test

import (
	"testing"
	"time"

	"sleepplanner/gateway/internal/providers/oura"
)

// Gates G1 to G4 of plans/oura-scheduled-sync.md ("Choosing the next run
// (pure)"). Fixed example from the plan: zone America/Toronto, now
// 2026-12-13T15:00:00Z (10:00 local), so To = 2026-12-13; import From =
// 2026-06-16 (To - 180), daily From = 2026-11-30 (To - 13), hourly From =
// 2026-12-11 (To - 2). The expected dates are copied from the plan, not
// computed here.

var schedNow = time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)

const schedTZ = "America/Toronto"

func schedAgo(d time.Duration) *time.Time {
	t := schedNow.Add(-d)
	return &t
}

func schedDay(s string) *string { return &s }

// schedImported is a person whose import was kept 3 days ago, whose last kept
// sweep started 2 h ago, and whose last run (ok) started 61 min ago, ending on
// today. NextRun gives them an hourly run.
func schedImported() oura.PersonState {
	return oura.PersonState{
		TZ:          schedTZ,
		ImportedAt:  schedAgo(72 * time.Hour),
		LastStarted: schedAgo(61 * time.Minute),
		LastOutcome: "ok",
		LastSweep:   schedAgo(2 * time.Hour),
		Anchor:      schedDay("2026-12-13"),
		FailStreak:  0,
	}
}

type schedCase struct {
	name    string
	p       oura.PersonState
	now     time.Time
	wantDue bool
	want    oura.Run // checked only when wantDue
}

func checkNextRun(t *testing.T, cases []schedCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, due := oura.NextRun(tc.p, tc.now)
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
		})
	}
}

// G1 (invariants 1, 2): the kind and range of a due run.
func TestOuraNextRunKinds(t *testing.T) {
	daily := schedImported()
	daily.LastSweep = schedAgo(25 * time.Hour)

	checkNextRun(t, []schedCase{
		{
			name:    "never run, not imported: import",
			p:       oura.PersonState{TZ: schedTZ},
			now:     schedNow,
			wantDue: true,
			want:    oura.Run{Kind: "import", From: "2026-06-16", To: "2026-12-13"},
		},
		{
			name:    "imported, last sweep 25 h ago: daily",
			p:       daily,
			now:     schedNow,
			wantDue: true,
			want:    oura.Run{Kind: "daily", From: "2026-11-30", To: "2026-12-13"},
		},
		{
			name:    "imported, last sweep 2 h ago, last run 61 min ago: hourly",
			p:       schedImported(),
			now:     schedNow,
			wantDue: true,
			want:    oura.Run{Kind: "hourly", From: "2026-12-11", To: "2026-12-13"},
		},
	})
}

// G2 (invariant 3): at most one run an hour, except a person never run or
// whose last run was discarded. A failed run waits for the next hour (D6).
func TestOuraNextRunDue(t *testing.T) {
	ok59 := schedImported()
	ok59.LastStarted = schedAgo(59 * time.Minute)

	ok60 := schedImported()
	ok60.LastStarted = schedAgo(60 * time.Minute)

	failed5 := schedImported()
	failed5.LastStarted = schedAgo(5 * time.Minute)
	failed5.LastOutcome = "failed"
	failed5.FailStreak = 1

	// Discarded on 409, then reconnected: every connect clears imported_at,
	// so the run at once is an import (G16).
	discarded5 := schedImported()
	discarded5.ImportedAt = nil
	discarded5.LastStarted = schedAgo(5 * time.Minute)
	discarded5.LastOutcome = "discarded"

	checkNextRun(t, []schedCase{
		{
			name:    "never run: due",
			p:       oura.PersonState{TZ: schedTZ},
			now:     schedNow,
			wantDue: true,
			want:    oura.Run{Kind: "import", From: "2026-06-16", To: "2026-12-13"},
		},
		{
			name:    "last ok 59 min ago: not due",
			p:       ok59,
			now:     schedNow,
			wantDue: false,
		},
		{
			name:    "last ok 60 min ago: due",
			p:       ok60,
			now:     schedNow,
			wantDue: true,
			want:    oura.Run{Kind: "hourly", From: "2026-12-11", To: "2026-12-13"},
		},
		{
			name:    "last failed 5 min ago: not due",
			p:       failed5,
			now:     schedNow,
			wantDue: false,
		},
		{
			name:    "last discarded 5 min ago: due",
			p:       discarded5,
			now:     schedNow,
			wantDue: true,
			want:    oura.Run{Kind: "import", From: "2026-06-16", To: "2026-12-13"},
		},
	})
}

// G3 (invariants 1, 2): catch-up to the newest kept run's to_day, the
// 180-day clamp, and To as today in the person's zone.
func TestOuraNextRunCatchUpAndZone(t *testing.T) {
	withAnchor := func(day string) oura.PersonState {
		p := schedImported()
		p.Anchor = schedDay(day)
		return p
	}

	// Rule 4 covers daily runs too: a daily reaches back past To - 13.
	dailyBehind := schedImported()
	dailyBehind.LastSweep = schedAgo(25 * time.Hour)
	dailyBehind.Anchor = schedDay("2026-11-20")

	// 2026-12-14T03:00:00Z is 22:00 on 2026-12-13 in Toronto (EST, -05:00).
	late := time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)
	zoned := func(tz string) oura.PersonState { return oura.PersonState{TZ: tz} }

	checkNextRun(t, []schedCase{
		{
			name:    "hourly, anchor 2026-12-01: From is the anchor",
			p:       withAnchor("2026-12-01"),
			now:     schedNow,
			wantDue: true,
			want:    oura.Run{Kind: "hourly", From: "2026-12-01", To: "2026-12-13"},
		},
		{
			name:    "hourly, anchor 2026-12-12: From stays To - 2",
			p:       withAnchor("2026-12-12"),
			now:     schedNow,
			wantDue: true,
			want:    oura.Run{Kind: "hourly", From: "2026-12-11", To: "2026-12-13"},
		},
		{
			name:    "hourly, anchor 2026-01-01: clamped to To - 180",
			p:       withAnchor("2026-01-01"),
			now:     schedNow,
			wantDue: true,
			want:    oura.Run{Kind: "hourly", From: "2026-06-16", To: "2026-12-13"},
		},
		{
			name:    "daily, anchor 2026-11-20: From is the anchor",
			p:       dailyBehind,
			now:     schedNow,
			wantDue: true,
			want:    oura.Run{Kind: "daily", From: "2026-11-20", To: "2026-12-13"},
		},
		{
			name:    "zone America/Toronto at 03:00Z: To is the day before",
			p:       zoned("America/Toronto"),
			now:     late,
			wantDue: true,
			want:    oura.Run{Kind: "import", From: "2026-06-16", To: "2026-12-13"},
		},
		{
			name:    "zone UTC at 03:00Z: To is the UTC day",
			p:       zoned("UTC"),
			now:     late,
			wantDue: true,
			want:    oura.Run{Kind: "import", From: "2026-06-17", To: "2026-12-14"},
		},
		{
			name:    "fixed offset -05:00 at 03:00Z: To is the day before",
			p:       zoned("-05:00"),
			now:     late,
			wantDue: true,
			want:    oura.Run{Kind: "import", From: "2026-06-16", To: "2026-12-13"},
		},
		{
			name:    "unknown zone Not/AZone: UTC",
			p:       zoned("Not/AZone"),
			now:     late,
			wantDue: true,
			want:    oura.Run{Kind: "import", From: "2026-06-17", To: "2026-12-14"},
		},
	})
}

// G4 (invariant 6): the 3rd try in a row keeps what worked, i.e.
// KeepPartial when FailStreak >= 2.
func TestOuraNextRunKeepPartial(t *testing.T) {
	streak := func(n int) oura.PersonState {
		p := schedImported()
		p.FailStreak = n
		if n > 0 {
			p.LastOutcome = "failed"
		}
		return p
	}

	// The failing import of G14, on its 3rd try: an import still, kept partial.
	importStreak := oura.PersonState{
		TZ:          schedTZ,
		LastStarted: schedAgo(61 * time.Minute),
		LastOutcome: "failed",
		FailStreak:  2,
	}

	checkNextRun(t, []schedCase{
		{
			name: "streak 0", p: streak(0), now: schedNow, wantDue: true,
			want: oura.Run{Kind: "hourly", From: "2026-12-11", To: "2026-12-13", KeepPartial: false},
		},
		{
			name: "streak 1", p: streak(1), now: schedNow, wantDue: true,
			want: oura.Run{Kind: "hourly", From: "2026-12-11", To: "2026-12-13", KeepPartial: false},
		},
		{
			name: "streak 2", p: streak(2), now: schedNow, wantDue: true,
			want: oura.Run{Kind: "hourly", From: "2026-12-11", To: "2026-12-13", KeepPartial: true},
		},
		{
			name: "streak 3", p: streak(3), now: schedNow, wantDue: true,
			want: oura.Run{Kind: "hourly", From: "2026-12-11", To: "2026-12-13", KeepPartial: true},
		},
		{
			name: "import, streak 2", p: importStreak, now: schedNow, wantDue: true,
			want: oura.Run{Kind: "import", From: "2026-06-16", To: "2026-12-13", KeepPartial: true},
		},
	})
}
