# Plan: one Oura import when two runners meet

_Status: frozen 2026-12-20. Risk: normal. Asked by the user: "there is a new issue for flaky test, fix it" (BACKLOG "Found while working", "Double Oura import")._

## Goal

1. **A second runner imports again.** `TestOuraSchedulerSecondRunner` (G18 of `plans/oura-scheduled-sync.md`, `gateway/internal/api/oura_sched_test.go`) fails about 1 run in 20 under `make test-full`: 2 `import` rows for one person, every Oura request sent twice. Cause, checked in the code: in `runOne` (`gateway/internal/providers/oura/schedule.go`) the kept run's `sync_runs` row is written inside the run's transaction (`BeforeCommit`), but `connections.imported_at` is written by `s.Store.SyncState.ImportFinished` on the pool after the commit, and `SyncWith` (`sync.go`) runs `MarkSynced` on the pool before that. The person lock is `pg_advisory_xact_lock` (`store.SyncRuns.LockPerson`), let go at commit. A runner waiting on it then reads the state in `AfterLock` with the import row present and `imported_at` null; `NextRun` owes an import, so it fetches all 180 days again. Why it matters: a second full import costs Oura calls (no data harm, rows upsert), it can happen with two gateways on one database, and the flaky test blocks the verify step.
2. **The other suspect is ruled out.** The test's wait (`pg_locks ... advisory AND NOT granted`) cannot see other packages' locks: each scheduler test runs in its own scratch database (`schedScratchDB`, `oura_sched_helpers_test.go`) and the query filters `database = current_database()`. And an early end of the wait alone cannot double the import, since the second runner asks `NextRun` again under the lock. Still, the wait matches any advisory waiter, not this person's lock. Why it matters: a tidy wait says what it means.

**Done when** G23 and G24 fail before the fix, committed alone, for the reasons under Gates, "Build order"; after the fix G24 passes and G18 and G23 pass `go test -count=20 -run 'TestOuraSchedulerSecondRunner' ./internal/api` (from `gateway/`, with `TEST_DATABASE_URL`); `make test-full`, `make vet`, `make lint`, `make build` exit 0; the BACKLOG entry and the gotchas line are gone.

## Design

### 1. `imported_at` commits with the import

- `schedule.go`, `runOne`, the `BeforeCommit` closure: after `tx.SyncRuns.Add`, when `run.Kind == KindImport`, call `tx.SyncState.ImportFinished(ctx, userID, "oura", row.FinishedAt)`; on error return `fmt.Errorf("set imported_at: %w", err)`. Then `kept = true`. Both outcomes `ok` and `partial` set it, as today (G14's partial import wants `imported_at` = t3).
- Drop the post-commit block (`if kept && run.Kind == KindImport { ... ImportFinished ... }`, its `doneCtx` and its warning).
- Why: the data, the `sync_runs` row and `imported_at` then commit at once, while the person lock is held. A runner that gets the lock next sees `imported_at` set, `LastSweep` at or after the slot, and `NextRun` goes to `eveningRun`: not due, so `AfterLock` stops it with `ErrSyncStopped`.
- Why this is safe in the transaction: `SyncWith`'s comment keeps token, status, `missing_scopes` and `last_synced_at` writes on the pool, because a refresh later in the run (the 401 path, `Tokens.Locked`, `SELECT ... FOR UPDATE` from another connection) would wait for ever on a row its own run had locked. `BeforeCommit` runs after every type is fetched, so no refresh follows it. Between the `UPDATE` and `COMMIT` the run waits on nothing. The writers that can hold the row before it (`Start`'s `Tokens.Locked`, a connect, the connection routes) never take the person lock, so there is no cycle; at worst the run waits for one `Start` refresh (up to its 15 s timeout).
- What changes when `ImportFinished` fails: today the data stays, a warning is logged, the row says `ok`, and the next tick (1 min) imports all 180 days again, every minute while the failure lasts. After: the import is undone and `runOne`'s default branch writes a `failed` row (`failed_types` empty, warning `oura run could not finish` with the sqlstate only). Why that is fine: both ways the next sweep is a full import, so nothing is lost; the row now tells the truth; and the retry waits `retryAfter` (30 min, 1 h past `keepAfter` failures) instead of each minute. A failure here means the connection row is gone (`ErrNotFound`: the connections `DELETE` route ran mid-import) or the database failed, when the commit would likely fail too. G24 checks the first case.
- Shutdown during `BeforeCommit` now undoes the import and leaves no row (the `ctx.Err()` branch), so the next start imports again. Today's `context.WithoutCancel` was only needed because the write came after the commit.
- `runOne`'s doc comment: say the kept run's row and, for an import, `imported_at` are written in the run's transaction, after the last fetch, so no refresh can follow.
- `sync.go`, comment only: `SyncWith`'s doc says connections writes go "through the pool, never the run's transaction". Add: "except `imported_at`, which the scheduler's `BeforeCommit` writes after the last fetch, when no refresh can follow". So no reader moves it back to the pool.
- This departs from `plans/oura-scheduled-sync.md` (line 113: `ImportFinished` "On the pool"; line 140: no `connections` write in the run's transaction). The reason that rule exists, a refresh after the write, cannot happen after `BeforeCommit`. That plan is done and stays as written; this plan is the record.

### 2. Test tidies (not gates): G18 waits on this person's lock only; the scratch pool gets headroom

- `oura_sched_test.go`: G18's wait adds `AND classid = 7402217 AND objid = hashtext($1)::oid AND objsubid = 2`, with `$1` the user id. Postgres shows a two-`int4` advisory key with the first key in `classid`, the second in `objid`, and `objsubid` 2; 7402217 is `store.syncLockClass`, and `LockPerson` keys on `hashtext(user_id)`. `::oid` turns a negative hash into the same unsigned value `pg_locks` shows.
- G18 and G23 share one function, `scenarioSecondRunner(t, holdRow bool)`, so G23 asserts exactly what G18 asserts. G23 needs the person's-lock wait itself (step 3), so G18 gets it for free. The shared checks add one line: `imported_at` = `schedT0`. That tightens G18; it relaxes nothing.
- `oura_sched_helpers_test.go`, `schedScratchDB`: set `pool_max_conns=8` in the scratch URL's query (`u.Query()`, `Set`, `u.RawQuery = q.Encode()`). `pgxpool.ParseConfig` (pgx v5.13.0, `pgxpool/pool.go`) reads it and strips it before connecting; without it the pool is `max(4, NumCPU)` and `db.Open` sets no `MaxConns`. G23's peak is 4 connections, so the floor left no room: one more taker and a poll would block on the pool until the 2-minute `ctx`, not fail with a message. All scheduler tests use it; a bigger pool changes nothing else they check.

## Invariants this keeps

- Core rows are unique on `(user_id, source, source_id)`; running a fetch twice changes nothing. The fix removes the second fetch; the upserts are untouched.
- `raw_payloads` is append-only: no new write to it.
- OAuth tokens are only stored encrypted and never logged: the token path (`Start`, `Tokens.Locked`) is untouched.
- Request and run logs hold no ids or values: the removed warning and the new failure path log the sqlstate only (`storeErrAttr`).
- Every timestamp is UTC: `ImportFinished` stores `at.UTC()`.
- A missing value stays null: `imported_at` stays null until an import commits.
- G17 still holds: the hand route (`Sync`, no `BeforeCommit`) never sets `imported_at` and writes no `sync_runs` row.

## Gates

Numbers go on from `plans/oura-scheduled-sync.md`, which uses G1 to G22 (G20 to G22 sit in `store/cascade_test.go`, `db/migrate_0003_test.go`, `store/connect_import_test.go`). Each test comment names this plan.

**G23, database, `package api_test`, `gateway/internal/api/oura_sched_test.go`, `TestOuraSchedulerSecondRunnerImportCommit`.** Deterministic: it holds the gap after the commit open instead of hoping a runner lands in it.

1. `newSchedEnv`, one user in `America/Toronto`, `allFixtures`, clock at `schedT0`. A hook holds the first data request until released, as G18.
2. Two `s.scheduler()` run `RunDue` at once.
3. When a request is held: wait (20 ms polls, at most 10 s, stop if a runner returned) until `pg_locks` shows 1 advisory lock not granted with `classid = 7402217`, `objid = hashtext(uid)::oid`, `objsubid = 2`. Not seen → `t.Errorf`. This means the other runner has passed `Start`, whose `Tokens.Locked` would otherwise block on step 4.
4. A test transaction on the pool runs `SELECT 1 FROM connections WHERE user_id = $1 AND provider = 'oura' FOR NO KEY UPDATE`. `NO KEY UPDATE` blocks `UPDATE connections` (imported_at, last_synced_at) and `FOR UPDATE`, but not the data writes: no table references `connections`.
5. Release the hook. Wait (same polls) until exactly 2 backends in the scratch database have `cardinality(pg_blocking_pids(pid)) > 0`. Not seen → `t.Errorf`. Before the fix: runner A committed and waits on the row in `MarkSynced`; runner B got the lock, found `imported_at` null, imported again, committed, and waits there too. After: A waits on the row inside its transaction (`ImportFinished`), B waits on the person lock behind A.
6. Roll back the test transaction; wait for both runners.
7. Assert: both `RunDue` return nil; `sync_runs` holds exactly 1 row, `{import 2026-06-16..2026-12-13 ok failed_types [] started 2026-12-13T17:30:00Z}`; the data requests cover all 19 types with the import range (`checkFetched`); each distinct request (type plus query) was sent exactly 1 time; the token URL was hit 0 times; `imported_at` = `schedT0` (2026-12-13T17:30:00Z); every row count equals `allFirstCounts`.

Before the fix it fails every run on two values: `sync_runs rows: 2, want 1` and each data request `sent 2 times, want once`. Pool use at the peak is 4 connections (test transaction, the poll, two runners), under the 8 that `schedScratchDB` now sets (Design 2).

G18 itself stays a non-gate: before the fix it passes about 19 runs in 20.

**G24, database, `package api_test`, `oura_sched_test.go`, `TestOuraSchedulerImportLostConnection`.** The new failure path of Design 1: `ImportFinished` finds no row.

1. `newSchedEnv`, one user in `America/Toronto`, `allFixtures`. A hook, on the first data request only, runs `DELETE FROM connections WHERE user_id = $1 AND provider = 'oura'` on the pool, then lets the request go on. Nothing locks that row during the run (the run's `State` read is a plain `SELECT`), so the delete does not wait.
2. `s.runDueAt(t, schedT0)`.
3. Assert: `sync_runs` holds exactly 1 row, `{import 2026-06-16..2026-12-13 failed failed_types [] started 2026-12-13T17:30:00Z}`; no data rows (`checkNoDataRows`); 0 `connections` rows for the person (the hook ran).

Before the fix it fails on both: `sync_runs` holds 2 rows, `ok` (committed with the data) then `failed` (`MarkSynced` gets `ErrNotFound` after the commit, so `runOne` writes a second row on the pool), and every data count is `allFirstCounts`. Not asserted: `imported_at` (its row is gone) and the next pass (the person is not listed by `SyncRuns.Due` without a connection, fix or not); the `retryAfter` wait is NextRun's, already covered by G14.

**Build order.** (1) Set the fix in `schedule.go` and `sync.go` aside (a WIP commit on a side branch, not a bare `git stash`). (2) Commit the gates alone: `oura_sched_test.go` and `oura_sched_helpers_test.go`. (3) Run G23 and G24 against that commit (HEAD's `schedule.go`), `-count=5`, with `TEST_DATABASE_URL`, and paste the output: G23 fails every run with only `sync_runs rows: 2, want 1` and `sent 2 times, want once` lines (no "never waited", "never both waiting", pool hang or 2-minute timeout); G24 fails every run on its row list and data counts; G18 passes. Already seen before this plan: G23 5 of 5 failing with those two lines, G18 5 of 5 passing. (4) Commit the fix and run them again.

## Assumptions

- A1. The fix stays in `runOne`. Moving `MarkSynced` into the transaction is not needed: `last_synced_at` does not feed `NextRun`, and `SyncWith` serves the hand route too.
- A2. `7402217` is written out in the test: `syncLockClass` is unexported in `package store`, and the test is black-box. A comment names it.
- A3. Risk normal: no invariant changes, no migration, no auth, no paid call. Files to edit: `schedule.go`, `sync.go` (comment only), `oura_sched_test.go`, `oura_sched_helpers_test.go`, `BACKLOG.md`, `docs/gotchas.md`, `handoff.md` (7). Of these, 4 are code or tests; the other 3 are the docs every feature updates (`feature` step 8), so the feature skill's "more than 5 files" high-risk line is read as code files here (main session, round 1).
- A4. `docs/architecture.md` (Oura scheduler) does not say when `imported_at` is set, and README line 232 ("set when an import is kept") stays true: no change to either.
- A5. A connection deleted mid-import now undoes that import's data (G24); before, the data stayed for a person with no connection. Nothing stored before the run is touched, and a reconnect imports again, so this is not data loss.

## Out of scope

- BACKLOG's "Two gateways on one database" entry (an undone run's row is written after its rollback, so a second gateway can run the person again): a different gap with a different fix (a savepoint undo before the row). It stays in BACKLOG.
- Docs: drop the BACKLOG entry "Double Oura import" and the last `docs/gotchas.md` line (`TestOuraSchedulerSecondRunner` ... rerun `make test-full`); `handoff.md` drops "Open: double Oura import". Those are this work, not new BACKLOG items.

## Review round 1

1. **medium** — Gates, "Done when" and Gates section. The plan says G1 "fails before the fix on every run" but names no step that shows it. The working tree holds the fix (`schedule.go`) and the gate (`oura_sched_test.go`) together, uncommitted. AGENTS.md "Tests first" wants the gate committed alone and seen failing for the missing behavior. Fix: add a step. Commit the gate alone. Run it against HEAD's `schedule.go` and paste the two failures (`sync_runs rows: 2, want 1`, each request `sent 2 times`). Then commit the fix. Check it fails for that reason, not a hang or a pool wait.

2. **medium** — Design 1, no gate for the new failure path. The plan changes what happens when `ImportFinished` fails: the import is undone, a `failed` row is written, and the retry waits `retryAfter`. Nothing tests it, and the reasoning rests on code no test reaches. Fix: add a small gate. Have the test hook delete the person's `connections` row during the import. Assert that the run ends `failed`, `imported_at` is null, no data rows remain, and the next `RunDue` inside 30 minutes does not fetch. Or drop the claim from the plan.

3. **low** — Gate numbering. The plan calls the new test G1, but the test comment in `oura_sched_test.go` says "G20" and a G1 already exists in `plans/oura-scheduled-sync.md`. Fix: use one name, G20, in the plan and the test.

4. **low** — Design 1, "Why this is safe" versus `sync.go` and `plans/oura-scheduled-sync.md`. `SyncWith`'s doc says connections writes "go to the pool, never the run's transaction". The older plan (lines 113 and 140) says `ImportFinished` is "On the pool" and any `connections` write in the transaction is forbidden. After this change `imported_at` is the one exception. The plan's argument holds: `BeforeCommit` follows every fetch and no refresh runs after it. But "sync.go: no change" leaves the next reader free to move it back. Fix: add one clause to `SyncWith`'s comment, "except `imported_at`, written in `BeforeCommit`, after the last fetch". Add a line in `runOne` too. Log the departure from the old plan in Decisions.

5. **low** — Gate, step 4 and the closing pool paragraph. The pool peak is exactly 4 (test transaction, poll, two runners) and the pool default is `max(4, NumCPU)`. `db.Open` sets no `MaxConns`. There is no headroom. If anything else takes a connection, `s.count` blocks on the pool and the gate hangs until the 2-minute `ctx` instead of failing with a message. Fix: have `schedScratchDB` set `MaxConns` to at least 6, or state in the plan that the poll uses its own connection. Do not rely on the floor.

6. **low** — Scope, Design 2. Changing G18's wait and its asserts is a test tidy that the fix does not need. The plan itself says the early-wait suspect is ruled out. It is small and tightens the test, but it is extra. Fix: keep it only if it stays a few lines in the shared function, or move it to BACKLOG.

## Decisions round 1

1. **Applied.** Gates gets "Build order": fix set aside, gates committed alone, G23 and G24 run `-count=5` against HEAD's `schedule.go` with output pasted, failing only on the named lines (no wait message, pool hang or timeout), then the fix committed. "Done when" points to it. Records the 5 of 5 pre-plan runs.
2. **Applied another way.** Added G24 (connections row deleted mid-import): asserts 1 `failed` row with empty `failed_types`, no data rows, the row gone. Dropped "imported_at null" (its row is gone) and "next RunDue does not fetch" (`SyncRuns.Due` lists active connections only, so it passes with or without the fix). Checked in the code: before the fix the run commits an `ok` row and data, then `MarkSynced` gets `ErrNotFound` and `runOne` adds a `failed` row, so G24 fails on 2 rows and full counts. Added A5.
3. **Applied another way.** One name, but G23, not G20: `plans/oura-scheduled-sync.md` uses G1 to G22, and G20 is already `store/cascade_test.go`'s cascade gate. The new failure-path gate is G24. The test comment `G20` must become `G23`.
4. **Applied.** Design 1 adds the `SyncWith` comment clause (sync.go, comment only) and a `runOne` doc line, and logs the departure from `plans/oura-scheduled-sync.md` lines 113 and 140. A3 now lists 7 files.
5. **Applied.** `schedScratchDB` sets `pool_max_conns=8` in the scratch URL; checked that `pgxpool.ParseConfig` (v5.13.0) reads and strips it, and defaults to `max(4, NumCPU)` otherwise. Design 2 and A3 list `oura_sched_helpers_test.go`.
6. **Rejected.** Already met: G23 needs the person's-lock wait itself (step 3), and in the shared function it is one SQL line plus a 3-line `imported_at` check. Design 2 now says so.

## Review round 2

Scope: the parts changed by Decisions round 1 (Build order, G23, G24, A3 to A5, Design 1 comment lines, Design 2 pool setting). Each applied fix landed in the plan body: Build order and "Done when" (1), G24 and A5 (2), G23 naming (3), the `sync.go` and `runOne` comment lines and the departure note (4), `pool_max_conns=8` (5). Checked against HEAD and the working tree: `ImportFinished` in the transaction reaches the row only after the last fetch; `execOne` returns `ErrNotFound` without aborting the transaction, so G24's failed row path is as described; no table references `connections`; `LockPerson` is also taken by `gcal.go`, but that run never writes the Oura row, so no lock cycle; `pgxpool` v5.13.0 reads `pool_max_conns` through `ParseConfig`, which `db.Open` calls; the `pg_locks` key (`classid` 7402217, `objid` `hashtext(uid)::oid`, `objsubid` 2) matches `syncLockClass` and `LockPerson`.

No findings. 0 high, 0 medium, 0 low.

## Decisions round 2

No findings. The plan is frozen.
