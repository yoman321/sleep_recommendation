package oura_test

import (
	"slices"
	"testing"
	"time"

	"sleepplanner/gateway/internal/providers/oura"
)

// Gates G4, G5, G6 and G10 of plans/oura-fetch-times.md: the morning probe
// until last night is in, the daily at the latest time, the faster retry, and
// the 18:00 evening run. Toronto, December: 05:00 local = 10:00Z, 12:00 =
// 17:00Z, 18:00 = 23:00Z. D = 2026-12-14. Cases marked guard pass before the
// work too. Expected dates are copied from the plan.

// probeRun is the probe of D in Toronto: last night's two dates, sleep only.
var probeRun = oura.Run{Kind: "hourly", From: "2026-12-13", To: "2026-12-14", SleepOnly: true}

// dailyRun is D's daily.
var dailyRun = oura.Run{Kind: "daily", From: "2026-12-01", To: "2026-12-14"}

// eveningRun is D's evening run: the last 3 dates of the page types.
var eveningRun = oura.Run{Kind: "hourly", From: "2026-12-12", To: "2026-12-14"}

// morningPerson was swept at yesterday's 05:00 slot, and last night's sleep
// (day D) has not come: SleepDay is D-1.
func morningPerson() oura.PersonState {
	p := schedSwept(schedTZ, schedAt("2026-12-13T10:00:00Z"), "2026-12-13")
	p.SleepDay = schedDay("2026-12-13")
	return p
}

// ran is p after a run that started at at with outcome; kept runs move
// LastKept, and a run that is not a probe moves LastFetch.
func ran(p oura.PersonState, at time.Time, outcome string, probe bool) oura.PersonState {
	p.LastStarted, p.LastOutcome = schedPtr(at), outcome
	if outcome == "ok" || outcome == "partial" {
		p.LastKept = schedPtr(at)
	}
	if !probe {
		p.LastFetch = schedPtr(at)
	}
	return p
}

// G4: before the latest time, a probe every 30 minutes until last night is in.
func TestOuraNextRunProbe(t *testing.T) {
	probed := ran(morningPerson(), schedAt("2026-12-14T10:00:00Z"), "ok", true)
	nightIn := ran(morningPerson(), schedAt("2026-12-14T14:39:00Z"), "ok", true)
	nightIn.SleepDay = schedDay("2026-12-14")
	latest := ran(morningPerson(), schedAt("2026-12-14T16:50:00Z"), "ok", true)
	failedDaily := func(streak int) oura.PersonState {
		p := ran(morningPerson(), schedAt("2026-12-14T17:00:00Z"), "failed", false)
		p.SweepStarted, p.SweepOutcome, p.FailStreak = schedPtr(schedAt("2026-12-14T17:00:00Z")), "failed", streak
		return p
	}
	keep := dailyRun
	keep.KeepPartial = true

	checkNextRunAt(t, fetchMorning, []schedCase{
		{name: "guard: 09:59Z not due", p: morningPerson(), now: schedAt("2026-12-14T09:59:00Z")},
		{name: "10:00Z: a probe", p: morningPerson(), now: schedAt("2026-12-14T10:00:00Z"), wantDue: true, want: probeRun},
		{name: "probe at 10:00Z: 10:29Z not due", p: probed, now: schedAt("2026-12-14T10:29:00Z")},
		{name: "probe at 10:00Z: 10:30Z a probe", p: probed, now: schedAt("2026-12-14T10:30:00Z"), wantDue: true, want: probeRun},
		{name: "guard: night in at 14:40Z, a run at 14:39Z: daily", p: nightIn, now: schedAt("2026-12-14T14:40:00Z"), wantDue: true, want: dailyRun},
		{name: "guard: 17:00Z, a run at 16:50Z: daily", p: latest, now: schedAt("2026-12-14T17:00:00Z"), wantDue: true, want: dailyRun},
		{name: "daily failed at 17:00Z, streak 1: 17:09Z not due", p: failedDaily(1), now: schedAt("2026-12-14T17:09:00Z")},
		{name: "daily failed at 17:00Z, streak 1: 17:10Z daily", p: failedDaily(1), now: schedAt("2026-12-14T17:10:00Z"), wantDue: true, want: dailyRun},
		{name: "daily failed at 17:00Z, streak 2: 17:10Z keeps partial", p: failedDaily(2), now: schedAt("2026-12-14T17:10:00Z"), wantDue: true, want: keep},
	})
}

// G5: the evening run at 18:00 local, at most 2 tries, gone at midnight.
func TestOuraNextRunEvening(t *testing.T) {
	swept := schedSwept(schedTZ, schedAt("2026-12-14T14:31:00Z"), "2026-12-14")
	swept.SleepDay = schedDay("2026-12-14")
	failed1 := ran(swept, schedAt("2026-12-14T23:00:00Z"), "failed", false)
	failed2 := ran(failed1, schedAt("2026-12-14T23:30:00Z"), "failed", false)
	paged := ran(swept, schedAt("2026-12-14T22:50:00Z"), "ok", false)

	checkNextRunAt(t, fetchMorning, []schedCase{
		{name: "guard: 22:59Z not due", p: swept, now: schedAt("2026-12-14T22:59:00Z")},
		{name: "23:00Z: the evening run", p: swept, now: schedAt("2026-12-14T23:00:00Z"), wantDue: true, want: eveningRun},
		{name: "guard: kept at 23:10Z, not due at 23:45Z", p: ran(swept, schedAt("2026-12-14T23:10:00Z"), "ok", false), now: schedAt("2026-12-14T23:45:00Z")},
		{name: "guard: kept at 23:30Z, not due at 12-15T00:30Z", p: ran(swept, schedAt("2026-12-14T23:30:00Z"), "ok", false), now: schedAt("2026-12-15T00:30:00Z")},
		{name: "guard: never run, not due after midnight", p: swept, now: schedAt("2026-12-15T05:00:00Z")},
		{name: "guard: failed at 23:00Z, 23:29Z not due", p: failed1, now: schedAt("2026-12-14T23:29:00Z")},
		{name: "failed at 23:00Z: 23:30Z due", p: failed1, now: schedAt("2026-12-14T23:30:00Z"), wantDue: true, want: eveningRun},
		{name: "guard: failed twice, not due at 12-15T00:00Z", p: failed2, now: schedAt("2026-12-15T00:00:00Z")},
		{name: "guard: failed twice, not due at 12-15T04:00Z", p: failed2, now: schedAt("2026-12-15T04:00:00Z")},
		{name: "guard: page run kept at 22:50Z, 23:00Z not due", p: paged, now: schedAt("2026-12-14T23:00:00Z")},
		{name: "page run kept at 22:50Z: 23:20Z due", p: paged, now: schedAt("2026-12-14T23:20:00Z"), wantDue: true, want: eveningRun},
	})
}

// G6: a whole day, every minute, with the runs fed back.
func TestOuraNextRunFetchDay(t *testing.T) {
	start, end := schedAt("2026-12-14T05:00:00Z"), schedAt("2026-12-15T04:59:00Z")
	nightAt := func(after time.Time) func(*oura.PersonState, time.Time) {
		return func(p *oura.PersonState, now time.Time) {
			if !now.Before(after) {
				p.SleepDay = schedDay("2026-12-14")
			}
		}
	}
	evening := []string{"2026-12-14T23:00:00Z"}
	probeTimes := func(from string, n int) []string {
		var out []string
		at := schedAt(from)
		for i := 0; i < n; i++ {
			out = append(out, at.Add(time.Duration(i)*30*time.Minute).Format(time.RFC3339))
		}
		return out
	}
	for _, c := range []struct {
		name     string
		p        oura.PersonState
		morning  time.Duration
		sleepAt  func(*oura.PersonState, time.Time)
		probes   []string
		dailies  []string
		evenings []string
	}{
		{"05:00, night never in", morningPerson(), fetchMorning, nil,
			probeTimes("2026-12-14T10:00:00Z", 14), []string{"2026-12-14T17:00:00Z"}, evening},
		{"05:00, night in with the 14:30Z probe", morningPerson(), fetchMorning, nightAt(schedAt("2026-12-14T14:30:00Z")),
			probeTimes("2026-12-14T10:00:00Z", 10), []string{"2026-12-14T14:31:00Z"}, evening},
		{"00:00, night never in", morningPerson(), 0, nil,
			probeTimes("2026-12-14T05:00:00Z", 24), []string{"2026-12-14T17:00:00Z"}, evening},
		{"19:00", func() oura.PersonState {
			p := schedSwept(schedTZ, schedAt("2026-12-14T00:00:00Z"), "2026-12-13")
			p.SleepDay = schedDay("2026-12-13")
			return p
		}(), 19 * time.Hour, nil, nil, []string{"2026-12-15T00:00:00Z"}, evening},
	} {
		t.Run(c.name, func(t *testing.T) {
			runs := walk(t, c.p, c.morning, start, end, c.sleepAt)
			if got := walkTimes(runs, "probe"); !slices.Equal(got, c.probes) {
				t.Errorf("%d probes at %v, want %d at %v", len(got), got, len(c.probes), c.probes)
			}
			if got := walkTimes(runs, "daily"); !slices.Equal(got, c.dailies) {
				t.Errorf("dailies at %v, want %v", got, c.dailies)
			}
			if got := walkTimes(runs, "evening"); !slices.Equal(got, c.evenings) {
				t.Errorf("evening runs at %v, want %v", got, c.evenings)
			}
			for _, r := range runs {
				switch {
				case r.run.SleepOnly && (r.run.From != "2026-12-13" || r.run.To != "2026-12-14"):
					t.Errorf("probe at %s asked %s..%s, want 2026-12-13..2026-12-14", r.at.Format(time.RFC3339), r.run.From, r.run.To)
				case r.run.Kind == "hourly" && !r.run.SleepOnly && (r.run.From != "2026-12-12" || r.run.To != "2026-12-14"):
					t.Errorf("evening run at %s asked %s..%s, want 2026-12-12..2026-12-14", r.at.Format(time.RFC3339), r.run.From, r.run.To)
				}
			}
		})
	}
}

// G10: every clock time is wall-clock in the person's zone.
func TestOuraNextRunZones(t *testing.T) {
	dst := schedSwept(schedTZ, schedAt("2027-03-13T10:00:00Z"), "2027-03-13")
	dst.SleepDay = schedDay("2027-03-13")
	dstSwept := schedSwept(schedTZ, schedAt("2027-03-14T16:00:00Z"), "2027-03-14")
	east := schedSwept("+10:00", schedAt("2026-12-13T23:00:00Z"), "2026-12-14")
	west := schedSwept("-08:00", schedAt("2026-12-14T18:00:00Z"), "2026-12-14")
	kolkata := ran(func() oura.PersonState {
		p := schedSwept("Asia/Kolkata", schedAt("2026-12-12T23:30:00Z"), "2026-12-13")
		p.SleepDay = schedDay("2026-12-13")
		return p
	}(), schedAt("2026-12-14T06:00:00Z"), "ok", true)

	checkNextRunAt(t, fetchMorning, []schedCase{
		{name: "guard: Toronto 2027-03-14 08:59Z not due", p: dst, now: schedAt("2027-03-14T08:59:00Z")},
		{
			name: "Toronto 2027-03-14 09:00Z (05:00 EDT): probe", p: dst, now: schedAt("2027-03-14T09:00:00Z"), wantDue: true,
			want: oura.Run{Kind: "hourly", From: "2027-03-13", To: "2027-03-14", SleepOnly: true},
		},
		{
			name: "Toronto 2027-03-14 16:00Z (12:00 EDT), a run at 15:50Z: daily", p: ran(dst, schedAt("2027-03-14T15:50:00Z"), "ok", true),
			now: schedAt("2027-03-14T16:00:00Z"), wantDue: true, want: oura.Run{Kind: "daily", From: "2027-03-01", To: "2027-03-14"},
		},
		{name: "Toronto 2027-03-14 swept at 16:00Z: 21:59Z not due", p: dstSwept, now: schedAt("2027-03-14T21:59:00Z")},
		{
			name: "Toronto 2027-03-14 swept at 16:00Z: 22:00Z (18:00 EDT) evening", p: dstSwept, now: schedAt("2027-03-14T22:00:00Z"), wantDue: true,
			want: oura.Run{Kind: "hourly", From: "2027-03-12", To: "2027-03-14"},
		},
		{name: "+10:00: 12-14T07:59Z not due", p: east, now: schedAt("2026-12-14T07:59:00Z")},
		{name: "+10:00: 08:00Z evening", p: east, now: schedAt("2026-12-14T08:00:00Z"), wantDue: true, want: eveningRun},
		{name: "-08:00: 12-15T01:59Z not due", p: west, now: schedAt("2026-12-15T01:59:00Z")},
		{name: "-08:00: 12-15T02:00Z evening, To 2026-12-14", p: west, now: schedAt("2026-12-15T02:00:00Z"), wantDue: true, want: eveningRun},
		{name: "Asia/Kolkata, probe at 06:00Z: 06:29Z not due", p: kolkata, now: schedAt("2026-12-14T06:29:00Z")},
		{name: "Asia/Kolkata, 06:30Z (12:00 IST): daily", p: kolkata, now: schedAt("2026-12-14T06:30:00Z"), wantDue: true, want: dailyRun},
	})
}
