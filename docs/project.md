# Project facts

Read fully before writing code, after `AGENTS.md`.

`AGENTS.md` holds the fixed rules: how a session works, when to stop and ask, boundaries. This file holds what changes as the project grows: commands, stack, style, invariants. Keep it current: when your work changes a command, the stack, a style rule or adds a fact, update it in the same pull request.

Changing or removing a rule under "Invariants" is a Stop-and-ask item (`AGENTS.md`). Adding a new invariant is not: state it in the pull request.

## Commands

```bash
make setup                                       # .env from .env.example if missing; go mod download; make worker-setup
make worker-setup                                # worker/.venv from worker/requirements.txt (wheels only)
make test-unit                                   # test-fast: Go and pytest unit tests only, no database
make test-full                                   # Go and pytest, with database tests; fails if TEST_DATABASE_URL is unset
make test-one RUN=TestName PKG=./internal/api    # test-single: one Go test, verbose, no cache
make vet                                         # typecheck: go vet compiles the tests too; byte-compiles the worker
make lint                                        # fails if any Go file is not gofmt-formatted
make build                                       # binary at gateway/bin/gateway
```

One worker test: `cd worker && .venv/bin/python -m pytest -q tests/test_x.py -k name`. Pass `TEST_DATABASE_URL`/`DATABASE_URL` yourself, as `make test-full` does.

Dev server and database (allowed without asking):

```bash
make db-up                                       # Postgres in docker on localhost:55432
LC_ALL=en_US.UTF-8 pg_ctl -D /opt/homebrew/var/postgresql@16 -l /opt/homebrew/var/log/postgresql@16.log start   # or Homebrew Postgres on :5432
make migrate                                     # apply pending migrations
make run                                         # gateway on 127.0.0.1:8080
make admin ARGS='token create --user <id>'       # CLI: user create|list|set-email, token create|list|revoke
make smoke                                       # curl every endpoint (gateway must be running)
make worker-run                                  # worker loop: a pass now, then one a minute; Ctrl-C stops it
make worker-once                                 # one worker pass, then exit
```

`.env` is loaded by the Makefile only. A bare `go test` does not see it, so database tests skip. Run tests through `make`.

## Stack

- Go 1.25+ (`go.mod` says `go 1.25.0`). Module `sleepplanner/gateway`, in `gateway/`. Run Go commands from there, or through `make`.
- Go dependencies: `github.com/jackc/pgx/v5` v5.13.0 (`pgxpool`, `pgx.NamedArgs`) and `github.com/google/uuid` v1.6.0. Nothing else. Lockfile is `gateway/go.sum`; source is under `$(go env GOMODCACHE)`.
- HTTP is the standard library `net/http` ServeMux with method and wildcard patterns (`"GET /v1/users/{userID}"`, `r.PathValue`). No router or framework.
- Logging is `log/slog`, JSON to stdout.
- Postgres 16. Docker compose maps it to host port 55432; Homebrew Postgres uses 5432. `.env.example` points at 55432.
- The pool forces every session to UTC and scans `timestamptz` as UTC (`internal/db/db.go`).
- Migrations are plain SQL in `db/migrations/NNNN_name.up.sql` and `.down.sql`, run by the gateway (`gateway migrate`, `gateway migrate down`). Database tests apply them on start.
- Sign-in mail: `internal/mail`, standard library `net/smtp` with STARTTLS required and the certificate checked (never `smtp.SendMail`: no timeout, and it goes on in clear). Settings `SMTP_HOST`, `SMTP_PORT` (587), `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`, read only by `run()`, never by the CLI. Passwords use standard library `crypto/pbkdf2`.
- `time/tzdata` is embedded in the binary, so zone checks work in a bare container.
- Python worker in `worker/` (package `sleepworker`), Python 3.14. It shares the database and the migrations folder; the gateway runs the migrations, the worker never does. Each pass builds `nights` (`plans/oura-nights.md`), then makes tonight's plan in `recommendations` (`plans/sleep-plan.md`). With `PLANNER=claude`, Claude proposes the plan and up to 3 tips, and code checks them (`plans/llm-planner.md`); otherwise it is a rule plan and no LLM is called.
- Worker dependencies: `psycopg[binary]`, `pandas`, `pytest`, `anthropic` (the Claude SDK, 2.x; approved in `plans/llm-planner.md` L3). Nothing else. Pinned, with what they pull in, in `worker/requirements.txt`; installed in `worker/.venv`, source under `worker/.venv/lib`.
- Worker settings from the environment: `DATABASE_URL`, `PLAN_AT_LOCAL` (HH:MM, each person's own zone), `RESEARCH_DIR` (default `data/research`), `RULES_FILE` (default `worker/rules/rules-1.toml`), `PLANNER` (`none` or `claude`; default `none`), `PLANNER_MODEL` (default `claude-haiku-5-5`; `plans/llm-prompt-3.md` D1).
- Claude credentials are the SDK's own, never a setting of ours: `ANTHROPIC_API_KEY` in `.env`, or a profile from `ant auth login`. The worker never reads, logs or stores a key. Tests never call the network.

## Style

- A new user-owned table is: a migration, a model, an `XInput` with `Normalize()` and `Args()`, a `tableSpec`, a field in `store.Store`, and one `mount(...)` line in `internal/api/server.go`. Never hand-write CRUD handlers or CRUD SQL. Exception: tables that hold secrets (`api_tokens`, `user_logins`, `auth_emails`) are never mounted; their stores are hand-written and no route returns their rows.
- The five sign-in routes register through `s.handleAuth` (`internal/api/email_auth.go`), which refuses any other pattern.
- Routes that need a token register through `s.handle` (path has `/v1/users/{userID}`; the owner is checked). The one token-only route with no id, `GET /v1/me`, uses `s.handleSelf`, which refuses any other pattern.
- All input checks live in `Normalize()`, built from the helpers in `internal/store/validate.go` (`required`, `oneOf`, `validTZ`, `validDay`, `utcRange`, `trimPtr`, `utcPtr`, `jsonObject`, `validEmail`, `validPassword`, `validCode`).
- A bad input returns `*store.ValidationError`. The API turns it into a 400 that names the field.
- Errors go out through `writeError` / `writeStoreError` as `{"error": {"code", "message", "field"}}`. Never `http.Error`.
- Nullable columns are pointer fields (`*int32`, `*string`, `*time.Time`). Dates are `YYYY-MM-DD` strings.
- Enums are `text` with a `CHECK (x IN (...))`, mirrored by `oneOf` in `Normalize()`. No Postgres enum types.
- Every user-owned table has `user_id ... REFERENCES users (id) ON DELETE CASCADE` and an `updated_at` trigger.
- Comments say why, briefly. Every package has a doc comment.
- Tests use the standard `testing` package only. No assertion library.
- Unit tests sit in the package (`package store`). HTTP tests are black-box (`package api_test`) against a real Postgres through `newTestServer`, which skips when `TEST_DATABASE_URL` is unset. Each test makes its own user and deletes it.

```go
func (in *ConnectionInput) Normalize() error {
	if err := oneOf("provider", in.Provider, "oura", "whoop", "gcal", "msgraph"); err != nil {
		return err
	}
	if in.Status == "" {
		in.Status = "pending"
	}
	in.TokenExpiresAt = utcPtr(in.TokenExpiresAt)
```

## Invariants

- Every timestamp is `timestamptz` and UTC: stored, in the database session, and in API output. The person's zone at that moment goes in `tz` (IANA name, or a fixed offset like `-05:00`).
- Core rows are unique on `(user_id, source, source_id)`. Writers upsert on it. Running any fetch twice changes nothing.
- `connections` are unique on `(user_id, provider)`. `nights` are unique on `(user_id, day)`.
- A re-plan inserts a new `recommendations` row. The newest row for a night is the current plan. Plans are never overwritten.
- `raw_payloads` is append-only. No UPDATE, ever. Rows go only when their user is deleted.
- `busy_blocks` hold start, end and `tz` only. No title, attendees, location or description, in any column.
- OAuth tokens are stored only AES-GCM encrypted, in `access_token_enc` / `refresh_token_enc`. The key comes from the environment. Tokens are never returned by the API and never logged. The API exposes only `has_tokens`.
- Request logs hold method, route pattern, status and duration. Never bodies, IDs, query strings or health values.
- Deleting a user deletes every row they own, `raw_payloads` included.
- Unknown JSON fields in a request are rejected with a 400.
- Passwords are stored only as PBKDF2-HMAC-SHA256 (600000 rounds, 16-byte salt), email codes only as salted SHA-256. Neither is returned or logged. Emails are stored lowercase, ASCII, one login per address (`plans/email-auth.md`).
- The `/v1/auth/` routes never tell whether an email has an account: signup and forgot answer the same bytes and send one mail either way, login has one 401 body, every bad code is one 400 body, none answers 409. At most 4 password hashes run at once (429 past that). A password reset revokes every other token of that user.
- A missing value stays null. Never fill it with zero or a guess.
- Every API route but `GET /healthz`, the Oura callback and the five `POST /v1/auth/` routes needs a Bearer token (`plans/api-auth.md`, `plans/email-auth.md` D1), but there is no TLS. The gateway listens on `127.0.0.1` only, and compose publishes every port on `127.0.0.1` only, until TLS exists.

## Models

Which model runs each step of a session (`AGENTS.md` → Sessions). Each agent's model is set in its own file under `.claude/agents/`; change both together.

| Step | Who | Model |
|---|---|---|
| Plan, decide findings | `planner` | opus |
| Grade the plan | `plan-grader` | sonnet |
| Gates, build, fixes, pull request | main session | opus (the user's `~/.claude/settings.json`) |
| Review the build | `build-reviewer` | sonnet |

The worker's planner model is a product setting, not an agent's: `PLANNER_MODEL` (see Stack). A costlier default there is a Stop-and-ask item.

## Skills

Reusable workflows in `.claude/skills/<name>/SKILL.md`. Claude picks one by its `description` line; typing `/<name>` forces it. Each follows `AGENTS.md`, which wins if they disagree.

| Skill | Use for | Changes code |
|---|---|---|
| `triage` | Any request; always when one message asks for several things. Picks a skill per task and decides what runs in parallel. | No |
| `feature` | Build or change behavior, plan to pull request. | Yes |
| `investigate` | "Why does X happen?", a failing test, an error. | No |
| `project-status` | "What is left?", "What blocks the front end?", "What next?" | No |
