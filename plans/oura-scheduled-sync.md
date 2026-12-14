# Plan: Oura scheduled sync

_Status: **frozen** 2026-12-13 by the user ("you can freeze and start building"), without a Grade session. Do not edit this plan while building against it. Written 2026-12-13 by a Plan session. Reworked the same day, before any gate was written: a first rework made every run a full 180-day pull, from a misread of the user; the user then clarified, and this text follows that clarification._

## Goal

Today an Oura sync runs only when someone calls `POST /v1/users/{userID}/connections/oura/sync`. This plan makes it run by itself:

- A person's **first** run after they connect is an **import**: 180 days of history.
- After that, a run every **hour** fetches the **last 3 days**. Once a day the run fetches the **last 14 days**, to catch late changes.
- A run that **fails partway is undone**: nothing it wrote stays, and its whole range is pulled again on the next try.
- Every run is written down in a log table, so the next run knows what kind of fetch it needs.

**Done when** the gateway, left running against the user's real ring, makes one import and then one run an hour, with a 14-day run once a day, each recorded in `sync_runs`; and every gate below passes.

## Decisions (the user, 2026-12-13)

| # | Question | Answer |
| --- | --- | --- |
| D1 | How far back does the import reach? | **180 days**, the existing default (`ouraSyncDays`). |
| D2 | What does each later run fetch? | **The last 3 days every hour, plus the last 14 days once a day.** Oura changes recent days (scores finish later, the ring uploads late). Re-fetching is safe: same data, no new rows. **Catch-up:** if runs were missed (laptop asleep), a run also reaches back to the last run that was kept. |
| D3 | Where does the timer run? | **Inside the Go gateway.** A loop in the running server. No new process. |
| D4 | How is "import done" recorded? | **A new column, `connections.imported_at`.** Set only by the scheduler, when an import is kept. |
| D5 | What does a failure do? | **Any failure undoes the whole run**: lost access (409), Oura errors (5xx or 429 after retries), network drops, database errors, the run timeout. The user: "all failures count, network and outages too", and "remove the data that was only pulled halfway from our tables". The next try pulls that run's whole range again. A refused scope (`skipped_scope`) is not a failure. |
| D6 | When is an undone run tried again? | **At the next hour.** After lost access (409): the person is skipped until they connect again; every connect clears `imported_at`, so the next run is a full 180-day import. |
| D7 | What if the same type keeps failing? | **After 3 tries in a row, keep what worked.** The 3rd failed try in a row keeps every type that finished, drops the failed types' rows, and logs the failed type names. The failed types are pulled again on later runs. |
| D8 | Record what kind of run it was | **Yes.** Each run's kind (`import`, `daily`, `hourly`), range and outcome go in `sync_runs`. The next run reads it to choose what to fetch. |
| D9 | Is it OK that only `raw_payloads` is the append-only log? | **Yes, as is.** `raw_payloads` keeps every version of every document. Typed tables and `time_series` hold the newest value (upsert). Heart rate has no raw copy, so a changed sample keeps only its new value. |

How this plan reads D5: a run's writes to the data tables are **one database transaction**. A failure rolls it back. Nothing committed is ever deleted, so `raw_payloads` stays append-only.

## What exists today (read before building)

- `oura.Client.Sync(ctx, userID, from, to, names)` in `gateway/internal/providers/oura/sync.go` fetches types in `DataTypes` order and writes each document as it goes, each write its own statement through `*pgxpool.Pool`. Raw first (`RawPayloads.Append`, its own short transaction with a per-document advisory lock), then the typed row (`Resource.Create`, upsert). Samples go to `TimeSeries.Upsert` per 7-day window.
- A failed type today does not stop the sync: the other types go on and **keep** their rows. A failed heart-rate window keeps the windows before and after it. The route answers 502.
- A refresh runs in `Tokens.Locked`: its own transaction, `SELECT ... FOR UPDATE` on the `connections` row, held across the HTTP call to the token URL.
- On `ErrReconnectNeeded` / `ErrNotConnected` the sync returns at once. Rows already written **stay** (BACKLOG: "Decide whether a partial sync should count"). D5 decides it: they go.
- `missing_scopes` is written per type, the moment a refusal is seen (`SyncState.AddMissingScopes`). `last_synced_at` is written at the end if any type is `ok` (`SyncState.MarkSynced`).
- The route's default range: `to` = today in the user's zone (`zoneOf` in `internal/api/oura.go`), `from` = `to` − 180 days.
- Every store type holds a `*pgxpool.Pool`. Nothing can write inside a caller's transaction yet.
- No existing gate asserts that rows stay when a type fails, so D5 breaks no gate.
- pgx v5.13.0 (checked in the module cache): `pgx.Tx` has `Begin` (a savepoint, "pseudo nested transaction"), `Exec`, `Query`, `QueryRow`, as `*pgxpool.Pool` does. `pgx.BeginFunc` takes anything with `Begin`.

## Scope

In:

- Migration `0003_sync_schedule`: `connections.imported_at`, table `sync_runs`.
- The store can write inside one transaction (`Store.InTx`).
- A sync writes all data in one transaction, with one savepoint per type and a per-person lock. Any failure rolls it back, unless the caller asks to keep what worked.
- A pure function that decides each person's next run.
- A scheduler loop in the gateway process, started from `main.go`, that runs due people one at a time.
- `Tokens.Connect` clears `imported_at`.
- `README.md` and `.env.example` for the new env var.

Out (to `BACKLOG.md` by the build session):

- **Webhooks.** Still need a public HTTPS URL and API auth.
- **Running people in parallel.** One at a time is enough for the 10-user cap of a new Oura app. The refresh-holds-a-connection item stays open for then.
- **The hand route's retry waits.** The hand route still waits inside the HTTP request. The scheduler has no HTTP caller, so its waits are harmless.
- **An API route to read `sync_runs` or `imported_at`.** SQL is enough until a frontend needs "import in progress".
- **Heart-rate history** (D9).
- **Recording hand-route runs in `sync_runs`.**
- **Starting the import at once after a reconnect that was not caused by lost access** (say, to grant a refused scope). It starts at the next hour (A9).

## Design

### Migration `0003_sync_schedule`

```sql
-- When the scheduler's import was last kept for this connection. Null: the next run is an import.
-- Cleared by every connect, so a reconnect imports again (user, 2026-12-13).
ALTER TABLE connections ADD COLUMN imported_at timestamptz;

-- One row per scheduled run, written once and never updated.
CREATE TABLE sync_runs (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider      text        NOT NULL CHECK (provider IN ('oura', 'whoop', 'gcal', 'msgraph')),
    kind          text        NOT NULL CHECK (kind IN ('import', 'daily', 'hourly')),
    from_day      date        NOT NULL,
    to_day        date        NOT NULL CHECK (from_day <= to_day),
    outcome       text        NOT NULL CHECK (outcome IN ('ok', 'partial', 'failed', 'discarded')),
    failed_types  text[]      NOT NULL DEFAULT '{}',
    started_at    timestamptz NOT NULL,
    finished_at   timestamptz NOT NULL
);
CREATE INDEX sync_runs_user_idx ON sync_runs (user_id, provider, started_at DESC);
```

`sync_runs` has no `updated_at` or trigger: like `raw_payloads`, a row is written once. `failed_types` holds Oura type names only, never values. The `.down.sql` drops the table and the column.

`outcome`:

| Value | Meaning | Data |
| --- | --- | --- |
| `ok` | No type `failed` (`skipped_scope` is fine). | Kept. |
| `partial` | The 3rd failed try in a row (D7): some types `failed`. | Kept, minus every failed type's rows. |
| `failed` | A type `failed`, or the run timed out, or a store error outside a type, or the commit failed. | Undone. |
| `discarded` | Stopped by `ErrReconnectNeeded` or `ErrNotConnected` (the 409 cases). | Undone. |

"Kept" runs are `ok` and `partial`. Only they count as the last import, the last sweep, or the catch-up anchor below.

### Store

- `internal/store` gains a small interface that both `*pgxpool.Pool` and `pgx.Tx` satisfy (`Begin`, `Exec`, `Query`, `QueryRow`). The store types and `queryOne` / `queryMany` / `execOne` take it instead of `*pgxpool.Pool`. No SQL changes.
- `Store.InTx(ctx, fn func(tx *Store) error) error` runs `fn` with a `*Store` whose tables write inside one transaction. `fn` returning an error rolls back.
- `RawPayloads.Append` keeps its own `pgx.BeginFunc`. Inside a transaction that becomes a savepoint, and its `pg_advisory_xact_lock` is held until the outer commit. That is fine: the per-person lock (below) already keeps two runs for one person apart.
- New `SyncRuns` (hand-written, like `SyncState`, not mounted as CRUD):
  - `Add(ctx, SyncRun) error`: one insert.
  - `Due(ctx, provider)`: one row per connection with `status = 'active'` and an access token, as a `PersonState` (below), plus `user_id`.
  - `State(ctx, userID, provider)`: the same for one person (for the re-check after the lock).
- `SyncState.ImportFinished(ctx, userID, provider, at)` sets `imported_at`. On the pool.
- `Tokens.Connect` also sets `imported_at = NULL`, on insert and on update.

### The sync writes in one transaction

`Client.Sync` keeps its signature, its report shape and its codes. It calls a new `Client.SyncWith(ctx, userID, from, to, names, opts)` with zero options. `opts` holds:

- `KeepPartial bool`: on failed types, keep the types that finished (D7). The scheduler sets it on the 3rd try.
- `InTx func(tx *store.Store, report map[string]TypeReport) (proceed bool, err error)`, called twice by the scheduler: once right after the lock (may say "not due any more, stop"), and once just before commit (inserts the `sync_runs` row). Names are the builder's choice; the behavior is the plan.

Steps:

1. `Start` runs first, on the pool, as now. A refresh commits on its own.
2. Then `Store.InTx`. The first statement takes `pg_advisory_xact_lock(<sync lock class>, hashtext(user_id))`: a second sync for the same person (hand route, or a second gateway) waits until the first commits or rolls back. The class number differs from `rawLockClass` and the migration lock.
3. Each type runs inside its own savepoint (`tx.Begin`), in `DataTypes` order. When a type ends `failed` (fetch error after retries, network error, store error, a failed sample window), its savepoint is rolled back: that type's half-written rows go. The sync goes on to the next type, as today, so the report is complete. Without the savepoint, a store error would make Postgres refuse every later statement.
4. `ErrReconnectNeeded` or `ErrNotConnected` from any type: stop, roll back everything. The route still answers 409, same body.
5. At the end:
   - No type `failed` → commit. Outcome `ok`.
   - Some type `failed` and `KeepPartial` → commit (the failed types were already rolled back). Outcome `partial`.
   - Some type `failed` and not `KeepPartial` → roll back everything. Outcome `failed`.
6. After a commit with at least one `ok` type: `MarkSynced` on the pool, as now. After a rollback: `last_synced_at` is not touched.

**The report after a rollback.** The hand route still answers 502 (a type failed) or 409, same body shape. But nothing was kept, so every type's `inserted`, `updated`, `deleted` and `raw_appended` are 0 in the report; `status`, `fetched` and `rejected` stay as they were. A failed type kept out of a `partial` commit also reports 0 for those four counts.

**What never goes in the run's transaction**, and why:

- **Token writes and status changes** (`Tokens.Locked`, `revoke`). Refresh tokens are single-use. If a refresh committed with the run and the run rolled back, the stored refresh token would be the dead one, and the person would be locked out.
- **Any write to the `connections` row** (`AddMissingScopes`, `MarkSynced`, `imported_at`). The run's transaction would hold that row's lock until commit. A refresh later in the same run takes `SELECT ... FOR UPDATE` on that row from another pool connection, and would wait for ever on its own run. Data rows reference `users`, not `connections`, so they take no lock on this row.

So `AddMissingScopes` still writes at once, on the pool, and is **not** rolled back. That is right: a refused scope is not a failure (D5), and a reconnect replaces the list anyway.

**The hand route** gets the same rule (one sync, one rule): any failure undoes its whole run. It never sets `KeepPartial`, never writes `sync_runs`, never sets `imported_at`. Side effect: a caller that hangs up mid-sync cancels the request context, and the whole run rolls back.

### Choosing the next run (pure)

`oura.NextRun(p PersonState, now time.Time) (Run, bool)` in `internal/providers/oura/schedule.go`. No I/O, so every rule is a unit gate.

`PersonState`:

| Field | From |
| --- | --- |
| `TZ` | `users.timezone` |
| `ImportedAt *time.Time` | `connections.imported_at` |
| `LastStarted *time.Time`, `LastOutcome string` | the newest `sync_runs` row, any outcome |
| `LastSweep *time.Time` | `started_at` of the newest **kept** `import` or `daily` run |
| `Anchor *string` | `to_day` of the newest **kept** run (`YYYY-MM-DD`) |
| `FailStreak int` | how many of the newest rows, in a row, are `failed` (stops at the first row that is not) |

`Run`: `Kind`, `From`, `To` (both `YYYY-MM-DD`), `KeepPartial`.

Rules, in order:

1. **Due?** Yes if `LastStarted` is null (never run: a new connection starts at once), or `LastOutcome` is `discarded` (the connection is listed, so it is active again: the person reconnected, start at once), or `now − LastStarted ≥ 1 h`. Not due → `false`. So a `failed` run waits for the next hour (D6).
2. **`To`** = today in `TZ` at `now`. Same zone rule as the route (IANA name or `±HH:MM`; anything else is UTC). The route's `zoneOf` and default-range code move to package `oura`, so both use one rule.
3. **Kind and `From`:**
   - `ImportedAt` null → `import`, `From = To − 180 days`.
   - else `LastSweep` null or `now − LastSweep ≥ 24 h` → `daily`, `From = To − 13 days` (14 dates).
   - else → `hourly`, `From = To − 2 days` (3 dates).
4. **Catch-up** (daily and hourly only): if `Anchor` is set and earlier than `From`, `From = Anchor`. The anchor's own day is fetched again.
5. **Clamp:** `From` is never earlier than `To − 180 days`.
6. **`KeepPartial`** = `FailStreak ≥ 2`: this is the 3rd try in a row.

An undone run changes no kept state, so the next try gets the same kind and at least the same range (D5): an undone import is an import again; an undone daily is a daily again, because `LastSweep` did not move; an undone hourly reaches back to the same anchor.

### The scheduler

`oura.Scheduler` in `internal/providers/oura/schedule.go`. Fields: the pool `*store.Store`, a `*Client`, `Now`, `Tick` (default 1 minute), `RunTimeout` (default 10 minutes).

- `Run(ctx)`: one pass at start, then one pass per `Tick`, until `ctx` ends. Each pass reads the database, so a restart, or a Mac that slept, simply finds who is due. No in-memory timer decides who is due.
- `RunDue(ctx) error`: one pass. Gates call this with a fake clock.
  1. `SyncRuns.Due` lists active connections with tokens. `error`, `revoked` and `pending` rows are not listed, so they cost no Oura call.
  2. Oldest `LastStarted` first (null first). For each person `NextRun`; skip if not due.
  3. Run one at a time, each under its own `RunTimeout` context, through `SyncWith` with the run's range, all types, and its `KeepPartial`.
  4. Right after the per-person lock, inside the transaction, read `SyncRuns.State` again and call `NextRun` again. Not due any more (another runner just did it) → roll back, no row. This is how two gateways stay correct without a global lock.
- After each run:
  - Kept (`ok`, `partial`): the `sync_runs` row is inserted **inside** the run's transaction, just before commit, so data and log land together. An `import` → `ImportFinished`. A `partial` logs `oura run kept with failures` and the failed type names.
  - Undone (`failed`, `discarded`): the row is inserted after the rollback, on the pool. A timeout or a commit failure is `failed` with empty `failed_types`.
  - Cancelled by shutdown (the parent `ctx` ended): no row. The person is still due at the next start.
  - `discarded`: nothing else. `Start` or the 401 path already set `status`, so the person is skipped until they connect again (D6).
- Logs: one line per run: `kind`, `outcome`, duration, failed type names. **No user id**, token, body or health value. `sync_runs` holds the per-person detail.
- Pool use: one run transaction, plus one short connection for a refresh or a state write. A hand-route sync for the same person waiting on the lock holds one more. That fits the pool's minimum of 4.

### Wiring and config

| Var | Meaning |
| --- | --- |
| `OURA_SCHEDULER` | `off` turns the loop off. Default: on. The loop starts only when Oura is configured (`OURA_CLIENT_ID`, `OURA_CLIENT_SECRET`, `TOKEN_ENC_KEY`). |

`main.go` starts `Scheduler.Run` in a goroutine next to the HTTP server, with the signal context, and waits for it on shutdown. `api.NewServerWithConfig` does **not** start it, so `newTestServer` and every existing test run without a background loop. The `oura.Config` built in `ouraSync` moves to one helper that the route and `main.go` share.

### Append-only, in one place (D9)

| Table | On a repeat or a change |
| --- | --- |
| `raw_payloads` | Append-only log. A new row only when a document's hash changes. Never updated. Rows go only when the user is deleted. Unchanged. An undone run's rows were never committed, so nothing committed is removed. |
| `sleep_sessions`, `workouts`, `daily_scores` | Upsert on `(user_id, source, source_id)`: the current value. `sleep` with `type=deleted` deletes the typed row; its raw versions stay. Unchanged. |
| `time_series` | Upsert on `(user_id, source, metric, ts)`: the current value. No history. Unchanged. |
| `sync_runs` | New. One row per scheduled run, never updated. |

So "a run over unchanged data changes nothing" holds for every data table. `sync_runs` grows by one row per run, by design.

### BACKLOG items "revisit with the scheduler"

- **Refresh holds a DB connection across the token call.** Not changed. The scheduler runs one person at a time, so it holds at most one such connection at once. Keep the item open for parallel runs.
- **Retry waits inside the request.** Not changed. In the scheduler the waits run in the background, with no HTTP caller to time out, under the 10-minute run limit. Keep the item open for the hand route.
- **A sync stopped by 409 keeps its rows.** Decided by D5: it no longer does, and neither does any other failed sync. The build removes the item.

## Invariants

1. A person's first scheduled run after any connect is an `import` from `To − 180 days` to `To`, `To` being today in the person's zone.
2. After the import is kept, a run is `daily` (`To − 13`) if no kept `import` or `daily` run started in the last 24 hours, else `hourly` (`To − 2`). `From` reaches back to the newest kept run's `to_day`, and never before `To − 180`.
3. The scheduler starts at most one run per person per hour. Exceptions: a person with no run yet, or whose last run was `discarded`, runs at the next pass.
4. A connection that is `error`, `revoked`, `pending` or has no tokens gets no Oura call and no `sync_runs` row from the scheduler.
5. A sync in which any type fails, or which stops on 409, leaves `raw_payloads`, `sleep_sessions`, `workouts`, `daily_scores` and `time_series` exactly as they were before it started. The one exception is invariant 6. True for the hand route too.
6. On the 3rd scheduled try in a row that fails, the types that finished are kept, and the failed types leave no row from that run.
7. An undone run's next try has the same kind, and a range that starts no later than the undone one.
8. Tokens, `status` and `missing_scopes` written during a sync stay written when its data is undone.
9. A sync never waits on a lock that it holds itself. A refresh mid-run, after data and missing-scope writes, finishes.
10. Two syncs for the same person never write at the same time.
11. Every scheduled run that is not cut by shutdown leaves exactly one `sync_runs` row with its kind, range, outcome and failed types. A kept run's row commits with its data.
12. `imported_at` is set when an import is kept (`ok` or `partial`). Every connect sets it null. The hand route never sets it.
13. A repeat run over unchanged Oura data adds no row to any data table (`oura-ingest` invariant 5).
14. Scheduler log lines hold no user id, token, Oura body or health value.
15. Deleting a user deletes their `sync_runs`.
16. The hand route's request and response keep their shape, codes and defaults.

## Gates (for the "Write the gates" session)

Database gates go through `make test-full`, against the existing fake Oura and helpers (`internal/providers/oura/fake_test.go`, `internal/api/oura_sync_helpers_test.go`). The clock is injected; nothing really waits.

Fixed example for range gates: user zone `America/Toronto`, `now = 2026-12-13T15:00:00Z` (10:00 local), so `To = 2026-12-13`. Then import `From = 2026-06-16`, daily `From = 2026-11-30`, hourly `From = 2026-12-11`.

| # | Gate | Asserts | Invariant |
| --- | --- | --- | --- |
| G1 | `NextRun` kinds (unit) | Table-driven. `ImportedAt` null, never run → `import` 2026-06-16..2026-12-13, due. Imported, `LastSweep` 25 h ago → `daily` 2026-11-30..2026-12-13. Imported, `LastSweep` 2 h ago, `LastStarted` 61 min ago → `hourly` 2026-12-11..2026-12-13. | 1, 2 |
| G2 | `NextRun` due (unit) | Never run → due. Last run `ok` 59 min ago → not due; 60 min → due. Last `failed` 5 min ago → not due. Last `discarded` 5 min ago → due. | 3 |
| G3 | `NextRun` catch-up and zone (unit) | Hourly with `Anchor` 2026-12-01 → `From` 2026-12-01. `Anchor` 2026-12-12 → `From` 2026-12-11. `Anchor` 2026-01-01 → `From` 2026-06-16 (clamp). `now = 2026-12-14T03:00:00Z`, zone `America/Toronto` → `To` 2026-12-13; `UTC` → 2026-12-14; `-05:00` → 2026-12-13; `Not/AZone` → 2026-12-14. | 1, 2 |
| G4 | `NextRun` keep-partial (unit) | `FailStreak` 0 and 1 → `KeepPartial` false; 2 and 3 → true. | 6 |
| G5 | Any failure undoes (hand route) | Connect, sync once (rows R0 per data table). Change one fixture doc per shape. Then three subtests, each from R0: (a) the fake answers 500 on every try for the **2nd** heart-rate window; (b) the fake drops the connection for `workout`; (c) the fake answers 500 for `ring_battery_level` (the last type). Each: route 502; row counts in all 5 data tables equal R0; the changed docs' typed fields hold the old values; every type in the report has `inserted`, `updated`, `deleted`, `raw_appended` = 0; `last_synced_at` unchanged. | 5, 16 |
| G6 | Refused scope is not a failure | `daily_spo2` answers "Missing Scopes": route 200, every other type's rows are kept (counts as a normal first run minus `daily_spo2`). | 5 |
| G7 | 409 undoes | From R0 with changed docs, the fake answers 401 after a good refresh on the last type. Sync: 409 `oura_reconnect_needed`, `status=revoked`. Row counts equal R0, the changed docs' typed fields hold the old values. The stored refresh token opens to the one the fake issued in that run. | 5, 8 |
| G8 | 409 on the first run | A fresh connection, the fake refuses after a good refresh on the last type: 0 rows for that user in all 5 data tables. | 5 |
| G9 | No self-wait | The fake answers `daily_spo2` "Missing Scopes", then expires the token so a 401 forces a refresh on a later type, then serves 200. The sync returns within 10 s (context deadline), status 200, `missing_scopes` contains `spo2`, the token URL hit once. | 9 |
| G10 | DB error undoes | The test adds a trigger to `sleep_sessions` that raises for one fixture `source_id`, syncs, then drops the trigger. `sleep` reports `failed`; route 502; 0 rows for that user in all 5 data tables (fresh connection). | 5 |
| G11 | Same-person lock | Sync A starts; the fake holds A's first data response. Once the fake has seen it, sync B starts for the same user; 500 ms later the fake lets A go. In the fake's request log, every data request of B comes after the last data request of A. Both 200. Row counts as after one run. | 10 |
| G12 | Scheduler: import, hourly, daily | `RunDue` at t0 (the fixed example): one `import` row, `ok`, range as G1; `imported_at` set; the fake got `start_date=2026-06-16`. t0+30 min: no new row, no Oura request. t0+61 min: one `hourly` row, the fake got `start_date=2026-12-11`; data row counts unchanged. t0+24 h+1 min (`To` is now 2026-12-14): one `daily` row, `start_date=2026-12-01`. | 1, 2, 3, 11, 12, 13 |
| G13 | Scheduler skips lost access | Three users: `active`, `error`, `revoked`. `RunDue`: Oura requests only for the `active` one; `sync_runs` rows only for it; the other two have 0 rows and unchanged `status`. | 4 |
| G14 | Failure streak, then keep | The fake fails `daily_stress` with 500 on every try. `RunDue` at t0: one `import` row `failed`, `failed_types = {daily_stress}`, 0 data rows, `imported_at` null. t0+1 min: no row, no request. t0+61 min: `import` again, `failed`, 0 data rows. t0+122 min: `import`, `partial`, `failed_types = {daily_stress}`; every other type's rows present; 0 `raw_payloads` rows of `daily_stress`; `imported_at` set. t0+183 min: an `hourly` row. | 6, 7, 11, 12 |
| G15 | Undone daily stays daily | After a kept import at t0: the fake fails `sleep` with 500. t0+24 h+1 min: a `daily` row, `failed`. The fake recovers. t0+25 h+2 min: a `daily` row again, `ok`, `start_date=2026-12-01` (`To` 2026-12-14). | 7 |
| G16 | 409, then reconnect | Imported user; at t0+61 min the fake refuses after refresh mid-run: one `hourly` row `discarded`, data counts unchanged. t0+2 h: no request, no row. Reconnect through the callback: `imported_at` null. `RunDue` the same minute: one `import` row, `ok`. | 1, 3, 5, 12 |
| G17 | Hand route sets nothing | A hand sync that ends `ok`: `imported_at` null, 0 `sync_runs` rows. | 12, 16 |
| G18 | Second runner | Two `Scheduler`s on one database run `RunDue` together for one due user: exactly one `sync_runs` row, one set of Oura requests. | 10, 11 |
| G19 | Logs | Capture `slog` across G12 to G16. No user id string, fixture token, fixture `bpm` or `score` appears. Each run logs one line with `kind` and `outcome`. | 14 |
| G20 | Cascade | Delete a user with `sync_runs` rows: 0 left. | 15 |
| G21 | Migration round trip | `0003` up, down, up again on the test database: succeeds; after down, `connections` has no `imported_at` and `sync_runs` does not exist. | — |
| G22 | Connect clears the import | A connection with `imported_at` set; `Tokens.Connect` again: `imported_at` null. | 12 |

Regression: every existing Oura gate (`TestOuraSyncAll`, `TestOuraSyncTimeSeries`, `TestOuraSyncReconnectNeeded`, and the rest) must still pass unchanged. Invariant 16 rests on them.

## Phases (build one at a time, stop at each boundary)

1. **Storage.** Migration `0003_sync_schedule`; the store interface and `Store.InTx`; `SyncRuns`; `SyncState.ImportFinished`; `Tokens.Connect` clears `imported_at`. Gates G20, G21, G22.
2. **One transaction per sync.** `SyncWith`, per-person lock, savepoint per type, undo on any failure, `KeepPartial`, connection-row writes kept outside, the zeroed report. Gates G5 to G11. All existing gates still pass.
3. **Next-run rule.** `NextRun`, with `zoneOf` and the range code moved to package `oura` (the route uses them). Gates G1 to G4.
4. **Scheduler.** `Scheduler`, `RunDue`, `Run`, the shared client helper, `main.go` wiring, `OURA_SCHEDULER`. Update `README.md` (what runs by itself, `sync_runs` SQL, the env var), `.env.example`, `BACKLOG.md` (remove the 409 item; note the two kept items). Gates G12 to G19.
5. **Real run (needs a human).** Run `make run` against the user's real ring for at least 2 hours, and again the next day. In `psql`: one `import` row (`ok`), then about one `hourly` row an hour, and one `daily` row a day; `raw_payloads` grows only when Oura changed a document; no warning lines in the log.

## Assumptions (stated, building goes on)

- **A1.** `sync_runs` is read only by the scheduler and by SQL. No HTTP route reads it.
- **A2.** The hand route follows D5 (any failure undoes its run), with no 3-try rule: a hand run is one try that someone is watching.
- **A3.** `missing_scopes` additions are not rolled back. The reconnect replaces them.
- **A4.** The user's real account has `imported_at` null after the migration, so the first pass imports again. Its data is already stored, so that run adds 0 rows.
- **A5.** "Today" for a run is the person's `users.timezone`, as the route does. A person who travels gets their home zone's day; the ranges overlap by days.
- **A6.** A run cut by shutdown leaves no `sync_runs` row and does not add to the fail streak.
- **A7.** A timeout on the 3rd try cannot keep anything (its context is gone): it is `failed`, and the 4th try keeps partial again.
- **A8.** One gateway runs today (localhost only). G18 keeps a second one correct anyway.
- **A9.** A reconnect that was not caused by lost access (say, to grant a refused scope) clears `imported_at`, but the import waits for the next hour, because the last run was not `discarded`.
- **A10.** 3 days is `To − 2` (today and the two days before). 14 days is `To − 13`. 180 days is `To − 180`, the route's existing rule.
- **A11.** A run with no errors costs about 21 Oura requests (17 document types once each, one window each for heart rate and battery). A 180-day import of a full history is about 70 requests and a guessed 1 to 3 minutes, under the 10-minute `RunTimeout`; measured only on 20 days of data (18.6 s).

## Review
