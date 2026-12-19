# Plan: fewer Oura calls (oura-fewer-calls)

_Status: draft 2026-12-18._ Asked by the user, 2026-12-18: "add also this feature to lower the oura api calls". They said yes to: "One Oura fetch in the morning, before the 05:00 plan. Another fetch when the person opens the page, so steps and heart rate are fresh. No hourly timer."

## Goal

1. **The gateway calls Oura every hour for every active person** (`schedule.go`, `runEvery`). The plan needs last night once a day; the page reads only on load. About 460 requests per person per day go mostly unused.
2. **The morning plan must still get the newest sleep Oura has.** The plan reads `nights`, which the worker builds at most hourly (`worker/sleepworker/schedule.py`, `EVERY`). So the fetch must land over an hour before `PLAN_AT_LOCAL`.
3. **The page must show fresh steps, workouts and heart rate when opened**, without each reload calling Oura.

**Done when** an active person costs one 14-date run a day plus at most one short run per 30 minutes of page use, and every gate below passes.

Requests per person per day. First pages only; not counted: `next_token` pages, token refreshes, retries after failures.

| Run | Types | Requests |
|---|---|---|
| import (181 dates) | 19 | 17 + 2×27 windows = 71 |
| daily (14 dates) | 19 | 17 + 2×3 = 23 |
| hourly today (3 dates) | 19 | 17 + 2×1 = 19 |
| page run (3 dates) | 6 | 5 + 1 = 6 |

Before: 1 daily + 23 hourly = **460**. After: never opens the page **23** (−95%); 3 opens a day **41** (−91%); worst, a page run every 30 min, 23 + 48×6 = **311** (−32%).

## Design

### 1. One morning run (`internal/providers/oura/schedule.go`)

- `MorningAt(planAt string) (time.Duration, error)`: parses `PLAN_AT_LOCAL` as the worker does (`H:MM`/`HH:MM`, h 0–23, m 0–59, empty = 05:00) and returns `planAt − morningLead`, mod 24 h, as time after local midnight. `morningLead = 90 * time.Minute`: one worker build gap (60 min), plus the run, plus a minute's tick on each side. Default 03:30.
- **Why read `PLAN_AT_LOCAL` and not a new setting:** the fetch must come before the plan. Two settings can drift; one cannot. The Makefile exports `.env` to both processes.
- `Scheduler.Morning time.Duration` (new field). `main.go` parses it in `run()`, only where the Oura scheduler starts, so the CLI never fails on it. A bad value stops the gateway: `PLAN_AT_LOCAL must be HH:MM`.
- `NextRun(p, now, morning)` replaces the hourly rule. `slot` = the newest local time at `morning` that is ≤ now, in `p.TZ` (`time.Date` in the zone, so DST is handled).
  1. **Owed?** An import is owed when `ImportedAt` is nil. Otherwise a daily is owed when `LastSweep` is nil or before `slot`. Nothing owed → not due.
  2. **Retry wait.** If the last run is `failed` and started at or after `slot`, wait `retryAfter = 30 min`. Once `FailStreak > keepAfter`, wait 1 h. So the 2nd and 3rd tries still come before the plan, and a long outage costs no more than today (≤ 1 run an hour). `discarded` goes at once, as now.
  3. Kind, range, anchor catch-up, clamp and `KeepPartial = FailStreak ≥ keepAfter` stay as they are (rules 2–6 of `plans/oura-scheduled-sync.md`). The kind is now only `import` or `daily`.
- **The 14-date sweep merges into the morning run.** One run a day either way. 14 dates cost 4 more requests than 3 and still catch late Oura edits.
- Removed: `runEvery`, `sweepEvery`, the hourly branch. A gateway that was off runs the owed daily at its first pass, reaching back to the anchor.

### 2. Anchor counts sweeps only (`internal/store/sync_runs.go`)

`syncPersonSQL`'s `anchor` subquery adds `AND r.kind IN ('import', 'daily')`, as `last_sweep` already does. **Why:** a page run ends on today. If it moved the anchor, a person back after 20 days would get only 14 days in the morning, not the whole gap (`plans/worker-scale.md`, "Coming back"). Read-only SQL; no migration.

### 3. Fetch on page open

- **New route** `POST /v1/users/{userID}/connections/oura/refresh`, through `s.handle` (token, owner checked), in `mountOura`. **Why not reuse `.../oura/sync`:** it defaults to 180 days of 19 types (71 requests), has no throttle, writes no `sync_runs` row, and its shape is fixed (`oura-scheduled-sync` invariant 16). No auth, permission or CORS change: `cors.go` already allows POST.
- The handler checks `ouraConfigured` (503) and `requireOuraConnection` (409, same bodies). Then it builds `&oura.Scheduler{Store, Client: NewOuraClient(...), RunTimeout: 20 * time.Second}` and calls `RunOpen(context.WithoutCancel(r.Context()), userID)`. It answers 200 `{"refreshed": true}` only when a run was kept (`ok` or `partial`), else `{"refreshed": false}`. No body or query is read. Store error → 500. 20 s fits under `WriteTimeout` (30 s). `WithoutCancel`: a closed tab must not undo a run half-way and leave no row, or the next reload would fetch again.
- `OpenRun(p, now) (Run, bool)`: not due if `ImportedAt` is nil (the import is the scheduler's job), or if any run started less than `openEvery = 30 * time.Minute` ago, whatever its kind or outcome. Else `Run{Kind: KindHourly, From: To−2, To}`, with no anchor catch-up, and `KeepPartial` as in `NextRun`.
- `PageTypes = sleep, workout, daily_sleep, daily_readiness, daily_activity, heartrate`. They are what the page shows: steps, workouts, heart rate, and last night once the worker builds it. `runOne` passes `PageTypes` as `names` when `run.Kind == KindHourly`, else nil. `Run` gets no slice field, so `again == run` still compiles.
- `RunOpen(ctx, userID) (kept bool, err error)`: `SyncRuns.State`; `ErrNotFound` → false, nil. Then `OpenRun`, then `runOne` with `decide = OpenRun` and `TryLock`.
- `runOne` gets a `decide func(PersonState, time.Time) (Run, bool)`, used again in `AfterLock`. `RunDue` passes `NextRun` with `s.Morning`. It returns whether the run was kept.
- `SyncOptions.TryLock bool` and `SyncRuns.TryLockPerson(ctx, userID) (bool, error)` (`SELECT pg_try_advisory_xact_lock(...)`, same key as `LockPerson`). If held: `ErrSyncStopped`, no fetch, no row. **Why:** a reload during a morning run or import answers at once and does not queue Oura calls. The scheduler and the hand route still wait, as now.
- **Kind name:** page runs are stored as `hourly`, the existing 3-date kind, so no migration touches the CHECK. The comment on `KindHourly` changes to "a short run of PageTypes, on page open".

### 4. The page (`web/`)

- `api.ts`: `ouraRefresh(me): Promise<boolean>` → `call("POST", .../connections/oura/refresh, {token: true})`. It returns `body.refreshed === true`. Any `ApiError` → false (a 401 has already signed out in `call`).
- `refreshThen(api, me, onFresh)` in `api.ts`: calls `ouraRefresh` once, and calls `onFresh` once if it gave true.
- `Dashboard.tsx`: a `fresh` counter. An effect on `[me.id, day]` runs `refreshThen(api, me, () => live && setFresh(n => n + 1))`. `steps`, `workouts`, `hr` and `last` add `fresh` to their deps, so they read again once after a kept run. `tonight` does not. Old data stays shown until the new data comes. No polling.

## Invariants this keeps

- Core rows upserted on `(user_id, source, source_id)`; fetching twice changes nothing (G8c).
- Every route but the listed public ones needs a Bearer token; the new one uses `s.handle` (G9). The gateway stays on `127.0.0.1`.
- Request logs: method, route pattern, status, duration only. Run logs: kind, outcome, failed types, no user id or token (G10).
- OAuth tokens never logged or returned. `raw_payloads` append-only. Inactive people (14 days) get no fetch: `Due` and `State` keep the filter.
- The web token stays in `sessionStorage`; every call goes through `createApi`.

## Gates

Fixed example: zone America/Toronto, `PLAN_AT_LOCAL` 05:00 → `Morning` 3h30m (08:30Z in December), import at t0 = 2026-12-13T15:00Z. "Requests" means fake-Oura data requests with no `next_token`.

**Replaced, not relaxed** (they assert the hourly rule this plan removes). `oura/schedule_test.go` G1–G4 → G1–G4 below. `api/oura_sched_test.go` scenarios G12, G14, G15, G16, G19 get new times: the hourly steps become the morning daily at 2026-12-14T08:30Z, and failed retries come at +30 min (G14: tries at t0, t0+30m, t0+60m = partial; t0+29m not due). Their row, range, count and log checks stay. `newSchedEnv.scheduler()` sets `Morning: 3h30m`.

- **G1** unit `oura/schedule_test.go`, `MorningAt`: "" and "05:00" → 3h30m; "5:00" → 3h30m; "07:15" → 5h45m; "01:00" → 23h30m; "00:00" → 22h30m. Errors: "24:00", "12:60", "5", "ab:cd".
- **G2** unit, `NextRun`: never run → import 2026-06-16..2026-12-13. Imported with `LastSweep` 2026-12-13T08:30Z: not due at 15:00Z or at 2026-12-14T08:29Z; due at 08:30Z, daily 2026-12-01..2026-12-14. Walking every minute from 2026-12-13T08:31Z to 2026-12-14T08:30Z (1440 calls), feeding each due run back as kept: exactly 1 due. UTC person: due at 03:30Z, not 03:29Z. Fixed "-05:00": 08:30Z. `LastSweep` 2026-12-12T08:30Z at 2026-12-13T15:00Z → daily 2026-11-30..2026-12-13. Anchor 2026-11-20 → From 2026-11-20. Anchor 2026-01-01 → 2026-06-16.
- **G3** unit, retries (slot 2026-12-14T08:30Z, last run failed at 08:30Z). Streak 1: +29m not due, +30m due with `KeepPartial` false. Streak 2: +30m due with `KeepPartial` true. Streak 3: +59m not due, +60m due. Failed at 08:00Z (before the slot): due at 08:30Z. Discarded 5 min ago with `ImportedAt` nil: import due. Nothing owed and a page run failed 30 min ago: not due.
- **G4** unit, `OpenRun` at 2026-12-13T15:00Z: `ImportedAt` nil → not due. Last run 29 min ago → not due. 30 min ago → hourly 2026-12-11..2026-12-13. Failed, streak 2 → `KeepPartial` true. Anchor 2026-12-01 → From stays 2026-12-11. `PageTypes` is exactly those 6 names, each in `DataTypes`.
- **G5** db, `oura_sched_test.go`: import at t0, then a pass every 5 min from t0+5m to t0+24h (288 passes). Exactly **23** requests (each of 17 types once; `heartrate` and `ring_battery_level` 3 each); 0 token calls. `sync_runs` = import, then daily 2026-12-01..2026-12-14 ok, started 2026-12-14T08:30Z. Data table counts unchanged after the import. Today's code makes ~23 runs, so this fails.
- **G6** db: `Morning = MorningAt("07:00")` → no run in passes before 10:30Z; the daily starts at 2026-12-14T10:30Z.
- **G7** db, store: rows daily ok `to_day` 2026-11-20 and hourly ok `to_day` 2026-12-13 (later). `State.Anchor` = "2026-11-20".
- **G8** db, new `oura_refresh_test.go`, real clock, `imported_at = now()`, a daily row started `now() − 31 min`:
  a. POST with the token → 200, body exactly `{"refreshed":true}`; **6** requests, types = `PageTypes`; date types ask today−2..today in the zone; 1 new row, hourly ok.
  b. Again at once → `{"refreshed":false}`, 0 requests, 0 token calls, still 2 rows.
  c. Move the rows 31 min back, POST → true, 6 requests; data table counts equal those after (a).
  d. `imported_at` null → false, 0 requests.
  e. Another connection holds the person's lock → answers in under 3 s, false, 0 requests, no new row.
  f. Revoked → 409 `oura_reconnect_needed`, 0 requests. Server without Oura config → 503 `not_configured`.
  g. Fake 500 on `sleep` → `{"refreshed":false}`, 1 new row, hourly failed `[sleep]`, data tables unchanged.
- **G9** db, `auth_test.go`: `userRoutes` adds the route, 48 → **49**. Each answers 401 with no token and changes no row; another person's token → 404 as the other routes.
- **G10** db, logs of G8a and G8g: no user id, access token or client secret. Exactly 2 lines with kind and outcome: `[hourly ok, hourly failed]`. The request line shows the route pattern, not the id.
- **G11** web, `tests/api.test.ts`. `ouraRefresh`: 1 fetch, POST to `<base>/v1/users/u1/connections/oura/refresh`, Bearer header, no body. `{"refreshed":true}` → true; false → false. 409, 503 or a network error → false, `onLoggedOut` 0 times. 401 → false, `onLoggedOut` 1 time. `refreshThen`: 1 `ouraRefresh` call; `onFresh` called 1 time on true, 0 on false, 0 on reject.

## Assumptions

- **A1** `morningLead` 90 min, so 03:30 by default. The run gets what Oura has then. Today an hourly run also picks up a night synced between 03:30 and 05:00; after this change, that night comes with a page open or the next morning. The user chose this trade.
- **A2** `openEvery` 30 min. Even the worst case stays under today's count (311 vs 460).
- **A3** Page runs reuse kind `hourly`, so there is no migration. The rename goes to `BACKLOG.md`.
- **A4** A page run fetches only `PageTypes`. The morning daily still fetches all 19.
- **A5** The route runs even with `OURA_SCHEDULER=off`, like the hand route.
- **A6** `last` (night detail) may not change on the re-read: `nights` waits for the worker's next build. It shows on a later load.

## Out of scope (to `BACKLOG.md`)

- Google Calendar's 15-minute fetch (`internal/providers/gcal/schedule.go`).
- Worker plan code and night-build timing (`one-plan-a-day` owns the plan; a build right after a fetch would allow a shorter lead).
- Oura webhooks instead of fetching.
- Renaming kind `hourly`. The hand route `.../oura/sync` stays unchanged.

## Order of work

1. Gates G1–G11 and the replaced old gates, one commit. Run them and see them fail on numbers.
2. Store: anchor SQL, `TryLockPerson`.
3. `oura`: `MorningAt`, `NextRun`, `OpenRun`, `PageTypes`, `Scheduler.Morning`, `runOne(decide)`, `RunOpen`, `SyncOptions.TryLock`.
4. API route, the `server.go` doc comment, `main.go` wiring.
5. Web: `ouraRefresh`, `refreshThen`, `Dashboard.tsx`.
6. Docs: README "Oura sync runs by itself" and the `sync_runs` kinds; `.env.example` (`OURA_SCHEDULER` comment; `PLAN_AT_LOCAL` is read by the gateway too); `docs/project.md` Stack; `BACKLOG.md`. `one-plan-a-day` may touch the same doc lines (`PLAN_AT_LOCAL`): on merge, keep both. It owns no file this plan edits.
7. `make test-full`, `vet`, `lint`, `build`.

## Open questions

None. No auth, money, dependency, data-loss or `docs/project.md` invariant change.
