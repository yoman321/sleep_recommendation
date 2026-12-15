# Plan: no ids in error logs; Postgres on localhost; auth rule text

_Status: **frozen** 2026-12-15, after its findings were decided (see `## Decisions`). Three small fixes from `BACKLOG.md`, "Found while working", and from the api-auth build review. User asked for them on 2026-12-15 ("run the small fixes first"), after being told they touch security and change one invariant's text._

## Goal

1. **Error logs hold user ids.** `internalError` (`gateway/internal/api/respond.go`) and the panic branch of `withMiddleware` (`gateway/internal/api/middleware.go`) log `"path", r.URL.Path`. Paths look like `/v1/users/<uuid>/...`, so a 500 or a panic writes a user id to the log. The invariant in `docs/project.md` says request logs hold the route pattern, never ids. The normal request line already logs `r.Pattern`.
2. **Postgres is open to the network.** `deploy/compose.yaml` publishes Postgres as `"55432:5432"`, on every interface, with the dev password `sleep-dev-only`. Another device on the same Wi-Fi can log in. The gateway port already binds `127.0.0.1`.
3. **One invariant is out of date.** `docs/project.md` says "The API has no auth. It must stay on localhost until auth exists." Token auth exists now (`plans/api-auth.md`). The gateway stays on `127.0.0.1` until TLS. Its Commands block also lacks `make admin` and says the gateway runs on `:8080`.

**Done when** the gates below pass, and `make test-full`, `make vet`, `make lint`, `make build` pass.

## Design

### 1. Logs

- `internalError`: replace `"path", r.URL.Path` with `"pattern", r.Pattern`. Same key as the request line.
- `withMiddleware` panic branch: same change.
- `r.Pattern` is filled by `ServeMux.ServeHTTP` on the same `*http.Request` before the handler runs (`net/http/server.go`, Go 1.27: `h, r.Pattern, r.pat, r.matches = mux.findHandler(r)`). So the middleware's deferred recover sees it after a handler panics. No other code changes.
- Nothing else in `gateway/` logs `r.URL` (checked: `grep -rn "r.URL" gateway --include=*.go`, outside tests). The build step checks again.

### 2. Compose

- `deploy/compose.yaml`: `"55432:5432"` → `"127.0.0.1:55432:5432"`, with a short comment like the gateway's. `make db-up` and `.env.example` use `localhost:55432`. `localhost` may resolve to `::1` first; the client then tries `127.0.0.1`. Build check: run `make db-up`, connect with `psql` through the `.env.example` URL, record the result in `handoff.md`.

### 3. Docs

- `docs/project.md` Invariants: replace the line with: "Every API route but `GET /healthz` and the Oura callback needs a Bearer token (`plans/api-auth.md`), but there is no TLS. The gateway listens on `127.0.0.1` only, and compose publishes every port on `127.0.0.1` only, until TLS exists." This is an invariant change. The user approved the change on 2026-12-15; the PR body shows this exact text for them to confirm.
- `docs/project.md` Commands: `make run` comment → `gateway on 127.0.0.1:8080`; add a line `make admin ARGS='user create|list', 'token create|list|revoke'`, with a short comment. Checked: the `admin` target is in the Makefile; the subcommands are the `case` lines in `gateway/internal/cli/cli.go` (`user create`, `user list`, `token create`, `token list`, `token revoke`).
- `BACKLOG.md`: delete the two "Found while working" entries this fixes (compose Postgres; `internalError` path). Add one: the panic value (`middleware.go`) and `err` (`internalError`) are still logged and can quote an id or a value (see A1, A2).

## Invariants this keeps

- Request logs hold method, route pattern, status and duration. Never bodies, ids, query strings or health values. (This plan makes the error and panic lines obey it.)
- The API stays on localhost until TLS exists (new wording above).

## Gates (for "Write the gates")

Both Go gates are unit tests in `package api`, no database, so `make test-unit` runs them. Each one saves `slog.Default()`, points it at a buffer with a JSON handler, and restores it in `t.Cleanup` (the idiom of `captureLogs`, `gateway/internal/api/oura_helpers_test.go:345`; that helper is in `package api_test`, so it is copied, not shared). Neither calls `t.Parallel`.

- **G1** `internalError` logs no id. Point `slog.Default` at a buffer (JSON handler). Make a request to `/v1/users/<fixed uuid>/sleep?x=<uuid2>` with `Pattern` set to `GET /v1/users/{userID}/sleep`. Call `internalError`. Assert: the response is 500; the buffer holds exactly 1 line; that line does not contain either uuid; its `pattern` field equals `GET /v1/users/{userID}/sleep`. Fails today: the line holds `path=/v1/users/<uuid>/sleep`.
- **G2** a panic logs no id. A `ServeMux` with `GET /v1/users/{userID}/boom` whose handler panics with a fixed string (no id), wrapped in `withMiddleware`. Request `/v1/users/<uuid>/boom` through `httptest.NewRecorder`. Assert: status 500; the buffer holds 2 lines (panic, request); no line contains the uuid; the panic line's `pattern` field equals `GET /v1/users/{userID}/boom`. Fails today: the panic line holds the path.
- **G3** compose binds every published port to 127.0.0.1. A test in `cmd/gateway` reads `../../../deploy/compose.yaml` (the test's cwd is `gateway/cmd/gateway`) and fails at once on a read error. It takes the list items under each `ports:` key: the lines right after it that start with `- ` (after spaces), stopping at the first line that does not. It asserts: at least 1 port was found, and each one (quotes stripped) starts with `127.0.0.1:`. No YAML library (none is a dependency; a line scan is ~20 lines). Fails today on `"55432:5432"`.

Docs have no gate.

## Assumptions

- A1. The panic value and stack are still logged. A panic value made from an id would still leak; no handler panics on purpose today. Out of scope.
- A2. `err` in `internalError` is still logged. Database errors can quote a value. Out of scope; goes to `BACKLOG.md` (Design 3).
- A3. The plan is written by the main session, not the `planner` agent: `AGENTS.md` puts "Plan" with the main agent, and this is three line-sized fixes.

## Review

1. **High** — Gates, G3. The test lives in `gateway/cmd/gateway`, and `go test` runs it with that directory as cwd. `../../deploy/compose.yaml` resolves to `gateway/deploy/compose.yaml`, which does not exist. The compose file is at the repo root. Why it breaks: the gate fails for a missing file, not for the missing `127.0.0.1:` bind. That is a failure for the wrong reason, and after the fix it would still fail. Fix: say `../../../deploy/compose.yaml`, and have the gate fail on a read error.

2. **Medium** — Gates, G3. "There are 2 of them" fixes the count of published ports. Why it breaks: the backlog already plans the worker in compose, and any new service or port then fails a gate that is about binds. The line scan also has no stated end for the `ports:` list, so a later `- "..."` item (a `command:` or `volumes:` entry) can be counted. Fix: drop the count of 2. Assert only that at least 1 port was found and that every one starts with `127.0.0.1:`. Say that the scan stops at the first line that is not a `- ` item.

3. **Medium** — Gates, G1 and G2. Both swap `slog.Default` and count lines in a buffer. Why it breaks: the plan does not say to restore the old logger or to avoid `t.Parallel`. A leaked default logger or a stray log line from another test makes "exactly 1 line" and "2 lines" flaky. Fix: say each gate saves `slog.Default()`, restores it in `t.Cleanup`, and does not call `t.Parallel`. Say to reuse the capture idiom at `gateway/internal/api/oura_helpers_test.go:349`.

4. **Medium** — Design 3, and Invariants this keeps. The new invariant text says "API routes need a Bearer token", but `GET /healthz` and `GET /v1/oauth/oura/callback` do not (`server.go` doc comment). Why it breaks: an invariant that is wrong on its face, and it replaces a rule that needs the user's approval. The approval the plan cites covers a different wording. Fix: write "Every API route but `GET /healthz` and the Oura callback needs a Bearer token". Put the final text to the user, since this is a Stop-and-ask item.

5. **Low** — Assumptions A1 and A2. Both name leaks left in the logs: the panic value and `err` in `internalError`. Neither goes to `BACKLOG.md`. A2 says "if the review agrees". Why it breaks: `AGENTS.md` says out-of-scope findings go to `BACKLOG.md`. As written the plan can drop them, and the invariant "never ids" is then only partly true for these two lines. Fix: add a step to `BACKLOG.md`, under "Found while working", for "panic value and `err` can quote ids".

6. **Low** — Design 2. The bind changes from all interfaces (IPv4 and IPv6) to IPv4 `127.0.0.1` only. `.env.example` and `make db-up` use the host name `localhost`, which can resolve to `::1` first. Why it breaks: "still works" is claimed, not checked. Fix: add a build check. Run `make db-up`, then connect through the `.env.example` URL, and record the result.

7. **Low** — Design 3, Commands. The `make admin` line lists subcommands (`user create|list`, `token create|list|revoke`), but the plan says to check only the Makefile. The Makefile does not list them. They do exist in `gateway/internal/cli/cli.go`. Fix: say the line is checked against `gateway/internal/cli/cli.go`.

## Decisions

1. **Applied.** G3 reads `../../../deploy/compose.yaml` and fails on a read error.
2. **Applied.** G3 asserts at least 1 port and every port on `127.0.0.1:`; the scan of a `ports:` list stops at the first line that is not a `- ` item.
3. **Applied.** G1 and G2 save and restore `slog.Default()` in `t.Cleanup`, copy the `captureLogs` idiom, and do not call `t.Parallel`.
4. **Applied.** The invariant text names the two open routes. The PR body shows the exact text for the user to confirm. The user's approval (2026-12-15, "run the small fixes first") answered a question that named "update the auth invariant"; it is taken as covering this wording, and the PR asks them to check it.
5. **Applied.** A `BACKLOG.md` entry for the panic value and `err`.
6. **Applied.** Build check: `make db-up`, then `psql` through the `.env.example` URL; result in `handoff.md`.
7. **Applied.** The `make admin` line is checked against `gateway/internal/cli/cli.go`.
