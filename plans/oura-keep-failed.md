# Plan: Oura sample type keeps `failed`

_Status: draft, 2026-12-15. Bug from `BACKLOG.md`, "Found while working"._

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

The fake answers by path:

- `sleep`: one page with one sleep document.
- `heartrate`, 1st request (window 1): 200, one sample.
- `heartrate`, 2nd to 4th request (window 2, all 3 tries): 500.
- `heartrate`, 5th request (window 3): 403, so a `ScopeError` with no scope names.

Two subtests, each with its own user:

1. **`Sync` (D5).** Want:
   - `heartrate` status `failed`; `sleep` status `ok`.
   - Every type's `inserted`, `updated`, `deleted`, `raw_appended` are 0 (the run was undone).
   - For this user: 0 rows in `sleep_sessions`, 0 in `raw_payloads`, 0 in `time_series`.
   - `missing_scopes` is `["heartrate"]` (plan A9 of `oura-scheduled-sync`: no scope named, so the type's name).
   - `last_synced_at` is null.
   - Exactly 5 `heartrate` requests reached the fake (window 4 is never asked for).
2. **`SyncWith` `KeepPartial` (D7).** Same fake. Want:
   - `heartrate` status `failed`, its `inserted` 0; `sleep` status `ok`, `inserted` 1.
   - For this user: 1 row in `sleep_sessions`, 1 in `raw_payloads`, 0 in `time_series`.

Today both fail: `heartrate` ends `skipped_scope`, its window-1 sample stays in `time_series` (1 row), and in subtest 1 the sleep rows stay too.

The gate is committed alone, before the fix, and shown failing on the status and row counts.

## Files

- `gateway/internal/providers/oura/sync.go`: the fix above, and the `syncSamples` doc comment says a scope refusal after a failed window keeps `failed`.
- `gateway/internal/providers/oura/sync_keep_failed_test.go`: the gate.
- `BACKLOG.md`: remove the item.
- `handoff.md`: a short rewrite. It will meet the `api-auth` branch's rewrite at merge, so keep it short.

Nothing in `internal/api`, `internal/store`, `cmd`, `db/migrations`, `Makefile`, `scripts/smoke.sh`: another branch (`api-auth`) is changing those now.

## Assumptions

- A1. The gate lives in the `oura` package, not in `internal/api` where the other sync gates are. Reason: `internal/api` is being changed on `api-auth`. The `oura` package tests already have a fake Oura and a connected user (`fake_test.go`).
- A2. No API or schema change: the report's shape and status names stay the same.
