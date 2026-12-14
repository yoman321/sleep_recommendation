# Handoff

_Last updated: 2026-12-14 (`oura-scheduled-sync` phase 5 run on the real ring; all work committed and sent as a PR)_

## Where things stand

The baseline Go gateway is in place: Postgres schema, a migration runner, and CRUD endpoints for users, connections, sleep sessions, workouts, busy blocks, daily scores, manual logs, nights and recommendations. The repo follows `AGENTS.md`. `CLAUDE.md` imports it.

Two plans:

- **`plans/oura-ingest.md`** (frozen 2026-12-12): Oura OAuth and all 19 data types. **Done.** Phases 1 to 5 built, the 10-scope change built, phase 6 run on the sandbox and the user's real ring (see "Phase 6 results").
- **`plans/oura-scheduled-sync.md`** (frozen 2026-12-13, by the user, without a Grade session): an hourly scheduler inside the gateway. **Done.** Phases 1 to 4 built and green. Phase 5 run on the real ring 2026-12-14: the import and the first hourly run were `ok`; the daily run was checked in a simulation on a copy of the data (see "Scheduled sync, phase 5 results"). The first real `daily` run is still to come (see "Next step").

Committed: everything since `c124500` (the 10-scope change, the `extapi:` fix, the scheduled-sync plan and its phases 1 to 5, the `AGENTS.md` PR rule, the docs), on branch `oura-ingest`, sent as a pull request to `main`. Not merged.

The real database `sleep_planner` has migration `0003`. The gateway is running on :8080 with the scheduler on, its log in `~/gateway-run.log`.

## Scheduled sync, phase 5 results (2026-12-14)

### Real ring (`sleep_planner`, `OURA_USE_SANDBOX=false`)

Before: migrations `0001` and `0002`, 164 raw rows, one connection, `active`, `imported_at` null. `make migrate` applied `0003`. Then `make run 2>&1 | tee -a ~/gateway-run.log`.

| Kind | From | To | Outcome | Failed types | Started (local) | Took |
| --- | --- | --- | --- | --- | --- | --- |
| `import` | 2026-06-17 | 2026-12-14 | `ok` | `{}` | 00:26:12 | 19.9 s |
| `hourly` | 2026-12-12 | 2026-12-14 | `ok` | `{}` | 01:26:12 | 5.9 s |

- `imported_at` set to 2026-12-14 00:26:32-05 by the import.
- `raw_payloads`: 164 before, 168 after the import, 170 after the hourly run. It grows only by changed documents, not by the range.
- The log has one `oura run` line per run (`kind`, `outcome`, `duration_ms`), and no WARN or ERROR lines.
- `make test-full` while the gateway ran did not touch the real database (it uses `sleep_planner_test`).

### Simulation of later runs (real Oura, copied database)

To see the daily run without waiting a day, a throwaway program ran `oura.Scheduler.RunDue` with a fake clock against `sleep_planner_sim`, a `pg_dump` copy of the real database (refresh token blanked there, so the real one could not be used up). Oura calls were real. The clock started at the import's start time (05:26:12 UTC).

| Fake clock | Run | From | To | Outcome | Wall time |
| --- | --- | --- | --- | --- | --- |
| +30 min | none (not due) | | | | |
| +61 min | `hourly` | 2026-12-12 | 2026-12-14 | `ok` | 5.4 s |
| +122 min | `hourly` | 2026-12-12 | 2026-12-14 | `ok` | 4.4 s |
| +24 h 3 min | `daily` | 2026-12-02 | 2026-12-15 | `ok` | 7.8 s |
| +25 h 4 min | `hourly` | 2026-12-13 | 2026-12-15 | `ok` | 4.1 s |

Raw rows in the copy: 168 to 170. The `sync_runs` "took" column read 0 s there, because the fake clock does not move during a run; that is the simulation, not the code. The program and the copy were deleted afterwards; the real database was unchanged (168 raw rows, 1 run, refresh token present at the time).

Not tried for real: any failure path (undone run, 3-failure keep, 409). Those are covered only by gates G5 to G19.

## Scheduled sync, phase 4 (the scheduler): built 2026-12-14

Gates (written by another session, unchanged by this one), in `gateway/internal/api/oura_sched_test.go`, helpers in `oura_sched_helpers_test.go`. Each gate makes, migrates and drops its own scratch database (`sched_scratch_<hex>`).

| Gate | Test |
| --- | --- |
| G12 | `TestOuraSchedulerImportHourlyDaily` |
| G13 | `TestOuraSchedulerSkipsLostAccess` |
| G14 | `TestOuraSchedulerFailureStreakThenKeep` |
| G15 | `TestOuraSchedulerUndoneDailyStaysDaily` |
| G16 | `TestOuraScheduler409ThenReconnect` |
| G17 | `TestOuraSchedulerHandRouteSetsNothing` |
| G18 | `TestOuraSchedulerSecondRunner` |
| G19 | `TestOuraSchedulerLogs` (G12 to G16 again as subtests, log captured) |

Before the build (seen by this session): the api test package did not compile, only for the missing name:

```
internal/api/oura_sched_helpers_test.go:170:38: undefined: oura.Scheduler
internal/api/oura_sched_helpers_test.go:186:15: undefined: oura.Scheduler
FAIL	sleepplanner/gateway/internal/api [build failed]
```

The gates session also ran them against an empty stub (`RunDue` returns nil): G12 to G16, G18 and G19 failed on their asserts.

**G17 passed before the build** with that empty stub: the hand route already set nothing. `AGENTS.md` calls that a plan defect. The user decided (2026-12-13) to keep G17 unchanged, as a regression guard, like G6 and G9.

After: all 8 pass. `make test-full` exit 0 (56 top-level tests PASS, 0 SKIP, 0 FAIL across all packages, counted with `go test -v` and `.env` loaded), `make vet` exit 0, `make lint` exit 0, `make build` exit 0.

Checked once more by this session, each with a throwaway file swapped in by `go test -overlay` (no repo file touched, all deleted):

- G18 really leans on the re-check after the lock: with `AfterLock` always saying "go on", G18 fails with 2 `sync_runs` rows and every data request sent twice.
- A pass cut by its context (shutdown) while the first data request is in flight: 0 `sync_runs` rows, 0 data rows, `imported_at` null; the next pass runs the import, `ok`.
- A commit that fails after the kept row was added (a deferred trigger on `sync_runs`): one `import` row `failed`, `failed_types` empty, 0 data rows, `imported_at` null. This found a bug in my first draft (it would have set `imported_at` for a rolled-back import); fixed before the final run.
- The real binary on a throwaway database (port 18080, Oura pointed at a closed port, Ctrl-C after 2 s): logs `oura scheduler started`, then on Ctrl-C `shutting down` and `oura scheduler stopped`, and exits. With `OURA_SCHEDULER=off`: logs `oura scheduler off (OURA_SCHEDULER=off)`, and no scheduler line after.

What the build changed:

| File | What it does now |
| --- | --- |
| `gateway/internal/providers/oura/schedule.go` | New `Scheduler{Store, Client, Now, Tick, RunTimeout}`. `Run(ctx)`: one pass at once, then one per `Tick` (default 1 min), until `ctx` ends. `RunDue(ctx) error`: one pass. `runOne`: one person, under `RunTimeout` (default 10 min), through `SyncWith`. `logRun`, `failedTypes`, and the converter `personState(store.SyncPerson) PersonState`. |
| `gateway/internal/api/oura.go` | New `Config.OuraConfigured()` (sealer, client id and secret all set) and `NewOuraClient(st, cfg) *oura.Client`: the shared client helper. The sync route and `ouraConfigured` use them. `ouraClient()` now calls a plain `ouraOAuth(OuraConfig)`. No route behavior changed. |
| `gateway/cmd/gateway/main.go` | Reads `OURA_SCHEDULER`. When Oura is configured and it is not `off`, starts `Scheduler.Run` in a goroutine with the signal context. On shutdown (or a listen error) it cancels that context and waits for the scheduler to stop. `api.NewServerWithConfig` does not start it, so tests run with no background loop. |
| `README.md` | "What exists today", the layout line, and a new section "Oura sync runs by itself": the rules, `OURA_SCHEDULER`, the log line, and `sync_runs` SQL (run against the test database: it parses). |
| `.env.example` | `OURA_SCHEDULER=`, with what it does. |
| `BACKLOG.md` | Removed "A sync that stops with 409 keeps its rows" (D5 decided it). The scheduled-sync line now points at the plan. The two "revisit with the scheduler" items stay open, with why (plan, "BACKLOG items"). New "Found while working" item: the two-gateway gap (decision 7). |

### How one run goes (`runOne`)

1. `started_at` = the Scheduler's `Now`. The duration in the log is real time.
2. `SyncWith` with the run's range, all types, `KeepPartial` from `NextRun`.
3. `AfterLock`: read `SyncRuns.State` in the transaction and call `NextRun` again at the same `started_at`. Not found (connection lost), not due, or a different run → stop, no row.
4. `BeforeCommit` (only on a run that will commit): `ok`, or `partial` when some type failed; the row goes in inside the transaction.
5. After: stopped → no row, a debug line only. Kept and committed → nothing more to write. Parent context ended → no row. Otherwise the row goes in on the pool: `discarded` for `ErrReconnectNeeded` / `ErrNotConnected`; `failed` with empty `failed_types` for any other error (timeout, lock, savepoint, commit); `failed` with the failed type names for an undone report; `failed` with empty `failed_types` when `Start` failed (no lock taken, no type tried).
6. A kept `import` → `ImportFinished` on the pool, at the run's finish time.
7. One log line.

### Phase 4 build decisions (no gate covers them)

1. **`imported_at` is the run's finish time** (`Now` after the run). The gates use a fixed clock, so they see `started_at`. With a real clock it is a few seconds later.
2. **`ImportFinished` survives shutdown.** It runs on `context.WithoutCancel(ctx)` with a 5 s limit: the data is already committed, so the import should count. If it still fails, a warning is logged and the next run is an import again (adds no rows).
3. **The re-check compares runs.** If `NextRun` under the lock gives a different `Run` than planned, the run stops with no row; the next pass (a minute later) decides again. That only happens when another runner ran the person meanwhile.
4. **`RunDue` does not sort.** `SyncRuns.Due` already orders oldest `last_started` first, never-run first (phase 1 decision 6), and says so in its doc comment.
5. **`RunDue` returns an error** only when the list cannot be read, or its context ended (`ctx.Err()`). A run's own failure is in `sync_runs` and the log. `Run` logs a pass error only when its context is still alive.
6. **Log lines and levels.** One line per run with `kind`, `outcome`, `duration_ms`, plus `failed_types` on `partial` and `failed`. Messages: `ok` → INFO `oura run`; `partial` → WARN `oura run kept with failures`; `failed` → WARN `oura run undone`; `discarded` → WARN `oura run undone: access lost`. Extra lines without `kind`: WARN `oura run could not finish` (SQLSTATE or error type only), INFO `oura run cut by shutdown; ...`, DEBUG for a stopped run. No dates are logged: G19 would read a day like `16` as a fixture health value. So in phase 5, every WARN line means a run did not fully work.
7. **Two gateways have a small gap.** An undone run writes its row after its rollback, so after the lock is let go. A second gateway can take the lock in that gap, find the person still due, and run them again. The plan puts the row there and accepts one gateway (A8); G18 covers only a kept run. In `BACKLOG.md`.
8. **`OURA_SCHEDULER`** is trimmed and compared without case: `off`, `OFF`, ` off ` all turn it off. Anything else is on.
9. **`main.go` waits for the scheduler without a limit.** Its context is cancelled first, so a run in progress stops at its next HTTP call or SQL statement. The 10 s limit is still only on the HTTP server's shutdown.
10. **A pass longer than `Tick`** drops the ticks it missed; the next pass starts right after. No pile-up.

## Scheduled sync, phase 3 (the next-run rule): built 2026-12-13

Gates (written by another session, unchanged by this one), all in `gateway/internal/providers/oura/schedule_test.go` (package `oura_test`, no database):

| Gate | Test | Subtests |
| --- | --- | --- |
| G1 | `TestOuraNextRunKinds` | 3 |
| G2 | `TestOuraNextRunDue` | 5 |
| G3 | `TestOuraNextRunCatchUpAndZone` | 8 |
| G4 | `TestOuraNextRunKeepPartial` | 5 |

Before the build (seen by this session, with `go test -overlay` swapping `schedule.go` for an empty file; no repo file touched): the test package does not compile, only for the missing names:

```
internal/providers/oura/schedule_test.go:31:27: undefined: oura.PersonState
internal/providers/oura/schedule_test.go:48:15: undefined: oura.Run
internal/providers/oura/schedule_test.go:55:21: undefined: oura.NextRun
```

After: all 4 pass, 21 subtests. `make test-full` exit 0 (48 top-level tests PASS, 0 SKIP, 0 FAIL across all packages, counted with `go test -v` and `.env` loaded), `make vet` exit 0, `make lint` exit 0, `make build` exit 0.

What the build changed:

| File | What it does now |
| --- | --- |
| `gateway/internal/providers/oura/schedule.go` (new) | `ImportDays = 180`; `KindImport/KindDaily/KindHourly`; `OutcomeOK/OutcomePartial/OutcomeFailed/OutcomeDiscarded`; `PersonState` (the plan's 7 fields, no `UserID`); `Run{Kind, From, To, KeepPartial}`; `NextRun(p, now) (Run, bool)`, pure, the plan's rules 1 to 6 in order; `Today(tz, now) time.Time` (the date in the zone, as midnight UTC); `Zone(tz) *time.Location` (the old `zoneOf`, moved as is). |
| `gateway/internal/api/oura.go` | `zoneOf` and `ouraSyncDays` removed. `parseOuraSyncQuery` now does `toDay := oura.Today(userTZ, now)` and `fromDay := toDay.AddDate(0, 0, -oura.ImportDays)`. Nothing else changed. |

### Phase 3 build decisions (no gate covers them)

1. **The route's default `from` changed in 4 hours a year, in a few zones.** The old code did `AddDate(0, 0, -180)` on a time in the person's zone. In zones whose clock jumps at midnight (`America/Santiago`, `America/Havana`), the wall time 00:xx falls in the gap on the target day, and Go moved it back to the day before: a 181-day range. The new code counts days on a UTC midnight, so it is always 180. Checked with a throwaway overlay test (deleted): every hour of 2025 and 2026 in 10 zones (`America/Toronto`, `UTC`, `-05:00`, `+14:00`, `Not/AZone`, `America/Santiago`, `Asia/Beirut`, `Australia/Lord_Howe`, `Pacific/Apia`, `America/Havana`), 175,200 cases: 175,196 give the same `from` and `to`; 4 differ, each old `from` one day earlier (e.g. Santiago at `2025-03-07T03:00Z`: old `2024-09-07`, new `2024-09-08`, `to` `2025-03-07`). `to` never differs. I kept the new rule: the plan says the route and `NextRun` share one rule, and A10 says 180 days is `To − 180`.
2. **`Kind` and `LastOutcome` are plain `string`**, with named constants, like `StatusOK` in `sync.go` and `store.SyncRun.Kind`. Phase 4 can pass them straight to `store.SyncRun`.
3. **An `Anchor` that does not parse as `YYYY-MM-DD` is ignored** (no catch-up). It comes from `to_day::text` of a `date` column, so it cannot happen.
4. **Catch-up applies only to `daily` and `hourly`**, as rule 4 says. An import's `From` is already `To − 180`, the clamp.
5. **No converter from `store.SyncPerson` yet.** Phase 4 added it (`personState` in `schedule.go`).
6. **A `LastStarted` in the future** (clock moved back) gives a negative age, so not due until an hour after that start. No gate; the plan does not say.

## Scheduled sync, phase 2 (one transaction per sync): built 2026-12-13

Gates (written by another session, unchanged by this one), all in `gateway/internal/api/oura_sync_tx_test.go`, helpers in `oura_sync_tx_helpers_test.go`:

| Gate | Test | Before the build |
| --- | --- | --- |
| G5 | `TestOuraSyncAnyFailureUndoes` (3 subtests) | FAIL |
| G6 | `TestOuraSyncRefusedScopeKeeps` | PASS (regression guard) |
| G7 | `TestOuraSync409Undoes` | FAIL |
| G8 | `TestOuraSync409FirstRunLeavesNothing` | FAIL |
| G9 | `TestOuraSyncNoSelfWait` | PASS (regression guard) |
| G10 | `TestOuraSyncDBErrorUndoes` | FAIL |
| G11 | `TestOuraSyncSamePersonLock` | FAIL |

**G6 and G9 passed before the build.** `AGENTS.md` calls that a plan defect. The user decided (2026-12-13) to keep both unchanged, as regression guards, the same as G14 in the ingest plan.

The build session saw the five fail itself: a scratch copy of `gateway/` with the old `sync.go` (from `HEAD`), run against `sleep_planner_test`, then deleted. All for the missing behavior, for example:

```
oura_sync_tx_test.go:89: types.daily_readiness = {status ok fetched 2 inserted 0 updated 1 deleted 0 raw_appended 1 rejected 0}, want inserted, updated, deleted, raw_appended all 0 (the run was undone)
oura_sync_tx_test.go:91: drd-1 readiness score = 85, want the old 80 (the changed 85 came from an undone run)
oura_sync_tx_test.go:93: last_synced_at = 2026-12-14 03:56:43.470031 +0000 UTC, want R0's 2026-12-14 03:56:40.447369 +0000 UTC unchanged (the run was undone)
oura_sync_tx_test.go:201: rows in raw_payloads: 26, want 0 (the run was undone)
oura_sync_tx_test.go:280: rows in sleep_sessions: 1, want 0 (the run was undone)
oura_sync_tx_test.go:368: B's first data request (#1) came before A's last (#13): the two syncs ran at the same time
```

After: all 7 pass. `make test-full` exit 0 (44 top-level tests PASS, 0 SKIP, 0 FAIL across all packages), `make vet` exit 0, `make lint` exit 0, `make build` exit 0. G5 takes about 21 s (real 1 s + 2 s retry waits).

What the build changed:

| File | What it does now |
| --- | --- |
| `gateway/internal/providers/oura/sync.go` | `Sync` keeps its signature and calls `SyncWith(ctx, userID, from, to, names, SyncOptions{})`. New `SyncOptions{KeepPartial, AfterLock, BeforeCommit}`, `ErrSyncStopped`, `TypeReport.undone()`, `syncTypeSaved`. `syncType`, `syncSamples`, `writeDoc` take the store to write through (the type's savepoint). |
| `gateway/internal/store/sync_runs.go` | New `SyncRuns.LockPerson(ctx, userID)`: `pg_advisory_xact_lock(7402217, hashtext(user_id))`. Class `syncLockClass` = `rawLockClass` + 1. |
| `gateway/internal/providers/oura/client.go` | Comment only: `Config.Store` must be the pool's store. |
| `BACKLOG.md` | One "Found while working" item (`syncSamples` can lose a failure). |

How `SyncWith` runs:

1. `Start` on the pool. A refresh commits on its own. `ErrReconnectNeeded` / `ErrNotConnected` → returned, no report (409 as before). A plain error → every type `failed`, nothing written, no transaction, no hook (502 as before).
2. `c.cfg.Store.InTx`. First statement: `tx.SyncRuns.LockPerson`. Then `AfterLock`, if set: `false` → `ErrSyncStopped`, an error → that error; both roll back.
3. Each type in `DataTypes` order, inside `tx.InTx` (a savepoint). A type that ends `failed` returns a private sentinel, so its savepoint rolls back; its `inserted`, `updated`, `deleted`, `raw_appended` become 0. `ErrReconnectNeeded` / `ErrNotConnected` roll back everything and are returned.
4. Some type `failed` and not `KeepPartial` → roll back everything; every type's four counts become 0; the report is returned with no error (502 as before). Otherwise → `BeforeCommit`, if set, then commit.
5. After a commit with at least one `ok` type: `MarkSynced` on the pool.

Writes that go through the pool, never the run's transaction: `Tokens.Locked` (refresh, `status=error`), `revoke` (`status=revoked`), `AddMissingScopes`, `MarkSynced`. Only `RawPayloads.Append`, the typed upserts and deletes, and `TimeSeries.Upsert` use the transaction.

### Phase 2 build decisions (no gate covers them)

1. **Hook names and shapes.** `AfterLock func(ctx, tx *store.Store) (proceed bool, err error)`; `BeforeCommit func(ctx, tx *store.Store, report map[string]TypeReport) error`. The plan's one `InTx` hook is split in two, because the two calls need different things. `BeforeCommit` runs only on a run that will commit (`ok`, or `partial` with `KeepPartial`), so phase 4 can insert the kept run's `sync_runs` row there. An error from it rolls back and is returned. `KeepPartial` and both hooks have no gate yet; phase 4's G14 and G18 will cover them.
2. **How phase 4 tells the outcome**, from what `SyncWith` returns: `ErrReconnectNeeded` / `ErrNotConnected` → `discarded`. `ErrSyncStopped` → no row. Any other error (lock, savepoint, `BeforeCommit`, commit, a dead context) → `failed`, empty `failed_types`. A report with a `failed` type and no `KeepPartial` → `failed`, undone. With `KeepPartial` → `partial`, kept. No `failed` type → `ok`. Phase 4 should note whether its `BeforeCommit` ran, since a `Start` failure under `KeepPartial` gives an all-`failed` report with no transaction and no hook.
3. **A savepoint that cannot be made or let go** (for example, the context ended mid-run) returns the error and undoes the run. On the hand route that is a 500 through `internalError`, where the old code gave 502. It is reached only by a caller that hung up, or a database that went away.
4. **pgx detail (v5.13.0, `tx.go`, `beginFuncExec`).** When `fn` returns an error, `BeginFunc` ignores the rollback's own error. So a savepoint rollback that fails (dead context) is silent. That is safe: the same dead context makes the next statement and the commit fail, so the whole run rolls back.
5. **Lock class 7402217**, next to `rawLockClass` 7402216. Two-key form, so it never meets the migration runner's one-key lock.
6. **The BACKLOG item "A sync that stops with 409 ... keeps the rows"** was out of date (D5 fixed it). Phase 4 removed it.

## Scheduled sync, phase 1 (storage): built 2026-12-13

Gates (written by another session, unchanged by this one):

| Gate | Test | File |
| --- | --- | --- |
| G20 | `TestDeleteUserCascadesSyncRuns` | `gateway/internal/store/cascade_test.go` |
| G21 | `TestMigration0003RoundTrip` (up, down, up in a scratch database it makes and drops) | `gateway/internal/db/migrate_0003_test.go` |
| G22 | `TestConnectClearsImportedAt` | `gateway/internal/store/connect_import_test.go` |

Before the build, all three failed for the missing behavior:

```
cascade_test.go:178: insert sync_runs row: ERROR: relation "sync_runs" does not exist (SQLSTATE 42P01)
connect_import_test.go:38: read imported_at: ERROR: column "imported_at" does not exist (SQLSTATE 42703)
migrate_0003_test.go:151: after first up: schema_migrations = [0001 0002], want it to hold 0003
```

After: all three pass. `make test-full` exit 0 (37 top-level tests PASS, 0 SKIP, 0 FAIL across all packages), `make vet` exit 0, `make lint` exit 0, `make build` exit 0.

What the build changed:

| File | What it does now |
| --- | --- |
| `db/migrations/0003_sync_schedule.up.sql` | The plan's SQL, word for word: `connections.imported_at timestamptz`, table `sync_runs`, index `sync_runs_user_idx`. |
| `db/migrations/0003_sync_schedule.down.sql` | Drops `sync_runs`, then the `imported_at` column. |
| `gateway/internal/store/store.go` | New unexported interface `dbtx` (`Begin`, `Exec`, `Query`, `QueryRow`), with compile-time checks that `*pgxpool.Pool` and `pgx.Tx` both satisfy it. `Resource`, `queryOne`, `queryMany`, `execOne` take it. `Store` gains an unexported `db` field and `SyncRuns`. New `Store.InTx(ctx, fn func(tx *Store) error) error`, built on `pgx.BeginFunc`. No SQL changed. |
| `connections.go`, `tokens.go`, `raw.go`, `users.go`, `oauth_states.go`, `timeseries.go` | The field `pool *pgxpool.Pool` is now `db dbtx` in every store type. Only the name and type changed. |
| `gateway/internal/store/tokens.go` | `Tokens.Connect` also sets `imported_at = NULL` on update. On insert the column starts null. |
| `gateway/internal/store/connections.go` | New `SyncState.ImportFinished(ctx, userID, provider, at)`: sets `imported_at` (UTC). `ErrNotFound` if no row. |
| `gateway/internal/store/sync_runs.go` (new) | `SyncRun` (one row), `SyncPerson` (the plan's `PersonState` fields plus `UserID`), and `SyncRuns` with `Add`, `Due`, `State`. |

### Phase 1 build decisions (no gate covers them)

1. **`Store.Pool` stays `*pgxpool.Pool`**, and stays the pool even in a `Store` from `InTx`. The gates and `server.go` (`Ping`) use it. The tables write through the unexported `db` field instead. So `tx.Pool.Exec` in an `InTx` callback escapes the transaction. Phase 2 should use the tx store's tables, and the pool store for connection-row writes (as the plan wants).
2. **`InTx` on a store that is already in a transaction opens a savepoint** (pgx's `Tx.Begin`). Phase 2 can use `tx.InTx` for the savepoint per type. Checked once: an inner `InTx` that errors rolls back only its own rows; the outer commit keeps the rest.
3. **`RawPayloads.Append`, `OAuthStates.Save` and `Tokens.Locked` keep their own `pgx.BeginFunc`.** On a tx store those become savepoints. `Tokens.Locked` must never run on a tx store (plan: token writes stay outside the run). Phase 2 must call it on the pool store.
4. **The store struct is `SyncPerson`**, not `PersonState`, because `oura.PersonState` comes in phase 3. Fields: `UserID`, `TZ`, `ImportedAt`, `LastStarted`, `LastOutcome` (`""` when no run), `LastSweep`, `Anchor` (`*string`, `YYYY-MM-DD`), `FailStreak`.
5. **One SQL for `Due` and `State`.** "Newest" is by `(started_at DESC, id DESC)`, so two runs with the same start still have one newest. `FailStreak` counts the newest rows before the first one that is not `failed` (a `discarded` row ends the streak). `LastSweep` = max `started_at` of kept `import`/`daily` runs. `Anchor` = `to_day::text` of the newest kept run. Kept = `ok` or `partial`.
6. **`Due` filters and orders in SQL**: `status = 'active'` and `access_token_enc IS NOT NULL`; oldest `last_started` first, never-run first, then `user_id`. The plan puts the ordering in `RunDue`; doing it in SQL as well is harmless.
7. **`State` returns `ErrNotFound`** when the connection is missing, not active, or has no access token. So the re-check after the lock sees a lost connection as "not due".
8. **`SyncRun` is checked before insert**: `user_id` set; `provider`, `kind`, `outcome` from the migration's lists; both days `YYYY-MM-DD`; `from_day` not after `to_day`; both times set (stored UTC); nil `failed_types` → `{}`. A bad value gives `*store.ValidationError`.

Checked once by hand (a throwaway test in `internal/store`, run, then deleted): `Due` lists a never-run person first with all-null state, skips an `error` connection; for runs `import ok`, `hourly discarded`, `daily failed`, `daily failed` it gives `LastOutcome=failed`, `LastSweep` = the import's start, `Anchor=2026-12-13`, `FailStreak=2`. `State` on an `error` connection → not found. `ImportFinished` sets the column, and on a missing row → not found. `InTx` returning an error leaves 0 rows; the pool does not see rows inside an open `InTx`. `Add` with kind `weekly` or `from_day` after `to_day` → `*store.ValidationError`.

The real database `sleep_planner` does not have `0003` yet. `make migrate` applies it (`make run` migrates only with `MIGRATE_ON_START=true`; `.env.example` has `false`). It adds a null column and an empty table, so no data changes.

Everything from here down to "Decisions made so far" is the `oura-ingest` record. Its phase numbers are that plan's, not the scheduled-sync plan's.

## 10-scope change (user's decision, 2026-12-13) — built

The Oura developer form offers 10 scopes. The user's dev app has these ticked: `personal`, `daily`, `heartrate`, `workout`, `tag`, `session`, `spo2`, `heart_health`, `ring_configuration`, `stress`. Still no `email`. The gateway asks for all 10. This replaces the plan's 8-scope list. The plan text stays frozen; this file records the change.

### Build (this session)

| File | What changed |
| --- | --- |
| `gateway/internal/api/oura.go` | `ouraRequestedScopes` is now the 10, in the order above. Its comment ("every Oura scope except email") still holds. |
| `gateway/internal/providers/oura/client.go` | `knownScopes` gains `ring_configuration` and `stress` (now `email` plus the 10). A "Missing Scopes" reply naming them now stores the scope name, not the type name (A9). |

No doc listed the 8 scopes outside the frozen plan and this file. `README.md` names no scope list, so it is unchanged.

Ungated check of `knownScopes`, done once with a throwaway test in `internal/providers/oura`, then deleted. `scopesIn` splits `detail` on any rune that is not `a-z`, `0-9` or `_`, lower-cased, and matches whole words. Results:

- `Missing Scopes: ring_configuration` → `[ring_configuration]`; `stress` → `[stress]`; `heart_health` → `[heart_health]`.
- `ring_configuration, stress, heart_health` → `[heart_health ring_configuration stress]` (knownScopes order).
- `RING_CONFIGURATION` → `[ring_configuration]`.
- `ring`, `configuration`, `ring_configurations`, `daily_stress`, `heart` → none. So the underscore keeps `ring_configuration` one word, and the type name `daily_stress` is not read as the scope `stress`.

A person who granted only the old 8 gets `ring_configuration` and `stress` in `missing_scopes`, by the existing "asked for, minus granted" rule in the callback. No gate checks it.

### Gates (previous session, tests only)

| File | What changed |
| --- | --- |
| `gateway/internal/api/oura_helpers_test.go` | Shared list `ouraScopes` holds the 10. |
| `gateway/internal/providers/oura/fake_test.go` | Shared list `allScopes` holds the 10. |
| `gateway/internal/api/oura_connect_test.go` | G2 `TestOuraAuthorize` wants exactly the 10, no `email`. G3 `TestOuraCallback`: "9 of 10 scopes granted" (minus `spo2`), wants `missing_scopes` = `[spo2]`. |
| `gateway/internal/api/oura_sync_test.go` | G13 `TestOuraSyncNotice`: "grants 9 of 10" (minus `heart_health`), wants notice `[heart_health]`. |
| `gateway/internal/api/oura_sync_helpers_test.go` | Comment "all 8" → "all 10". |

Before the build, G2 failed for the missing behavior:

```
    oura_connect_test.go:79: scope = "personal daily heartrate workout tag session spo2 heart_health" (8 scopes), want exactly the 10 [personal daily heartrate workout tag session spo2 heart_health ring_configuration stress]
--- FAIL: TestOuraAuthorize (0.03s)
    --- FAIL: TestOuraAuthorize/redirect_to_Oura (0.01s)
```

## Verification (after the `extapi:` fix, 2026-12-13)

`.env` now exists. `DATABASE_URL` → `sleep_planner` (holds the user's real Oura data). `TEST_DATABASE_URL` → `sleep_planner_test` (tests only). Homebrew Postgres on :5432.

`make test-full`: `ok` for api, auth, normalize, providers/oura, store. `internal/api` verbose: 68 PASS, 0 SKIP. `make vet`, `make lint`, `make build`: exit 0. No test file changed during the fix.

Tip: `make test-one RUN='A$|B'` breaks, because make eats `$|`. Write `$$`.

## G10 gate fix (user's decision, 2026-12-13)

The defect: in `TestOuraSyncTimeSeries` (G10), both subtests ran the sync twice in a loop, then called `checkWindows` once over the requests of both runs, wanting `wantWindows` (5). One sync needs 5 windows of at most 7 days to cover 2026-11-01 .. 2026-12-01, so two syncs sent 10. No build could pass.

The user chose: count the windows of each sync on its own, and want exactly `wantWindows` each time. Nothing else changes.

The diff, in words (`gateway/internal/api/oura_sync_all_test.go`, subtests `heartrate` and `ring_battery_level`):

- The `reqsBefore := len(fake.requests())` line before the loop is gone.
- Inside the loop, `reqsBefore := len(fake.requests())` is taken right before each `env.sync`.
- The `checkWindows(t, fake.requests()[reqsBefore:], <type>, rangeFrom, rangeTo, wantWindows)` call moved from after the loop to the end of the loop body. So it checks only that run's requests, once per run.

Every other assert is the same. No tolerance was added. No assert was removed. `checkWindows` itself is unchanged: it still wants exactly `wantN` windows, each RFC 3339 `start_datetime`/`end_datetime` with no `start_date`/`end_date`, each longer than 0 and at most 7 days, no gap between sorted windows, the first starting at or before the range start and the last ending at or after the range end. The check is stricter than before: both runs are checked, not their sum.

## Phase 5: what it added

| File | What it does now |
| --- | --- |
| `gateway/internal/providers/oura/types.go` | `DataTypes` has all 19 types, in the plan's order: `personal_info`, `ring_configuration`, the 5 shape-1 types (phase 4 order), the 10 date-based shape-2 types, then `heartrate`, `ring_battery_level`. New `ShapeRaw`, `ShapeSamples`, `QueryDatetimes`, `QueryNone`, and a `Single` flag for an endpoint that answers with one bare document (`personal_info`). Paths are the type names. |
| `gateway/internal/providers/oura/client.go` | `List` now calls a shared `fetch` (one request, refresh-once on a token 401, `*ScopeError`, `*StatusError`). New `Session.One(ctx, dataType)`: one bare document, no query, body as received. A request with no query has no trailing `?`. |
| `gateway/internal/providers/oura/sync.go` | `syncType`: `Single` → `One`; `QueryDates` → `start_date`/`end_date`; `QueryNone` → no query; `ShapeSamples` → `syncSamples`. Fetch errors go through one helper, `refused`. `syncSamples`: 7-day windows by `start_datetime`/`end_datetime`, each window's samples normalized and upserted in one `TimeSeries.Upsert` batch; nothing goes to `raw_payloads`. `sampleWindows(from, to)`. |
| `gateway/internal/normalize/oura.go` | `OuraSample(dataType, doc) (store.Sample, error)`: `heartrate` → `heart_rate`, value `bpm`, attrs exactly `{"context": source}`; `ring_battery_level` → `ring_battery`, value `level`, attrs exactly `{"charging", "in_charger"}`. `ts` from `timestamp`, in UTC. Pure. |
| `README.md` | "What exists today", layout (`providers/oura`, `normalize`), the full `types=` list, how sample windows count, a "Read the Oura data with SQL" section (`provider_documents`, `time_series`), and the raw-layer rule (no longer "nothing writes to it"). The SQL was run against the scratch database and parses. |
| `BACKLOG.md` | Oura line: phases 1 to 5 built and green, phase 6 not started. |

`.env.example` already listed every env var the gateway reads (`TOKEN_ENC_KEY`, `OURA_CLIENT_ID`, `OURA_CLIENT_SECRET`, `OURA_REDIRECT_URL`, `OURA_AUTH_URL`, `OURA_API_URL`, `OURA_USE_SANDBOX`), checked against `cmd/gateway/main.go`. Not changed. No migration added: the `provider_documents` view was already in `0002_oura`.

## Phase 5 build decisions (no gate covers them)

1. **Sample window range.** The sync gets only `from`/`to` dates, not the user's zone (the `Sync` signature is kept). So the windows run from `from` 00:00 at UTC+14 to the midnight after `to` at UTC−12: `from−1 10:00Z` to `to+1 12:00Z`. That covers the person's days in any zone. The overlap is harmless: samples upsert on their instant. For 2026-11-01 .. 2026-12-01 that is 5 windows (4 of 7 days, the last of 4 days 2 hours).
2. **Windows touch end to start.** Whether Oura's `end_datetime` is inclusive is unknown, so there is never a gap. A sample exactly on an edge may come twice; the upsert keeps one row, but `fetched` counts it twice.
3. **A failed window** (5xx, 4xx, network) marks the type `failed`, and the next windows are still fetched and stored ("one failed window doesn't lose the whole range"). The route then answers 502, as for any failed type. A missing scope in any window stops that type at once: `skipped_scope`. A database error stops the type: `failed`.
4. **A bad sample** (no `timestamp`, no `bpm`/`level`, wrong type) is `rejected`, logged by type and field name only. A missing `source`, `charging` or `in_charger` stays null inside `attrs`, never guessed.
5. **`personal_info`** is read as one bare JSON object (the gates' choice 3). A reply that is not JSON fails the type. If real Oura answers `{"data": [...]}`, this is wrong (phase 6).
6. **Counts for shapes 2 and 3** follow the gates: shape 2 `fetched` + `raw_appended` only; samples `fetched` + `inserted`/`updated` from `TimeSeries.Upsert`, `raw_appended` 0.

## Phase 5 gates

| Gate | Test | File |
| --- | --- | --- |
| G8 (first half) | `TestOuraTypesCoverPlan` | `gateway/internal/providers/oura/types_coverage_test.go` |
| G7 in full, G8 (second half) | `TestOuraSyncAll` | `gateway/internal/api/oura_sync_all_test.go` |
| G9 on `daily_spo2` | `TestOuraSyncMissingScopeSpO2` | same |
| G10 | `TestOuraSyncTimeSeries` (subtests `heartrate`, `ring_battery_level`) | same (fixed 2026-12-13, see above) |
| G11 in full | `TestOuraLogsAll` | same |

Helpers: `gateway/internal/api/oura_sync_all_helpers_test.go`.

Choices the gates fixed (the build follows them): shape-2 and sample counts as in decision 6; paths are the type names; `personal_info` is one bare object; sample windows by `start_datetime`/`end_datetime` (RFC 3339), each ≤ 7 days, no gaps, 5 per sync for the gate range; `attrs` exactly the plan's object; every shape-2 fixture has an `id`; no `types=` means all 19.

## Phase 4: what it added (still true)

| File | What it does |
| --- | --- |
| `gateway/internal/normalize/oura.go` | `OuraSleep`, `OuraWorkout`, `OuraDailyScore`: pure maps to `store.*Input`. RFC 3339 times stored UTC; `tz` is the start's offset as `±HH:MM` (`Z` → `+00:00`). Null stays nil. `type=deleted` sleep: `deleted=true`. Errors are `*store.ValidationError` naming the Oura field, never a value. |
| `gateway/internal/providers/oura/sync.go` | `(*Client).Sync(ctx, userID, from, to, names) (map[string]TypeReport, error)`. One `Start`, then each type. Per document: raw first (appended only on a new hash), then typed. |
| `gateway/internal/api/oura.go` | `POST /v1/users/{userID}/connections/oura/sync?from=&to=&types=`. 503 → 400 bad UUID → 404 → 400 bad query → 409 → sync → 409 on lost access → 200, or 502 if any type `failed`. `notice` from `connections.missing_scopes`. |
| `gateway/internal/store/store.go`, `connections.go` | `Resource.DeleteBySource`; `Store.SyncState` (`MissingScopes`, `AddMissingScopes`, `MarkSynced`). |

## Phase 4 build decisions (no gate covers them)

1. Sync lives in package `oura` (`Client.Sync`). The route only parses, checks, maps errors and builds the notice.
2. Counts: `updated` = typed row written again from a document whose raw row was appended (a repeat run says 0). The typed row is written every run, so a crash between raw and typed heals. `rejected` counts every run.
3. Rejected = `*store.ValidationError` from a normalizer, `Normalize()`, or `RawPayloads.Append`. Logged as `type` and `field` only.
4. A store error stops that type (`failed`), counts so far kept. Logged by SQLSTATE or Go error type only.
5. `Start` failing with a plain error: every asked type `failed`, 502. `ErrReconnectNeeded` / `ErrNotConnected` anywhere: whole sync stops, 409, no report, `last_synced_at` untouched.
6. `missing_scopes` is written per type as soon as the refusal is seen.
7. `last_synced_at` uses the client's clock.
8. Query rules: `from`/`to` `YYYY-MM-DD`; `from` > `to` → 400 field `from`; `types` absent → all; unknown or empty → 400 field `types`; the sync runs in `DataTypes` order. `end_date` is `to` itself (A5).
9. User timezone for the default `to`: IANA name or fixed offset; anything else falls back to UTC.
10. Unknown user: 404 before the connection check.
11. 502 body has the same shape as 200.
12. Two scopes in the notice are joined with `", "`. Ungated.
13. Retries really wait (1 s, 2 s) inside the request (see `BACKLOG.md`).

## Phase 3: what it added (still true)

`client.go`: `NewClient(Config)`, `Client.Start` once per sync, `Session.List` per type (now also `Session.One`). Bearer, `User-Agent: sleep-planner-gateway/0.1.0`, `Accept: application/json`. Follows `next_token`. 429 waits `Retry-After` (60 s default). 5xx and network errors wait 1 s, then 2 s. At most 3 tries per request. Refresh under the row lock, before a sync and after a 401. `store.Tokens.Locked`. `auth.Refresh`. `requireOuraConnection`. `OURA_USE_SANDBOX` → `OuraConfig.UseSandbox`.

**`Start`**, under the row lock: no row / `pending` / no access token → `ErrNotConnected`; `error`/`revoked` → `ErrReconnectNeeded`; neither calls Oura. Expiry null or ≥ 5 min away → stored token. Under 5 min → refresh: no refresh token or `invalid_grant` → `status=error`, `ErrReconnectNeeded`; other failures → plain error, nothing written.

**Each request**: up to 3 tries for 429/5xx/network. 401 "Missing Scopes" or any 403 → `*ScopeError`, no refresh. Other 401 → refresh (unless another refresh already ran) and retry once. 401 on a token Oura has not yet accepted after a refresh → `status=revoked`, `ErrReconnectNeeded`. Other non-200 → `*StatusError`.

Phase 3 decisions that still matter: "Missing Scopes" is told from a token 401 by `detail` containing "missing scope"; `ScopeError.Scopes` = known scope names (`knownScopes`, now `email` plus the 10) found as whole words (may be empty, then the type name is stored, A9); errors never print a body; null `token_expires_at` → no refresh before the sync; refresh reply with no `refresh_token` keeps the stored one; network errors drop the URL; `Retry-After` whole seconds only; page cap 64 MiB; a repeated `next_token` is an error; the client logs nothing.

## Oura ingest phase 1 and 2 decisions that still matter

- Whole `0002_oura` shipped in phase 1 (user's decision), with `missing_scopes`, the `provider_documents` view, and a `.down.sql`.
- `store.Tokens` deals in sealed bytes only. `Tokens.Connect` is one statement, replaces `missing_scopes`, keeps `last_synced_at`.
- `OAuthStates.Take` matches only that provider's state; the row is deleted either way. `Save` deletes expired rows first.
- `RawPayloads.Append` takes a per-document advisory lock and inserts only when the hash differs from the newest row.
- `TimeSeries.Upsert` counts "updated" only on a real change. A duplicate key in one call: the later sample wins.
- `TOKEN_ENC_KEY` unset: no sealer, the server starts. Set but wrong: the server stops, naming the var only.
- Code exchange failure: 502 `oauth_exchange_failed` (not in the plan). Valid state with `error=`: used up, then 400 `oauth_denied`. Valid state with no `code`: 400 `invalid`.
- Client credentials go in the form body, not Basic auth. `expires_in` counts from just before the token request. `TokenError.Code` is never logged.

## Not covered by any gate

- Every "build decision" above, in all phases.
- Scheduled sync: `Run` and `Tick`; `main.go` wiring and `OURA_SCHEDULER` (checked once by hand); a run cut by shutdown and a failed commit (each checked once, see phase 4); a `Start` failure's row; `ImportFinished` failing; the run timeout.
- The default range; `failed` → 502; bad query values; 503 on the sync route; `ErrNotConnected` from `Start` after the route's check.
- A failed sample window (decision 3), a rejected sample (decision 4), and `personal_info` not being JSON.
- `OURA_USE_SANDBOX` reaching the client; env defaults.
- `nights.main_sleep_id` becoming null when a sleep is deleted.
- Rejected-document logs naming the field (G11 checks only that no value leaks).
- Token replies with no `scope`, `expires_in` or `refresh_token`; the callback's 502 and "no code" 400; `Tokens.Connect` keeping `last_synced_at`.
- A granted scope with a prefix other than `extapi:`.
- `knownScopes` reading `ring_configuration` and `stress` from a "Missing Scopes" reply (checked once by hand, see "10-scope change").
- A person who granted only the old 8 getting `ring_configuration` and `stress` in `missing_scopes`.

## Phase 6 results (2026-12-13)

### Bug found and fixed: `extapi:` scope prefix

Oura's token reply lists granted scopes as `extapi:personal extapi:daily ...`, not `personal daily ...`. The callback compared plain names, so every scope looked refused: `missing_scopes` held all 10 and every sync carried a false `oura_missing_scopes` notice.

- Gate: `TestOuraCallbackPrefixedScopes` in `gateway/internal/api/oura_scope_prefix_test.go` (3 subtests: all 10 prefixed → none missing and no notice; 9 of 10 prefixed minus `spo2` → `[spo2]`; plus `extapi:email` → still `[spo2]`). Failed first for the false missing scopes, all 10 listed.
- Fix: `ouraCallback` in `gateway/internal/api/oura.go` strips a leading `extapi:` before comparing (`slices.ContainsFunc` + `strings.TrimPrefix`). The `scopes` column still stores Oura's names as given.
- Not gated: another prefix (say `other:spo2`) is not stripped.
- Checked on the real account: after reconnect, `missing_scopes` = `{}`, sync has no `notice`.

### Sandbox run (`OURA_USE_SANDBOX=true`)

16 of 19 types `ok`, second run inserted 0, updated 0, appended 0 raw.
- `personal_info`: HTTP 404. The sandbox has no such endpoint; real Oura answers it (below).
- `sleep` and `workout`: all 180 rejected on field `end_at`. Every sandbox record has start = end to the second, and a zero-length range is refused, correctly. Raw copies were kept. Real data has no such rows.
- The sandbox user and its data were deleted afterwards, so no fake data sits beside real data.

### Real ring run (`OURA_USE_SANDBOX=false`, 180-day default range)

User "me" (`America/Toronto`) in `sleep_planner`. HTTP 200 in 19 s. All 19 types `ok`, 0 rejected, no notice. The ring's data starts 2026-11-24, so most types hold about 15 to 23 documents. `rest_mode_period`, `session` and `vO2_max` returned 0 documents (nothing recorded). A second run: inserted 0, updated 0, raw appended 0, rejected 0.

Rows: 164 raw documents, all with an `id`, 164 in `provider_documents`; 23 `sleep_sessions` (one `tz`); 19 `workouts`; 51 `daily_scores` (16 sleep, 16 readiness, 19 activity); `time_series` 20,872 `heart_rate` + 671 `ring_battery` samples over 2026-11-24 .. 2026-12-13. The gateway log had no warnings.

### The unverified guesses, now

| # | Guess | Result |
| --- | --- | --- |
| 1 | A1, localhost redirect URI | **Confirmed.** Connect returns to `http://localhost:8080/v1/oauth/oura/callback`. |
| 2 | "Missing Scopes" body | **Not seen.** Nothing was refused. |
| 3 | Token 401 body | **Not seen.** No 401 happened. |
| 4 | A10, token reply lists scopes | **Yes, with an `extapi:` prefix.** Fixed, see above. |
| 5 | Client credentials in the form body | **Confirmed.** Exchange worked. |
| 6 | `personal_info` is one bare object | **Confirmed** on real Oura: a JSON object, no `data` key. 404 on the sandbox. |
| 7 | Every document has an `id` | **Confirmed.** 0 raw rows without one, real and sandbox. |
| 8 | A2, times carry a UTC offset | **Confirmed.** 0 rejects on real data; sandbox times end `+00:00`. |
| 9 | A3, daily ids don't clash | **Confirmed.** Sandbox: 540 daily docs, 540 distinct ids. Real: 51 daily scores, all three kinds stored, no clash. |
| 10 | A4, scopes cover all 19 types | **Confirmed.** No `skipped_scope`, real or sandbox. |
| 11 | A8, sandbox takes the same token | **Confirmed.** |
| 12 | 7-day sample windows | **Confirmed.** Heart rate and battery fetched with no failure. Inclusive end still unknown; the upsert makes it harmless. |
| 13 | `ring_configuration` is a list, no query | **Confirmed.** |
| 14 | Paths are the type names, `vO2_max` too | **Confirmed.** No 404 on real Oura. |
| 15 | A7, volume | **Higher than the plan's guess.** 20,872 heart-rate samples in about 20 days, about 1,000 a day. 180 days would be about 190,000 rows per person, not 52,000. Still fine for Postgres; no design change. |
| 16 | Authorize URL `cloud.ouraring.com/oauth/authorize` | **Works.** It sends the person on to `moi.ouraring.com` and back with an extra `iss` query parameter, which the callback ignores. |

## Plan notes (no behavior change)

- "Back off 1s, 2s, then 4s, for at most 3 tries": 3 tries have only 2 waits, so 4 s is never reached.
- 401 means two things in the plan; told apart by `detail`.
- G9 names `daily_spo2`; phase 4's `daily_readiness` form stays, and `TestOuraSyncMissingScopeSpO2` is the plan's form.
- The plan does not define the count fields, the `types` shape, how `personal_info` is returned, or the zone of sample windows. The gates and the build decisions above pick.
- The plan's scope lists (Context, phase 2, G2, G13, A4) say 8. The user replaced them with 10 (2026-12-13). The plan text stays frozen.

## Decisions made so far

- **Upserts by natural key** live in `internal/store` table specs (`conflict` field). Recommendations are the exception. `Tokens.Connect`, `Tokens.Locked` and `SyncState` are hand-written connection SQL, not CRUD. `DeleteBySource` is generated from the spec.
- **Manual logs** take an optional client `source_id` so a retried submit doesn't duplicate.
- **Labels and flags on `nights` are JSONB**, so the Python labeller can version them without a migration per label.
- **`tz` columns** accept an IANA zone or a fixed offset like `-05:00`.
- **Migrations** are plain SQL with a small runner in the gateway, so the Python worker can share the files.
- **Lint is `gofmt -l` only.** Adding a linter needs dependency approval.
- **Oura: take every data type, not just sleep** (user, 2026-12-12). `email` is the one scope not asked for.
- **Ask Oura for 10 scopes, not the plan's 8** (user, 2026-12-13): `personal`, `daily`, `heartrate`, `workout`, `tag`, `session`, `spo2`, `heart_health`, `ring_configuration`, `stress`. Still no `email`. Replaces the plan's list; the plan text stays frozen. Built 2026-12-13.
- **Ignore Oura's `extapi:` scope prefix when checking granted scopes** (user, 2026-12-13, after phase 6 found it). Built and gated.
- **Sync shape: one import, then hourly** (user, 2026-12-13). A person's first sync is an import that backfills their history. After that, a sync runs every hour and only fetches recent data, adding to their data as an append-only log. Planned in `plans/oura-scheduled-sync.md` (frozen 2026-12-13), with the user's answers D1 to D9 there: 180-day import, last 3 days hourly plus last 14 days daily, timer inside the gateway, any failure undoes the run. Phases 1 to 5 done.
- **Tests use their own database, `sleep_planner_test`**; `sleep_planner` holds the user's real Oura data (2026-12-13).
- **Oura connect is a one-time setup** (user, 2026-12-12). The person is asked again only when access is lost or a scope is refused; then the error or `notice` carries a plain `message` and an `action_url`.
- **`make test-full` refuses to run without `TEST_DATABASE_URL`.**
- **Oura plan frozen without a Grade session** (user, 2026-12-12).
- **G14 stays as written, paired with G14b** (user, 2026-12-12).
- **The hand route and `NextRun` share one day rule** (plan, phase 3): `oura.Today` and `oura.ImportDays`. The route's default range is now exactly 180 calendar days in every zone (phase 3 decision 1).
- **Scheduled-sync G6, G9 and G17 stay unchanged as regression guards** (user, 2026-12-13), though they passed before their builds (G6 and G9 phase 2, G17 phase 4).
- **Every sync is one transaction; any failure undoes it** (plan D5; user, 2026-12-13: 'all failures count, network and outages too'). Built in phase 2, for the hand route too. Only the scheduler's 3rd failed try in a row keeps the types that worked (`KeepPartial`, built in phase 4).
- **A failed refresh with `invalid_grant` sets `status=error`** (user, 2026-12-12), not `revoked` as the plan's "Token refresh" section says. **A 401 straight after a good refresh sets `status=revoked`**, as the plan says. Both give 409 `oura_reconnect_needed` with the same `action_url` and the same message, the user's text in `ouraPermissionErrors` (user, 2026-12-12: one message; do not invent a second).
- **Gate APIs to keep**: phase 1 `NewSealer(key []byte)`, `OAuthStates.Save(ctx, OAuthState)`, `RawPayloads.Append(ctx, userID, RawPayloadInput) (bool, error)`, `TimeSeries.Upsert(ctx, userID, []Sample) (inserted, updated int, err error)`. Phase 2 `api.Config{Sealer, Oura}`, `api.OuraConfig{ClientID, ClientSecret, RedirectURL, AuthURL, APIURL, UseSandbox}`, `api.NewServerWithConfig`, `ouraPermission`, `ouraNotConnected`, `ouraReconnectNeeded`, `writeOuraPermissionError(w, userID, p)`. Phase 3 package `oura` with `Config`, `Client`, `Session`, `NewClient`, `Client.Start`, `Session.List`, `ErrReconnectNeeded`; `(*api.Server).requireOuraConnection(w, r, userID) bool`. Phase 4 `normalize.OuraSleep`, `OuraWorkout`, `OuraDailyScore`; the sync response shape `{"types": {"<type>": {"status", "fetched", "inserted", "updated", "deleted", "raw_appended", "rejected"}}, "notice": {...}}`. Phase 5 `oura.DataTypes`, `oura.LookupType`.
- **The scheduler runs inside the gateway, on by default when Oura is configured** (plan D3). `OURA_SCHEDULER=off` turns it off. Built in phase 4.
- **Agents may commit, push a feature branch and open a pull request; never push to `main`, merge, tag or force-push** (user, 2026-12-14, `AGENTS.md` Boundaries). Before a PR: `make test-full`, `make vet`, `make lint`, `make build` pass and this file is current.

## Needs a human

1. Check the first real `daily` run, near 00:26 local on 2026-12-15 (see "Next step").
2. Review and merge the pull request from `oura-ingest` to `main`. Agents may not merge.
3. Run `make up` once and fix what breaks. The Docker image and `deploy/compose.yaml` have never run. Both count as deploy manifests.
4. The open `BACKLOG.md` items, most of all `internalError` logging `r.URL.Path`, which holds user ids.

## Next step

**Check the first real `daily` run.** The gateway is running on :8080 (scheduler on, log in `~/gateway-run.log`). Leave it running past 00:26 local on 2026-12-15. Restarting it is fine: the next run comes from `sync_runs`, not from memory.

```bash
set -a; . ./.env; set +a; psql "$DATABASE_URL" -c "SELECT kind, from_day, to_day, outcome, failed_types, started_at, finished_at - started_at AS took FROM sync_runs ORDER BY started_at"
```

```bash
grep -E '"level":"(WARN|ERROR)"' ~/gateway-run.log
```

What to see: one `hourly` row about every hour, all `ok`; at the first pass at or after 00:26:12 on 2026-12-15, one `daily` row from 2026-12-02 to 2026-12-15 (14 dates), then hourly again. No WARN lines. A WARN line `oura run undone` or `kept with failures` names the failed types; `oura run undone: access lost` means the connection needs a reconnect.

After that, the next feature needs a Plan session. Candidates are in `BACKLOG.md`.

APIs the scheduler added: `oura.Scheduler`, `Scheduler.Run`, `Scheduler.RunDue`, `api.Config.OuraConfigured`, `api.NewOuraClient`.
