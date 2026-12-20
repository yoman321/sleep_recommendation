package api_test

import (
	"slices"
	"testing"
	"time"
)

// Gates G8 and G9 of plans/oura-fetch-times.md: a whole day of scheduler
// passes after the import, PLAN_AT_LOCAL 05:00, zone America/Toronto, D =
// 2026-12-14. Fake Oura serves sleep as the real one does by the plan's
// evidence: only days before end_date. "Requests" are data requests with no
// next_token.

// fetchMorning is oura.MorningAt("05:00"), written out.
const fetchMorning = 5 * time.Hour

// fetchDay runs the import at t0, then a pass every 5 minutes from
// 2026-12-14T05:00Z to 2026-12-15T04:55Z (288 passes). nightAt, when not
// zero, is the pass from which fake Oura holds a long_sleep for D. It returns
// the user, the first-page requests of each pass by its time, and their total.
func fetchDay(t *testing.T, nightAt time.Time) (s *schedEnv, uid string, byPass map[time.Time][]fullReq, total, tokens int) {
	t.Helper()
	s = newSchedEnv(t)
	morning := fetchMorning
	s.morning = &morning
	uid = s.newSchedUser(t, schedTZ)
	setAllDocs(s.syncEnv, allFixtures())
	sleeps := allFixtures()["sleep"]
	serveSleepBefore(s.h, sleeps)
	s.runDueAt(t, schedT0)
	s.checkRuns(t, uid, runWant{"import", importFrom, t0To, "ok", nil, schedT0})

	byPass = map[time.Time][]fullReq{}
	passes := 0
	start, end := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC), time.Date(2026, 12, 15, 4, 55, 0, 0, time.UTC)
	for at := start; !at.After(end); at = at.Add(5 * time.Minute) {
		passes++
		if !nightAt.IsZero() && at.Equal(nightAt) {
			serveSleepBefore(s.h, append(slices.Clone(sleeps), fixtureSleepOn("sleep-d", dayTo)))
		}
		reqs, tok := s.runDueAt(t, at)
		tokens += tok
		for _, r := range reqs {
			if r.query.Get("next_token") == "" {
				byPass[at] = append(byPass[at], r)
				total++
			}
		}
	}
	if passes != 288 {
		t.Fatalf("%d passes, want 288", passes)
	}
	return s, uid, byPass, total, tokens
}

// checkProbes wants each probe pass to have made exactly one request: sleep,
// with end_date the day after D.
func checkProbes(t *testing.T, byPass map[time.Time][]fullReq, probes []time.Time) {
	t.Helper()
	for _, at := range probes {
		reqs := byPass[at]
		if len(reqs) != 1 || reqs[0].dataType != "sleep" || reqs[0].query.Get("end_date") != "2026-12-15" {
			var got []string
			for _, r := range reqs {
				got = append(got, r.dataType+" end_date="+r.query.Get("end_date"))
			}
			t.Errorf("probe at %s made %d requests %v, want 1: sleep end_date=2026-12-15", at.Format(time.RFC3339), len(reqs), got)
		}
	}
}

// probeWants are n probe rows (hourly D-1..D, ok) every 30 minutes from 10:00Z.
func probeWants(n int) ([]runWant, []time.Time) {
	var rows []runWant
	var at []time.Time
	for i := 0; i < n; i++ {
		start := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC).Add(time.Duration(i) * 30 * time.Minute)
		rows = append(rows, runWant{"hourly", t0To, dayTo, "ok", nil, start})
		at = append(at, start)
	}
	return rows, at
}

// G8: last night arrives at 14:30Z. 10 probes, the daily at 14:35Z, the
// evening run at 23:00Z: 10 + 23 + 6 = 39 requests.
func TestOuraSchedulerFetchDayNightIn(t *testing.T) {
	s, uid, byPass, total, tokens := fetchDay(t, time.Date(2026, 12, 14, 14, 30, 0, 0, time.UTC))
	if total != 39 || tokens != 0 {
		t.Errorf("%d requests and %d token calls in the day, want 39 and 0", total, tokens)
	}
	probes, probeAt := probeWants(10)
	want := append([]runWant{{"import", importFrom, t0To, "ok", nil, schedT0}}, probes...)
	want = append(want,
		runWant{"daily", dailyFrom, dayTo, "ok", nil, time.Date(2026, 12, 14, 14, 35, 0, 0, time.UTC)},
		runWant{"hourly", "2026-12-12", dayTo, "ok", nil, time.Date(2026, 12, 14, 23, 0, 0, 0, time.UTC)})
	s.checkRuns(t, uid, want...)
	checkProbes(t, byPass, probeAt)
}

// G9: last night never arrives. 14 probes, the daily at 17:00Z (12:00 local,
// the latest time), the evening run at 23:00Z: 14 + 23 + 6 = 43 requests.
func TestOuraSchedulerFetchDayNoNight(t *testing.T) {
	s, uid, byPass, total, tokens := fetchDay(t, time.Time{})
	if total != 43 || tokens != 0 {
		t.Errorf("%d requests and %d token calls in the day, want 43 and 0", total, tokens)
	}
	probes, probeAt := probeWants(14)
	want := append([]runWant{{"import", importFrom, t0To, "ok", nil, schedT0}}, probes...)
	want = append(want,
		runWant{"daily", dailyFrom, dayTo, "ok", nil, schedSlot},
		runWant{"hourly", "2026-12-12", dayTo, "ok", nil, time.Date(2026, 12, 14, 23, 0, 0, 0, time.UTC)})
	s.checkRuns(t, uid, want...)
	checkProbes(t, byPass, probeAt)
}
