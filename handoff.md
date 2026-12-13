# Handoff

_Last updated: 2026-12-13 (Write-the-gates session: phase 5 G10 gate fix)_

## Where things stand

The baseline Go gateway is in place: Postgres schema (`db/migrations/0001_init`), a migration runner, and CRUD endpoints for users, connections, sleep sessions, workouts, busy blocks, daily scores, manual logs, nights and recommendations. The repo follows `AGENTS.md`. `CLAUDE.md` imports it.

`plans/oura-ingest.md` is frozen (2026-12-12, by the user, without a Grade session). It connects Oura through OAuth and syncs all 19 Oura data types, in six phases.

- **Phases 1 to 5 are built and green.** All 19 types sync against the fake Oura. `make test-full`, `make test-unit`, `make vet`, `make lint` and `make build` all pass.
- **The G10 gate defect is fixed** (see "G10 gate fix" below). Only the test changed. No build code changed.
- **Phase 6 is not started.** It needs a human (see "Next step").
- Nothing is committed: phases 1 to 3 and the phase 4 gates are in commit `ee68307`; the phase 4 build, the phase 5 gates, the phase 5 build and the G10 fix are in the working tree.

## G10 gate fix (user's decision, 2026-12-13)

The defect: in `TestOuraSyncTimeSeries` (G10), both subtests ran the sync twice in a loop, then called `checkWindows` once over the requests of both runs, wanting `wantWindows` (5). One sync needs 5 windows of at most 7 days to cover 2026-11-01 .. 2026-12-01, so two syncs sent 10. No build could pass.

The user chose: count the windows of each sync on its own, and want exactly `wantWindows` each time. Nothing else changes.

The diff, in words (`gateway/internal/api/oura_sync_all_test.go`, subtests `heartrate` and `ring_battery_level`):

- The `reqsBefore := len(fake.requests())` line before the loop is gone.
- Inside the loop, `reqsBefore := len(fake.requests())` is taken right before each `env.sync`.
- The `checkWindows(t, fake.requests()[reqsBefore:], <type>, rangeFrom, rangeTo, wantWindows)` call moved from after the loop to the end of the loop body. So it checks only that run's requests, once per run.

Every other assert is the same. No tolerance was added. No assert was removed. `checkWindows` itself is unchanged: it still wants exactly `wantN` windows, each RFC 3339 `start_datetime`/`end_datetime` with no `start_date`/`end_date`, each longer than 0 and at most 7 days, no gap between sorted windows, the first starting at or before the range start and the last ending at or after the range end. The check is stricter than before: both runs are checked, not their sum.

After the fix, `make test-one RUN=TestOuraSyncTimeSeries PKG=./internal/api`:

```
--- PASS: TestOuraSyncTimeSeries (0.03s)
    --- PASS: TestOuraSyncTimeSeries/heartrate (0.01s)
    --- PASS: TestOuraSyncTimeSeries/ring_battery_level (0.00s)
PASS
ok  	sleepplanner/gateway/internal/api	0.505s
```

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

## Verification (this session)

Homebrew Postgres 16 on :5432, scratch database `oura_run_scratch` (kept). `TEST_DATABASE_URL=postgres://luoph@localhost:5432/oura_run_scratch?sslmode=disable`, passed in the environment (no `.env`).

`make test-full`:

```
?   	sleepplanner/gateway/cmd/gateway	[no test files]
ok  	sleepplanner/gateway/internal/api	0.614s
ok  	sleepplanner/gateway/internal/auth	0.213s
?   	sleepplanner/gateway/internal/db	[no test files]
ok  	sleepplanner/gateway/internal/normalize	0.535s
ok  	sleepplanner/gateway/internal/providers/oura	1.117s
ok  	sleepplanner/gateway/internal/store	0.922s
```

`internal/api` with the database, verbose: 64 `--- PASS`, 0 `--- SKIP`. `make test-unit`: all 5 packages `ok`. `make vet`, `make lint`, `make build`: exit 0.

Tip: `make test-one RUN='A$|B'` breaks, because make eats `$|`. Write `$$`.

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

Phase 3 decisions that still matter: "Missing Scopes" is told from a token 401 by `detail` containing "missing scope"; `ScopeError.Scopes` = known scope names found as whole words (may be empty, then the type name is stored, A9); errors never print a body; null `token_expires_at` → no refresh before the sync; refresh reply with no `refresh_token` keeps the stored one; network errors drop the URL; `Retry-After` whole seconds only; page cap 64 MiB; a repeated `next_token` is an error; the client logs nothing.

## Phase 1 and 2 decisions that still matter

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
- The default range; `failed` → 502; bad query values; 503 on the sync route; `ErrNotConnected` from `Start` after the route's check.
- A failed sample window (decision 3), a rejected sample (decision 4), and `personal_info` not being JSON.
- `OURA_USE_SANDBOX` reaching the client; `main.go` wiring and env defaults.
- `nights.main_sleep_id` becoming null when a sleep is deleted.
- Rejected-document logs naming the field (G11 checks only that no value leaks).
- Token replies with no `scope`, `expires_in` or `refresh_token`; the callback's 502 and "no code" 400; `Tokens.Connect` keeping `last_synced_at`.

## Unverified guesses phase 6 must check against real Oura

All fixtures were written from the spec, not from real replies. Check each with the sandbox first, then a real account:

1. **A1, redirect URI on localhost.** Oura accepts `http://localhost:8080/v1/oauth/oura/callback`. If not, a tunnel is needed: a user decision.
2. **"Missing Scopes" body.** Fixtures use 401 `{"detail":"Missing Scopes: <scope>"}`. The code looks for "missing scope" in `detail` and scope names as whole words (A9). If the real body differs, refused types look like bad tokens.
3. **Token 401 body.** Fixtures use `{"detail":"Unauthorized"}`. It must not contain "missing scope".
4. **A10, does the token response list scopes?** If not, missing scopes show only after a sync hits one.
5. **Client credentials in the form body** (not Basic auth) are accepted at the token URL.
6. **`personal_info` shape.** Built as one bare object. If it is `{"data": [...]}`, `Session.One` must become `List`.
7. **`personal_info` and every shape-2 type carry an `id`** (gates' choice 6, including `daily_cardiovascular_age`). A document with no `id` still lands in `raw_payloads`, but not in `provider_documents`.
8. **A2, `LocalizedDateTime` offsets.** `bedtime_start`, `start_datetime`, `timestamp` and the rest carry a UTC offset. If not, G6's mapping is wrong (a plan defect), and samples are rejected.
9. **A3, id uniqueness across `daily_sleep`, `daily_readiness`, `daily_activity`.** `daily_scores` is unique on `(user_id, source, source_id)` without `kind`. A clash needs a migration.
10. **A4, the 8 scopes cover all 19 types.** Watch for `skipped_scope` on a full sync.
11. **A8, the sandbox accepts the same bearer token.**
12. **Sample windows.** Oura takes RFC 3339 `start_datetime`/`end_datetime` in UTC (`...Z`) on `heartrate` and `ring_battery_level`, and allows a 7-day range. Whether `end_datetime` is inclusive (decision 2).
13. **`ring_configuration`** answers as a list with no query, as built.
14. **Paths** are the type names, including `vO2_max` with its capital O.
15. **A7, volume.** 180 days of heart rate is about 52,000 rows per person; check the real count.

## Plan notes (no behavior change)

- "Back off 1s, 2s, then 4s, for at most 3 tries": 3 tries have only 2 waits, so 4 s is never reached.
- 401 means two things in the plan; told apart by `detail`.
- G9 names `daily_spo2`; phase 4's `daily_readiness` form stays, and `TestOuraSyncMissingScopeSpO2` is the plan's form.
- The plan does not define the count fields, the `types` shape, how `personal_info` is returned, or the zone of sample windows. The gates and the build decisions above pick.

## Decisions made so far

- **Upserts by natural key** live in `internal/store` table specs (`conflict` field). Recommendations are the exception. `Tokens.Connect`, `Tokens.Locked` and `SyncState` are hand-written connection SQL, not CRUD. `DeleteBySource` is generated from the spec.
- **Manual logs** take an optional client `source_id` so a retried submit doesn't duplicate.
- **Labels and flags on `nights` are JSONB**, so the Python labeller can version them without a migration per label.
- **`tz` columns** accept an IANA zone or a fixed offset like `-05:00`.
- **Migrations** are plain SQL with a small runner in the gateway, so the Python worker can share the files.
- **Lint is `gofmt -l` only.** Adding a linter needs dependency approval.
- **Oura: take every data type, not just sleep** (user, 2026-12-12). `email` is the one scope not asked for.
- **Oura connect is a one-time setup** (user, 2026-12-12). The person is asked again only when access is lost or a scope is refused; then the error or `notice` carries a plain `message` and an `action_url`.
- **`make test-full` refuses to run without `TEST_DATABASE_URL`.**
- **Oura plan frozen without a Grade session** (user, 2026-12-12).
- **G14 stays as written, paired with G14b** (user, 2026-12-12).
- **A failed refresh with `invalid_grant` sets `status=error`** (user, 2026-12-12), not `revoked` as the plan's "Token refresh" section says. **A 401 straight after a good refresh sets `status=revoked`**, as the plan says. Both give 409 `oura_reconnect_needed` with the same `action_url` and the same message, the user's text in `ouraPermissionErrors` (user, 2026-12-12: one message; do not invent a second).
- **Gate APIs to keep**: phase 1 `NewSealer(key []byte)`, `OAuthStates.Save(ctx, OAuthState)`, `RawPayloads.Append(ctx, userID, RawPayloadInput) (bool, error)`, `TimeSeries.Upsert(ctx, userID, []Sample) (inserted, updated int, err error)`. Phase 2 `api.Config{Sealer, Oura}`, `api.OuraConfig{ClientID, ClientSecret, RedirectURL, AuthURL, APIURL, UseSandbox}`, `api.NewServerWithConfig`, `ouraPermission`, `ouraNotConnected`, `ouraReconnectNeeded`, `writeOuraPermissionError(w, userID, p)`. Phase 3 package `oura` with `Config`, `Client`, `Session`, `NewClient`, `Client.Start`, `Session.List`, `ErrReconnectNeeded`; `(*api.Server).requireOuraConnection(w, r, userID) bool`. Phase 4 `normalize.OuraSleep`, `OuraWorkout`, `OuraDailyScore`; the sync response shape `{"types": {"<type>": {"status", "fetched", "inserted", "updated", "deleted", "raw_appended", "rejected"}}, "notice": {...}}`. Phase 5 `oura.DataTypes`, `oura.LookupType`.

## Needs a human

1. Run `make up` once and fix what breaks. The Docker image and `deploy/compose.yaml` have never run. Both count as deploy manifests.
2. Decide the open `BACKLOG.md` items: real retry waits inside the sync request, and whether a sync stopped by a 409 should set `last_synced_at`.

## Next step

**Phase 6, "Real data". It needs a human.**

1. Register an Oura API application at `https://cloud.ouraring.com/oauth/applications`, with redirect URI `http://localhost:8080/v1/oauth/oura/callback`.
2. Put `OURA_CLIENT_ID`, `OURA_CLIENT_SECRET`, and a key from `openssl rand -base64 32` as `TOKEN_ENC_KEY`, in `.env`.
3. Decide whether 180 days is the right default backfill.
4. First run with `OURA_USE_SANDBOX=true`: connect, sync, and compare the documents with the fixtures. Check every item in "Unverified guesses".
5. Then connect a real account and sync 180 days. Check row counts per type in `psql` (queries in `README.md`), and fix the fixtures if the shapes differ.
