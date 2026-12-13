# Handoff

_Last updated: 2026-12-12 (Write-the-gates session: Oura phase 4, "Typed sync")_

## Where things stand

The baseline Go gateway is in place: Postgres schema (`db/migrations/0001_init`), a migration runner, and CRUD endpoints for users, connections, sleep sessions, workouts, busy blocks, daily scores, manual logs, nights and recommendations. The repo follows `AGENTS.md`. `CLAUDE.md` imports it.

`plans/oura-ingest.md` is frozen (2026-12-12, by the user, without a Grade session). It connects Oura through OAuth and syncs all 19 Oura data types, in six phases.

- **Phase 1 is built.** G1 and G12 pass.
- **Phase 2 is built.** G2, G3, G11 (callback part), G14 and G14b pass.
- **Phase 3 is built.** G4, G5, G15 and G13 (`invalid_grant` part, `TestOuraReconnectAfterInvalidGrant`) pass.
- **Phase 4 gates are written and fail for missing behavior.** No phase 4 code exists beyond the stub below. Phases 5 and 6 are not started.

## Phase 4 gates

| Gate | Test | File |
| --- | --- | --- |
| G6 Normalize (unit) | `TestNormalizeOuraSleep`, `TestNormalizeOuraWorkout`, `TestNormalizeOuraDailyScores` | `gateway/internal/normalize/oura_test.go` |
| G7 Sync, shape 1 only | `TestOuraSyncTyped` | `gateway/internal/api/oura_sync_test.go` |
| G9 Missing scope, on `daily_readiness` | `TestOuraSyncMissingScope` | `gateway/internal/api/oura_sync_test.go` |
| G13 rest: not connected | `TestOuraSyncNotConnected` | `gateway/internal/api/oura_sync_test.go` |
| G13 rest: access lost | `TestOuraSyncReconnectNeeded` | `gateway/internal/api/oura_sync_test.go` |
| G13 rest: notice | `TestOuraSyncNotice` | `gateway/internal/api/oura_sync_test.go` |

Helpers (new file, test only): `gateway/internal/api/oura_sync_helpers_test.go`. It has `syncFake` (one `httptest` server: `POST /oauth/token` for code exchange and refresh, `GET /v2/usercollection/{type}` paged 2 documents a page with `next_token`), `syncEnv` (the gateway fully configured on the fake), the shape-1 fixtures, and the response parser. The fake checks the bearer token, so a sync with a wrong token gets 401. It fails the test if the sync fetches a type the test did not list in `types=`.

### What each gate asserts

**G6** (pure, no database). Every field is compared one by one with the expected `store.*Input`. Times must be equal **and** in UTC.
- `sleep`, full fixture: `bedtime_start` `2026-12-10T23:15:00+01:00` → `StartAt` `2026-12-10T22:15:00Z`, `TZ` `+01:00`; `EndAt`, `Day`, `SleepType`, the six durations, `Efficiency`, `AvgHRVMs`, `LowestHeartRate`, `AvgHeartRate` (53.625) equal the fixture; `Source=oura`, `SourceID=id`; `deleted=false`; the result passes `Normalize()`.
- `sleep` with mapped fields null or left out: every one is nil; `Z` gives `TZ` `+00:00`.
- Offsets `-05:00`, `+05:30`, and a start/end with different offsets: start, end in UTC; `TZ` is the start's offset.
- `sleep` with `type=deleted`: `deleted=true`, `Source=oura`, `SourceID=id`.
- `workout`: `activity`→`Sport`, `intensity`→`Intensity`, `calories`→`EnergyKcal`, times in UTC, `TZ` `-08:00`; `Strain`, `AvgHeartRate`, `MaxHeartRate` nil. Null `calories` stays nil.
- `daily_sleep`, `daily_readiness`, `daily_activity`: `Kind` `sleep`/`readiness`/`activity`, `Source`, `SourceID`, `Day`, `Score`, and `Contributors` equal to the fixture's as a JSON value (key order free; a null contributor stays null). Null `score` stays nil.

**G7** (`TestOuraSyncTyped`). Fixtures: 3 `sleep` (paged), 3 `workout` (one, `workout-bad`, ends before it starts, so `Normalize()` rejects it), 2 each of the daily types. Every sync is `?from=2026-11-01&to=2026-12-01&types=sleep,workout,daily_sleep,daily_readiness,daily_activity`.
1. Before: `last_synced_at` null.
2. First run: 200, no `notice` key. Report: `sleep` ok 3 fetched / 3 inserted / 3 raw; `workout` ok 3 / 2 inserted / 3 raw / 1 rejected; each daily type ok 2 / 2 / 2 raw. Rows: `sleep_sessions` 3, `workouts` 2, `daily_scores` 6 (2 per kind), `time_series` 0, `raw_payloads` 12 (3, 3, 2, 2, 2 by `resource_type`). Connection `active`, no missing scopes, `last_synced_at` within the request (±1 s). Every type was fetched with `start_date=2026-11-01` and `end_date` ≥ `2026-12-01`. `content_hash` = SHA-256 of the document's bytes as served, for `sleep-s1` and for the rejected `workout-bad`. Spot checks: `sleep-s1` `start_at` `2026-11-09T22:15:00Z`, `tz` `+01:00`, efficiency 91; `workout-w1` `cycling`, `-08:00`, 412.5 kcal; `drd-1` score 80.
3. Second identical run: 200; every type ok with only `fetched` (and `workout` `rejected` 1); all row counts unchanged.
4. `drd-1` score 80 → 85: `daily_readiness` reports `updated` 1, `raw_appended` 1; `raw_payloads` 13; `daily_scores` still 6; `drd-1` score 85 with the **same row id**; `provider_documents` has exactly 1 row for `drd-1`, equal to the new body.
5. `sleep-s2` → `type=deleted`: `sleep` reports `deleted` 1, `raw_appended` 1; `sleep_sessions` 2 (`sleep-s2` gone); `raw_payloads` 14.

Each type's report must have exactly the 7 keys `status fetched inserted updated deleted raw_appended rejected`. The body must have exactly the keys `types` (and `notice` only when expected).

**G9** (`TestOuraSyncMissingScope`), two cases, fresh user each:
- `daily_readiness` answered 401 `{"detail":"Missing Scopes: daily"}`: 200; `daily_readiness` `skipped_scope` with all counts 0; the other 4 types ok with their exact first-run counts; connection `active`; `missing_scopes` = `[daily]`; `last_synced_at` set; **0** token calls; `daily_scores` 4; `raw_payloads` 10; `notice.missing_scopes` = `[daily]`.
- `daily_readiness` answered 403 `{"detail":"Forbidden"}` (no scope named): same, but `missing_scopes` = `[daily_readiness]` (plan A9: store the type name).

**G13, not connected** (`TestOuraSyncNotConnected`): no row, status `pending`, and `active` with no tokens. Each: sync gives 409 `oura_not_connected`, message exactly "Connect your Oura ring so we can read your sleep data.", `action_url` = `/v1/users/<id>/connections/oura/authorize`; 0 token calls, 0 data requests. Then the `action_url` is opened (302 to the fake's `/oauth/authorize`, with a state), the callback is called with a code granting all 8, and a sync gives 200, `sleep` ok, no `notice`, status `active`, no missing scopes.

**G13, access lost** (`TestOuraSyncReconnectNeeded`), expiring token (2 minutes):
- Refresh refused with `invalid_grant`: the sync route answers 409 `oura_reconnect_needed` with the user's message (exact) and the `action_url`; 1 token call, 0 data requests; status `error`.
- Refresh works but Oura answers 401 to the new token: 409 `oura_reconnect_needed`, same message; 1 token call, 1 data request; status `revoked`.
- Each: a second sync gives the same 409 with 0 token calls. Then reconnect through `action_url` with all 8: 200, no `notice`.

**G13, notice** (`TestOuraSyncNotice`):
- Callback grants 7 of 8 (no `heart_health`): sync 200 with `notice` keys exactly `action_url code message missing_scopes`; `code` `oura_missing_scopes`; `message` exactly "Some Oura data is not shared: heart_health. Connect again and allow all items to share it."; `action_url` the authorize path; `missing_scopes` `[heart_health]`. Reconnect through the notice's `action_url` with all 8: 200, no `notice`.
- Connected with all 8, `daily_sleep` answered 401 `{"detail":"Missing Scopes: spo2"}`: 200, `sleep` ok, `daily_sleep` `skipped_scope`, notice as above with `spo2` (the plan's own example text), status `active`. Then `daily_sleep` is served, reconnect with all 8: 200, both ok, no `notice`, no missing scopes.

## Stubs and new signatures (Build must keep these)

`gateway/internal/normalize/oura.go` (new package `normalize`; every body returns `errors.New("not implemented")`):

```go
func OuraSleep(doc []byte) (in store.SleepSessionInput, deleted bool, err error)
func OuraWorkout(doc []byte) (store.WorkoutInput, error)
func OuraDailyScore(dataType string, doc []byte) (store.DailyScoreInput, error)
```

- `OuraSleep`: for `type=deleted`, `deleted=true` and only `Source` and `SourceID` need to be set.
- `OuraDailyScore` takes the Oura type name (`daily_sleep`, `daily_readiness`, `daily_activity`) and picks the kind itself.
- The normalizers map only. The sync still writes through `store.<Resource>.Create` after `Normalize()`, as the plan says.

No other stub. The route `POST /v1/users/{userID}/connections/oura/sync` does not exist yet (the gates get 404 "no such route"). `types.go` does not exist yet: no gate reads it in phase 4 (G8 is phase 5). The gates rely on the sync's JSON only.

The response shape the gates read: `{"types": {"<type>": {"status", "fetched", "inserted", "updated", "deleted", "raw_appended", "rejected"}}, "notice": {"code", "message", "action_url", "missing_scopes"}}`, with `notice` absent when `missing_scopes` is empty.

## Choices made in this session

1. **Every gate sync passes `types=`** with only the types it serves. So the phase 4 gates still hold when phase 5 adds 14 types. The fake fails the test if any other type is fetched, so `types=` must really limit the sync. The default (no `types=`) is not gated in phase 4.
2. **`types` in the response is an object keyed by type name.** The plan shows `"types": { ... }` and does not say more.
3. **`updated` counts real changes only**: an existing typed row written from a document whose raw version changed. A second identical run reports `updated` 0, not one per document. This matches phase 1's `TimeSeries.Upsert` ("updated only on a real change"). The plan does not define it. Hint for Build: write the typed row every time (so a crash between raw and typed heals), and count `updated` when `Create` hit an existing row **and** the raw row was appended.
4. **A type with a rejected document still reports `ok`.** `failed` is for refusals and errors (plan, "Client").
5. **`end_date` ≥ `to`** is accepted, not `end_date = to`, because the plan (A5) leaves inclusivity open.
6. **Rejected fixture:** `workout-bad` ends before it starts. Its raw row must still be written.
7. **G13 messages are asserted exactly**: the plan's `oura_not_connected` text, the user's `oura_reconnect_needed` text, and the plan's notice text "Some Oura data is not shared: <scopes>. Connect again and allow all items to share it." Only one-scope notices are tested, so how two scopes are joined is open.
8. **The revoked case** (401 straight after a good refresh) is checked at the route too. The plan's G13 names only `invalid_grant`, but invariant 13 and "Token refresh" cover both.
9. **Reconnect goes through the real flow**: open `action_url` (302 to Oura with a state), read the state's verifier from `oauth_states`, call the callback with a code. That also checks "opening `action_url` gives a 302 to Oura" every time.
10. **The fake's checks were tried once by hand** with the real phase 3 client and a throwaway test (deleted): fixtures are valid JSON and come back byte-identical through `Session.List`; paging works; `workout-bad` fails `Normalize()` ("end_at: must be after start_at"); the two refusals give `*ScopeError`; refused refresh gives `status=error`; 401 after refresh gives `status=revoked`; the parser accepts a well-formed body.

## Plan gaps (recorded, not acted on)

- **G9 names `daily_spo2`**, a shape-2 type built in phase 5. Phase 4's G9 uses `daily_readiness`. **The `daily_spo2` form of G9 lands with phase 5's gates.**
- **The real "Missing Scopes" body is unknown.** The fixtures use `{"detail":"Missing Scopes: daily"}` and `{"detail":"Missing Scopes: spo2"}`, which match phase 3's rule (a 401/403 whose `detail` contains "missing scope", any case; scope names found as whole words). Unchecked until phase 6.
- The plan does not define the count fields (`updated` in particular) or the `types` shape. See choices 2 and 3.

## Not covered by any gate (phase 4)

- The default range (`to` = today in the user's zone, `from` = `to` − 180 days) and the default type list.
- A `failed` type giving 502 with the report.
- Bad `from`/`to`/`types` values; 503 `not_configured` on the sync route; `ErrNotConnected` from `Start` after `requireOuraConnection` passed (a race).
- `OURA_USE_SANDBOX` reaching the client.
- `nights.main_sleep_id` becoming null when a sleep is deleted (relies on the existing `ON DELETE SET NULL`).
- Logging of rejected documents by field name only (G11 in full is phase 5).

## Failing output (before any phase 4 code)

`make test-full` (G7, G9, G13 all stop at the missing route; G6 at the stub):

```
=== RUN   TestOuraSyncTyped
    oura_sync_test.go:97: first sync: status 404, want 200; body {"error":{"code":"not_found","message":"no such route"}}
--- FAIL: TestOuraSyncTyped
    oura_sync_test.go:293: status 404, want 200 (skipped_scope alone is not a failure); body {"error":{"code":"not_found","message":"no such route"}}
--- FAIL: TestOuraSyncMissingScope (both cases)
    oura_sync_test.go:414: status 404, want 409 oura_not_connected; body {"error":{"code":"not_found","message":"no such route"}}
--- FAIL: TestOuraSyncNotConnected (no_row, status_pending, active_with_no_tokens)
    oura_sync_test.go:453: status 404, want 409 oura_reconnect_needed; body {"error":{"code":"not_found","message":"no such route"}}
--- FAIL: TestOuraSyncReconnectNeeded (refresh_invalid_grant, 401_straight_after_a_good_refresh)
    (authorize 302 and callback 200 pass first)
    oura_sync_test.go:518: status 404, want 200; body {"error":{"code":"not_found","message":"no such route"}}
--- FAIL: TestOuraSyncNotice (both cases)

--- FAIL: TestNormalizeOuraSleep/every_mapped_field
    oura_test.go:105: OuraSleep: not implemented
    oura_test.go:110: StartAt = 0001-01-01T00:00:00Z (location "UTC"), want 2026-12-10T22:15:00Z (location "UTC")
    oura_test.go:110: TZ = "", want "+01:00"
    oura_test.go:110: AvgHeartRate = nil, want &53.625
--- FAIL: TestNormalizeOuraSleep/type_deleted
    oura_test.go:190: deleted = false for type deleted, want true
--- FAIL: TestNormalizeOuraWorkout/every_mapped_field
    oura_test.go:207: Sport = "", want "cycling"
    oura_test.go:207: EnergyKcal = nil, want &412.5
--- FAIL: TestNormalizeOuraDailyScores/daily_readiness
    oura_test.go:285: Kind = "", want "readiness"
    oura_test.go:285: Score = nil, want &79
(11 G6 subtests fail in all)
```

The null checks in G6 pass on the stub. Each is a guard in the same subtest as checks that fail (`Source`, `SourceID`, times, `TZ`).

## Verification

Homebrew Postgres 16 on :5432, scratch database `oura_run_scratch` (kept). `TEST_DATABASE_URL=postgres://luoph@localhost:5432/oura_run_scratch?sslmode=disable`, passed in the environment (no `.env`).

```
make test-full
?   	sleepplanner/gateway/cmd/gateway	[no test files]
FAIL	sleepplanner/gateway/internal/api        (only the 5 TestOuraSync* gates)
ok  	sleepplanner/gateway/internal/auth
FAIL	sleepplanner/gateway/internal/normalize  (only the 3 G6 gates)
ok  	sleepplanner/gateway/internal/providers/oura
ok  	sleepplanner/gateway/internal/store
```

Every older API test passes on its own (`go test -skip TestOuraSync ./internal/api`: `TestOuraReconnectAfterInvalidGrant`, `TestOuraPermissionError`, `TestCRUD`, `TestOtherErrorsUnchanged`, `TestOuraAuthorize`, `TestOuraCallback`, `TestOuraCallbackLogs` PASS). `make test-unit`: every package `ok` except `internal/normalize` (G6). `make vet`, `make lint`, `make build`: exit 0. No existing test was changed.

## Next step

**Build phase 4** ("Typed sync"): `internal/providers/oura/types.go` with the 5 shape-1 types; the three normalizers in `internal/normalize/oura.go`; the sync (`internal/providers/oura/sync.go` per the plan); `POST /v1/users/{userID}/connections/oura/sync` in `internal/api/oura.go`. The route calls `requireOuraConnection`, then `Client.Start` once, then `Session.List` per type. Map `ErrReconnectNeeded` → 409 `oura_reconnect_needed`, `ErrNotConnected` → 409 `oura_not_connected`, `*ScopeError` → `skipped_scope` (add `Scopes`, or the type name when empty, to `missing_scopes`), `*StatusError` and other errors → `failed` (502 if any). Pass `OuraConfig.UseSandbox` to `oura.Config.UseSandbox`. Set `last_synced_at` when at least one type is `ok`. The `notice` comes from `connections.missing_scopes`. Keep the stub signatures above.

## Phase 3: what it added

| File | What it does now |
| --- | --- |
| `gateway/internal/providers/oura/client.go` | The Oura client. `NewClient(Config)`, `Client.Start(ctx, userID) (*Session, error)` once per sync, `Session.List(ctx, dataType, query) ([]json.RawMessage, error)` per type. Sends `Authorization: Bearer`, `User-Agent: sleep-planner-gateway/0.1.0` (const `Version`), `Accept: application/json`. Follows `next_token`. 429 waits `Retry-After` (60 s if missing or not a number of seconds). 5xx and network errors wait 1 s, then 2 s. At most 3 tries per request. Refresh under the row lock, both before a sync and after a 401. New exported names: `ErrNotConnected`, `*ScopeError{DataType, Status, Scopes}`, `*StatusError{DataType, Status}`, `Config.UseSandbox`, `Version`. |
| `gateway/internal/store/tokens.go` | New `Tokens.Locked(ctx, userID, provider, fn func(TokenRow) (TokenUpdate, error)) error`: one transaction, `SELECT status, tokens, expiry ... FOR UPDATE`, runs `fn` on the row as it is after the lock, writes `fn`'s update (new sealed tokens, and/or a new status), commits. The update is committed even when `fn` also returns an error, so a refused refresh can set `status=error`; `Locked` then returns `fn`'s error. No row: `ErrNotFound`. New types `TokenRow{Status; SealedTokens}` and `TokenUpdate{Tokens *SealedTokens; Status string}`. |
| `gateway/internal/auth/tokens.go` | `(*Client).Refresh(ctx, refreshToken) (Token, error)`, next to `Exchange`, on the shared `postToken` with `grant_type=refresh_token`. `postToken` sends `Client.UserAgent` when set. |
| `gateway/internal/auth/oauth.go` | `auth.Client` has a new `UserAgent string` field. The Oura client copies its `OAuth` client and sets it, so token requests carry our User-Agent too. |
| `gateway/internal/api/oura.go` | `requireOuraConnection` is real. It reads the user's connections through the generic `Connections.List` (no new SQL). `active` with tokens: true, writes nothing. `error` or `revoked`: 409 `oura_reconnect_needed`. No row, `pending`, or `active` with no tokens: 409 `oura_not_connected`. Both with `action_url=/v1/users/<id>/connections/oura/authorize`. A database error goes through `writeStoreError`. |
| `gateway/internal/api/server.go` | `OuraConfig.UseSandbox bool`. |
| `gateway/cmd/gateway/main.go` | Reads `OURA_USE_SANDBOX` (`true`, any case, turns it on; anything else is off) into `OuraConfig.UseSandbox`. Phase 4 passes it to `oura.Config.UseSandbox`. |
| `.env.example`, `README.md` | `OURA_USE_SANDBOX=false`, and one sentence on what it does. |
| `BACKLOG.md` | Phases line updated. One new "Found while working" item (refresh holds a pool connection across the HTTP call). |

### How the client behaves

**`Start`**, all under the row lock (`Tokens.Locked`):
1. No row → `ErrNotConnected`. Status `pending` → `ErrNotConnected`. Status `error` or `revoked` → `ErrReconnectNeeded`. No access token → `ErrNotConnected`. None of these calls Oura.
2. `token_expires_at` null, or at least 5 minutes away by `Config.Now` → use the stored access token. No refresh.
3. Under 5 minutes → refresh. No stored refresh token → `status=error`, `ErrReconnectNeeded`. Refused with `invalid_grant` → `status=error`, `ErrReconnectNeeded`. Any other failure (network, 5xx, other OAuth codes such as `invalid_client`) → plain error, nothing written, status stays `active`. Success → seal and save the new pair and expiry, commit, then return.

Because the expiry is re-read after the lock, a second sync that waited on the lock sees the new expiry and does not refresh. That is what G4's "two syncs" case checks.

**`List`**, per request (one page):
1. Up to 3 tries for 429, 5xx and network errors. After the third: `*StatusError` (429 or 5xx) or a wrapped network error. Never `ErrReconnectNeeded`, never a status change.
2. 401 whose `detail` says "Missing Scopes" (case-insensitive), or any 403 → `*ScopeError`. No refresh, status stays `active`.
3. Any other 401 → refresh under the lock, unless the stored access token already differs from the refused one (another refresh ran; use it). Then retry that page once.
4. A 401 while the current token comes from a refresh and Oura has not yet accepted it → `status=revoked`, `ErrReconnectNeeded`. This covers the retry after a 401-refresh and the first request after `Start` refreshed.
5. Other non-200 → `*StatusError`.

## Phase 3 build decisions (no gate covers them)

1. **"Missing Scopes" vs a token 401.** Told apart by the reply's JSON `detail` (string, or raw JSON if not a string) containing "missing scope". It gives `*ScopeError`, and does not refresh. `ScopeError.Scopes` = known Oura scope names (`email personal daily heartrate workout tag session spo2 heart_health`) found as whole words in `detail`, in that order. It may be empty: then phase 4 stores the type name (plan, A9). A **403** also gives `*ScopeError` (plan: "401 Missing Scopes, or a 403 → skipped_scope"). The real body is unknown: phase 6 checks it. The 401 fixture `{"detail":"Unauthorized"}` is still a guess.
2. **Other refusals are `*StatusError{DataType, Status}`.** Phase 4 maps it to `failed`. `Error()` prints type and status only, never the body.
3. **`Start` on a bad row** (see "How the client behaves"). New sentinel `ErrNotConnected`, so phase 4 can map it to 409 `oura_not_connected` if the row changes between `requireOuraConnection` and `Start`.
4. **Null `token_expires_at`**: no refresh before the sync. The 401 path refreshes when Oura refuses the token.
5. **Refresh reply with no `refresh_token`**: keep the stored refresh token (OAuth's rule). If Oura spent it, the next refresh gets `invalid_grant` → `status=error`. **No `expires_in`**: expiry stored null (same as the callback).
6. **Refresh needed, no refresh token stored**: `status=error`, `ErrReconnectNeeded`, no token call.
7. **Only `invalid_grant` sets `status=error`.** Other token endpoint failures leave the row alone, so an Oura outage or our own bad client secret never forces the person to reconnect.
8. **"401 straight after a good refresh" includes the first data request after `Start` refreshed.** Either way the token was just issued and refused. `status=revoked` is set without checking whether yet another refresh ran meanwhile (rare; keeps it simple).
9. **Network-error backoff** is the same 1 s, 2 s as 5xx, sharing the 3-try count with 429 and 5xx. A cancelled context stops at once with the context's error. Network errors drop the request URL (`*url.Error` unwrapped), so the query (dates, `next_token`) can't reach a log.
10. **429 `Retry-After`** is read as whole seconds only. An HTTP-date or junk value gives 60 s.
11. **User-Agent version** is a const, `oura.Version = "0.1.0"`. There is no gateway version anywhere else.
12. **Page cap** 64 MiB (more is an error). Error replies are read only for 401/403, capped at 64 KiB. A repeated `next_token` is an error, so a broken server can't loop us.
13. **`revoked` keeps the user's one reconnect text** (user, 2026-12-12). No second text.
14. **The client logs nothing.** Callers (phase 4) must log only the error's type/status, never a body.

These were checked once by hand with a throwaway test (deleted after; no test file changed): "Missing Scopes: spo2, heart_health" 401 → `ScopeError` with `[spo2 heart_health]`, 0 token calls, still `active`; 403 → `ScopeError`; 404 → `StatusError` with no wait; 429 with no header three times → waits `[1m 1m]`, `StatusError 429`; connection refused → waits `[1s 2s]`, not `ErrReconnectNeeded`; `UseSandbox` → path `/v2/sandbox/usercollection/sleep`; `Start` on `revoked`/`error` → `ErrReconnectNeeded`, `pending` → `ErrNotConnected`, both 0 token calls; null expiry → no refresh; expiring with no refresh token → `ErrReconnectNeeded`, `status=error`, 0 token calls; no row → `ErrNotConnected`. All passed.

## Phase 3 gate choices that still matter

1. **Entry point.** `Client.Start` once per sync does the "before each sync" refresh. `Session.List` does pages, 429, 5xx and the 401 refresh-and-retry. The phase 4 sync (19 types) calls `Start` once, then `List` per type.
2. **The 5-minute line uses the injected clock** (`Config.Now`). The new expiry comes from `auth`'s real clock.
3. **Two syncs together use two `Client` values**, sharing only the database. The row lock does the work, not a mutex.
4. **`ErrReconnectNeeded`** is one sentinel for `invalid_grant` (status `error`) and a 401 after a good refresh (status `revoked`).
5. **`requireOuraConnection(w, r, userID) bool`** writes the 409 itself. The phase 4 route returns on false.
6. **Data path** `/v2/usercollection/{dataType}`, query passed through, plus `next_token` on later pages.
7. **5xx gives an error that is not `ErrReconnectNeeded`**, and status stays `active`.

## Plan notes (no behavior change)

- **"Back off 1s, 2s, then 4s, for at most 3 tries"**: 3 tries have only 2 waits, so 4 s is never reached. G5 asserts 1 s and 2 s.
- **401 means two things in the plan.** Handled by `detail` (decision 1). Phase 6 must check the real body.
- **"A sync" in G4, G15 and G13 is phase 4's route.** Phase 3 drives `Start` + `List`; the route-level asserts land with phase 4.

## Phase 2: what it added

| File | What it does now |
| --- | --- |
| `gateway/internal/auth/oauth.go` | `auth.Client` (one provider's OAuth app). `NewState()`, `NewVerifier()` (32 random bytes, base64url, 43 chars). `Challenge(verifier)`. `AuthCodeURL(state, challenge)` builds the 7-param authorize URL. |
| `gateway/internal/auth/tokens.go` | `Exchange(ctx, code, verifier)`. Shared `postToken` posts a form with `client_id` and `client_secret` in the body (1 MiB cap, 15 s timeout by default). `Token{AccessToken, RefreshToken, ExpiresAt, Scopes}`. A non-200 gives `*TokenError{Status, Code}`; `Error()` prints only the status. |
| `gateway/internal/store/tokens.go` | `Tokens.Connect`: one upsert that sets `status=active`, scopes, `missing_scopes` (replaced), both sealed tokens and expiry. Keeps `external_user_id` and `last_synced_at` on a reconnect. |
| `gateway/internal/api/respond.go` | `errorDetail.ActionURL` (`omitempty`). Other errors are byte-identical (G14). |
| `gateway/internal/api/oura.go` | The authorize and callback routes, `ouraRequestedScopes` (8), 10-minute state life, the 503 check, `writeOuraPermissionError`, `ouraPermissionErrors` (both messages, one place). |
| `gateway/cmd/gateway/main.go` | Reads the `OURA_*` vars and `TOKEN_ENC_KEY`. Logs one line, with no values, when Oura is not configured. |

**Authorize** (`GET /v1/users/{userID}/connections/oura/authorize`): not configured → 503; bad UUID → 400; unknown user → 404; else builds the URL, saves the state, 302 with `Cache-Control: no-store`.

**Callback** (`GET /v1/oauth/oura/callback`): not configured → 503; no state → 400 `invalid_state`; take the state (used up from here); unknown/used/expired → 400 `invalid_state`; `error=` → 400 `oauth_denied`; no code → 400 `invalid`; exchange fails → 502 `oauth_exchange_failed` (log holds status only); else `missing_scopes` = requested minus granted (empty if no scopes listed), seal, `Tokens.Connect`, 200 with the public `Connection`.

## Phase 2 build decisions that still matter

1. `Tokens.Connect` is one statement, so a connection is never `active` without tokens.
2. Code exchange failure is 502 `oauth_exchange_failed`. Not in the plan.
3. A valid state with `error=` is used up, then 400 `oauth_denied`.
4. A valid state with no `code` gives 400 `invalid` "code is missing".
5. Client credentials go in the form body, not Basic auth. Phase 6 checks against real Oura.
6. `expires_in` counts from just before the token request.
7. No refresh token in a callback reply → `refresh_token_enc` null. No `expires_in` → `token_expires_at` null.
8. `TokenError.Code` is never logged.
9. Wiring was checked by hand (no gate): with the three vars set, authorize gives a 302 to Oura with the default redirect URI and 8 scopes; with none set, 503 and one log line, no secret in it.

## Phase 1 build decisions that still matter

1. Whole `0002_oura` shipped in phase 1 (user's decision), with `missing_scopes`, the `provider_documents` view, and a `.down.sql`.
2. `store.Tokens` deals in sealed bytes only. The caller seals before `Save`/`Connect`/`Locked` updates, and opens after reading.
3. `OAuthStates.Take(ctx, provider, state)` matches only that provider's state. Expiry uses the database clock. The row is deleted either way.
4. `OAuthStates.Save` accepts a past `expires_at` and deletes expired rows first.
5. `RawPayloads.Append` takes a per-document advisory lock and inserts only when the hash differs from the newest row.
6. `TimeSeries.Upsert` counts "updated" only on a real change. A duplicate key in one call: the later sample wins.
7. `TOKEN_ENC_KEY`: unset means no sealer and the server starts. Set but wrong stops the server, naming the var but not the value.

## Not covered by any gate (phases 1 to 3)

- Everything in "Phase 3 build decisions" above (checked once by hand only).
- `OURA_USE_SANDBOX` in `main.go`.
- `main.go` wiring and env defaults; the callback's 502 and "no code" 400; `Tokens.Connect` keeping `last_synced_at`; token replies with no `scope`, `expires_in` or `refresh_token`.
- (`requireOuraConnection` for no row, `pending`, and `active` without tokens is now gated through the route by `TestOuraSyncNotConnected`.)

## Needs a human

- Run `make up` once and fix what breaks. The Docker image and `deploy/compose.yaml` have never run. Both count as deploy manifests.
- Before phase 6: register an Oura API application (redirect URI `http://localhost:8080/v1/oauth/oura/callback`), and put `OURA_CLIENT_ID`, `OURA_CLIENT_SECRET` and a `TOKEN_ENC_KEY` in `.env`. Also decide whether 180 days is the right default backfill.

## Decisions made so far

- **Upserts by natural key** live in `internal/store` table specs (`conflict` field). Recommendations are the exception. `Tokens.Connect` and `Tokens.Locked` are hand-written token SQL, next to `Tokens.Save`.
- **Manual logs** take an optional client `source_id` so a retried submit doesn't duplicate.
- **Labels and flags on `nights` are JSONB**, so the Python labeller can version them without a migration per label.
- **`tz` columns** accept an IANA zone or a fixed offset like `-05:00`.
- **Migrations** are plain SQL with a small runner in the gateway, so the Python worker can share the files.
- **Lint is `gofmt -l` only.** Adding a linter needs dependency approval.
- **Oura: take every data type, not just sleep** (user, 2026-12-12). `email` is the one scope not asked for.
- **Oura connect is a one-time setup** (user, 2026-12-12). The person is asked again only when access is lost or a scope is refused; then the error or `notice` carries a plain `message` and an `action_url`.
- **`make test-full` refuses to run without `TEST_DATABASE_URL`.**
- **Oura plan frozen without a Grade session** (user, 2026-12-12).
- **Phase 1 gate API**: `NewSealer(key []byte)`, `OAuthStates.Save(ctx, OAuthState)`, `RawPayloads.Append(ctx, userID, RawPayloadInput) (bool, error)`, `TimeSeries.Upsert(ctx, userID, []Sample) (inserted, updated int, err error)`.
- **Phase 2 gate API**: `api.Config{Sealer, Oura}`, `api.OuraConfig{ClientID, ClientSecret, RedirectURL, AuthURL, APIURL}` (plus `UseSandbox` now), `api.NewServerWithConfig`, `ouraPermission`, `ouraNotConnected`, `ouraReconnectNeeded`, `writeOuraPermissionError(w, userID, p)`. Keep them.
- **Phase 3 gate API**: package `oura` with `Config`, `Client`, `Session`, `NewClient`, `Client.Start`, `Session.List`, `ErrReconnectNeeded`; `(*api.Server).requireOuraConnection(w, r, userID) bool`. Keep them.
- **Phase 4 gate API**: package `normalize` with `OuraSleep`, `OuraWorkout`, `OuraDailyScore` (signatures above); the sync response shape above. Keep them.
- **G14 stays as written, paired with G14b** (user, 2026-12-12).
- **A failed refresh with `invalid_grant` sets `status=error`** (user, 2026-12-12), not `revoked` as the plan's "Token refresh" section says (the plan's G4 already says `error`). **A 401 straight after a good refresh sets `status=revoked`**, as the plan says. Both give `ErrReconnectNeeded`, and both give 409 `oura_reconnect_needed` with the same `action_url` and **the same message**, the user's text (user, 2026-12-12: one message is fine; do not invent a second).
