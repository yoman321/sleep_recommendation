# Plan: Oura in

_Status: **frozen** 2026-12-12 by the user, without a Grade session (user's choice). Do not edit this plan while building against it. Written 2026-12-12 by a Plan session. Revised the same day: the user decided to take every Oura data type, so a later LLM can read all of it. Revised again: connecting is a one-time setup. When Oura permission is missing or lost, the error says so in plain words and carries the link that fixes it, so a frontend can show it later._

## Goal

A user connects their Oura account through OAuth. The gateway backfills **every Oura data type** the user allows. Every document lands in `raw_payloads`, or in `time_series` for samples. Fields the rules engine needs also land in typed tables. All of it can be read back by SQL, so a later LLM step can see everything.

**Done when** months of one real person's Oura data, of every type they granted, can be queried in Postgres, and every gate below passes.

## Sources checked

- Oura OpenAPI spec `https://cloud.ouraring.com/v2/static/json/openapi-1.43.json`, fetched 2026-12-12.
- Oura docs pages `/docs/authentication` and `/docs/error-handling`, read 2026-12-12.

Facts this plan relies on, from those sources:

- Authorize URL `https://cloud.ouraring.com/oauth/authorize`. Token URL `https://api.ouraring.com/oauth/token` (POST, form body), used for both the code exchange and refresh.
- PKCE with `code_challenge_method=S256` is supported.
- **Refresh tokens are single-use.** Each refresh returns a new refresh token, and the old one stops working.
- Scopes: `email`, `personal`, `daily`, `heartrate`, `workout`, `tag`, `session`, `spo2`, `heart_health`. The user can untick scopes, so fewer may be granted than asked. The spec does not say which scope each endpoint needs.
- Every request needs a non-empty `User-Agent`, or Oura may return 403.
- Rate limits are per token and per app. There is no fixed number in the spec. A 429 comes with `Retry-After` in seconds.
- New apps are capped at 10 users until Oura approves them.
- List responses are `{"data": [...], "next_token": string|null}`.
- Sandbox copies of every list endpoint exist at `/v2/sandbox/usercollection/...` and return sample data.
- Webhooks need a public HTTPS callback URL, verified by Oura with a GET `challenge`, and signed with `x-oura-signature`.

## Data types

Every user-data endpoint in spec v1.43, and where each one goes. Each type comes in one of three shapes.

**Shape 1: documents with an `id`, also mapped to a typed table.** The rules engine needs typed columns for these.

| Oura type | Query by | Raw | Typed table |
| --- | --- | --- | --- |
| `sleep` | `start_date`/`end_date` | yes | `sleep_sessions` (see Mapping) |
| `workout` | dates | yes | `workouts` (see Mapping) |
| `daily_sleep` | dates | yes | `daily_scores`, `kind=sleep` |
| `daily_readiness` | dates | yes | `daily_scores`, `kind=readiness` |
| `daily_activity` | dates | yes | `daily_scores`, `kind=activity` (score and contributors; steps, calories and the rest stay in raw) |

**Shape 2: documents with an `id`, raw only.** Nothing needs typed columns yet. They are read through the `provider_documents` view.

| Oura type | Query by | Notes |
| --- | --- | --- |
| `daily_spo2` | dates | `spo2_percentage`, `breathing_disturbance_index` |
| `daily_stress` | dates | `stress_high`, `recovery_high`, `day_summary` |
| `daily_resilience` | dates | `level`, `contributors` |
| `daily_cardiovascular_age` | dates | `vascular_age`, `pulse_wave_velocity` |
| `vO2_max` | dates | `vo2_max` |
| `session` | dates | meditation and breathing sessions |
| `tag` | dates | user tags |
| `enhanced_tag` | dates | user tags with times and comments (`start_day`, not `day`) |
| `rest_mode_period` | dates | rest mode episodes (`start_day`, not `day`) |
| `sleep_time` | dates | Oura's own bedtime advice |
| `ring_configuration` | none, all at once | ring model and firmware |
| `personal_info` | none, one document | age, weight, height, biological sex |

**Shape 3: samples with no `id`.** These go into the new `time_series` table and **not** into `raw_payloads`. The spec gives no `id`, and page edges can shift between runs, so raw pages could never be de-duplicated. Each sample has only 3 or 4 fields, and `time_series` keeps all of them, so nothing is lost.

| Oura type | Query by | `metric` | `value` | `attrs` |
| --- | --- | --- | --- | --- |
| `heartrate` | `start_datetime`/`end_datetime` | `heart_rate` | `bpm` | `{"context": source}` (awake, workout, rest, sleep, live, session) |
| `ring_battery_level` | datetimes | `ring_battery` | `level` | `{"charging": …, "in_charger": …}` |

Not requested: the `email` scope. An email address says nothing about sleep, and it identifies the person.

## Scope

In:

- AES-GCM token encryption.
- The Oura OAuth connect flow, with PKCE and state, asking for scopes `personal daily heartrate workout tag session spo2 heart_health`.
- Token refresh.
- An Oura HTTP client with pagination and 429 and 5xx handling.
- A sync over every type in the tables above.
- One sync route that a person or script calls by hand.
- Permission errors that carry a plain message and an `action_url` to the connect link.
- The `provider_documents` view, so the latest version of every document can be read with SQL.

Out (goes to `BACKLOG.md`):

- **The LLM step itself.** What data the model may see, and where it runs, is its own plan and a privacy decision.
- **Webhooks.** They need a public HTTPS URL, and the API must stay on localhost until it has auth.
- **A scheduler or automatic sync.** Sync runs only when called.
- **Disconnect with revoke at Oura.** The existing `DELETE /connections/{id}` only deletes our row.
- **API routes for reading the new data.** The data is readable with SQL. Routes come with the LLM plan, once it's clear what that step needs.
- **Showing the notice.** There is no frontend yet. The error carries the message and link, and a frontend shows them later.
- **Matching Oura workouts with Whoop workouts** (`workout_links`). That comes with the Whoop plan.

## Design

### Configuration (env vars, added to `.env.example` without real values)

| Var | Meaning |
| --- | --- |
| `TOKEN_ENC_KEY` | 32 random bytes, base64. The key for AES-GCM. |
| `OURA_CLIENT_ID`, `OURA_CLIENT_SECRET` | From the Oura API application. |
| `OURA_REDIRECT_URL` | Default `http://localhost:8080/v1/oauth/oura/callback`. |
| `OURA_AUTH_URL`, `OURA_API_URL` | Defaults `https://cloud.ouraring.com` and `https://api.ouraring.com`. Tests point them at an `httptest` server. |
| `OURA_USE_SANDBOX` | `true` makes the client call `/v2/sandbox/usercollection/...`. Default `false`. |

The server starts without the Oura vars, and the Oura routes then return 503 `not_configured`. A `TOKEN_ENC_KEY` that is set but does not decode to exactly 32 bytes stops the server at start, with an error that names the var but not the value.

### Packages

- `internal/auth`
  - `crypto.go`: `Sealer` with `Seal(plain []byte) ([]byte, error)` and `Open(sealed []byte) ([]byte, error)`. AES-256-GCM from the standard library, with a random 12-byte nonce put in front of the ciphertext.
  - `oauth.go`: makes the state and PKCE values, and builds the authorize URL.
  - `tokens.go`: code exchange and refresh against a token URL. Not tied to Oura, so Whoop can reuse it.
- `internal/providers/oura`
  - `client.go`: HTTP calls, pagination and retries.
  - `types.go`: one table of all 19 data types, giving each type's path, query style (dates, datetimes or none) and shape. The sync loops over this table, so a type can't be forgotten in one place and handled in another.
  - `sync.go`: the order of fetches for one user.
- `internal/normalize/oura.go`: pure functions from Oura documents to `store.SleepSessionInput`, `store.WorkoutInput`, `store.DailyScoreInput` and time-series rows. No I/O.
- `internal/store`
  - `raw.go`: `RawPayloads.Append`.
  - `timeseries.go`: bulk upsert of samples.
  - `tokens.go`: reads and writes the token columns of `connections`, kept apart from the public `Connection` model so tokens can never reach the API.
  - `oauth_states.go`: saves and takes OAuth states.
- `internal/api/oura.go`: the three routes below.

No new dependencies. The standard library covers AES-GCM, SHA-256, base64url and HTTP.

### Migration `0002_oura`

```sql
CREATE TABLE oauth_states (
    state          text PRIMARY KEY,           -- 32 random bytes, base64url
    user_id        uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider       text        NOT NULL CHECK (provider IN ('oura', 'whoop', 'gcal', 'msgraph')),
    code_verifier  text        NOT NULL,       -- PKCE verifier; useless without the code
    expires_at     timestamptz NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);

-- Scopes Oura refused for this connection, learned from the token response or a "Missing Scopes" reply.
ALTER TABLE connections ADD COLUMN missing_scopes text[] NOT NULL DEFAULT '{}';

-- Samples with no provider id: heart rate, ring battery. One row per (metric, instant).
CREATE TABLE time_series (
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source      text        NOT NULL CHECK (source IN ('oura', 'whoop')),
    metric      text        NOT NULL CHECK (metric IN ('heart_rate', 'ring_battery')),
    ts          timestamptz NOT NULL,
    value       double precision NOT NULL,
    attrs       jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(attrs) = 'object'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, source, metric, ts)
);
CREATE TRIGGER time_series_updated_at BEFORE UPDATE ON time_series FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Latest version of every provider document, with the day it belongs to.
CREATE VIEW provider_documents AS
SELECT DISTINCT ON (user_id, provider, resource_type, external_id)
       user_id, provider, resource_type, external_id,
       COALESCE(body->>'day', body->>'start_day')::date AS day,
       body, fetched_at
FROM raw_payloads
WHERE external_id IS NOT NULL
ORDER BY user_id, provider, resource_type, external_id, fetched_at DESC, id DESC;
```

A state row is deleted when it is used. Expired rows are deleted whenever a new state is saved.

### Routes

| Route | What it does |
| --- | --- |
| `GET /v1/users/{userID}/connections/oura/authorize` | Saves a state (10-minute life), then sends a 302 to Oura's authorize URL with `response_type=code`, `client_id`, `redirect_uri`, `scope`, `state`, `code_challenge`, `code_challenge_method=S256`. Unknown user: 404. |
| `GET /v1/oauth/oura/callback?code=&state=` | Takes the state (single use). Missing, unknown or expired: 400 `invalid_state`. `error=` from Oura: 400 `oauth_denied`. Exchanges the code, then upserts the `oura` connection with `status=active`, the granted `scopes` (from the token response, if present), `token_expires_at`, and both tokens sealed. Returns 200 with the public `Connection` JSON. |
| `POST /v1/users/{userID}/connections/oura/sync?from=&to=&types=` | Runs a sync and returns, per data type, `status` (`ok`, `skipped_scope` or `failed`) and counts: `fetched`, `inserted`, `updated`, `deleted`, `raw_appended`, `rejected`. `from` and `to` are dates. Defaults: `to` = today in the user's timezone, `from` = `to` minus 180 days. `types` is an optional comma list that limits the sync to those types. No usable Oura connection: a permission error, see below. |

I checked these patterns with Go's ServeMux next to the existing `/connections` routes. They register and match without clashing.

### Token refresh

- Before each sync, if `token_expires_at` is less than 5 minutes away, refresh.
- If the API answers 401 with an expired or invalid token, refresh once and retry that one request once.
- **A refresh runs inside a transaction that holds `SELECT ... FOR UPDATE` on the connection row.** After taking the lock, re-read the row. If another refresh already ran, use its token and skip this one. Reason: refresh tokens are single-use, so two refreshes at once would lock the user out.
- The new tokens are saved in the same transaction, before any data request uses them.
- A refresh that fails with `invalid_grant` sets `status=revoked` and stops the whole sync. A 401 straight after a successful refresh also sets `status=revoked`. There is no retry loop. The person has to connect again.

### Client

- Sends `Authorization: Bearer`, `User-Agent: sleep-planner-gateway/<version>`, and `Accept: application/json`.
- Follows `next_token` until it is null.
- On 429: wait `Retry-After` seconds (default 60 if the header is missing), then retry. At most 3 tries per request.
- On 5xx or a network error: back off 1s, 2s, then 4s, for at most 3 tries.
- On a 401 "Missing Scopes", or a 403: that one type gets `skipped_scope`, and the sync moves on to the next type. The connection stays `active`. The scope names in the reply's `detail` are added to `connections.missing_scopes`. Reason: users may untick scopes, and one missing scope must not block the rest.
- On any other 4xx: that type gets `failed`, and the sync moves on.
- Sleep and clock are injected, so tests can count waits without really waiting.
- Calls are sequential, one user and one type at a time. There is no proactive rate limiter. Revisit this with webhooks or many users.
- `heartrate` and `ring_battery_level` are fetched in 7-day windows, so one failed window doesn't lose the whole range. Other types are fetched over the whole range and paged.

### Permission errors (the one-time setup)

Connecting is meant to happen once. After that, refresh keeps the connection alive with no action from the person. The person is asked again only when Oura permission is missing or lost, and then the API says so.

The existing error shape gets one optional field, `action_url`. `errorDetail` in `internal/api/respond.go` gains ``ActionURL string `json:"action_url,omitempty"` ``. Other errors don't change.

```json
{"error": {
  "code": "oura_not_connected",
  "message": "Connect your Oura ring so we can read your sleep data.",
  "action_url": "/v1/users/{userID}/connections/oura/authorize"
}}
```

| Code | HTTP | When | `message` |
| --- | --- | --- | --- |
| `oura_not_connected` | 409 | No `oura` row, or `status=pending` | "Connect your Oura ring so we can read your sleep data." |
| `oura_reconnect_needed` | 409 | `status` is `revoked` or `error` | "Oura access stopped working. Connect your Oura ring again." |

`action_url` is the authorize route for that user. Opening it sends the person to Oura's allow screen.

**Some data not shared.** A sync where some types were refused is not an error: the other types still sync. The 200 response then has a top-level `notice`, in the same shape:

```json
{"notice": {
  "code": "oura_missing_scopes",
  "message": "Some Oura data is not shared: spo2. Connect again and allow all items to share it.",
  "action_url": "/v1/users/{userID}/connections/oura/authorize",
  "missing_scopes": ["spo2"]
}, "types": { ... }}
```

- `missing_scopes` on the connection is set by the callback to the requested scopes minus the granted ones, if the token response lists them. Otherwise it is set to empty. A later "Missing Scopes" reply adds to it. `notice` is present whenever `missing_scopes` is not empty.
- A successful reconnect replaces `missing_scopes` and sets `status=active`, so the errors and the notice stop on their own.
- The messages live in one place in `internal/api/oura.go`. They name no data values and no tokens.

### Sync

The sync loops over the type table in `types.go`, in a fixed order: `personal_info`, `ring_configuration`, then the date-based types, then the time series.

**Documents (shapes 1 and 2), for each one:**

1. **Raw.** `content_hash` = hex SHA-256 of the document's bytes as received. Append a row (`provider=oura`, `resource_type` = the type name, `external_id` = `id`, `body`) **only if** the newest raw row for that `(user, provider, resource_type, external_id)` has a different hash, or there is none. This way, running the same sync twice appends nothing.
2. **Typed (shape 1 only).** Write through `store.<Resource>.Create`, so `Normalize()` rules and the upsert both apply.
3. A document that fails `Normalize()` counts as `rejected` and is skipped. Its raw row is still written. The reason is logged by field name only, and the sync doesn't stop.

**Samples (shape 3):** upsert each sample into `time_series` on `(user_id, source, metric, ts)`, in batches.

At the end, set `last_synced_at` to now if at least one type finished `ok`. If any type `failed`, return 502 with the per-type report. `skipped_scope` alone is not a failure.

### Mapping to typed tables

Times: `start_at`/`end_at` are the parsed times in UTC. `tz` is the UTC offset of the start time as `±HH:MM`, and `Z` becomes `+00:00`. Every field Oura leaves null stays null.

- **`sleep`** with `type=deleted`: delete the `sleep_sessions` row with `source=oura` and `source_id=id`, if one exists. `nights.main_sleep_id` becomes null through the existing `ON DELETE SET NULL`.
- **`sleep`**, any other type, maps to `SleepSessionInput`:
  - `source=oura`, `source_id=id`, `day`
  - `start_at=bedtime_start`, `end_at=bedtime_end`, `sleep_type=type`
  - `total_sleep_seconds=total_sleep_duration`, `deep_seconds=deep_sleep_duration`, `rem_seconds=rem_sleep_duration`, `light_seconds=light_sleep_duration`, `awake_seconds=awake_time`, `latency_seconds=latency`
  - `efficiency`, `avg_hrv_ms=average_hrv`, `lowest_heart_rate`, `avg_heart_rate=average_heart_rate`
- **`workout`** maps to `WorkoutInput`:
  - `source=oura`, `source_id=id`, `sport=activity`
  - `start_at=start_datetime`, `end_at=end_datetime`
  - `intensity`, `energy_kcal=calories`
  - Oura gives no strain or heart rate here, so those stay null.
- **`daily_sleep`**, **`daily_readiness`** and **`daily_activity`** map to `DailyScoreInput`: `kind` = `sleep`, `readiness` or `activity`, `source=oura`, `source_id=id`, `day`, `score`, and `contributors` as given.

## Invariants (from `AGENTS.md`, plus new ones)

1. The DB never holds a token in plain text. `access_token_enc` and `refresh_token_enc` decrypt to the token, and contain no plain-text substring of it.
2. No API response and no log line contains a token, code, state, verifier or client secret. No log line contains an Oura response body or health value.
3. A state works once, for 10 minutes, for the user who made it.
4. A refresh token is used at most once. Two syncs at the same moment cause exactly one call to the token URL.
5. Running the same sync twice over the same Oura data leaves the row counts in `sleep_sessions`, `workouts`, `daily_scores`, `raw_payloads` and `time_series` unchanged.
6. A changed Oura document appends exactly one raw row and updates its typed row in place. `provider_documents` then shows only the new version.
7. `raw_payloads` rows are never updated. This is already enforced by a trigger.
8. Every document type in `types.go` writes raw. Every sample type writes `time_series`. No type is fetched and then dropped.
9. All stored times are UTC. `tz` holds the offset Oura gave.
10. A null field from Oura is null in the typed row.
11. A missing scope for one type never stops the other types.
12. Deleting a user deletes their `oauth_states`, connection, raw payloads and time series.
13. Whenever the person must act (no connection, lost access, or a refused scope), the response carries a plain `message` and an `action_url` that leads to Oura's allow screen. When they don't need to act, there is no `notice` and no permission error.
14. After the first connect, the person is never asked again unless access is lost or a scope is refused.

## Gates (for the "Write the gates" session)

All gates use an `httptest` server as a fake Oura, which serves fixture JSON written from the spec field names above. Database gates go through `make test-full`.

| # | Gate | Asserts |
| --- | --- | --- |
| G1 | Sealer | Round trip gives the same bytes. Sealed bytes do not contain the plain text. Two seals of the same input differ. Opening with another key fails. A key of 31 or 33 bytes is refused. |
| G2 | Authorize | 302. Location host and path are Oura's authorize URL. Query has exactly the 7 params listed, with `code_challenge_method=S256`. `scope` is exactly the 8 scopes listed, with no `email`. `code_challenge` equals base64url(SHA-256(stored verifier)). State is ≥ 43 chars. Unknown user: 404. Oura vars unset: 503. |
| G3 | Callback | Valid state: 200, connection `active`, `has_tokens=true`. DB token columns ≠ plain text and open to it. Response body contains neither token string. Same state a second time: 400. State past `expires_at`: 400. Unknown state: 400. `error=access_denied`: 400, and no connection row. |
| G4 | Refresh | Expiring token: the token URL is hit once, and the new refresh token is in the DB before the first data request. Two syncs started together: the token URL is hit exactly once. `invalid_grant`: `status=error`, the token URL is hit once, and no data requests. |
| G5 | Client | 3 pages joined by `next_token` give the sum of the page sizes. A 429 with `Retry-After: 7` gives one injected wait of 7s, then success. 5xx three times: waits of 1s and 2s, then an error. Every request has a non-empty `User-Agent`. A 401 then 200 gives exactly one refresh and one retry. |
| G6 | Normalize (unit) | A `sleep` with `bedtime_start` `2026-12-10T23:15:00+01:00` gives `start_at` `2026-12-10T22:15:00Z` and `tz` `+01:00`. `Z` gives `+00:00`. Null `average_hrv` gives null `avg_hrv_ms`. A `workout` maps `activity`, `intensity` and `calories` to `sport`, `intensity` and `energy_kcal`. Every mapped field equals its fixture value. |
| G7 | Sync | The fake serves fixtures for all 19 types. First run: the exact row count per table, and per `resource_type` in `raw_payloads`. Second identical run: no count changes in any table. Changing one fixture document: `raw_payloads` +1, typed count unchanged, field updated, and `provider_documents` returns the new body only. A `sleep` changed to `type=deleted`: `sleep_sessions` −1, `raw_payloads` +1. `last_synced_at` is set. |
| G8 | Coverage | Every type in `types.go` is one of the 19 types in this plan, and all 19 are in `types.go`. After G7's first run, every document type has ≥ 1 raw row and every sample type has ≥ 1 `time_series` row. |
| G9 | Missing scope | The fake answers `daily_spo2` with 401 "Missing Scopes". That type reports `skipped_scope`, every other type reports `ok` with its expected counts, and the connection stays `active`. |
| G10 | Time series | 3 heart-rate samples, run twice: 3 rows. A sample with a changed `bpm`: still 3 rows, value updated. `attrs.context` equals the Oura `source`. |
| G11 | Logs | Capture `slog` output across G3, G4 and G7. No fixture token, code, state, verifier or client secret string appears, and no fixture health value (for example the fixture `bpm` or `score`). |
| G13 | Permission errors | No row: sync gives 409 `oura_not_connected`, with `message` and `action_url` = that user's authorize path. Refresh `invalid_grant`, then sync: 409 `oura_reconnect_needed` with the same `action_url`. Token response granting 7 of 8 scopes, then sync: 200 with `notice.code=oura_missing_scopes` and `notice.missing_scopes` = the missing one. A "Missing Scopes" reply naming `spo2`: 200 with `notice.missing_scopes` containing `spo2`. A reconnect granting all 8 after each case: sync gives 200 and no `notice`. Opening `action_url` gives a 302 to Oura. |
| G14 | Other errors unchanged | A 400 validation error and a 404 have no `action_url` key at all, and are byte-identical to before this change. |
| G15 | No re-ask | 3 syncs in a row, with an expiring token before each: every sync gives 200 with no `notice`, the token URL is hit 3 times, and `status` stays `active`. |
| G12 | Cascade | Delete the user: 0 rows left for them in `oauth_states`, `connections`, `raw_payloads` and `time_series`. |

## Phases (build one at a time, stop at each boundary)

1. **Key and storage.** `TOKEN_ENC_KEY` config, `auth.Sealer`, migration `0002_oura`, `store/tokens.go`, `store/oauth_states.go`, `store/raw.go`, `store/timeseries.go`. Gates G1 and G12.
2. **Connect.** The authorize and callback routes, the `missing_scopes` column, `action_url` on errors, and the code exchange. Gates G2, G3, G11 for the callback, and G14.
3. **Client and refresh.** The Oura client, and refresh with the row lock. Gates G4, G5, G15, and G13 for `invalid_grant`.
4. **Typed sync.** `types.go` with the 5 shape-1 types, the normalizers, and the sync route. Gates G6, G7 restricted to shape 1, G9, and the rest of G13.
5. **Everything else.** The 12 shape-2 types, the 2 sample types, and the `provider_documents` view. Gates G7 in full, G8, G10, and all of G11. Update `.env.example` and `README.md`.
6. **Real data (needs a human).** First run with `OURA_USE_SANDBOX=true` and compare its documents with the fixtures. Then connect a real account and sync 180 days. Check row counts per type in `psql`, and fix the fixtures if the shapes differ.

## Assumptions (state them, keep going; check each in phase 6)

- **A1.** Oura accepts `http://localhost:8080/...` as a redirect URI. If not, phase 6 needs a tunnel, and that is a user decision.
- **A2.** `bedtime_start`, `start_datetime` and the other `LocalizedDateTime` fields carry a UTC offset. The spec types them only as strings. If they don't, the mapping in G6 is wrong, and that is a plan defect. The sandbox can check this before a real account is needed.
- **A3.** Oura `id`s are unique across `daily_sleep`, `daily_readiness` and `daily_activity`. `daily_scores` is unique on `(user_id, source, source_id)` with no `kind`. If two ids could clash, the unique key needs `kind` in a new migration.
- **A4.** The 8 scopes asked for cover all 19 types. The spec doesn't map scopes to endpoints. If a type still says "Missing Scopes", G9's handling keeps the rest working, and phase 6 finds the missing scope.
- **A5.** Whether `end_date` is inclusive doesn't matter. Overlapping fetches are safe because of the upserts and the raw hash check.
- **A6.** The token lifetime comes from `expires_in`. Nothing assumes a fixed lifetime.
- **A7.** 180 days of heart rate is about 52,000 samples per person at one every 5 minutes. That fits Postgres easily. A ring that samples more often would mean more rows, but no design change.
- **A8.** The sandbox endpoints accept the same bearer token as the real ones.
- **A9.** A "Missing Scopes" reply names the scope in its `detail`, as the error docs say. If it doesn't, store the type name in `missing_scopes` instead, and the notice lists data types rather than scopes.
- **A10.** The token response says which scopes were granted. If it doesn't, missing scopes are only found when a sync hits one. The person then sees the notice after their first sync, not right after connecting.

## Needs the user (before phase 6)

- Register an API application at `https://cloud.ouraring.com/oauth/applications`, with redirect URI `http://localhost:8080/v1/oauth/oura/callback`.
- Put `OURA_CLIENT_ID`, `OURA_CLIENT_SECRET` and a fresh `TOKEN_ENC_KEY` in `.env`. Make the key with `openssl rand -base64 32`.
- Decide: is 180 days the right default backfill?

## Review
