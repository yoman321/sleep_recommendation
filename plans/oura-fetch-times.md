# Plan: two fetch times a day (oura-fetch-times)

_Status: draft 2026-12-20._ Asked by the user, 2026-12-20: "basically every user should then have a data fetch 2 times a day, once at 6pm to help plan next day, and once at 5 am to plan the current day, is that something we do already?" Told no, they said "Yes, plan it" to: 1. fix the date bug first; 2. morning: fetch and plan once last night's sleep is in, with a latest time; 3. evening 18:00: fetch today's workouts, naps and calendar, re-plan tonight only if something changed.

## Goal

1. `syncType` (`oura/sync.go`) sends `end_date = to = Today(tz, now)`. Real data: the `sleep` row for day X came only from a fetch with `to` = X+1, so no fetch sees last night the same day.
2. The 05:00 plan comes before the wake (~08:40–10:10 for the user). With one model answer a night, it never sees last night.
3. Nothing fetches in the evening.

## Design

Zone America/Toronto (UTC−5 in December). D = today, local. Naming stays: on day D the plan is for night D+1 ("tonight"). Last night is the `nights` row with `day` = D.

### 1. Date fix (`sync.go`, `syncType`)

`end_date` = `to` + 1 day for every `QueryDates` type. `from`, `to`, `sync_runs.to_day` and the hand route's input stay. Same request count. Samples already reach `to` + 1 day + 12 h.

### 2. Morning (`oura/schedule.go`)

- `MorningAt` returns `PLAN_AT_LOCAL` itself (default 5h). `morningLead` goes. New constants: `morningLatest = 12h` and `eveningAt = 18h`. The latest time is max(Morning, 12:00).
- `PersonState`/`SyncPerson` gain two fields, read-only SQL in `syncPersonSQL`, no migration:
  - `SleepDay *string`: newest `day` of an Oura `sleep_sessions` row with `sleep_type = 'long_sleep'` (the main-sleep rule in `nights.py`).
  - `LastKept *time.Time`: newest kept run of any kind.
- `NextRun` keeps rule 1 (owed) and rule 2 (failed-sweep wait). New: a daily owed for **today's** slot, before the latest time, with `SleepDay` ≠ D, becomes a **probe**. It runs only if no run started in the last `openEvery` (30 min): `Run{Kind: KindHourly, From: D−1, To: D, SleepOnly: true}`, 1 request. When `SleepDay` = D, or at the latest time, the daily (14 dates, 19 types) runs at once. A page run that brings last night counts too. A daily owed for a past slot runs at once, as today.
- `Run.SleepOnly bool` (still comparable for `again == run`). `runOne` fetches `["sleep"]` when it is set, else `PageTypes` for `hourly`.

### 3. Evening (`oura/schedule.go`)

Applies when no sweep is owed. Due when all hold: now ≥ D 18:00, `LastKept` before that, no run in the last 30 min. `Run{Kind: KindHourly, From: D−2, To: D}`: `PageTypes` (naps, workouts, scores, heart rate), all or nothing, 6 requests. A kept page run after 18:00 counts as the evening run. Not due after local midnight. No calendar step: Google is fetched every 15 min already.

### 4. Worker waits for last night

- `plan_schedule.due_night(..., ready=True)`. In the first-plan branch only: if not `ready` and local time < max(`plan_at`, `LATEST` = 12:30) → `None`.
- `runner._morning_ready(conn, uid, tz, now, plan_at)`, asked only while the night has no `ok`/`skipped` run. It is true in two cases:
  - No `oura` connection that is `active` with a token. Nothing will come, so plan at `PLAN_AT_LOCAL` as today.
  - A kept Oura `daily`/`import` run started at or after D's `plan_at`, and an `ok` `label_runs` row started after its `finished_at`.

  Why the sweep and not the `nights` row: a probe or page run brings `sleep` without scores, battery or workouts, and with a model planner nothing re-plans.
- Builds follow fetches: `schedule.State.last_fetch_finished` (newest kept Oura run's `finished_at`, default `None`). `next_run` builds when that is after `last_started`, even inside `EVERY`.

### 5. Evening re-plan

- `PLANNER=none`, or AI off: unchanged. A replan-hash change re-plans (a nap changes last night's row), within the 30-min gap and `MAX_PLANS = 2`.
- Claude, AI on, and a model already answered for the night: today, never a re-plan. New: from `EVENING_REPLAN` = 18:30 local, the normal rules allow one. It uses a new `planner.ModelAnswered`, which never calls (fallback `model_answered`, not logged as a model asked).
  - `_due`: `replans = not model or plan_schedule.evening_open(tz, now)`.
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

Unit unless marked db. 05:00 local = 10:00Z, 12:00 = 17:00Z, 18:00 = 23:00Z. D = 2026-12-14.

- **G1** db `api/oura_sync_test.go`: hand route 2026-11-01..2026-12-01. Every date type asks `end_date` exactly 2026-12-02 (today: 2026-12-01).
- **G2** db `api/oura_refresh_test.go`: the fake serves `sleep` only for `day < end_date`, with a `long_sleep` dated today. After POST refresh: 1 `sleep_sessions` row for today (today: 0).
- **G3** `oura/schedule_test.go` `MorningAt`: "" and "05:00" → 5h; "5:00" → 5h; "07:15" → 7h15m; "00:00" → 0. Errors as before.
- **G4** `NextRun`, with `LastSweep` 12-13T10:00Z and `SleepDay` 12-13:
  - 09:59Z → not due. 10:00Z → `{hourly 12-13..12-14 SleepOnly}`.
  - `LastStarted` 10:00Z: not due at 10:29Z; a probe at 10:30Z.
  - `SleepDay` 12-14 at 14:40Z, `LastStarted` 14:39Z → daily 12-01..12-14.
  - 17:00Z with `LastStarted` 16:50Z → daily.
  - Morning 13h → daily at 18:00Z, and 0 probes.
- **G5** Evening, sweep kept 14:31Z:
  - 22:59Z → not due. 23:00Z → `{hourly 12-12..12-14}`.
  - `LastKept` 23:10Z → not due at 23:30Z.
  - Failed at 23:00Z: not due at 23:29Z, due at 23:30Z.
  - Kept page run at 22:50Z: not due at 23:00Z, due at 23:20Z.
  - 12-15T05:00Z → not due.
- **G6** Walk every minute, 12-14T05:00Z..12-15T04:59Z, kept runs fed back:
  - `SleepDay` never D → 14 probes, a daily at 17:00Z, an evening run at 23:00Z.
  - `SleepDay` D from the 14:30Z probe on → 10 probes, a daily at 14:31Z, the evening run.
- **G7** db `store/sync_runs_test.go`:
  - `long_sleep` 12-13 and `sleep` 12-14 → `SleepDay` "2026-12-13".
  - Kept 09:00Z, failed 10:00Z → `LastKept` 09:00Z.
- **G8** db `api/oura_sched_test.go`. After the import, a pass every 5 min, 12-14T05:00Z..12-15T04:55Z. The fake adds a `long_sleep` for D at 14:30Z.
  - **39** requests, 0 token calls.
  - 10 hourly ok rows 12-13..12-14. Each is 1 `sleep` request with `end_date` 2026-12-15.
  - A daily 12-01..12-14 at 14:35Z, and an hourly 12-12..12-14 at 23:00Z.
  - Today: 23 requests.
- **G9** db, as G8 with no new night: **43** requests. 14 probes, a daily at 17:00Z, an evening run at 23:00Z.
- **W1** `worker/tests/test_fetch_times.py`:
  - `due_night`, no runs, `ready=False`: 05:00 and 12:29 → None; 12:30 → night. `ready=True` at 05:00 → night. `plan_at` 13:00, not ready, at 13:00 → night.
  - `in_batch_window`: 04:59 F, 05:00 T, 13:29 T, 13:30 F.
  - `evening_open`: 18:29 F, 18:30 T.
  - `next_run`: label run 10 min ago and fetch 5 min ago → recent; fetch 15 min ago → None.
- **W2** db, connected person, `NoModel`:
  - 05:00 and 09:00 → 0 `plan_runs`.
  - Daily kept at 09:30, then an ok label run → 1 plan at 09:35.
  - With no later label run → 0. Daily started 02:00 → 0 at 09:00.
- **W3** db, connected, no data: 12:29 → 0 plans; 12:30 → 1.
- **W4** db, claude, AI on, `batch=False`, `FakeClient(VALID, sync_reply ×3)`, ready at 09:35 → 1 call, `llm`.
  - A block on the night: 1 row at 14:30 and at 18:29.
  - 18:30 → 1 call, 2 rows; the newest is `("rules", "model_answered")` with advice `[]`.
  - Another block → still 2 rows at 19:30.
  - Today: 1 row at 18:30.
- **W5** db, as W4 with no change: 1 row and 1 call at 18:30 and at 21:00.
- **W6** db, claude, batch on, ready at 09:35 → `batches.create` 1 and 0 direct calls. Today: a direct call.
- **W7** db `run_due`: a label run at T−10 min and a kept sync run at T−5 min → 1 new `label_runs` row. With no sync run → 0.
- **K1** (guard): no Oura connection → the plan is at 05:00, as today.

**Replaced, not relaxed:**
- The `MorningAt`/`NextRun` tests → G3–G6.
- `newSchedEnv` gets `Morning` 5h and a `long_sleep` for 12-14, so its dailies come at 10:00Z (not 08:30Z). Retries stay +30 min.
- `TestOuraSchedulerOneRunADay` gains the 12-13 evening run: 23 → 29 requests.
- `checkFetched` and `checkPageRun` want `end_date` = `to` + 1.
- `test_g9_first_plan_outside_window_is_sync` moves from 06:00 to 13:30.

## Assumptions

- **A1** The repo does not settle Oura's `end_date` rule: `plans/oura-ingest.md` A5 guessed. One more date is safe either way. If Oura refuses a future `end_date`, the run is undone, leaving a `failed` row and losing no data. The first real run checks this.
- **A2** "Last night is in" means an Oura `long_sleep` with `day` = D.
- **A3** Probes are stored as kind `hourly`, so no migration is needed. They count for the page throttle (`OpenRun` is unchanged).
- **A4** Only connected people wait. With `OURA_SCHEDULER=off`, they get the plan at 12:30.
- **A5** Every kept run triggers one build: at most 14 more a morning, all local.
- **A6** Today's workouts label tomorrow's night (`_workout_labels`). They change no plan today.

## Answers

Asked 2026-12-20; the user picked each recommendation.

- **Q1** The latest morning time: "Fixed times": 12:00 (fetch) and 12:30 (plan), in each person's zone.
- **Q2** 18:00 as a setting: "Fixed times": fetch at 18:00, re-plan from 18:30.
- **Q3** The evening rule re-plan with claude: "Allow it": from 18:30, only after a change; the morning advice leaves the page for the evening; no extra model call.
- **Q4** Money: "Batch, same cost": the waited plan goes in a batch; no price change.
- **Q5** Today's workouts re-planning tonight: not asked; the planner's recommendation stands (not now; BACKLOG). A small call, logged.
- Also asked: Oura calls per person on a normal day, about 23 → 39 (a sleep-only probe every 30 min from 05:00 until the night is in, plus 18:00): "Yes, that's fine".

## Out of scope (to `BACKLOG.md`)

Google's 15-minute fetch. Probes from the person's usual wake time. Renaming kind `hourly`. Oura webhooks.

## Order of work

1. One commit: the gates, the replaced tests, and compile-only stubs, each commented `// stub for the oura-fetch-times gates`:
   - `Run.SleepOnly`.
   - `SleepDay` and `LastKept`, with the SQL unchanged.
   - `ready=`, which is ignored.
   - `evening_open` → False.
   - `last_fetch_finished = None`.
   - `ModelAnswered`, with `NoModel`'s body.

   Each gate must fail on a number.
2. `sync.go`.
3. Store SQL, `schedule.go`, the `main.go` comment.
4. Worker: `plan_schedule.py`, `schedule.py`, `runner.py`, `planner.py`.
5. Docs: README, `.env.example` (lines 52, 81–89), `docs/project.md` Stack, BACKLOG ("Wait for last night", "build right after a fetch").
6. `make test-full`, `vet`, `lint`, `build`. After merge, the user checks one real morning in `sync_runs`.
