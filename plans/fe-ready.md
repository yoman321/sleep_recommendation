# Plan: make the API usable from a browser front end

_Status: **frozen** 2026-12-15, after its findings were decided (see `## Decisions`). User asked on 2026-12-15: "fix all 3 things stopping the FE from being built, and also the good fix". The three blockers and the two "good to fix" items were listed to them first. CORS, a token route and the Oura connect route are Stop-and-ask items (security); the user's request is the approval for each, and the PR shows every choice below for them to check._

## Goal

A web page served on this machine (for example a dev server on `http://localhost:5173`) can use the gateway with a token.

1. **CORS.** The gateway sends no CORS headers, so a browser refuses every call from a page on another port.
2. **Connect Oura.** `GET /v1/users/{userID}/connections/oura/authorize` answers 302. A page calls it with `fetch` and a Bearer header; it cannot read a cross-origin redirect's `Location`, and following it to Oura fails CORS. The page needs the URL as JSON (`BACKLOG.md`: "A JSON answer from the Oura authorize route", api-auth U4).
3. **Who am I.** Every route needs the user id in its path. A page that holds only a token cannot learn that id.
4. **Refused scopes are hidden.** The public `Connection` has no `missing_scopes` (`BACKLOG.md`, "Found while working"). A page cannot say "allow X in Oura" from `GET /connections` or from the callback body.
5. **Fake "active".** `POST`/`PUT /v1/users/{userID}/connections` can set `status: "active"` with no tokens (`BACKLOG.md`, "Found while working"). A page would show "connected". Sync already treats that row as not connected (`requireOuraConnection`).

**Done when** the gates below pass, `make test-full`, `make vet`, `make lint`, `make build` pass, and `grep -rnE 'StatusFound|302|"Location"' gateway/internal/api/*_test.go` finds no authorize-route check left (Decision 10).

## Design

### 1. CORS, for local origins only

- New setting `CORS_ORIGINS`: a comma-separated list of exact origins. Unset or blank → no CORS headers at all (today's behavior).
- `cmd/gateway` parses it in `loadConfig` with a new `loadCORSOrigins(v string) ([]string, error)`. Each entry, trimmed, must:
  - parse with `net/url`; scheme `http` or `https`;
  - have host name exactly `localhost`, `127.0.0.1` or `[::1]` (`u.Hostname()` is `localhost`, `127.0.0.1` or `::1`), with an optional port that, if there is a `:`, is 1 to 5 digits (`u.Port()`), so `http://localhost:` and `http://localhost:abc` are refused;
  - equal `u.Scheme + "://" + u.Host` exactly: no path (not even `/`), no query, no fragment, no user info. So `*`, `null`, `http://localhost:5173/` and `http://localhost.evil.com` are refused.
  - Empty entries (from `a,,b` or a trailing comma) are skipped.
  A bad entry stops the gateway at start, like a bad `TOKEN_ENC_KEY`. The error names `CORS_ORIGINS` and the bad entry (an origin is not a secret).
  Why only local: the gateway stays on `127.0.0.1` until TLS (Invariants). A page on another host has no business calling it.
- `config` (in `cmd/gateway`) gets `corsOrigins []string`, filled by `loadConfig`. A bad value stops both the server and the CLI (`runCLI` also calls `loadConfig`), like a bad `TOKEN_ENC_KEY` does today (Decision 7). The `api.Config` that `run()` builds moves into a small `apiConfig(c config) api.Config`, so a test can see that the origins reach the server (Decision 1).
- `api.Config` gets `CORSOrigins []string`. `NewServerWithConfig` returns `withMiddleware(withCORS(cfg.CORSOrigins, srv.mux))`, so preflights are logged and panics recovered as before.
- `withCORS` (new, `gateway/internal/api/cors.go`):
  - List empty → return `next` unchanged.
  - Always add `Vary: Origin` (the answer depends on it).
  - `Origin` header in the list (exact string match) → set `Access-Control-Allow-Origin: <that origin>`. Then, if the method is `OPTIONS` and `Access-Control-Request-Method` is set, it is a preflight: set `Access-Control-Allow-Methods: GET, POST, PUT, DELETE`, `Access-Control-Allow-Headers: Authorization, Content-Type`, `Access-Control-Max-Age: 600`, answer `204`, and do not call `next`. A preflight carries no token, so it must be answered before auth.
  - Otherwise call `next`. Error answers (401, 404, 400) carry the allow-origin header too, so the page can read the error body.
  - Origin not in the list, or no `Origin` → no `Access-Control-*` header; call `next` as today.
  - Never `Access-Control-Allow-Credentials`: the page sends a Bearer header, not cookies. Never `*`.
- `.env.example`: `CORS_ORIGINS=` with a comment and the example `http://localhost:5173`. `README.md`: one line in the setup part. Left blank in `.env.example`, so nothing changes until the user sets it.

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
- `GET /v1/me` does not join `userRoutes` in `auth_test.go` (the 48 routes): that table sends another user's token and wants 404, which does not fit a route with no id. G5 covers its 401 cases (Decision 2).

### 4. `missing_scopes` on the public connection

- `store.Connection` gets `MissingScopes []string \`db:"missing_scopes" json:"missing_scopes"\``. `connectionsSpec.selectCols` adds `missing_scopes`. The column is `text[] NOT NULL DEFAULT '{}'` (`0002_oura.up.sql`), so it is never null; JSON shows `[]` when nothing is refused.
- `Tokens.Connect` returns `connectionsSpec.selectCols`, so the callback's 200 body shows it too.
- `ConnectionInput` does not get the field: only a sync or a connect writes it. A client that sends `missing_scopes` gets the usual 400 for an unknown field.
- The `SyncState` comment ("Kept apart from the public Connection, which shows neither missing_scopes nor tokens") changes to say only tokens stay hidden.
- No migration.
- Known hole kept (Decision 4): a generic `POST`/`PUT` with no `status` still sets a real connected row to `pending`, tokens kept. Logged in `BACKLOG.md`.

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

- **G1 CORS config** (`cmd/gateway/main_test.go`, unit). `loadCORSOrigins`: `""` → empty; `" http://localhost:5173 , http://127.0.0.1:3000,https://[::1]:8443,"` → exactly those 3 strings, in order. Each of `*`, `null`, `http://localhost:5173/`, `http://localhost.evil.com`, `http://192.168.1.5:5173`, `https://example.com`, `ftp://localhost`, `http://user@localhost:5173`, `http://localhost:5173?x=1`, `localhost:5173` → error that contains `CORS_ORIGINS`. Also `http://localhost:` and `http://localhost:abc` → error. `loadConfig` (with `DATABASE_URL` set and `TOKEN_ENC_KEY=""`, as `TestListenDefault` does) with `CORS_ORIGINS=*` returns an error, and with `CORS_ORIGINS=http://localhost:5173` gives `corsOrigins` = `[http://localhost:5173]`. `apiConfig(c).CORSOrigins` equals `c.corsOrigins`.
- **G2 CORS headers** (`internal/api/cors_test.go`, unit, `package api`, a stub `next` that writes 200 and counts calls). With list `[http://localhost:5173]`:
  - `GET` with `Origin: http://localhost:5173` → `Access-Control-Allow-Origin` = `http://localhost:5173`, `Vary` contains `Origin`, `next` called once.
  - Preflight (`OPTIONS`, that origin, `Access-Control-Request-Method: GET`, `Access-Control-Request-Headers: authorization`) → status 204, allow-origin set, `Allow-Methods` lists exactly GET, POST, PUT, DELETE, `Allow-Headers` contains `Authorization` and `Content-Type`, `next` called 0 times.
  - `Origin: http://localhost:3000` (not listed) → no header starting `Access-Control-`, `next` called once; a preflight from it also reaches `next`.
  - No `Origin` → no `Access-Control-` header.
  - No response ever has `Access-Control-Allow-Credentials` or allow-origin `*`.
  - Empty list → with the listed origin, no `Access-Control-` header and no `Vary` added.
- **G3 CORS through the server** (`internal/api`, `package api_test`, database). `NewServerWithConfig` with `CORSOrigins: [http://localhost:5173]`: a `GET /v1/users/{id}` with that origin and no token → 401 and allow-origin set (the page can read the error). A preflight to the same path → 204 with no token. `GET /v1/me` with a token and the listed origin → 200 and allow-origin set; with an unlisted origin → 200 and no `Access-Control-` header.
- **G4 authorize JSON** (database). With the owner's token: status 200; `Content-Type` `application/json`; no `Location`; `Cache-Control: no-store`; body has exactly one key, `authorize_url`; it parses, host and path are the fake Oura's `/oauth/authorize`; its `state` is saved for that user (1 row in `oauth_states`); it has `code_challenge` and `code_challenge_method=S256`.
- **G5 /v1/me** (database). With user A's token → 200 and the body equals `GET /v1/users/{A}` with the same token (same `id`, `timezone`, etc.). No header → 401 `unauthorized`. A malformed token → 401. A revoked token → 401. Another user B's token → B's id, never A's.
- **G5b handleSelf guard** (unit, `package api`). `handleSelf("GET /v1/other", ...)` panics; `handleSelf("POST /v1/me", ...)` panics; `handle("GET /v1/me", ...)` still panics.
- **G6 missing_scopes shown** (database). Connect through the fake Oura granting all but `spo2` → callback body `missing_scopes` = `["spo2"]`; `GET /connections` item has `missing_scopes` = `["spo2"]`. A connection made with `POST /connections` (status pending) shows `missing_scopes` = `[]` (JSON array, not null). `POST /connections` with a `missing_scopes` field → 400.
- **G7 no hand-made active** (unit + database). Unit: `ConnectionInput{Provider: "oura", Status: "active"}.Normalize()` → `*ValidationError` with `Field` `status`; `pending`, `error`, `revoked` and empty pass. Database: `POST /connections` with `status: "active"` → 400, field `status`, and no row made. `PUT` of an existing pending row to `active` → 400 and its status is still `pending`.

Gates G4 and the moved 302 tests: the old 302 tests are changed in the same commit as the gates, so they too are seen failing before the build.

## Assumptions

- A1. Only `localhost`, `127.0.0.1` and `[::1]` origins. A FE on another host needs TLS first (Invariants).
- A2. The setting is a list of exact origins, not patterns; no "any localhost port".
- A3. The authorize route always answers JSON; the 302 is gone.
- A4. `GET /v1/me` returns the user record only (no token info).
- A5. "Active" is refused for every provider in the generic route, not only Oura.

### 6. Docs

- `README.md` route table: the authorize row says it returns `{"authorize_url"}` as JSON (200), and the curl example reads it from the body (`jq -r .authorize_url`, or plain output); add a `GET /v1/me` row; the callback row and the connections text mention `missing_scopes`; the `status` rule (no `active` by hand). Setup: `CORS_ORIGINS`.
- `server.go` package doc: add `GET /v1/me`; authorize line says JSON. `oura.go` comment the same.
- `docs/project.md`: no invariant changes. Stack/settings line unchanged (no new dependency).

## Out of scope (to `BACKLOG.md`)

- After Oura connect, send the browser back to the page (a `return_to`, or a fixed FE URL setting).
- CORS for non-local origins, with TLS.
- A generic connection write with no `status` resets a connected row to `pending` (Decision 4).

## Review

1. **medium** - Gates, G1/G3, `cmd/gateway` `run()`. Nothing fails if `run()` forgets to pass the parsed origins into `api.Config{CORSOrigins: ...}`. G1 tests only the parser, and G3 builds the server by hand. CORS would then be silently off in the real binary. Smallest fix: give `config` a `corsOrigins` field, have G1 assert `loadConfig` fills it from `CORS_ORIGINS`, and move the `api.Config` build into a small tested func (`apiConfig(cfg)`) that `run()` calls, with a test that its `CORSOrigins` equals the parsed list.

2. **medium** - Design 3 / Gates, `auth_test.go` `userRoutes` and `TestAuthAllRoutesNeedToken` (hard-codes `len(routes) != 48`). The plan never says whether `GET /v1/me` joins that table. If it does, the count test breaks. If it does not, the "every protected route answers 401 and changes nothing" gate skips the new route. Smallest fix: say it in the plan. Add `GET /v1/me` as a special route (no uid in the path) and change 48 to 49, or state that G5's 401 cases are the only cover.

3. **medium** - Design 3, `handleSelf`. The claim "no other route can skip the owner check" has no gate. A `handleSelf` that accepts any pattern would pass G5. Smallest fix: add a unit gate (package `api`) that `handleSelf("GET /v1/other", ...)` and `handleSelf("POST /v1/me", ...)` panic, and that `handle("GET /v1/me", ...)` still panics.

4. **medium** - Design 5 and Goal 5. After this change a client can still do the reverse. `POST` or `PUT /connections` with no `status` defaults it to `pending` (`Normalize`) and the upsert overwrites a real active oura row, tokens kept. Sync then answers `oura_not_connected` and the page shows "not connected". The FE can hit this by saving a connection form. Smallest fix: either log this under Out of scope (`BACKLOG.md`) as a known hole, or decide now. The generic upsert should not write `status` on conflict for a row that has tokens. Do not leave it unmentioned.

5. **low** - Gates, G3. Only the 401 and preflight paths are checked through the server. No gate that an authorized call with an `Origin` gets `Access-Control-Allow-Origin` on its 200 (for example `GET /v1/me` or authorize with a token). That is the real browser flow. Smallest fix: add one authorized `GET /v1/me` with the listed origin → 200 and allow-origin set; with an unlisted origin → 200 and no `Access-Control-` header.

6. **low** - Design 1, `loadCORSOrigins`. `http://localhost:` (empty port) passes the "equals scheme://host" rule, because `u.Host` is `localhost:`. The plan says "optional numeric port". Smallest fix: reject an entry whose `u.Host` ends in `:`, and add it to G1's bad list, with `http://localhost:abc`.

7. **low** - Design 1, `loadConfig`. `runCLI` (`gateway user`/`token`) also calls `loadConfig`, so a bad `CORS_ORIGINS` blocks the CLI that makes tokens. Smallest fix: state that this is accepted, or parse `CORS_ORIGINS` only in `run()`. In `G1`'s `loadConfig` case, say it must also set `TOKEN_ENC_KEY=""` and `DATABASE_URL`, as `TestListenDefault` does.

8. **low** - Invariants / Assumptions A1. The plan cites "the gateway stays on 127.0.0.1 until TLS (Invariants)". `docs/project.md` says "until auth exists", and says nothing about TLS. Smallest fix: quote the real rule, or say the TLS condition is the plan's own new rule. If it is new, add it to `docs/project.md` in this PR as a new invariant and list it in the PR body. Do not cite it as existing.

9. **low** - Design 1-3, docs the plan does not update. `README.md` documents the routes (line ~113 area). The authorize route changes from 302 to JSON, `/v1/me` is new and `missing_scopes` is new. The plan says "README: one line" for CORS only. The package doc in `server.go` lists routes and also needs `GET /v1/me`. `AGENTS.md` requires README updates for route or env changes. Smallest fix: list the README route-table edits and the `server.go` doc edit in the plan.

10. **low** - Design 2, tests that move. The plan names the 302 sites by approximate line. `auth_test.go` is at line 351 (the comment is at 331), and `oura_connect_test.go` L117 compares `status != 302`. The G4 gate's "no `Location`" check would also catch a leftover. Smallest fix: add "grep for `StatusFound`, `302` and `\"Location\"` in `*_test.go` must find none" to the done criteria, so no site is missed.

## Decisions

All findings decided 2026-12-15 by the main agent. None hit "Stop and ask" beyond what the user already asked for.

1. **Applied.** `config.corsOrigins` filled by `loadConfig`; `apiConfig(c)` built in one tested func; G1 checks both.
2. **Applied another way.** `GET /v1/me` stays out of `userRoutes`: that table sends another user's token and wants 404; `/v1/me` has no id, so that case does not fit. G5 covers its 401 cases. Count stays 48. Stated in Design 3.
3. **Applied.** New gate G5b: `handleSelf` panics on any pattern but `GET /v1/me`; `handle` still panics on `/v1/me`.
4. **Rejected for this plan, logged.** Making the generic upsert keep `status` on a row with tokens is a new rule a user would notice (a "disconnect" by `PUT status=revoked` would also change). Kept small: stated in Design 5 as a known hole, added to `BACKLOG.md` and Out of scope. The FE should connect only through the authorize route.
5. **Applied.** G3 adds an authorized `GET /v1/me` with a listed and an unlisted origin.
6. **Applied.** An origin with `:` must have a 1–5 digit port. G1 adds `http://localhost:` and `http://localhost:abc`.
7. **Applied (accepted as is).** A bad `CORS_ORIGINS` also stops the CLI, like a bad `TOKEN_ENC_KEY`. Loud is better than a silently ignored setting. G1 sets `DATABASE_URL` and `TOKEN_ENC_KEY=""`.
8. **Rejected.** The invariant does say TLS: `docs/project.md` line 91, "...compose publishes every port on `127.0.0.1` only, until TLS exists." (changed by `plans/log-ids-localhost.md`). The grader read an older text.
9. **Applied.** New Design 6 lists the README route-table, setup and `server.go` doc edits.
10. **Applied.** Done criteria add a grep for leftover 302 checks in the tests.

