# Plan: Oura sample type keeps `failed`

_Status: **frozen** 2026-12-15, after its findings were decided (see `## Decisions`). Bug from `BACKLOG.md`, "Found while working"._

## Goal

In `syncSamples` (`gateway/internal/providers/oura/sync.go`), a sample type fetches 7-day windows one by one. A window that fails (5xx after retries, a network error) sets the type to `failed`, and the next window is still fetched. If a later window is refused for a missing scope, the code sets the status to `skipped_scope` and stops. That overwrites `failed`.

So the failure is lost:

- `syncTypeSaved` does not roll back the type's savepoint (it only does for `failed`), so the windows that worked stay.
- `SyncWith` sees no `failed` type and keeps the run.

D5 of `plans/oura-scheduled-sync.md` says any failure undoes the whole run. D7 says that, when a run is kept on the 3rd try (`KeepPartial`), the failed types' rows are dropped. Both break here.

**Done when** the gate below passes, and `make test-full`, `make vet`, `make lint`, `make build` pass.

## The fix

In `syncSamples`, on a scope refusal: stop the type as today, but keep `failed` if the type is already `failed`. Only an `ok` type becomes `skipped_scope`.

```go
if status == StatusSkippedScope {
	if r.Status != StatusFailed {
		r.Status = status
	}
	return r, nil
}
r.Status = status
continue
```

Nothing else changes:

- The refused scope is still added to `connections.missing_scopes` at once, on the pool, by `refused`. That write is not part of the run, so it stays when the run is undone. Same as a plain `skipped_scope` today.
- The type still stops at the scope refusal. Later windows are not fetched.
- The report shows `failed` for the type. A `failed` type has no "also refused a scope" mark; the scope shows in `missing_scopes`.
- Only `syncSamples` has more than one fetch per type. `syncType` (date types) fetches once, so it cannot hit this.

## Invariants this keeps

- D5: a run with a failed window is undone, whatever comes after it in the same type.
- D7: under `KeepPartial`, a type with a failed window has none of its rows kept; the other types are kept.
- A scope refusal is recorded in `missing_scopes` even when the run is undone (`plans/oura-scheduled-sync.md`, "So `AddMissingScopes` still writes at once").

## Gate

New file `gateway/internal/providers/oura/sync_keep_failed_test.go`, `package oura_test`, using the helpers in `fake_test.go` (`newEnv`, `env.client`, `fakeOura.setData`). It needs `TEST_DATABASE_URL`; it skips without it, like the other database tests there.

`TestOuraSyncKeepsFailedAfterScope`. One user, connected with all scopes and a token good for 24 hours. Sync types `sleep` and `heartrate`, range `2026-11-01`..`2026-11-20`. That range gives 4 heart-rate windows (`sampleWindows`: 2026-10-31T10:00Z to 2026-11-21T12:00Z, 21 days 2 hours).

The fake's data handler matches exact paths and keeps its own count of `heartrate` requests (the `n` that `setData` passes counts every data request, `sleep` included):

- `/v2/usercollection/sleep`: one page with one sleep document (`sleepDoc`).
- `/v2/usercollection/heartrate`, 1st request (window 1): 200, one sample, `{"bpm":61,"source":"rest","timestamp":"2026-11-01T12:00:00+00:00"}` (the fields `normalize.OuraSample` reads).
- `heartrate`, 2nd to 4th request (window 2, all 3 tries): 500.
- `heartrate`, 5th request (window 3): 403, so a `ScopeError` with no scope names.
- Any other path: one empty page.

Three subtests, each with its own user:

1. **`Sync` (D5).** Want:
   - `heartrate` status `failed`, `fetched` 1, `rejected` 0 (the sample was read, so the undo is what removes it); `sleep` status `ok`.
   - Every type's `inserted`, `updated`, `deleted`, `raw_appended` are 0 (the run was undone).
   - For this user: 0 rows in `sleep_sessions`, 0 in `raw_payloads`, 0 in `time_series`.
   - `missing_scopes` is `["heartrate"]` (plan A9 of `oura-scheduled-sync`: no scope named, so the type's name).
   - `last_synced_at` is null.
   - Exactly 5 `heartrate` requests reached the fake (window 4 is never asked for).
2. **`SyncWith` `KeepPartial` (D7).** Same fake. Want:
   - `heartrate` status `failed`, its `inserted` 0; `sleep` status `ok`, `inserted` 1.
   - For this user: 1 row in `sleep_sessions`, 1 in `raw_payloads`, 0 in `time_series`.
3. **A plain scope refusal still skips (guard).** The fake answers `heartrate` window 1 with 403 at once. Want, through `Sync`:
   - `heartrate` status `skipped_scope`; `sleep` status `ok`.
   - For this user: 1 row in `sleep_sessions` (the run is kept).
   - `missing_scopes` is `["heartrate"]`; `last_synced_at` is set.
   - Exactly 1 `heartrate` request.

   This one passes today. It is a guard, not a gate: it keeps a fix that always says `failed`, or never says `skipped_scope`, from passing.

Today subtests 1 and 2 fail: `heartrate` ends `skipped_scope`, its window-1 sample stays in `time_series` (1 row), and in subtest 1 the sleep rows stay too.

The gate is committed alone, before the fix, and shown failing on the status and row counts.

## Files

- `gateway/internal/providers/oura/sync.go`: the fix above. The `syncSamples` doc comment and the `Sync` doc comment (its paragraph on `skipped_scope` and `failed`) say a scope refusal after a failed window keeps `failed`.
- `gateway/internal/providers/oura/sync_keep_failed_test.go`: the gate.
- `BACKLOG.md`: remove the item.
- `handoff.md`: a short rewrite. It will meet the `api-auth` branch's rewrite at merge, so keep it short.

Nothing in `internal/api`, `internal/store`, `cmd`, `db/migrations`, `Makefile`, `scripts/smoke.sh`: another branch (`api-auth`) is changing those now.

## Assumptions

- A1. The gate lives in the `oura` package, not in `internal/api` where the other sync gates are. Reason: `internal/api` is being changed on `api-auth`. The `oura` package tests already have a fake Oura and a connected user (`fake_test.go`).
- A2. No API or schema change: the report's shape and status names stay the same.

## Review

1. **Medium.** Gate, subtests. The "only an `ok` type becomes `skipped_scope`" half of the fix has no gate. A plain scope refusal (no earlier failed window) must still end `skipped_scope`, keep the run, and keep the type's other rows. Without it, a fix that always keeps `failed`, or never sets `skipped_scope`, passes. Fix: add a third subtest. Window 1 gets 403 and `sleep` is ok. Want `heartrate` `skipped_scope`, `missing_scopes` `["heartrate"]`, 1 row in `sleep_sessions`, `last_synced_at` set.
2. **Low.** Gate, fake setup. `fakeOura.setData` hands the handler `n`, the count of all data requests, `sleep` included. The plan speaks of "`heartrate`, 1st request" and "5th request". The handler must keep its own per-path counter, or the numbers are off by one (`sleep` goes first in `DataTypes`). Also, the `sleep` path is `/v2/usercollection/sleep`, so match it exactly, not by prefix. Fix: say "count `heartrate` requests per path in the handler", and name the exact paths.
3. **Low.** Gate, heart-rate sample. "One sample" has no shape. `normalize.OuraSample` rejects a doc without `timestamp` and `bpm`. A rejected doc leaves 0 `time_series` rows, so the "today it fails: 1 row stays" claim would be false and the failing-for-the-right-reason check unclear. Fix: give the doc, for example `{"timestamp":"2026-11-01T03:00:00+00:00","bpm":55,"source":"rest"}` (check the field names against `normalize/oura.go`), and assert `fetched` 1 and `rejected` 0 on the type before the undo.
4. **Low.** Files. The `Sync` doc comment in `sync.go` says a missing scope is `skipped_scope` and "any other" error marks the type `failed`. After this fix that is not true for a type that failed first. Fix: add that sentence to the list of comments to change, beside the `syncSamples` one.

## Decisions

1. Medium, no guard for the "only an `ok` type becomes `skipped_scope`" half. **Applied**: subtest 3. It passes today on purpose, so it is logged as a guard beside the gate, not as a gate; subtests 1 and 2 are the gate and fail today.
2. Low, `setData`'s `n` counts all data requests. **Applied**: the handler keeps its own `heartrate` count and matches exact paths.
3. Low, sample shape not given. **Applied**: the sample doc is in the plan, and subtest 1 asserts `fetched` 1, `rejected` 0 on `heartrate`.
4. Low, the `Sync` doc comment goes stale. **Applied**: added to "Files".
