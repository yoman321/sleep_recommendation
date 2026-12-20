# Plan: two fetch times a day (oura-fetch-times)

_Status: frozen 2026-12-20._ Asked by the user, 2026-12-20: "basically every user should then have a data fetch 2 times a day, once at 6pm to help plan next day, and once at 5 am to plan the current day, is that something we do already?" Told no, they said "Yes, plan it" to: 1. fix the date bug first; 2. morning: fetch and plan once last night's sleep is in, with a latest time; 3. evening 18:00: fetch today's workouts, naps and calendar, re-plan tonight only if something changed.

## Goal

1. `syncType` (`oura/sync.go`) sends `end_date = to = Today(tz, now)`. Real data: the `sleep` row for day X came only from a fetch with `to` = X+1, so no fetch sees last night the same day.
2. The 05:00 plan comes before the wake (~08:40–10:10 for the user). With one model answer a night, it never sees last night.
3. Nothing fetches in the evening.

## Design

Zone America/Toronto (UTC−5 in December). D = today, local. Naming stays: on day D the plan is for night D+1 ("tonight"). Last night is the `nights` row with `day` = D. Every clock time here (05:00, 12:00, 12:30, 18:00, 18:30) is wall-clock in the person's zone. The gateway builds it with `time.Date` in `Zone(tz)`, as `morningSlot` does. The worker builds it with `zones.zone` and `datetime.combine`, as `in_batch_window` does. It is never midnight plus a duration, so DST days and fixed offsets work.

### 1. Date fix (`sync.go`, `syncType`)

- Only `sleep` changes: it asks `end_date` = `to` + 1 day. This is the one type with proof. The other 14 date types still ask `to`. `from`, `to`, `sync_runs.to_day` and the hand route's input stay.
- A new `DataType.EndNextDay bool` marks it. It is set on `sleep` only.
- **Fallback:** if Oura answers that request with a `*StatusError` of 400 or 422, the same type is asked once more with `end_date` = `to`, which is today's request. One log line holds the type name only.
- So a refusal costs 1 more request and falls back to today's behavior. It never fails a run. Last night then arrives only after midnight, as today.
- Samples already reach `to` + 1 day + 12 h.

### 2. Morning (`oura/schedule.go`)

- `MorningAt` returns `PLAN_AT_LOCAL` itself (default 5h). `morningLead` goes. New constants: `morningLatest = 12h` and `eveningAt = 18h`. The latest time is max(Morning, 12:00).
- `PersonState`/`SyncPerson` gain three fields. They are read-only SQL in `syncPersonSQL`; no migration.
  - `SleepDay *string`: the newest `day` of an Oura `sleep_sessions` row with `sleep_type = 'long_sleep'`. This is the main-sleep rule in `nights.py`.
  - `LastKept *time.Time`: the newest kept run, any kind.
  - `LastFetch *time.Time`: the newest run that is not a probe, any outcome. A probe is `kind = 'hourly' AND to_day - from_day = 1`. Only probes span 2 dates; page and evening runs span 3.
- `OpenRun` throttles on `LastFetch`, not `LastStarted`. So a probe never blocks a page open.
- `NextRun` keeps rule 1 (owed) and rule 2 (the failed-sweep wait). Two things are new.
  - **Probe.** A daily owed for **today's** slot becomes a probe when the latest time has not come and `SleepDay` ≠ D. It runs only if no run of any kind started in the last `openEvery` (30 min). It is `Run{Kind: KindHourly, From: D−1, To: D, SleepOnly: true}`: 1 request.
  - **Daily.** When `SleepDay` = D, or at the latest time, the daily (14 dates, 19 types) runs at once. A page run that brings last night counts too. A daily owed for a past slot runs at once, as today.
- **Retry.** A failed daily of today's slot waits `latestRetry` = 10 min, not 30. So a daily that fails at 12:00 tries again at 12:10, and keeps partial at 12:20 (the 3rd try, `keepAfter`). Both come before the 12:30 plan. Past `keepAfter`, the wait is 1 h, as today. A daily for a past slot keeps the 30 min wait.
- `Run.SleepOnly bool` keeps `Run` comparable, so `again == run` still works. `runOne` fetches `["sleep"]` when it is set, else `PageTypes` for `hourly`.

### 3. Evening (`oura/schedule.go`)

This only applies when no sweep is owed. Let E = D at 18:00. The evening run is due when all of these hold:
- now ≥ E;
- `LastKept` is before E;
- no run started in the last 30 min;
- `LastStarted` is before E + 30 min.

The last rule allows at most 2 tries an evening. Every run since E has failed (`LastKept` < E). A try that starts at or after 18:30 is the last one.

The run is `Run{Kind: KindHourly, From: D−2, To: D}`. It fetches `PageTypes` (naps, workouts, scores, heart rate), all or nothing, in 6 requests. A kept page run after 18:00 counts as the evening run. After local midnight it is no longer due. There is no calendar step: Google is already fetched every 15 min.

### 4. Worker waits for last night

- `plan_schedule.due_night(..., ready=True)`. In the first-plan branch only: if not `ready` and local time < max(`plan_at`, `LATEST` = 12:30) → `None`.
- `runner._morning_ready(conn, uid, tz, now, plan_at)`, asked only while the night has no `ok`/`skipped` run. It is true in two cases:
  - No `oura` connection that is `active` with a token. Nothing will come, so plan at `PLAN_AT_LOCAL` as today.
  - A kept Oura `daily`/`import` run started at or after D's `plan_at`, and an `ok` `label_runs` row started after its `finished_at`.

  Why the sweep and not the `nights` row: a probe or page run brings `sleep` without scores, battery or workouts, and with a model planner nothing re-plans.
- **Builds follow fetches.** `schedule.State` gains two fields, both default `None`:
  - `last_fetch_finished`: the newest kept Oura run's `finished_at`, any kind;
  - `last_ok_started`: the newest `ok` label run.

  `next_run` also builds inside `EVERY` when `last_fetch_finished` is after `last_ok_started` (or there is no ok run), and the newest label run of any outcome started at least `FETCH_GAP` = 5 min ago. So a failed build is tried again 5 min later, not 1 h later. A build that keeps failing runs at most every 5 min, and only while a fetch is newer than the last ok build.

### 5. Evening re-plan

- `PLANNER=none`, or AI off: unchanged. A replan-hash change re-plans (a nap changes last night's row), within the 30-min gap and `MAX_PLANS = 2`.
- Claude, AI on, and a model already answered for the night: today, never a re-plan. New: from `EVENING_REPLAN` = 18:30 local, the normal rules allow one. It uses a new `planner.ModelAnswered`, which never calls (fallback `model_answered`, not logged as a model asked).
  - `_due`: first `model = claude and inp.ai_on and _model_planned(conn, uid, night)` (short-circuit, as today). Then `replans = not model or plan_schedule.evening_open(tz, now)`.
  - `not model` is exactly today's clause: `not (claude and ai_on) or not _model_planned`. So a fallback plan with no `model_call` (`model_error`) still re-plans with a call at any hour, as `plans/one-plan-a-day.md` K2 pins.
  - `_plan_person` uses `ModelAnswered` for any re-plan where `_model_planned` is true.

### 6. Batch

`in_batch_window` becomes [`plan_at`, max(`plan_at`, `LATEST`) + 1 h): 05:00–13:30. A waited first plan is still batched, at today's price. `BATCH_WAIT` stays.

### 7. Settings

None new. `PLAN_AT_LOCAL` keeps its name and default. It now means the earliest morning fetch and plan; both wait from then for last night.

### Oura requests per person per day

First pages only. Not counted: token refreshes and retries.

| Day | Before | After |
|---|---|---|
| no page opens, night in at 09:30 | 23 | 10 + 23 + 6 = **39** |
| night in by 05:00 | 23 | 1 + 23 + 6 = **30** |
| ring never syncs | 23 | 14 + 23 + 6 = **43** |
| 3 page opens, night in at 09:30 | 41 | **57** |
| a page run every 30 min | 311 | ≈ **311** |

## Invariants this keeps

- Upserts on `(user_id, source, source_id)`: the extra date changes nothing.
- Inactive people get nothing: `SyncRuns.Due`/`State` and `ACTIVE_SQL` are untouched.
- One model answer a night: the evening re-plan has `model_call` null. `MAX_PLANS` is unchanged. Re-plans insert rows. `ai_advice` off → `PersonOff`.
- Run logs hold no id. Missing values stay null.

## Gates

How to read these gates:
- Unit unless marked db.
- Each case not marked *guard* fails before the work, on the value in its "today" note or on the stub's return (Order 1).
- A *guard* passes before and after the work. Each one sits next to a failing case in the same test.
- Toronto, December: 05:00 local = 10:00Z, 12:00 = 17:00Z, 18:00 = 23:00Z. D = 2026-12-14.

- **G1** db `api/oura_sync_test.go`: hand route 2026-11-01..2026-12-01.
  - `sleep` asks `end_date` exactly 2026-12-02. Today: 2026-12-01.
  - Each of the other 14 date types asks exactly 2026-12-01. These are guards.
  - `oura_sync_test.go:124` and `oura_sync_all_test.go:156` become exact, not `>=`.
- **G1b** db, same file: the fake answers 400 to `sleep` when `end_date` is 2026-12-02.
  - 2 `sleep` requests: `end_date` 2026-12-02, then 2026-12-01. Today: 1.
  - `sleep` is `ok` and the route answers 200.
- **G2** db `api/oura_refresh_test.go`: the fake serves `sleep` only for `day < end_date`, with a `long_sleep` dated today. After POST refresh: 1 `sleep_sessions` row for today. Today: 0.
- **G3** `oura/schedule_test.go` `MorningAt`:
  - "" and "05:00" → 5h. Today: 3h30m.
  - "5:00" → 5h; "07:15" → 7h15m; "00:00" → 0.
  - Errors as before (guard).
- **G4** `NextRun`, Morning 5h, `LastSweep` 12-13T10:00Z, `SleepDay` 12-13:
  - 09:59Z → not due (guard).
  - 10:00Z → `{hourly 12-13..12-14 SleepOnly}`. Today: a daily.
  - `LastStarted` 10:00Z: 10:29Z → not due (today: due); 10:30Z → a probe.
  - Guards: `SleepDay` 12-14 at 14:40Z, `LastStarted` 14:39Z → daily 12-01..12-14. 17:00Z with `LastStarted` 16:50Z → daily.
  - Daily failed at 17:00Z: streak 1 → 17:09Z not due, 17:10Z daily (today: not until 17:30Z). Streak 2 at 17:10Z → `KeepPartial`.
- **G4b** `TestOuraOpenRun` at 12-13T15:00Z:
  - Probe at 14:50Z (`LastStarted` 14:50Z, `LastFetch` 08:30Z) → due, hourly 12-11..12-13. Today: not due.
  - Page run at 14:50Z (`LastStarted` = `LastFetch`) → not due (guard).
- **G5** Evening, sweep kept 14:31Z. Guards: 22:59Z, `LastKept` 23:10Z then 23:30Z, and 12-15T05:00Z → not due.
  - 23:00Z → `{hourly 12-12..12-14}`. Today: not due.
  - Failed at 23:00Z: 23:29Z not due (guard); 23:30Z due.
  - Failed at 23:00Z and at 23:30Z → not due at 12-15T00:00Z or 04:00Z (guard; pins the 2-try cap).
  - Kept page run at 22:50Z: 23:00Z not due (guard); 23:20Z due.
- **G6** Walk every minute 12-14T05:00Z..12-15T04:59Z, kept runs fed back:
  - Morning 5h, `SleepDay` never D → 14 probes, a daily at 17:00Z, an evening run at 23:00Z. Today: 1 daily at 10:00Z.
  - `SleepDay` = D from the 14:30Z probe on → 10 probes, a daily at 14:31Z, the evening run.
  - Morning 0 → 24 probes (05:00Z..16:30Z), a daily at 17:00Z, the evening run.
  - Morning 19h → 0 probes, the evening run at 23:00Z, a daily at 12-15T00:00Z. Today: no evening run.
- **G10** `NextRun`, wall-clock zones:
  - Toronto 2027-03-14 (UTC−4 from 02:00), `LastSweep` 2027-03-13T10:00Z, `SleepDay` 03-13:
    - 08:59Z → not due (guard).
    - 09:00Z → probe. Today: a daily.
    - 16:00Z, `LastStarted` 15:50Z → daily.
    - With a sweep kept at 16:00Z: 21:59Z not due; 22:00Z → evening 2027-03-12..2027-03-14. Today: not due.
  - "+10:00", sweep kept 12-13T23:00Z: 12-14T07:59Z not due; 08:00Z → evening 12-12..12-14.
  - "-08:00", sweep kept 12-14T18:00Z: 12-15T01:59Z not due; 02:00Z → evening, To 2026-12-14.
  - "Asia/Kolkata", `SleepDay` 12-13, probe at 12-14T06:00Z: 06:29Z not due (today: a daily); 06:30Z → daily 12-01..12-14.
- **G7** db `store/sync_runs_test.go` (today the stub SQL gives nil):
  - `long_sleep` 12-13 and `sleep` 12-14 → `SleepDay` "2026-12-13".
  - Kept 09:00Z and failed 10:00Z → `LastKept` 09:00Z.
  - Page hourly 12-12..12-14 at 09:00Z and probe hourly 12-13..12-14 at 10:00Z → `LastFetch` 09:00Z, `LastStarted` 10:00Z.
- **G8** db `api/oura_sched_test.go`. After the import, a pass every 5 min, 12-14T05:00Z..12-15T04:55Z. The fake adds a `long_sleep` for D at 14:30Z.
  - **39** requests, 0 token calls. Today: 23.
  - 10 hourly ok rows 12-13..12-14, each 1 `sleep` request with `end_date` 2026-12-15.
  - A daily 12-01..12-14 at 14:35Z, and an hourly 12-12..12-14 at 23:00Z.
- **G9** db, as G8 with no new night: **43** requests. 14 probes, a daily at 17:00Z, the evening run at 23:00Z.
- **W1** `worker/tests/test_fetch_times.py`:
  - `due_night`, no runs, `ready=False`: 05:00 → None (today: night); 12:29 → None.
  - `due_night` guards: 12:30 → night; `ready=True` at 05:00 → night; `plan_at` 13:00, not ready, at 13:00 → night.
  - `due_night` "-05:00", not ready: 17:29Z → None; 17:30Z → night.
  - `in_batch_window` Toronto: 13:29 → T. Guards: 04:59 F, 05:00 T, 13:30 F.
  - `in_batch_window` 2027-03-14 Toronto: 17:29Z → T; 17:30Z → F.
  - `evening_open` (stub False): 18:30 → T; "+10:00" 08:30Z → T. Guards: 18:29 F, 08:29Z F.
  - `next_run`: an ok build 10 min ago and a fetch 5 min ago → recent. Fetch 15 min ago → None (guard).
  - `next_run`: an ok build 40 min ago, a fetch 5 min ago, a failed build 2 min ago → None (guard); 3 min later → recent.
- **W2** db, a connected person, `NoModel`, a fresh person per case:
  - 05:00 and 09:00 → 0 `plan_runs`. Today: 1 at 05:00.
  - A daily kept 09:30 with no later label run → 0 at 09:35. A daily started 02:00 → 0 at 09:00.
  - A daily kept 09:30 plus an ok label run → 1 plan at 09:35 (guard).
- **W3** db, connected, no data: 12:29 → 0 plans (today: 1); 12:30 → 1 (guard).
- **W4** db, claude, AI on, `batch=False`, `FakeClient(VALID, sync_reply ×3)`.
  - Guards: ready at 09:35 → 1 call, `llm`. A block on the night → 1 row at 14:30 and at 18:29.
  - 18:30 → 1 call, 2 rows. The newest is `("rules", "model_answered")` with advice `[]`. Today: 1 row.
  - Another block → 2 rows at 19:30 (guard).
- **W5** db (guard): as W4 with no change → 1 row and 1 call at 18:30 and 21:00.
- **W6** db, claude, batch on, ready at 09:35 → `batches.create` 1, 0 direct calls. Today: a direct call.
- **W7** db `run_due`:
  - Label run at T−10 min and a kept sync run at T−5 min → 1 new `label_runs` row. Today: 0.
  - No sync run → 0 (guard).
- **Guards that must still pass:** K1, a person with no Oura connection plans at 05:00. `test_one_plan_a_day.py` K2: a `model_error` plan re-plans with a call at 05:40.

**Replaced, not relaxed.** Each test below moves to the new spec in the gate commit.
- `api/oura_sched_helpers_test.go`:
  - `schedMorning` 3h30m → `MorningAt("12:00")` = 12h. With 12h, the start is the latest time, so these scenarios have no probe.
  - `schedSlot` 08:30Z → 2026-12-14T17:00Z.
  - `checkFetched`: `sleep` wants `end_date` = `to` + 1; the other date types want `to`.
- `api/oura_sched_test.go`. `TestOuraSchedulerImportThenMorning`, `FailureStreakThenKeep`, `UndoneDailyStaysDaily`, `409ThenReconnect` (slot+2 h = 19:00Z, before 18:00 local), `SecondRunner` and `Logs` get only the new slot. Their runs, ranges, counts and log lines stay.
- `TestOuraSchedulerOneRunADay`: **29** requests (was 23). It adds the 12-13 evening run at 23:00Z, hourly 12-11..12-13.
  - Asked twice: `sleep`, `workout`, `daily_sleep`, `daily_readiness`, `daily_activity`.
  - `heartrate` 4 times, `ring_battery_level` 3, every other type once.
  - Rows: import, then that hourly, then the daily at 12-14T17:00Z.
- `TestOuraSchedulerMorningFollowsPlanAt`: `MorningAt("07:00")` = 7h. No request before 12:00Z. At 12:00Z, one probe: hourly 12-13..12-14, 1 `sleep` request, `end_date` 2026-12-15.
- `api/oura_refresh_test.go` `checkPageRun` (line 111): `sleep` wants `to` + 1; the others want `to`.
- `providers/oura/schedule_test.go`:
  - `schedMorning` (line 22) 3h30m → 12h. Every 08:30Z → 17:00Z. The UTC person's 03:30Z → 12:00Z; "-05:00" 08:30Z → 17:00Z. Expected dates stay.
  - `schedSwept` also sets `LastKept`. `TestOuraMorningAt` → G3.
  - `TestOuraNextRunMorning`: only the times move.
  - `TestOuraNextRunOncePerDay`: the walk 12-13T17:01Z..12-14T17:00Z gives 2 runs, the evening at 12-13T23:00Z and the daily at 12-14T17:00Z. The feed-back sets `LastKept`/`LastStarted` for `hourly` and the sweep fields for the daily.
  - `TestOuraNextRunRetry`: with today's slot, streaks 1 and 2 wait 10 min (+9 not due, +10 due). Streak 3 still waits 1 h. The interleaved page run moves to +5 (not due at +6, due at +10).
  - `TestOuraOpenRun`: `ran` sets `LastFetch` too; G4b's cases are added.
- `worker/tests/test_worker_scale.py` `test_g9_first_plan_outside_window_is_sync`: 06:00 → 13:30.

## Assumptions

- **A1** The repo does not settle Oura's `end_date` rule: `plans/oura-ingest.md` A5 guessed. So only `sleep`, which has proof, gets the extra day, with a fallback to `to` on 400/422 (Design 1). If Oura refuses, nothing breaks; last night just arrives after midnight, as today. `workout` and `daily_activity` may behave like `sleep`; checking them with real data goes to BACKLOG.
- **A2** "Last night is in" means an Oura `long_sleep` with `day` = D.
- **A3** Probes are stored as kind `hourly`, so no migration. `syncPersonSQL` tells them apart by their 2-date span. They never block a page open.
- **A4** Only connected people wait. With `OURA_SCHEDULER=off`, they get the plan at 12:30.
- **A5** Each kept run triggers at most one build, at least 5 min apart. That is at most ~48 a day beyond the hourly ones in the worst page-use case; about 13 on a normal day. All local.
- **A6** Today's workouts label tomorrow's night (`_workout_labels`). They change no plan today.
- **A7** The gateway and the worker read the same `PLAN_AT_LOCAL`: the Makefile exports one `.env` to both. If they differ and the gateway's is earlier, plans wait until 12:30; they still come. `PLAN_AT_LOCAL` 00:00 gives up to 24 probes. A value at or after 18:00 has no probe, and the evening run comes before the daily (G6).

## Answers

Asked 2026-12-20; the user picked each recommendation.

- **Q1** The latest morning time: "Fixed times": 12:00 (fetch) and 12:30 (plan), in each person's zone.
- **Q2** 18:00 as a setting: "Fixed times": fetch at 18:00, re-plan from 18:30.
- **Q3** The evening rule re-plan with claude: "Allow it": from 18:30, only after a change; the morning advice leaves the page for the evening; no extra model call.
- **Q4** Money: "Batch, same cost": the waited plan goes in a batch; no price change.
- **Q5** Today's workouts re-planning tonight: not asked; the planner's recommendation stands (not now; BACKLOG). A small call, logged.
- Also asked: Oura calls per person on a normal day, about 23 → 39 (a sleep-only probe every 30 min from 05:00 until the night is in, plus 18:00): "Yes, that's fine".

## Out of scope (to `BACKLOG.md`)

Google's 15-minute fetch. Probes from the person's usual wake time. Renaming kind `hourly` (and a `probe` kind). Checking `end_date` for `workout` and `daily_activity` with real data. Today's workouts in tonight's plan (Answers Q5). Oura webhooks.

## Order of work

1. One commit: the gates and the replaced tests only, plus compile-only stubs. Each stub is commented `stub for the oura-fetch-times gates`. The stubs:
   - `Run.SleepOnly`, `DataType.EndNextDay` (unset).
   - `SleepDay`, `LastKept`, `LastFetch`, with the SQL unchanged.
   - `ready=` (ignored), `evening_open` → False.
   - `last_fetch_finished`, `last_ok_started` = None.
   - `ModelAnswered`, with `NoModel`'s body.

   The stubs share the gate commit because without them the gates would fail to build, which is not a valid failure. Run every gate. Each non-guard case must fail on its number; none may fail on a build error.
2. `types.go` (`EndNextDay` on `sleep`), `sync.go` (the extra day and its fallback).
3. Store SQL, `schedule.go` (`MorningAt`, `NextRun`, `OpenRun`, `runOne`), the `main.go` comment.
4. Worker: `plan_schedule.py`, `schedule.py`, `runner.py`, `planner.py`.
5. Docs: README, `.env.example` (lines 52, 81–89), `docs/project.md` Stack, BACKLOG ("Wait for last night", "build right after a fetch").
6. `make test-full`, `vet`, `lint`, `build`. After merge, the user checks one real morning in `sync_runs`.

## Review

Round 1. Counts: 0 high, 6 medium, 5 low.

1. **medium**, Design 1 and A1. `end_date = to + 1` goes to all 15 `QueryDates` types, but the only evidence is for `sleep`. If Oura refuses an `end_date` in the future, every sweep, page run and probe of every person fails and is undone (`sync.go` `syncType` has no fallback). That is a total Oura outage, and the first real run only shows it after merge. Fix: add the day only for `sleep` (and any type with proof), or on a 400 naming `end_date` retry that type once with `to`. Add a gate that the other types still ask `to`, or that the retry happens.

2. **medium**, Design 5, `_due`. `replans = not model or plan_schedule.evening_open(tz, now)` drops today's `not _model_planned(...)` clause (`runner.py` `_due`). Read literally, with claude and AI on, a first plan that fell back (`model_error`, no `model_call`) can no longer re-plan, with or without a model call, before 18:30. Today that re-plan is allowed (`plans/one-plan-a-day.md`). It contradicts the next bullet, which keys `ModelAnswered` on `_model_planned`. Fix: `replans = not model or not _model_planned(...) or evening_open(...)`. Add a gate: claude, first plan fell back, busy block changes at 11:00 → a re-plan that calls the model.

3. **medium**, Design 2 and A3, page throttle. `OpenRun` refuses when any run started in the last 30 min, and probes start every 30 min from the slot. So a page open between 05:00 and the night arriving almost always meets a run under 30 min old, and gets no steps, workouts or heart rate. The "3 page opens → 57" row assumes they run. Probes are stored as `hourly`, so `LastStarted` cannot tell them apart. Fix: let a probe not count for `OpenRun` (for example, `OpenRun` ignores a newest run with `to_day - from_day = 1`, or `PersonState` gets `LastPageStarted`), and add a gate: probe at 10:00Z, page open at 10:10Z → a page run. Otherwise state in the plan that opens are blocked in the morning, and fix the table.

4. **medium**, Design 2/3 and Gates, time zones. Every gate uses Toronto in December. The plan does not say that 12:00 and 18:00 are wall-clock times built with `time.Date` in the zone, as `morningSlot` does. Midnight plus 12h or 18h is wrong on a DST day. No gate has a DST day (Toronto 2027-03-14 and 2026-11-01), a fixed offset (`-05:00`), a half-hour zone (+05:30), or a zone that is on another date from UTC at 18:00 (for example +10:00, where 18:00 local is 08:00Z the same UTC day, and -08:00, where it is 02:00Z the next day). The worker side (`due_night` 12:30, `evening_open` 18:30, `in_batch_window`) has no such gate either. Fix: say `time.Date` and `zones.zone` wall-clock, and add `NextRun` gates for the evening and latest edges on a spring-forward day and in the two other zones, plus `due_night` and `evening_open` gates for a fixed offset.

5. **medium**, Replaced tests. Only `OneRunADay`, `newSchedEnv`, `checkFetched` and `checkPageRun` are named. These also change: the slot moves from 08:30Z to 10:00Z, probes appear before it, and an evening run appears at 23:00Z. `oura_sched_test.go`: `TestOuraSchedulerImportThenMorning` (its 24 h walk from `schedT0` crosses 23:00Z, and it asserts "nothing until the slot"), `MorningFollowsPlanAt` (07:00 → 07:00, no longer 05:30), `FailureStreakThenKeep`, `UndoneDailyStaysDaily`, `409ThenReconnect` (`schedSlot+2h`), `SecondRunner`, `Logs`. Also `oura_refresh_test.go:111` (`e != to`), `oura_sched_helpers_test.go:45` (`schedMorning` 3h30), `providers/oura/schedule_test.go:22` and its `NextRun` tables, and `schedule_test.go` `TestOuraNextRunMorning`. `oura_sync_test.go:124` and `oura_sync_all_test.go:156` only check `>=`, so they pass before and after: tighten them to equality or they are not gates. Fix: list each test and its new expected number, or say what the fake serves so no probe or evening run occurs in it.

6. **medium**, Design 2 latest time and Design 4. The latest fetch is 12:00. A failed daily retries 30 min later (`retryAfter`), at 12:30. The worker stops waiting at 12:30. So any failure of the 12:00 daily, or a daily slower than the gap between the 12:00 run and 12:30, makes the plan without the night. With claude and a model answer, the plan is never re-planned until 18:30, and then becomes a rule plan with advice `[]`. Under batch, the prompt is sent at 12:30 with the stale data. Fix: make the worker's `LATEST` at least latest + `retryAfter` + one pass (13:00, batch window to 14:00), or retry the latest-time daily after 10 min. Add a gate: daily fails at 17:00Z → no plan at 17:30Z, a plan after the retry is kept.

7. **low**, Design 3. An evening run that fails is tried again every 30 min until midnight, with no streak wait like sweeps get (`FailStreak > keepAfter` → 1 h). In an Oura outage that is up to 12 tries of 6 requests each, per person. Fix: stop after 2 failed evening tries a day, or reuse the 1 h wait. Add it to G5.

8. **low**, Design 4. `ready` needs an `ok` label run started after the fetch's `finished_at`. A failed build writes a `label_runs` row with `started_at` newer than the fetch, so `last_fetch_finished > last_started` is false and `EVERY` (1 h) applies. One failed build then delays the plan 1 h or to 12:30, with no gate. Fix: let `next_run` ignore a failed row for the "builds follow fetches" test (or retry after 5 min), and add a W7 case.

9. **low**, A5. "At most 14 more a morning" is wrong. `next_run` builds after any kept Oura run, so every page run (up to 48 a day) also builds. Today builds are at most hourly. State the new bound (page runs plus probes plus the daily plus the evening run), or build after a page run only if it changed a `sleep_sessions` row.

10. **low**, Gates. Parts of these pass before the work exists: K1 (labelled guard), W5, W4's "1 row at 14:30 and 18:29", G4's "09:59Z → not due". The first commit also holds stubs, and AGENTS.md says gates alone. Fix: mark them guards (each next to a failing gate for the same file), and log that the compile stubs share the gate commit and why.

11. **low**, Settings. `PLAN_AT_LOCAL` is now read by two processes with different meanings (fetch start and plan start), and the gates only use 05:00 and 13:00. If the gateway and worker values differ, `ready` is never true, because the daily starts before the worker's `plan_at`, and everyone silently waits to 12:30. Also `PLAN_AT_LOCAL` of 00:00 gives 24 probes before 12:00, and one at or after 18:00 puts the evening run before the morning one. Fix: add a gate for `plan_at` 00:00 and 19:00, and either count a daily started on D at or after the earlier of the two or log a warning when no kept daily starts at or after `plan_at`.

## Decisions

1. **Applied, narrower.** True: `syncType` sets `end_date` for every `QueryDates` type, and a `400`/`422` becomes a `*StatusError` (`client.go`) with no fallback. The repo proves the bug for `sleep` only. Only `sleep` gets `end_date` = `to` + 1 now, through `DataType.EndNextDay`. On a 400/422 it asks once more with `to`. If Oura refuses, nothing fails: one more request, and today's behavior (A1). New gate G1b; G1 pins the other 14 types to `to`. `workout` and `daily_activity` go to BACKLOG.
2. **Applied another way.** The logic matched today: `model` stood for `claude and ai_on and _model_planned`, so `not model` is today's clause. But the plan never defined `model`. Design 5 now spells it out. The existing guard `test_one_plan_a_day.py` K2 (a `model_error` plan re-plans with a call) already pins the case and is named under Gates.
3. **Applied.** True: `OpenRun` reads `LastStarted`, any kind (`schedule.go`), and probes would block page opens all morning. A new `LastFetch` skips probes (2-date `hourly` rows, A3), and `OpenRun` throttles on it. New gate G4b and a G7 case. The "3 page opens" row (57) now holds.
4. **Applied.** Design now says every clock time is wall-clock, built with `time.Date` in `Zone(tz)` and `zones.zone`/`datetime.combine`. New G10 covers a spring-forward day, "+10:00", "-08:00" and "Asia/Kolkata". W1 adds "-05:00", "+10:00" and 2027-03-14 cases for `due_night`, `evening_open` and `in_batch_window`.
5. **Applied.** True: those tests depend on the 08:30Z slot. "Replaced, not relaxed" names each test and its new number. The scheduler scenarios use `MorningAt("12:00")`, so their start is the latest time: no probes, and a daily at 17:00Z. `OneRunADay` goes to 29. `MorningFollowsPlanAt` expects a probe at 12:00Z. The two `>=` checks become exact (G1).
6. **Applied another way.** True: a failed 12:00 daily retried at 12:30 races the 12:30 plan. Moving the plan to 13:00 would undo the user's answer (Q1: 12:30). Instead, a failed daily of today's slot retries after 10 min, and keeps partial on the 3rd try at 12:20, before 12:30 (Design 2). Gates are in G4; `TestOuraNextRunRetry` moves to 10 min.
7. **Applied.** An evening run is not started at or after 18:30 after a failed try, so there are at most 2 tries. It uses existing fields (Design 3). G5 adds the 2-try cap.
8. **Applied.** True: `last_started` counts failed builds. `next_run` now compares the fetch with `last_ok_started`, with a 5-min gap after any build (`FETCH_GAP`). So a failed build is retried in 5 min, never every minute. New cases in W1.
9. **Applied.** True: page runs trigger builds too. A5 states the new bound: one build per kept run, at least 5 min apart.
10. **Applied.** Gates now mark every case that passes before the work as a guard, next to a failing case in the same test. Order 1 says why the compile-only stubs share the gate commit: without them the gates would fail to build. The coordinator's rules allow it.
11. **Partly applied.** Applied: G6 adds `PLAN_AT_LOCAL` 00:00 (24 probes) and 19:00 (no probe, the evening run before the daily). A7 states both. Rejected, the code change: one `.env` feeds both processes through the Makefile, as `plans/oura-fewer-calls.md` relied on. A mismatch only delays plans to 12:30, and a per-pass warning would log every minute.
