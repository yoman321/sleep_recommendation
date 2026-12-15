# Plan: no ids in error logs; Postgres on localhost; auth rule text

_Status: draft. Three small fixes from `BACKLOG.md`, "Found while working", and from the api-auth build review. User asked for them on 2026-12-15 ("run the small fixes first"), after being told they touch security and change one invariant's text._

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

- `deploy/compose.yaml`: `"55432:5432"` → `"127.0.0.1:55432:5432"`, with a short comment like the gateway's. `make db-up` and `.env.example` use `localhost:55432`, which still works.

### 3. Docs

- `docs/project.md` Invariants: replace the line with: "API routes need a Bearer token (`plans/api-auth.md`), but there is no TLS. The gateway listens on `127.0.0.1` only, and compose publishes every port on `127.0.0.1` only, until TLS exists." This is an invariant change; the user approved it on 2026-12-15.
- `docs/project.md` Commands: `make run` comment → `gateway on 127.0.0.1:8080`; add a line `make admin ARGS='user create|list', 'token create|list|revoke'`, with a short comment. Check the Makefile for the exact target first.
- `BACKLOG.md`: delete the two "Found while working" entries this fixes (compose Postgres; `internalError` path).

## Invariants this keeps

- Request logs hold method, route pattern, status and duration. Never bodies, ids, query strings or health values. (This plan makes the error and panic lines obey it.)
- The API stays on localhost until TLS exists (new wording above).

## Gates (for "Write the gates")

Both Go gates are unit tests in `package api`, no database, so `make test-unit` runs them.

- **G1** `internalError` logs no id. Point `slog.Default` at a buffer (JSON handler). Make a request to `/v1/users/<fixed uuid>/sleep?x=<uuid2>` with `Pattern` set to `GET /v1/users/{userID}/sleep`. Call `internalError`. Assert: the response is 500; the buffer holds exactly 1 line; that line does not contain either uuid; its `pattern` field equals `GET /v1/users/{userID}/sleep`. Fails today: the line holds `path=/v1/users/<uuid>/sleep`.
- **G2** a panic logs no id. A `ServeMux` with `GET /v1/users/{userID}/boom` whose handler panics with a fixed string (no id), wrapped in `withMiddleware`. Request `/v1/users/<uuid>/boom` through `httptest.NewRecorder`. Assert: status 500; the buffer holds 2 lines (panic, request); no line contains the uuid; the panic line's `pattern` field equals `GET /v1/users/{userID}/boom`. Fails today: the panic line holds the path.
- **G3** compose binds every published port to 127.0.0.1. A test in `cmd/gateway` reads `../../deploy/compose.yaml`, takes every list item under a `ports:` key (lines `- "..."`), and asserts: there are 2 of them, and each starts with `127.0.0.1:`. No YAML library (none is a dependency; a line scan is ~20 lines). Fails today on `"55432:5432"`.

Docs have no gate.

## Assumptions

- A1. The panic value and stack are still logged. A panic value made from an id would still leak; no handler panics on purpose today. Out of scope.
- A2. `err` in `internalError` is still logged. Database errors can quote a value. Out of scope; goes to `BACKLOG.md` if the review agrees it matters.
- A3. The plan is written by the main session, not the `planner` agent: `AGENTS.md` puts "Plan" with the main agent, and this is three line-sized fixes.

## Review

## Decisions
