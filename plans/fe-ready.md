# Plan: make the API usable from a browser front end

_Status: draft 2026-12-15. User asked on 2026-12-15: "fix all 3 things stopping the FE from being built, and also the good fix". The three blockers and the two "good to fix" items were listed to them first. CORS, a token route and the Oura connect route are Stop-and-ask items (security); the user's request is the approval for each, and the PR shows every choice below for them to check._

## Goal

A web page served on this machine (for example a dev server on `http://localhost:5173`) can use the gateway with a token.

1. **CORS.** The gateway sends no CORS headers, so a browser refuses every call from a page on another port.
2. **Connect Oura.** `GET /v1/users/{userID}/connections/oura/authorize` answers 302. A page calls it with `fetch` and a Bearer header; it cannot read a cross-origin redirect's `Location`, and following it to Oura fails CORS. The page needs the URL as JSON (`BACKLOG.md`: "A JSON answer from the Oura authorize route", api-auth U4).
3. **Who am I.** Every route needs the user id in its path. A page that holds only a token cannot learn that id.
4. **Refused scopes are hidden.** The public `Connection` has no `missing_scopes` (`BACKLOG.md`, "Found while working"). A page cannot say "allow X in Oura" from `GET /connections` or from the callback body.
5. **Fake "active".** `POST`/`PUT /v1/users/{userID}/connections` can set `status: "active"` with no tokens (`BACKLOG.md`, "Found while working"). A page would show "connected". Sync already treats that row as not connected (`requireOuraConnection`).

**Done when** the gates below pass, and `make test-full`, `make vet`, `make lint`, `make build` pass.

## Design

### 1. CORS, for local origins only

- New setting `CORS_ORIGINS`: a comma-separated list of exact origins. Unset or blank → no CORS headers at all (today's behavior).
- `cmd/gateway` parses it in `loadConfig` with a new `loadCORSOrigins(v string) ([]string, error)`. Each entry, trimmed, must:
  - parse with `net/url`; scheme `http` or `https`;
  - have host name exactly `localhost`, `127.0.0.1` or `[::1]` (`u.Hostname()` is `localhost`, `127.0.0.1` or `::1`), with an optional numeric port;
  - equal `u.Scheme + "://" + u.Host` exactly: no path (not even `/`), no query, no fragment, no user info. So `*`, `null`, `http://localhost:5173/` and `http://localhost.evil.com` are refused.
  - Empty entries (from `a,,b` or a trailing comma) are skipped.
  A bad entry stops the gateway at start, like a bad `TOKEN_ENC_KEY`. The error names `CORS_ORIGINS` and the bad entry (an origin is not a secret).
  Why only local: the gateway stays on `127.0.0.1` until TLS (Invariants). A page on another host has no business calling it.
- `api.Config` gets `CORSOrigins []string`. `NewServerWithConfig` returns `withMiddleware(withCORS(cfg.CORSOrigins, srv.mux))`, so preflights are logged and panics recovered as before.
- `withCORS` (new, `gateway/internal/api/cors.go`):
  - List empty → return `next` unchanged.
  - Always add `Vary: Origin` (the answer depends on it).
  - `Origin` header in the list (exact string match) → set `Access-Control-Allow-Origin: <that origin>`. Then, if the method is `OPTIONS` and `Access-Control-Request-Method` is set, it is a preflight: set `Access-Control-Allow-Methods: GET, POST, PUT, DELETE`, `Access-Control-Allow-Headers: Authorization, Content-Type`, `Access-Control-Max-Age: 600`, answer `204`, and do not call `next`. A preflight carries no token, so it must be answered before auth.
  - Otherwise call `next`. Error answers (401, 404, 400) carry the allow-origin header too, so the page can read the error body.
  - Origin not in the list, or no `Origin` → no `Access-Control-*` header; call `next` as today.
  - Never `Access-Control-Allow-Credentials`: the page sends a Bearer header, not cookies. Never `*`.
- `.env.example`: `CORS_ORIGINS=` with a comment and the example `http://localhost:5173`. `README.md`: one line. Left blank in `.env.example`, so nothing changes until the user sets it.

### 2. Oura authorize answers JSON

- `ouraAuthorize` keeps every check and the saved state. In place of `Location` + 302 it writes `200` with `{"authorize_url": "<the same URL>"}` through `writeJSON`, and keeps `Cache-Control: no-store` (the URL holds a single-use state).
- Always JSON, no content negotiation. Why: the route needs a Bearer header, so a plain link click never worked; every caller is code (the page, or curl). One answer is simpler than two. curl users read the URL from the body.
- The `action_url` in permission errors stays the same path. The page calls it and reads `authorize_url`.
- The doc comments in `oura.go` and `server.go` change from "302 to Oura's allow screen" to "the Oura allow-screen URL, as JSON".
- Existing tests that assert the 302 move to the new answer (spec change, not a relaxed gate): `auth_test.go` G6 (~line 331), `oura_connect_test.go` (~lines 38–48, 117), `oura_sync_helpers_test.go` `followActionURL` and the connect helper (~lines 341–373). Each still checks the same things (host, path, state, PKCE), now read from `authorize_url`.
- Out of scope: after Oura, the person's browser lands on the gateway's callback, which shows JSON. Sending them back to the page is a later change (`BACKLOG.md`).

### 3. `GET /v1/me`

- New route `GET /v1/me`: the token's own user, the same JSON as `GET /v1/users/{userID}` (`store.User`). 401 with the same body as today for no token, a bad token, an expired or revoked one.
- `handle` panics on a pattern with no `/v1/users/{userID}`; that guard stays. A new `handleSelf(pattern, h func(w, r, userID string))` in `auth.go` registers token-only routes; it accepts only the exact pattern `GET /v1/me` (panics otherwise), so no other route can skip the owner check by mistake.
- Token lookup is shared with `requireOwner`: pull the first half of `requireOwner` (bearer → `APITokens.Lookup` → 401 / 500) into `tokenOwner(w, r) (string, bool)`. Same order, same messages, same log line.
- Owner row gone (deleted after the lookup) → `Users.Get` gives `ErrNotFound` → 404 through `writeStoreError`. Deleting a user cascades to `api_tokens`, so this is only a race.
- Log line: `pattern` is `GET /v1/me`. No id in the path, so nothing new reaches the logs.

### 4. `missing_scopes` on the public connection

- `store.Connection` gets `MissingScopes []string \`db:"missing_scopes" json:"missing_scopes"\``. `connectionsSpec.selectCols` adds `missing_scopes`. The column is `text[] NOT NULL DEFAULT '{}'` (`0002_oura.up.sql`), so it is never null; JSON shows `[]` when nothing is refused.
- `Tokens.Connect` returns `connectionsSpec.selectCols`, so the callback's 200 body shows it too.
- `ConnectionInput` does not get the field: only a sync or a connect writes it. A client that sends `missing_scopes` gets the usual 400 for an unknown field.
- The `SyncState` comment ("Kept apart from the public Connection, which shows neither missing_scopes nor tokens") changes to say only tokens stay hidden.
- No migration.

### 5. No hand-made "active"

- `ConnectionInput.Normalize` refuses `status: "active"`, for every provider: `*ValidationError{Field: "status", Message: "active is set only by connecting the provider"}`. Allowed by hand: `pending`, `error`, `revoked`. The `CHECK` constraint keeps all four; `Tokens.Connect` still writes `active` in its own SQL.
- Why every provider: no generic write can carry tokens, so a generic `active` is always a lie. Whoop and calendars will connect through their own OAuth code, like Oura.
- Existing uses to move (spec change): `api_test.go` connections case (~line 113) updates to `status: "revoked"`; `cascade_test.go` (~line 47) uses `pending`; `oura_sync_test.go` G13 "active with no tokens" (~line 399) makes its row with SQL (`INSERT ... status 'active'` with null tokens) since the route can no longer, and the 409 it checks stays. `scripts/smoke.sh` already sends no status.
- `requireOuraConnection` keeps its "active but no tokens" case: the scheduler test sets tokens to null by SQL, and old rows may exist.

## Invariants this keeps

- OAuth tokens are never returned or logged; the API shows only `has_tokens`. (`missing_scopes` holds scope names, not tokens.)
- Request logs hold method, route pattern, status and duration. (`GET /v1/me` has no id; preflights log with an empty pattern.)
- Unknown JSON fields are rejected with a 400. (`missing_scopes` is not an input field.)
- The gateway stays on `127.0.0.1` until TLS. (CORS admits only local origins and cannot be set to `*`.)
- Every route but `/healthz` and the Oura callback needs a Bearer token. (`/v1/me` needs one. A CORS preflight is answered with headers only, no data, before auth: browsers send no token on a preflight.)

## Gates (for "Write the gates")

Unit tests need no database (`make test-unit`). HTTP tests use `newTestServer` (skip without `TEST_DATABASE_URL`).

- **G1 CORS config** (`cmd/gateway/main_test.go`, unit). `loadCORSOrigins`: `""` → empty; `" http://localhost:5173 , http://127.0.0.1:3000,https://[::1]:8443,"` → exactly those 3 strings, in order. Each of `*`, `null`, `http://localhost:5173/`, `http://localhost.evil.com`, `http://192.168.1.5:5173`, `https://example.com`, `ftp://localhost`, `http://user@localhost:5173`, `http://localhost:5173?x=1`, `localhost:5173` → error that contains `CORS_ORIGINS`. And `loadConfig` with `CORS_ORIGINS=*` returns an error.
- **G2 CORS headers** (`internal/api/cors_test.go`, unit, `package api`, a stub `next` that writes 200 and counts calls). With list `[http://localhost:5173]`:
  - `GET` with `Origin: http://localhost:5173` → `Access-Control-Allow-Origin` = `http://localhost:5173`, `Vary` contains `Origin`, `next` called once.
  - Preflight (`OPTIONS`, that origin, `Access-Control-Request-Method: GET`, `Access-Control-Request-Headers: authorization`) → status 204, allow-origin set, `Allow-Methods` lists exactly GET, POST, PUT, DELETE, `Allow-Headers` contains `Authorization` and `Content-Type`, `next` called 0 times.
  - `Origin: http://localhost:3000` (not listed) → no header starting `Access-Control-`, `next` called once; a preflight from it also reaches `next`.
  - No `Origin` → no `Access-Control-` header.
  - No response ever has `Access-Control-Allow-Credentials` or allow-origin `*`.
  - Empty list → with the listed origin, no `Access-Control-` header and no `Vary` added.
- **G3 CORS through the server** (`internal/api`, `package api_test`, database). `NewServerWithConfig` with `CORSOrigins: [http://localhost:5173]`: a `GET /v1/users/{id}` with that origin and no token → 401 and allow-origin set (the page can read the error). A preflight to the same path → 204 with no token.
- **G4 authorize JSON** (database). With the owner's token: status 200; `Content-Type` `application/json`; no `Location`; `Cache-Control: no-store`; body has exactly one key, `authorize_url`; it parses, host and path are the fake Oura's `/oauth/authorize`; its `state` is saved for that user (1 row in `oauth_states`); it has `code_challenge` and `code_challenge_method=S256`.
- **G5 /v1/me** (database). With user A's token → 200 and the body equals `GET /v1/users/{A}` with the same token (same `id`, `timezone`, etc.). No header → 401 `unauthorized`. A malformed token → 401. A revoked token → 401. Another user B's token → B's id, never A's.
- **G6 missing_scopes shown** (database). Connect through the fake Oura granting all but `spo2` → callback body `missing_scopes` = `["spo2"]`; `GET /connections` item has `missing_scopes` = `["spo2"]`. A connection made with `POST /connections` (status pending) shows `missing_scopes` = `[]` (JSON array, not null). `POST /connections` with a `missing_scopes` field → 400.
- **G7 no hand-made active** (unit + database). Unit: `ConnectionInput{Provider: "oura", Status: "active"}.Normalize()` → `*ValidationError` with `Field` `status`; `pending`, `error`, `revoked` and empty pass. Database: `POST /connections` with `status: "active"` → 400, field `status`, and no row made. `PUT` of an existing pending row to `active` → 400 and its status is still `pending`.

Gates G4 and the moved 302 tests: the old 302 tests are changed in the same commit as the gates, so they too are seen failing before the build.

## Assumptions

- A1. Only `localhost`, `127.0.0.1` and `[::1]` origins. A FE on another host needs TLS first (Invariants).
- A2. The setting is a list of exact origins, not patterns; no "any localhost port".
- A3. The authorize route always answers JSON; the 302 is gone.
- A4. `GET /v1/me` returns the user record only (no token info).
- A5. "Active" is refused for every provider in the generic route, not only Oura.

## Out of scope (to `BACKLOG.md`)

- After Oura connect, send the browser back to the page (a `return_to`, or a fixed FE URL setting).
- CORS for non-local origins, with TLS.

## Review

## Decisions
