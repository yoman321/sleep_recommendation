# Plan: API auth

_Status: frozen, 2026-12-15. Findings decided under "Decisions"; the user's answers are U4 to U6._

## Goal

Today anyone who can reach the gateway can read or change any person's data. After this plan, every request names its person with an API token, and a token reaches only that person's data. Tokens expire after 90 days. The gateway listens on `127.0.0.1` by default.

**Done when** every gate below passes, `make smoke` passes against a running gateway using a token from the CLI, and `make test-full`, `vet`, `lint`, `build` pass.

## Settled by the user (2026-12-15)

- **U1.** Per-user API token, sent as `Authorization: Bearer <token>`. Stored only as a hash. No password, no login page. Standard library only.
- **U2.** A CLI on the gateway binary makes users and tokens, run on the server; a new token is printed once. Creating and listing users leave the HTTP API. No admin secret on HTTP.
- **U3.** Default `HTTP_ADDR` becomes `127.0.0.1:8080`. TLS, CORS and a public URL are a later step.
- **U4.** Connecting Oura from a browser: the curl step for now. The authorize route keeps its 302; the person gets the Oura link with curl and their token, then opens it. No token in URLs. A JSON authorize answer is later (`BACKLOG.md`).
- **U5.** A token expires 90 days after it is made. An expired token is treated like a bad token. The person makes a new one with the CLI.
- **U6.** `DELETE /v1/users/{userID}` stays on the API, for the owner's own token.

## Scope

In: everything under "Order of work".

Out: TLS, CORS, a public URL, rate limits on failed tokens (needed once public), a JSON authorize answer (U4), token renewal (a new token is made with the CLI), `last_used_at` (moved to `BACKLOG.md`), cleaning up expired or revoked rows, the `internalError` path-logging item in `BACKLOG.md` (handlers' own 500s and panics still log `r.URL.Path`; the token check never does). Agents do not edit `gateway/Dockerfile`, `deploy/compose.yaml` or `AGENTS.md` (see "Needs the user").

## Design

### Token

- `auth.NewAPIToken() (token string, hash []byte, err error)`: `"slp_"` + base64url, no padding, of 32 bytes from `crypto/rand` (47 chars). `auth.HashAPIToken(token) []byte` = SHA-256 of the whole string (32 bytes).
- Plain SHA-256, not bcrypt: 256 random bits cannot be guessed back from a fast hash; the hash must be stable to look it up by index; bcrypt is not in the standard library.
- Comparison is a hash lookup in SQL (`WHERE token_hash = $1`, unique index). No code compares raw tokens.

### Migration `0006_api_tokens`

```sql
CREATE TABLE api_tokens (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        text        NOT NULL DEFAULT '',          -- a label, e.g. "laptop"
    token_hash  bytea       NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_tokens_user_idx ON api_tokens (user_id);
CREATE TRIGGER api_tokens_updated_at BEFORE UPDATE ON api_tokens FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

Down: `DROP TABLE api_tokens`. A person may hold many tokens (one per device). Revoke sets `revoked_at`. Expiry (U5) is not a column: a token is live while `created_at > now() - interval '90 days'`, judged by the database clock, as `OAuthStates.Take` does. Nothing updates `created_at`. Revoked and expired rows stay until the user is deleted.

### Store

`store.APITokens`, hand-written and **not** mounted, by the precedent of `OAuthStates`: no route may make or read tokens. This is an exception to the Style rule "a `tableSpec` and one `mount(...)` line". The PR body lists it as a Stop-and-ask item for the user, with the `AGENTS.md` text below. Model `APIToken`: `id, user_id, name, created_at, expires_at, revoked_at`; never the hash. `expires_at` is `created_at + interval '90 days'`, computed in SQL. The lifetime is one Go constant, `tokenLife = "90 days"`, spliced into both queries (a constant, never input).

- `APITokenInput{UserID, Name}`, `Normalize()`: `user_id` through `required`, then `optionalUUID` ("must be a UUID"); `name` trimmed, at most 100 characters (runes), may be empty.
- `Create(ctx, in, hash)`: `Normalize()` first. Unknown user → `ErrNotFound`, no row.
- `Lookup(ctx, hash) (userID string, err error)`: live tokens only (not revoked, not expired); else `ErrNotFound`. `userID` is Postgres's text form (lowercase).
- `List(ctx, userID)`: id checked with `optionalUUID` (`*ValidationError`, field `user_id`). Oldest first; revoked and expired included.
- `Revoke(ctx, tokenID)`: id checked the same way (field `id`). Unknown → `ErrNotFound`; already revoked → no change, no error.

### HTTP

- **Default is protected.** Public routes go on the mux directly: `GET /healthz`, `GET /v1/oauth/oura/callback`, the `/` 404 catch-all. Every other route goes through `s.handle(pattern, h)`, which wraps `h` in the token check. `mount` takes `s.handle` instead of the mux; `server.go` keeps one `mount(...)` line per table.
- **Fail closed.** `s.handle` panics at registration if the pattern has no `/v1/users/{userID}`. A protected route with no owner cannot start.
- **Order:** route match → token → owner → handler. So a request with no good token gets 401 before any 400, 404 or 503 (`not_configured`), and before the body is read.
- **401** for: no header, a scheme other than `Bearer` (case-insensitive), not exactly two fields, a token not in the `slp_` + 43 form (no database query then), an unknown, revoked or expired token. One body for all: `{"error":{"code":"unauthorized","message":"send your API token as: Authorization: Bearer <token>"}}`, header `WWW-Authenticate: Bearer`. A token in the query string is never read.
- **Owner.** `{userID}` is parsed with `uuid.Parse`. Not a UUID → 400 `userID must be a UUID` (today's bytes). Else `id.String()` (lowercase) is compared with `Lookup`'s `userID`. So the owner's id in upper case works.
- **Another person's id → 404**, body `{"error":{"code":"not_found","message":"no such record"}}`, the same bytes as an id that does not exist. 404 rather than 403: it does not tell a token holder which ids exist, and the store already answers `not_found` for another person's row.
- **Users routes.** `POST /v1/users` and `GET /v1/users` are removed; they fall to the catch-all 404 `no such route`. `GET`, `PUT`, `DELETE /v1/users/{userID}` stay, owner only (U6). A deleted user's tokens go with it (cascade), so the next call is 401.
- **Oura authorize** (U4) needs the owner's token like any user route and still answers 302 with `Location`. The person gets the link with `curl -s -o /dev/null -w '%{redirect_url}' -H "Authorization: Bearer $TOKEN" ...` and opens it (README).
- **Oura callback** stays public: Oura redirects the browser there, and the single-use 10-minute `state` names the person. It ignores any `Authorization` header.
- **Logs.** Request lines unchanged: `method`, `pattern`, `status`, `duration_ms`. A `Lookup` error answers 500 `{"error":{"code":"internal","message":"internal error"}}` through `writeError`, plus one line `slog.Error("token check failed", "method", r.Method, "pattern", r.Pattern, "err", err)`. It does not call `writeStoreError` or `internalError`, which log `r.URL.Path`.

### CLI

Package `internal/cli`, `Run(ctx, st *store.Store, args []string, stdout, stderr io.Writer) error`, `flag.NewFlagSet` per command. Commands write no log lines.

`main.go`: when `os.Args[1]` is `user` or `token`, `main` takes a CLI path: `loadConfig`, `db.Open`, `cli.Run(..., os.Stdout, os.Stderr)`. Any error on that path (config, database, flags or command) prints one line `gateway: <message>` on stderr, nothing on stdout, never through slog, and exits 1. A `*ValidationError` prints as `gateway: <field>: <message>`. Serve and `migrate` stay as they are.

| Command | stdout |
| --- | --- |
| `user create --name N [--timezone TZ]` | the new id, one line. Checked by `UserInput.Normalize()`. |
| `user list` | one line per user: id, display name, timezone, created_at (UTC), tab-separated, oldest first. At most `store.MaxLimit` (1000); a personal app has a handful. |
| `token create --user ID [--name N]` | the token, one line, nothing else. Checked by `APITokenInput.Normalize()`. Unknown user: error, no row. |
| `token list --user ID` | one line per token: id, name, created_at, expires_at, revoked_at or `-`, tab-separated |
| `token revoke --id TOKEN_ID` | nothing |

`Makefile`: `admin: ## Run a gateway command: make admin ARGS='token create --user <id>'` → `cd gateway && go run ./cmd/gateway $(ARGS)`.

### Listen address, smoke

- `loadConfig` default `HTTP_ADDR` = `127.0.0.1:8080`; `.env.example` the same. The Dockerfile's own `HTTP_ADDR=:8080` stays (inside a container, loopback cannot be reached through the port map).
- `scripts/smoke.sh`: makes its user and token with the CLI (`go run ./cmd/gateway`, the Makefile's `DATABASE_URL`, so the gateway must use the same database), sends the token on every call, and also checks: no token → 401; `GET /v1/users` → 404. Its trap deletes the user with the token.

## Invariants

1. Every route but `GET /healthz`, `GET /v1/oauth/oura/callback` and the 404 catch-all answers 401 without a good token, before any other check, and changes nothing.
2. A token reaches only its own user's `/v1/users/{userID}/...` routes, whatever the case of the id. Another id answers 404 with the bytes of an unknown id, and changes nothing.
3. A token is stored only as its SHA-256 hash. It is shown once, by `token create`, and never returned by the API, listed, or logged. Raw tokens are never compared in code.
4. A revoked token, a token made 90 days ago or more, or one whose user is deleted, answers the same 401. Other tokens of the same user keep working.
5. Request log lines hold exactly `time, level, msg, method, pattern, status, duration_ms`. The token check logs no path, token, hash or user id.
6. No HTTP route creates or lists users, or creates, lists or revokes tokens.
7. Deleting a user deletes their `api_tokens`.
8. `HTTP_ADDR` unset → the gateway listens on `127.0.0.1:8080`.
9. Every existing test passes with the owner's token, with no expected status or body changed, except edits (a) to (f) in phase 3.
10. A protected route without `{userID}` cannot be registered.
11. A failed `user` or `token` command writes 0 bytes to stdout, one `gateway: ` line to stderr, and exits 1.

## Gates

Database gates run through `make test-full`. "48 routes" = `GET/PUT/DELETE /v1/users/{id}` (3) + 8 resources × 5 (40) + Oura authorize and sync (2) + the 3 read routes. Time is moved by setting `created_at` in SQL, the way the Oura gates set `expires_at`. No sleeps, no fake clock.

| # | Gate | Asserts | Inv. |
| --- | --- | --- | --- |
| G1 | Token form (unit) | 1000 `NewAPIToken`: each 47 chars, matches `^slp_[A-Za-z0-9_-]{43}$`; 1000 distinct; hash 32 bytes and equals `HashAPIToken(token)` and `sha256(token)`. | 3 |
| G2 | All routes need a token | On the plain server and the Oura server: the 48 routes, no header, with valid bodies → 48 × 401, code `unauthorized`, `WWW-Authenticate` starts `Bearer`. Also `GET /v1/users/not-a-uuid` and Oura routes with Oura unset → 401. The user's row count in every table is the same after. | 1 |
| G3 | One 401 for every reason | `GET /v1/users/{U}` with: no header; `Basic x`; `Bearer`; `Bearer <token> x`; an unknown `slp_` token; a revoked token; an expired token (`created_at = now() - interval '90 days'`); the token only in `?access_token=`. 8 × 401, 8 byte-identical bodies. | 1, 4 |
| G4 | Other person → 404 | A's token on the 48 routes with B's id (item routes use B's real row ids) → 48 × 404, bytes equal to an unknown id's; B's row counts unchanged in every table. A's token with A's id in upper case on `GET /v1/users/{ID}` and `GET .../workouts` → 2 × 200. | 2 |
| G5 | Public routes (regression guard) | Passes before the work; kept so the change cannot break it. `GET /healthz` no header → 200. Callback with a valid state for B and A's token in the header → 200, the connection is B's, A has 0 connections. | 1 |
| G6 | Authorize | No header → 401, 0 `oauth_states`; A's token, B's id → 404, 0 for B; B's token → 302, 1 state for B. | 1, 2 |
| G7 | Users routes gone | With a good token: `POST /v1/users` (valid body) → 404 `no such route`, `users` count unchanged; `GET /v1/users` → 404. | 6 |
| G8 | Revoke and delete | Tokens T1, T2 for U: both 200. Revoke T1 → T1 401, T2 200; `token list` shows 2 lines, 1 revoked. Delete U with T2 → 204; T2 → 401; `api_tokens` rows for U = 0; another user's token count unchanged. | 4, 7 |
| G9 | Hash only | After `token create`: 1 row with `token_hash = sha256(token)`; 0 rows whose `api_tokens::text` contains the token; the table's columns are exactly the 7 above. | 3 |
| G10 | CLI (in process) | `user create --name g --timezone America/Toronto`: stdout 37 bytes, row has that zone; `--timezone Mars/Base`: error naming `timezone`, stdout 0 bytes, `users` count unchanged. `token create`: stdout one line of 48 bytes. Unknown user, `--user not-a-uuid` (error names `user_id`), `--name` of 101 runes (names `name`): each stdout 0 bytes, 0 new rows. `--name "  laptop "` stores `laptop`. `token list --user x` names `user_id`; `token revoke --id x` names `id`. `token list`: N lines of 5 tab-separated fields for N tokens, `expires_at - created_at` = 2160 h exactly, no token, hex or base64 of its hash. `user list` holds the new id. | 3, 6 |
| G11 | Logs | Capture slog (`captureLogs`) over: a 200 with a token, a 401, an other-person 404, a token check on a server whose pool is closed before the request (good-form token → 500 `internal`), and CLI create, list, revoke. The text holds no token, no hex or base64 of a hash, no user id. The 401 line has status 401 and the route pattern. The lookup-failure error line has exactly `time, level, msg, method, pattern, err`. The CLI writes 0 lines. Regression guard part: a request line has exactly the 7 keys. | 3, 5 |
| G12 | Expiry | Token T for U. `created_at = now() - interval '90 days'` → `GET /v1/users/{U}` 401 (the G3 bytes), `Lookup` `ErrNotFound`. `created_at = now() - interval '90 days' + interval '1 minute'` → 200, `Lookup` returns U. A second token made now → 200 in both states. | 4 |
| G13 | Migration round trip | `migrationsUpTo("0006")`: up, down, up. After down `api_tokens` does not exist. | — |
| G14 | Listen default (unit) | `loadConfig` with `HTTP_ADDR` unset → `127.0.0.1:8080`; set `:9000` → `:9000`. | 8 |
| G15 | Fail closed (unit, `package api`) | `s.handle("GET /v1/things", h)` panics; `s.handle("GET /v1/users/{userID}/things", h)` does not. | 10 |
| G16 | CLI process (`cmd/gateway`) | The test binary runs itself again as the gateway (`TestMain` calls `main()` when `GATEWAY_TEST_MAIN=1`), `DATABASE_URL` = `TEST_DATABASE_URL`. `token create --user <random uuid>` → exit 1, stdout 0 bytes, stderr 1 line starting `gateway: `. Same with `DATABASE_URL=` (stderr names `DATABASE_URL`). `user create --name g16` → exit 0, stdout 37 bytes, stderr 0 bytes; the user is deleted at cleanup. | 11 |

Not a gate: "no raw-token compare" (invariant 3) has no reliable timing test; the build review checks the code for it.

## Order of work

0. **Gates.** All gate files and helpers, plus compile-only stubs (`NewAPIToken`, `HashAPIToken`, `store.APITokens`, `APITokenInput`, `cli.Run`, `s.handle` registering with no check), committed alone. Existing tests untouched. Helpers: `newTokenUser(t, st, in store.UserInput) (id, token)` (store user + token, deleted at cleanup); `client` gets a `token` field sent as Bearer; `rawGetAuth(t, url, token)`; tests without a store get one from `seedStore(t)` once per test. Run all; G1, G9, G13, G14, G15, G16 must fail on behavior now. Gates whose fixtures need `store.APITokens` fail at setup now; that run does not count.
1. **Storage.** First show G1, G9, G13 failing. Build the migration, token functions, `APITokens`. G1, G9, G13 pass. Then run G2 to G4, G6 to G8, G10 to G12 and G16, and record each one failing on behavior (fixtures now work) in `handoff.md`.
2. **CLI.** `internal/cli`, `main.go` CLI path, `make admin`. G10, G16.
3. **HTTP auth.** `s.handle`, the public list, 401/404 rules, removed routes, the lookup-failure line. Same commit, existing tests send the owner's token. The only edits: (a) `TestCRUD` makes its user with `newTokenUser` (`prep_minutes` 45) and checks `default_sleep_need_minutes` 480 and `prep_minutes` 45 on `GET u` instead of the POST body; (b) its `errors` subtest's two `POST /v1/users` 400 cases become `PUT /v1/users/{uid}`, same status; (c) `TestOtherErrorsUnchanged` cases 1 and 2 become `PUT /v1/users/{own id}` with a token, same bytes, and case 3 sends a token; (d) the cascade subtest makes `other` with `newTokenUser`, deletes with its token, checks the workouts count through the store, then expects 401; (e) `nights_read_test.go`: `newReadUser(t, st)` returns the id and a client with that user's token, and each test calls B's routes (seeding, lines 234 and 309) with B's client; (f) request helpers carry the token: `client`, authorize calls through `rawGetAuth`, the Oura env's `newUser` keeps a token per id for `sync` (`oura_sync_helpers_test.go`, `oura_sync_tx_helpers_test.go`) and `followActionURL`. G2 to G8, G11, G12, G15.
4. **Address and docs.** Default address, `.env.example`, `smoke.sh`, README (API table, authorize curl step, curl examples with the header, a "Users and tokens" section with the 90-day life, Privacy), BACKLOG (remove "Auth on the API" and the authorize-without-auth item; add rate limits on 401s, the JSON authorize answer (U4), `last_used_at`), `handoff.md`. G14. Then `make run` and `make smoke`. The PR body lists the Style exception and the `AGENTS.md` text as items for the user.

## Assumptions

- A1. Tokens look like `slp_…` so people and secret scanners can spot them.
- A3. `user create` does not also make a token; run `token create` next.
- A5. `make smoke` and the CLI use the same `DATABASE_URL` as the running gateway.
- A6. `localhost` in `OURA_REDIRECT_URL` still reaches a gateway on `127.0.0.1` (browsers fall back from `::1`).
- A7. The 401 body and the CLI's output format are this plan's choice; no client depends on them yet.
- A8. 90 days is `interval '90 days'` in a UTC session: exactly 2160 hours.
- A9. Token names are at most 100 characters.

(A2 and A4 are gone: A2 became U6; A4 went with `last_used_at`.)

## Open questions

None. Q1 to Q3 became U4 to U6.

## Needs the user (agents may not do these)

- Your `.env` likely has `HTTP_ADDR=:8080` (copied from `.env.example`). Change it to `127.0.0.1:8080`, or the default change has no effect for you.
- `deploy/compose.yaml` publishes `"8080:8080"`, on every network interface. Change it to `"127.0.0.1:8080:8080"`.
- After the merge, make a token for your real user: `make admin ARGS='token create --user <id> --name laptop'`. Make a new one every 90 days.
- Paste into `AGENTS.md`, replacing the invariant "The API has no auth. It must stay on localhost until auth exists.":

```
- Every route except `GET /healthz` and `GET /v1/oauth/oura/callback` needs `Authorization: Bearer <token>`. A token reaches only its own user's `/v1/users/{userID}/...` routes; another user's id answers 404.
- API tokens are stored only as SHA-256 hashes in `api_tokens`. A token is shown once, by `gateway token create`, never returned by the API, never logged. It expires 90 days after it is made.
- The gateway listens on `127.0.0.1` by default. It stays on localhost until TLS exists.
```

  Also in `AGENTS.md`: the `make run` comment becomes `# gateway on 127.0.0.1:8080`; add `make admin ARGS='token create --user <id>'   # user and token commands`; in Style, after the "new user-owned table" rule, add "Exception: `api_tokens`, like `oauth_states`, has no routes; only the CLI writes it."; in Invariants, "Request logs hold ... Never bodies, IDs, query strings, tokens or health values."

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

## Decisions

1. **Applied (user).** The user answered Q1 to Q3 on 2026-12-15: U4 (curl step, keep the 302, no token in URLs), U5 (90-day expiry, expired = bad token, new one from the CLI; gated by G3 and G12, time moved by setting `created_at` in SQL), U6 (owner self-delete stays). "Open questions" is now empty. 404 over 403 and the `slp_` shape stay as logged choices (Design, A1): neither widens access, and the PR lists them.
2. **Applied, changed.** `AGENTS.md` wants all gates written and committed first, so the gates stay in one commit (step 0). Proof of failure moves per phase: after storage lands (step 1), the HTTP, CLI and expiry gates run with working fixtures and must fail on behavior, recorded in `handoff.md`. G5 is marked a regression guard; G11's 7-key part is marked a regression guard, and its failing part is the 401 line, the lookup failure and the CLI.
3. **Applied.** `main` gets a CLI path for `user` and `token`: errors print `gateway: <message>` on stderr, never through slog, exit 1. New invariant 11 and gate G16 run the real `main` in a child process and check exit code, stdout bytes and stderr prefix.
4. **Applied.** Invariant 9 now names edits (a) to (f). Added (e) for `nights_read_test.go` (one client per user, since a token reaches one user) and (f) for the request helpers. (a) checks `default_sleep_need_minutes` and `prep_minutes` on `GET u` instead of the POST body.
5. **Applied (a), (b); (c) moot.** (a) The owner check compares `uuid.Parse(...).String()` with `Lookup`'s lowercase id; G4 adds an upper-case owner id → 200. (b) `s.handle` panics at registration on a pattern without `/v1/users/{userID}`; invariant 10, gate G15. (c) `Touch` is cut by decision 7, so there is no touch failure.
6. **Applied.** `APITokenInput.Normalize()` checks `user_id` as a UUID and trims and caps `name` at 100; `List` and `Revoke` check their ids. G10 covers each. `user list` caps at `store.MaxLimit` (1000), stated.
7. **Applied.** `last_used_at`, `Touch`, old G12 and A4 are cut and go to `BACKLOG.md`. G12 is now the expiry gate. The table has 7 columns.
8. **Applied.** The Store section says `api_tokens` follows `OAuthStates` by precedent. The PR body lists the Style exception and the `AGENTS.md` paste as items for the user. The proposed Style text names `oauth_states` too.
9. **Applied.** A lookup failure writes its 500 with `writeError` and logs only method, pattern and err; it never calls `internalError`. G11 adds a lookup failure on a closed pool. Handler 500s and panics still log the path; that stays the existing `BACKLOG.md` item (Scope, Out).
