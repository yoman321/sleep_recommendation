# Plan: one Oura import when two runners meet

_Status: draft 2026-12-20. Risk: normal. Asked by the user: "there is a new issue for flaky test, fix it" (BACKLOG "Found while working", "Double Oura import")._

## Goal

1. **A second runner imports again.** `TestOuraSchedulerSecondRunner` (G18 of `plans/oura-scheduled-sync.md`, `gateway/internal/api/oura_sched_test.go`) fails about 1 run in 20 under `make test-full`: 2 `import` rows for one person, every Oura request sent twice. Cause, checked in the code: in `runOne` (`gateway/internal/providers/oura/schedule.go`) the kept run's `sync_runs` row is written inside the run's transaction (`BeforeCommit`), but `connections.imported_at` is written by `s.Store.SyncState.ImportFinished` on the pool after the commit, and `SyncWith` (`sync.go`) runs `MarkSynced` on the pool before that. The person lock is `pg_advisory_xact_lock` (`store.SyncRuns.LockPerson`), let go at commit. A runner waiting on it then reads the state in `AfterLock` with the import row present and `imported_at` null; `NextRun` owes an import, so it fetches all 180 days again. Why it matters: a second full import costs Oura calls (no data harm, rows upsert), it can happen with two gateways on one database, and the flaky test blocks the verify step.
2. **The other suspect is ruled out.** The test's wait (`pg_locks ... advisory AND NOT granted`) cannot see other packages' locks: each scheduler test runs in its own scratch database (`schedScratchDB`, `oura_sched_helpers_test.go`) and the query filters `database = current_database()`. And an early end of the wait alone cannot double the import, since the second runner asks `NextRun` again under the lock. Still, the wait matches any advisory waiter, not this person's lock. Why it matters: a tidy wait says what it means.

**Done when** G1 fails before the fix on every run (2 import rows, each data request sent twice), and after the fix G1 and G18 pass `go test -count=20 -run 'TestOuraSchedulerSecondRunner' ./internal/api` (from `gateway/`, with `TEST_DATABASE_URL`); `make test-full`, `make vet`, `make lint`, `make build` exit 0; the BACKLOG entry and the gotchas line are gone.

## Design

### 1. `imported_at` commits with the import

- `schedule.go`, `runOne`, the `BeforeCommit` closure: after `tx.SyncRuns.Add`, when `run.Kind == KindImport`, call `tx.SyncState.ImportFinished(ctx, userID, "oura", row.FinishedAt)`; on error return `fmt.Errorf("set imported_at: %w", err)`. Then `kept = true`. Both outcomes `ok` and `partial` set it, as today (G14's partial import wants `imported_at` = t3).
- Drop the post-commit block (`if kept && run.Kind == KindImport { ... ImportFinished ... }`, its `doneCtx` and its warning).
- Why: the data, the `sync_runs` row and `imported_at` then commit at once, while the person lock is held. A runner that gets the lock next sees `imported_at` set, `LastSweep` at or after the slot, and `NextRun` goes to `eveningRun`: not due, so `AfterLock` stops it with `ErrSyncStopped`.
- Why this is safe in the transaction: `SyncWith`'s comment keeps token, status, `missing_scopes` and `last_synced_at` writes on the pool, because a refresh later in the run (the 401 path, `Tokens.Locked`, `SELECT ... FOR UPDATE` from another connection) would wait for ever on a row its own run had locked. `BeforeCommit` runs after every type is fetched, so no refresh follows it. Between the `UPDATE` and `COMMIT` the run waits on nothing. The writers that can hold the row before it (`Start`'s `Tokens.Locked`, a connect, the connection routes) never take the person lock, so there is no cycle; at worst the run waits for one `Start` refresh (up to its 15 s timeout).
- What changes when `ImportFinished` fails: today the data stays, a warning is logged, the row says `ok`, and the next tick (1 min) imports all 180 days again, every minute while the failure lasts. After: the import is undone and `runOne`'s default branch writes a `failed` row (`failed_types` empty, warning `oura run could not finish` with the sqlstate only). Why that is fine: both ways the next sweep is a full import, so nothing is lost; the row now tells the truth; and the retry waits `retryAfter` (30 min, 1 h past `keepAfter` failures) instead of each minute. A failure here means the connection row is gone (`ErrNotFound`) or the database failed, when the commit would likely fail too.
- Shutdown during `BeforeCommit` now undoes the import and leaves no row (the `ctx.Err()` branch), so the next start imports again. Today's `context.WithoutCancel` was only needed because the write came after the commit.
- `runOne`'s doc comment: say the kept run's row and, for an import, `imported_at` are written in the run's transaction.
- `sync.go`: no change. Its comment lists the pool writes by name; `imported_at` is not one of them, and `BeforeCommit`'s doc already says what it writes lands with the data.

### 2. G18 waits on this person's lock only (test-only tidy, not a gate)

- `oura_sched_test.go`: G18's wait adds `AND classid = 7402217 AND objid = hashtext($1)::oid AND objsubid = 2`, with `$1` the user id. Postgres shows a two-`int4` advisory key with the first key in `classid`, the second in `objid`, and `objsubid` 2; 7402217 is `store.syncLockClass`, and `LockPerson` keys on `hashtext(user_id)`. `::oid` turns a negative hash into the same unsigned value `pg_locks` shows.
- G18 and G1 share one function, `scenarioSecondRunner(t, holdRow bool)`, so G1 asserts exactly what G18 asserts. The shared checks add one line: `imported_at` = `schedT0`. That tightens G18; it relaxes nothing.

## Invariants this keeps

- Core rows are unique on `(user_id, source, source_id)`; running a fetch twice changes nothing. The fix removes the second fetch; the upserts are untouched.
- `raw_payloads` is append-only: no new write to it.
- OAuth tokens are only stored encrypted and never logged: the token path (`Start`, `Tokens.Locked`) is untouched.
- Request and run logs hold no ids or values: the removed warning and the new failure path log the sqlstate only (`storeErrAttr`).
- Every timestamp is UTC: `ImportFinished` stores `at.UTC()`.
- A missing value stays null: `imported_at` stays null until an import commits.
- G17 still holds: the hand route (`Sync`, no `BeforeCommit`) never sets `imported_at` and writes no `sync_runs` row.

## Gates

**G1, database, `package api_test`, `gateway/internal/api/oura_sched_test.go`, `TestOuraSchedulerSecondRunnerImportCommit`.** Deterministic: it holds the gap after the commit open instead of hoping a runner lands in it.

1. `newSchedEnv`, one user in `America/Toronto`, `allFixtures`, clock at `schedT0`. A hook holds the first data request until released, as G18.
2. Two `s.scheduler()` run `RunDue` at once.
3. When a request is held: wait (20 ms polls, at most 10 s, stop if a runner returned) until `pg_locks` shows 1 advisory lock not granted with `classid = 7402217`, `objid = hashtext(uid)::oid`, `objsubid = 2`. Not seen → `t.Errorf`. This means the other runner has passed `Start`, whose `Tokens.Locked` would otherwise block on step 4.
4. A test transaction on the pool runs `SELECT 1 FROM connections WHERE user_id = $1 AND provider = 'oura' FOR NO KEY UPDATE`. `NO KEY UPDATE` blocks `UPDATE connections` (imported_at, last_synced_at) and `FOR UPDATE`, but not the data writes: no table references `connections`.
5. Release the hook. Wait (same polls) until exactly 2 backends in the scratch database have `cardinality(pg_blocking_pids(pid)) > 0`. Not seen → `t.Errorf`. Before the fix: runner A committed and waits on the row in `MarkSynced`; runner B got the lock, found `imported_at` null, imported again, committed, and waits there too. After: A waits on the row inside its transaction (`ImportFinished`), B waits on the person lock behind A.
6. Roll back the test transaction; wait for both runners.
7. Assert: both `RunDue` return nil; `sync_runs` holds exactly 1 row, `{import 2026-06-16..2026-12-13 ok failed_types [] started 2026-12-13T17:30:00Z}`; the data requests cover all 19 types with the import range (`checkFetched`); each distinct request (type plus query) was sent exactly 1 time; the token URL was hit 0 times; `imported_at` = `schedT0` (2026-12-13T17:30:00Z); every row count equals `allFirstCounts`.

Before the fix it fails every run on two values: `sync_runs rows: 2, want 1` and each data request `sent 2 times, want once`. Pool use at the peak is 4 connections (test transaction, the poll, two runners), the pool's floor (`pgxpool` `defaultMaxConns` 4, or `NumCPU` if more).

G18 itself stays a non-gate: before the fix it passes about 19 runs in 20.

## Assumptions

- A1. The fix stays in `runOne`. Moving `MarkSynced` into the transaction is not needed: `last_synced_at` does not feed `NextRun`, and `SyncWith` serves the hand route too.
- A2. `7402217` is written out in the test: `syncLockClass` is unexported in `package store`, and the test is black-box. A comment names it.
- A3. Risk normal: no invariant changes, no migration, no auth, no paid call. Files to edit: `schedule.go`, `oura_sched_test.go`, `BACKLOG.md`, `docs/gotchas.md`, `handoff.md` (5).
- A4. `docs/architecture.md` (Oura scheduler) does not say when `imported_at` is set, and README line 232 ("set when an import is kept") stays true: no change to either.

## Out of scope

- BACKLOG's "Two gateways on one database" entry (an undone run's row is written after its rollback, so a second gateway can run the person again): a different gap with a different fix (a savepoint undo before the row). It stays in BACKLOG.
- Docs: drop the BACKLOG entry "Double Oura import" and the last `docs/gotchas.md` line (`TestOuraSchedulerSecondRunner` ... rerun `make test-full`); `handoff.md` drops "Open: double Oura import". Those are this work, not new BACKLOG items.
