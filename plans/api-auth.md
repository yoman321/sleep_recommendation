# Plan: API auth

_Status: draft, 2026-12-15. Written by the planner. Not graded yet._

## Goal

Today anyone who can reach the gateway can read or change any person's data. After this plan, every request names its person with an API token, and a token reaches only that person's data. The gateway listens on `127.0.0.1` by default.

**Done when** every gate below passes, `make smoke` passes against a running gateway using a token from the CLI, and `make test-full`, `vet`, `lint`, `build` pass.

## Settled by the user (2026-12-15)

- **U1.** Per-user API token, sent as `Authorization: Bearer <token>`. Stored only as a hash. No password, no login page. Standard library only.
- **U2.** A CLI on the gateway binary makes users and tokens, run on the server; a new token is printed once. Creating and listing users leave the HTTP API. No admin secret on HTTP.
- **U3.** Default `HTTP_ADDR` becomes `127.0.0.1:8080`. TLS, CORS and a public URL are a later step.

## Scope

In: everything under "Order of work".

Out: TLS, CORS, a public URL, rate limits on failed tokens (needed once public), a JSON authorize answer for a browser (Q1), token expiry (Q2), the `internalError` path-logging item in `BACKLOG.md`. Agents do not edit `gateway/Dockerfile`, `deploy/compose.yaml` or `AGENTS.md` (see "Needs the user").

## Design

### Token

- `auth.NewAPIToken() (token string, hash []byte, err error)`: `"slp_"` + base64url, no padding, of 32 bytes from `crypto/rand` (47 chars). `auth.HashAPIToken(token) []byte` = SHA-256 of the whole string (32 bytes).
- Plain SHA-256, not bcrypt: 256 random bits cannot be guessed back from a fast hash; the hash must be stable to look it up by index; bcrypt is not in the standard library.
- Comparison is a hash lookup in SQL (`WHERE token_hash = $1`, unique index). No code compares raw tokens; timing can leak at most hash bytes, which do not help.

### Migration `0006_api_tokens`

```sql
CREATE TABLE api_tokens (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name          text        NOT NULL DEFAULT '',          -- a label, e.g. "laptop"
    token_hash    bytea       NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    last_used_at  timestamptz,
    revoked_at    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_tokens_user_idx ON api_tokens (user_id);
CREATE TRIGGER api_tokens_updated_at BEFORE UPDATE ON api_tokens FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

Down: `DROP TABLE api_tokens`. A person may hold many tokens (one per device). Revoke sets `revoked_at`; the row stays until the user is deleted. No expiry (Q2).

### Store

`store.APITokens`, hand-written like `OAuthStates`, **not** mounted: tokens must never be made or read over HTTP (a stated exception to the Style rule "one `mount(...)` line"). Model `APIToken` has `id, user_id, name, last_used_at, revoked_at, created_at`; never the hash.

- `Create(ctx, userID, name, hash)`: unknown user → `ErrNotFound`.
- `Lookup(ctx, hash) (tokenID, userID string, lastUsed *time.Time, err)`: not revoked only; else `ErrNotFound`.
- `Touch(ctx, tokenID)`: `SET last_used_at = now()` only if null or older than 1 hour. The check calls it only when `lastUsed` says so, so a busy client writes at most once an hour.
- `List(ctx, userID)`: oldest first, revoked included. `Revoke(ctx, tokenID)`: unknown → `ErrNotFound`; already revoked → no change, no error.

### HTTP

- **Default is protected.** `routes()` registers every route through one wrapper that checks the token; only `GET /healthz` and `GET /v1/oauth/oura/callback` (and the `/` 404 catch-all) are registered as public. `mount` takes that register function instead of the mux; `server.go` keeps one `mount(...)` line per table.
- **Order:** route match → token → `userID` → handler. So a request with no good token gets 401 before any 400, 404 or 503 (`not_configured`), and before the body is read.
- **401** for: no header, a scheme other than `Bearer` (case-insensitive), not exactly two fields, a token not in the `slp_` + 43 form (no database query then), an unknown or revoked token. One body for all: `{"error":{"code":"unauthorized","message":"send your API token as: Authorization: Bearer <token>"}}`, header `WWW-Authenticate: Bearer`. A token in the query string is never read.
- **Another person's id → 404**, body `{"error":{"code":"not_found","message":"no such record"}}`, the same bytes as an id that does not exist. Why 404, not 403: it does not tell a token holder which ids exist, and the store already answers `not_found` for another person's row. A `userID` that is not a UUID stays 400 `userID must be a UUID`.
- **Users routes.** `POST /v1/users` and `GET /v1/users` are removed; they fall to the catch-all 404 `no such route`. `GET`, `PUT`, `DELETE /v1/users/{userID}` stay, owner only. A deleted user's tokens go with it (cascade), so the next call is 401.
- **Oura authorize** (`GET .../connections/oura/authorize`) needs the owner's token like any user route and still answers 302 with `Location`. A browser cannot add the header, so today the person gets the link with `curl -s -o /dev/null -w '%{redirect_url}' -H "Authorization: Bearer $TOKEN" ...` and opens it (README). The `state` it saves is the only link to the person. A browser-frontend form is Q1.
- **Oura callback** stays public: Oura redirects the browser there, and the single-use 10-minute `state` names the person. It ignores any `Authorization` header.
- **Logs** unchanged: one line per request with `method`, `pattern`, `status`, `duration_ms`. No token, hash or user id. A lookup error is a 500 through `writeStoreError`; its message never holds the token.

### CLI

Package `internal/cli`, `Run(ctx, st *store.Store, args []string, stdout, stderr io.Writer) error`, `flag.NewFlagSet` per command. `main.go` sends `user` and `token` to it after `db.Open`; `migrate` stays as is. On error: one line `gateway: <message>` on stderr, nothing on stdout, exit 1. Commands write no log lines, so stdout holds only their output.

| Command | stdout |
| --- | --- |
| `user create --name N [--timezone TZ]` | the new id, one line. Checked by `UserInput.Normalize()`; a bad zone names `timezone`. |
| `user list` | one line per user: id, display name, timezone, created_at (UTC), tab-separated, oldest first |
| `token create --user ID [--name N]` | the token, one line, nothing else. Unknown user: error, no row. |
| `token list --user ID` | one line per token: id, name, created_at, last_used_at or `-`, revoked_at or `-` |
| `token revoke --id TOKEN_ID` | nothing |

`Makefile`: `admin: ## Run a gateway command: make admin ARGS='token create --user <id>'` → `cd gateway && go run ./cmd/gateway $(ARGS)`.

### Listen address, smoke

- `loadConfig` default `HTTP_ADDR` = `127.0.0.1:8080`; `.env.example` the same. The Dockerfile's own `HTTP_ADDR=:8080` stays (inside a container, loopback cannot be reached through the port map).
- `scripts/smoke.sh`: makes its user and token with the CLI (`go run ./cmd/gateway`, the Makefile's `DATABASE_URL`, so the gateway must use the same database), sends the token on every call, and also checks: no token → 401; `GET /v1/users` → 404. Its trap deletes the user with the token.

## Invariants

1. Every route but `GET /healthz`, `GET /v1/oauth/oura/callback` and the 404 catch-all answers 401 without a good token, before any other check, and changes nothing.
2. A token reaches only its own user's `/v1/users/{userID}/...` routes. Another id answers 404 with the bytes of an unknown id, and changes nothing.
3. A token is stored only as its SHA-256 hash. It is shown once, by `token create`, and never returned by the API, listed, or logged. Raw tokens are never compared in code.
4. A revoked token, or one whose user is deleted, answers 401. Other tokens of the same user keep working.
5. Request log lines hold exactly `time, level, msg, method, pattern, status, duration_ms`.
6. No HTTP route creates or lists users, or creates, lists or revokes tokens.
7. Deleting a user deletes their `api_tokens`.
8. `HTTP_ADDR` unset → the gateway listens on `127.0.0.1:8080`.
9. Every existing gate passes with the owner's token, with no expected status or body changed, except the 4 test edits listed in phase 3.

## Gates

Database gates run through `make test-full`. "48 routes" = `GET/PUT/DELETE /v1/users/{id}` (3) + 8 resources × 5 (40) + Oura authorize and sync (2) + the 3 read routes.

| # | Gate | Asserts | Inv. |
| --- | --- | --- | --- |
| G1 | Token form (unit) | 1000 `NewAPIToken`: each 47 chars, matches `^slp_[A-Za-z0-9_-]{43}$`; 1000 distinct; hash 32 bytes and equals `HashAPIToken(token)` and `sha256(token)`. | 3 |
| G2 | All routes need a token | On the plain server and the Oura server: the 48 routes, no header, with valid bodies → 48 × 401, code `unauthorized`, `WWW-Authenticate` starts `Bearer`. Also `GET /v1/users/not-a-uuid` and Oura routes with Oura unset → 401. The user's row count in every table is the same after. | 1 |
| G3 | One 401 for every reason | `GET /v1/users/{U}` with: no header; `Basic x`; `Bearer`; `Bearer <token> x`; an unknown `slp_` token; a revoked token; the token only in `?access_token=`. 7 × 401, 7 byte-identical bodies. | 1, 4 |
| G4 | Other person → 404 | A's token on the 48 routes with B's id (item routes use B's real row ids) → 48 × 404, bytes equal to an unknown id's; B's row counts unchanged in every table. | 2 |
| G5 | Public routes | `GET /healthz` no header → 200. Callback with a valid state for B and A's token in the header → 200, the connection is B's, A has 0 connections. | 1 |
| G6 | Authorize | No header → 401, 0 `oauth_states`; A's token, B's id → 404, 0 for B; B's token → 302, 1 state for B. | 1, 2 |
| G7 | Users routes gone | With a good token: `POST /v1/users` (valid body) → 404 `no such route`, `users` count unchanged; `GET /v1/users` → 404. | 6 |
| G8 | Revoke and delete | Tokens T1, T2 for U: both 200. Revoke T1 → T1 401, T2 200; `token list` shows 2 lines, 1 revoked. Delete U with T2 → 204; T2 → 401; `api_tokens` rows for U = 0; another user's token count unchanged. | 4, 7 |
| G9 | Hash only | After `token create`: 1 row with `token_hash = sha256(token)`; 0 rows whose `api_tokens::text` contains the token; the table's columns are exactly the 8 above. | 3 |
| G10 | CLI | `user create --name g --timezone America/Toronto`: stdout 37 bytes (uuid + newline), row exists with that zone; `--timezone Mars/Base`: error naming `timezone`, stdout 0 bytes, `users` count unchanged. `token create`: stdout one line of 48 bytes. Unknown user: error, stdout 0 bytes, 0 rows. `token list`: N lines for N tokens, without the token, hex or base64 of its hash. `user list` holds the new id. | 3, 6 |
| G11 | Logs | Capture slog over: a 200 with a token, a 401, an other-person 404, and CLI create, list, revoke. The text holds no token, no hex or base64 of a hash, no user id. Each request line has exactly the 7 keys; the 401 line has status 401 and the route pattern. | 3, 5 |
| G12 | Last used | New token: `last_used_at` null. One request: within [before, after]. Again at once: same value. Set to now − 59 min, request: unchanged. Set to now − 61 min, request: ≥ before. | — |
| G13 | Migration round trip | `migrationsUpTo("0006")`: up, down, up. After down `api_tokens` does not exist. | — |
| G14 | Listen default (unit) | `loadConfig` with `HTTP_ADDR` unset → `127.0.0.1:8080`; set `:9000` → `:9000`. | 8 |

Not a gate: "no raw-token compare" (invariant 3) has no reliable timing test; the build review checks the code for it.

## Order of work

0. **Gates.** New gate files and helpers, plus compile-only stubs (`NewAPIToken`, `HashAPIToken`, `store.APITokens`, `cli.Run` return "not built") so gates fail on behavior, not on compile. Existing tests untouched. Helpers: `newTokenUser(t, st, name) (id, token)` (store user + token, deleted at cleanup); `client` gets a `token` field sent as Bearer; `rawGetAuth(t, url, token)`; tests without a store get one from `seedStore(t)` once per test.
1. **Storage.** Migration, token functions, `APITokens`. G1, G9, G13.
2. **CLI.** `internal/cli`, `main.go` dispatch, `make admin`. G10.
3. **HTTP auth.** The wrapper, public list, 401/404 rules, `Touch`, removed routes. Same commit: existing tests send the owner's token (Oura env `newUser` keeps a token per id; `sync`, `followActionURL` and authorize calls send it). The only other edits: (a) `TestCRUD` makes users with `newTokenUser`; (b) its `errors` subtest's two `POST /v1/users` 400 cases become `PUT /v1/users/{uid}`, same status; (c) `TestOtherErrorsUnchanged` cases 1 and 2 become `PUT /v1/users/{own id}` with a token, same bytes, and case 3 sends a token; (d) the cascade subtest checks the count through the store, then expects 401. G2 to G8, G11, G12.
4. **Address and docs.** Default address, `.env.example`, `smoke.sh`, README (API table, authorize text, curl examples with the header, a "Users and tokens" section, Privacy), BACKLOG (remove "Auth on the API" and the authorize-without-auth item; add rate limits on 401s and Q1/Q2 if deferred), `handoff.md`. G14. Then `make run` and `make smoke`.

## Assumptions

- A1. Tokens look like `slp_…` so people and secret scanners can spot them.
- A2. `DELETE /v1/users/{userID}` stays for the owner (U2 moves only create and list). See Q3.
- A3. `user create` does not also make a token; run `token create` next.
- A4. `last_used_at` is to the hour; enough to see which token is stale.
- A5. `make smoke` and the CLI use the same `DATABASE_URL` as the running gateway.
- A6. `localhost` in `OURA_REDIRECT_URL` still reaches a gateway on `127.0.0.1` (browsers fall back from `::1`).
- A7. The 401 body and the CLI's output format are this plan's choice; no client depends on them yet.

## Open questions

- **Q1. Connecting Oura from a browser.** A browser cannot add the header, so a link or button to the authorize route gets 401. The plan's default: keep the 302, and get the Oura link with `curl` (README). Later, for a frontend: the authorize route could answer `200 {"authorize_url": ...}` to a token call. Putting the token in the URL is rejected (it lands in history and Referer). Is the curl step fine for now?
- **Q2. Token expiry.** Default: none; a token lives until revoked or its user is deleted. Or a fixed life (say 90 days)?
- **Q3. Self-delete.** With `DELETE /v1/users/{userID}` on the API, a leaked token can erase all of that person's data. Keep it (default), or move delete to the CLI too?

## Needs the user (agents may not do these)

- Your `.env` likely has `HTTP_ADDR=:8080` (copied from `.env.example`). Change it to `127.0.0.1:8080`, or the default change has no effect for you.
- `deploy/compose.yaml` publishes `"8080:8080"`, on every network interface. Change it to `"127.0.0.1:8080:8080"`.
- After the merge, make a token for your real user: `make admin ARGS='token create --user <id> --name laptop'`.
- Paste into `AGENTS.md`, replacing the invariant "The API has no auth. It must stay on localhost until auth exists.":

```
- Every route except `GET /healthz` and `GET /v1/oauth/oura/callback` needs `Authorization: Bearer <token>`. A token reaches only its own user's `/v1/users/{userID}/...` routes; another user's id answers 404.
- API tokens are stored only as SHA-256 hashes in `api_tokens`. A token is shown once, by `gateway token create`, never returned by the API, never logged.
- The gateway listens on `127.0.0.1` by default. It stays on localhost until TLS exists.
```

  Also in `AGENTS.md`: the `make run` comment becomes `# gateway on 127.0.0.1:8080`; add `make admin ARGS='token create --user <id>'   # user and token commands`; in Style, after the "new user-owned table" rule, add "Exception: `api_tokens` has no routes; only the CLI writes it."; in Invariants, "Request logs hold ... Never bodies, IDs, query strings, tokens or health values."

## Review

1. **High. Q1, Q2, Q3 (lines 142-146).** Auth, tokens and sessions are on the "Stop and ask" list. The plan answers Q2 (no expiry) and Q3 (self-delete stays) with defaults, and builds on them (A2, "No expiry", G8). It also settles 404 over 403 and the token shape. Fix: get the user's answer to Q1 to Q3 before the plan freezes, or mark the defaults "pending user" and keep them out of the gates until answered.

2. **High. Order of work, step 0 (line 126).** The stubs make `store.APITokens` and `cli.Run` return "not built". `newTokenUser` calls them. So G2 to G12 fail at fixture setup, not on missing behavior, which breaks "Tests first". Parts of G5 (healthz 200, callback ignores the header) and G11 (the 200 line) would pass as soon as the fixtures work. Fix: build the migration and `store.APITokens` first as a fixture commit (with G1, G9, G13), so the HTTP and CLI gates fail on behavior. Split G5 and G11 so the parts that already pass are marked as regression guards.

3. **Medium. CLI errors (line 72, G10, `main.go` L103-105 and L123-132).** `run()` errors go out as a JSON `slog.Error` line on stdout. `loadConfig` and `db.Open` failures take the same path. "stderr `gateway: <msg>`, nothing on stdout, exit 1" does not hold unless `main` changes, and G10 calls `cli.Run` in process, so it never tests `main`. Fix: say that `main` sends `user` and `token` errors to stderr and not through slog. Add a gate that runs the real dispatch and checks stdout 0 bytes, the stderr prefix and exit 1.

4. **Medium. Phase 3 edit list (line 129, invariant 9).** `nights_read_test.go:32` makes its user with `POST /v1/users`, which this plan removes. It is not among edits (a) to (d), yet invariant 9 allows only 4. `TestCRUD` also asserts on the created user's body (`default_sleep_need_minutes`, `prep_minutes`), which `newTokenUser` does not return. Fix: add the `nights_read_test.go` edit, or change invariant 9 to say how many edits there are.

5. **Medium. Owner check (lines 62, 64).** Three things are not specified. (a) The path `userID` must be compared in the form `pathUUID` returns (lowercase), or an uppercase UUID gives its owner a 404. (b) A protected route with no `{userID}` should fail closed. (c) A `Touch` failure should not fail the request. Fix: state all three, and add one case each to G2/G4/G12.

6. **Low. CLI input checks (lines 76-79, Style).** `token create --user` takes any string. A non-UUID reaches Postgres and returns a raw `22P02` message. `--name` has no trim or length limit. `user list` stops silently at `MaxLimit`. Style puts input checks in `Normalize()` with the `validate.go` helpers. Fix: add an `APITokenInput.Normalize()` (uuid, trimmed name, max length) and gate it in G10. Say whether `user list` pages or caps.

7. **Low. Scope: `last_used_at`, `Touch`, G12, A4.** Nothing in U1 to U3 asks for it. It adds a write on every read path, a race, and an error path. Fix: cut it and move it to `BACKLOG.md`, or keep it and say who asked.

8. **Low. Style exception (line 52, line 161).** The plan makes an exception to the Style rule "never hand-write CRUD" and relies on a paste into `AGENTS.md` that agents cannot do. The build breaks that rule until the user pastes. Fix: log it as a Stop-and-ask item in the PR body. State that the rule is `OAuthStates`-style by precedent.

9. **Low. G11 and invariant 5 (line 117).** `internalError` (`respond.go:74`) and the panic log (`middleware.go:28`) log `r.URL.Path`, which holds the user id. A failed token lookup is a new route into that path (line 68). G11 covers only 200, 401 and 404. Fix: add a lookup-failure case to G11, or write the exception into invariant 5.
