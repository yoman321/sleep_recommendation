# Project facts

Read fully before writing code, after `AGENTS.md`.

`AGENTS.md` holds the fixed rules: how a session works, when to stop and ask, boundaries. This file holds what changes as the project grows: commands, stack, style, invariants. Keep it current: when your work changes a command, the stack, a style rule or adds a fact, update it in the same pull request.

Changing or removing a rule under "Invariants" is a Stop-and-ask item (`AGENTS.md`). Adding a new invariant is not: state it in the pull request.

## Commands

```bash
make setup                                       # .env from .env.example if missing; go mod download; make web-setup; make worker-setup
make web-setup                                   # web/node_modules from web/package-lock.json (npm ci)
make worker-setup                                # worker/.venv from worker/requirements.txt (wheels only)
make test-unit                                   # test-fast: Go, pytest and web unit tests only, no database
make test-full                                   # Go, pytest and web tests, with database tests; fails if TEST_DATABASE_URL is unset
make test-one RUN=TestName PKG=./internal/api    # test-single: one Go test, verbose, no cache
make vet                                         # typecheck: go vet compiles the tests too; byte-compiles the worker; tsc over web/
make lint                                        # fails if any Go file is not gofmt-formatted, or web/ has a banned call or outside URL
make build                                       # binary at gateway/bin/gateway; the web app at web/dist
```

One worker test: `cd worker && .venv/bin/python -m pytest -q tests/test_x.py -k name`. Pass `TEST_DATABASE_URL`/`DATABASE_URL` yourself, as `make test-full` does.

One web test file: `cd web && node --test tests/api.test.ts`. All of them: `cd web && node --test 'tests/*.test.ts'`.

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
make web-dev                                     # the web app on http://localhost:5173; VITE_API_URL picks the gateway
```

`.env` is loaded by the Makefile only. A bare `go test` does not see it, so database tests skip. Run tests through `make`.

The main folder (the first line of `git worktree list`) is the copy that `make run` and `make worker-run` run. A pull request merged on GitHub does not change it: it stays on its old branch until `git switch main && git merge --ff-only origin/main`, and a running gateway or worker keeps the old code until restarted. The `triage` skill does this switch at the start of a session when it is safe (step 0). New branches never need it: they start from `origin/main`.

### Verify

Before a pull request (`feature` skill, step 7). Each must exit 0:

```bash
make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"
```

```bash
for t in vet lint build; do make $t >/dev/null 2>&1; echo "$t: $?"; done
```

Check that the database tests ran, not skipped: from `gateway/`, `go test -count=1 -v ./internal/... -run '<gates>'` with the same `TEST_DATABASE_URL`. `make: stat: .env: Operation not permitted` is the sandbox and is harmless.

### Databases

- `sleep_planner_test`: the test database. Use it freely. One Go test against it: `make test-one RUN=TestName PKG=./internal/api TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"`.
- `sleep_planner_try`: scratch database for a paid test run.
- `sleep_planner`: the user's real Oura data. Ask before reading it.

### Routes

List the API routes: `grep -n 'HandleFunc\|mount(\|s.handle(' gateway/internal/api/*.go`.

## Stack

- Go 1.25+ (`go.mod` says `go 1.25.0`). Module `sleepplanner/gateway`, in `gateway/`. Run Go commands from there, or through `make`.
- Go dependencies: `github.com/jackc/pgx/v5` v5.13.0 (`pgxpool`, `pgx.NamedArgs`) and `github.com/google/uuid` v1.6.0. Nothing else. Lockfile is `gateway/go.sum`; source is under `$(go env GOMODCACHE)`.
- HTTP is the standard library `net/http` ServeMux with method and wildcard patterns (`"GET /v1/users/{userID}"`, `r.PathValue`). No router or framework.
- Logging is `log/slog`, JSON to stdout.
- Postgres 16. Docker compose maps it to host port 55432; Homebrew Postgres uses 5432. `.env.example` points at 55432.
- The pool forces every session to UTC and scans `timestamptz` as UTC (`internal/db/db.go`).
- Migrations are plain SQL in `db/migrations/NNNN_name.up.sql` and `.down.sql`, run by the gateway (`gateway migrate`, `gateway migrate down`). Database tests apply them on start.
- Google Calendar: `internal/providers/gcal`, free/busy only (`POST .../freeBusy`, scope `calendar.freebusy`) into `busy_blocks`; a reply with any key beyond start and end is refused whole (`plans/day-plan.md`). OAuth through `auth.Client` with `ExtraParams` (`access_type=offline`, `prompt=consent`). Settings `GCAL_CLIENT_ID`, `GCAL_CLIENT_SECRET`, `GCAL_REDIRECT_URL`, `GCAL_AUTH_URL`, `GCAL_TOKEN_URL`, `GCAL_API_URL` (full URLs: Google uses three hosts), `GCAL_SCHEDULER`.
- Oura scheduler: `internal/providers/oura/schedule.go`, in the gateway (`plans/oura-fewer-calls.md`, `plans/oura-fetch-times.md`). An import after each connect, then one 14-date run of all 19 types each morning; a failed one tries again 30 min later (10 min for that day's own morning run). From `PLAN_AT_LOCAL` in the person's zone, until an Oura `long_sleep` dated today is stored, a probe (kind `hourly`, 2 dates, `sleep` only) runs at most every 30 min; then the daily runs, or at max(`PLAN_AT_LOCAL`, 12:00) anyway. At 18:00 local, a page run of the last 3 dates unless a run was kept since 18:00; at most 2 tries, none after midnight. Every clock time is wall-clock, built with `time.Date` in the zone. `sleep` asks `end_date` = `to` + 1 day (`DataType.EndNextDay`); a 400 or 422 to that asks once more with `to`. The gateway reads `PLAN_AT_LOCAL` (same rules as the worker; default 05:00) only in `run()`, where the scheduler starts, so the CLI never fails on it; a bad value stops the gateway. Opening the page calls `POST .../connections/oura/refresh`: the last 3 dates of `oura.PageTypes`, at most every 30 min (probes do not count), all or nothing, never waiting on the person's lock; stored as kind `hourly`. Settings `OURA_SCHEDULER` (`off` turns the loop off, not the page run).
- Sign-in mail: `internal/mail`, standard library `net/smtp` with STARTTLS required and the certificate checked (never `smtp.SendMail`: no timeout, and it goes on in clear). Settings `SMTP_HOST`, `SMTP_PORT` (587), `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`, read only by `run()`, never by the CLI. Passwords use standard library `crypto/pbkdf2`.
- `time/tzdata` is embedded in the binary, so zone checks work in a bare container.
- Python worker in `worker/` (package `sleepworker`), Python 3.14. It shares the database and the migrations folder; the gateway runs the migrations, the worker never does. Each pass builds `nights` (`plans/oura-nights.md`; hourly, and 5 min after the last build when a kept Oura run finished after the last ok build), then makes tonight's plan in `recommendations` (`plans/sleep-plan.md`): first at `PLAN_AT_LOCAL`, or, for a person with an active Oura connection, once a kept Oura daily or import started since then today and an ok night build started after it, until 12:30 local at the latest (`runner._morning_ready`, `plans/oura-fetch-times.md`); then a re-plan (a new row) when the busy blocks or last night change, at most 2 plans a night (`plans/worker-scale.md`), but with a model planner a re-plan that would call the model only while no plan of the night came from one (`plans/one-plan-a-day.md`), and from 18:30 local a night a model answered may get its re-plan as a rule plan through `planner.ModelAnswered` (no call, `fallback_reason` `model_answered`), and at most 3 failed runs a night, and code adds the day items (`plan->'day'`; `plans/day-plan.md` phase 2) and the calendar warnings (`plan->'late_busy'`, `plan->'early_start'`; `busy_warnings.py`, `plans/short-night-warning.md`). With `PLANNER=claude`, Claude reads a code-made recap of yesterday and last night (`recap.py`) and proposes the plan and up to 5 advice items for today, and code checks them (`advice.py`; `plans/llm-planner.md`, `plans/recap-advice.md`). The prompt (prompt-9, `plans/advice-fixes.md`, `plans/advice-numbers.md`, `plans/advice-time-fixes.md`) names the recap lines far from usual, worst first (`recap.worst`), and asks one item to answer the worst; the plan stores whether one did (`engine.advice_answered_worst`). A number in an advice item's text is one written in a recap line or a finding's Suggested action (`recommendation`) it cites, never `param_low`/`param_high` or a worked-out one; a caffeine item names its own time only at the caffeine cutoff (`advice_caffeine_time`); an item may sit at the plan's own minute, and a caffeine or exercise item at its own cutoff that names it may sit in a busy time; otherwise, or when the person's `settings.ai_advice` is off, it is a rule plan and no LLM is called.
- Worker dependencies: `psycopg[binary]`, `pandas`, `pytest`, `anthropic` (the Claude SDK, 2.x; approved in `plans/llm-planner.md` L3). Nothing else. Pinned, with what they pull in, in `worker/requirements.txt`; installed in `worker/.venv`, source under `worker/.venv/lib`.
- Worker settings from the environment: `DATABASE_URL`, `PLAN_AT_LOCAL` (HH:MM, each person's own zone; default 05:00; the earliest first plan, and the start of the gateway's Oura morning run), `RESEARCH_DIR` (default `data/research`), `RULES_FILE` (default `worker/rules/rules-2.toml`; a file without the day knobs turns the plan step off), `PLANNER` (`none` or `claude`; default `none`), `PLANNER_MODEL` (default `claude-haiku-5-5`; `plans/llm-prompt-3.md` D1), `PLANNER_BATCH` (`on` or `off`; default `on`: with `PLANNER=claude` the night's first plan, made from `PLAN_AT_LOCAL` until an hour after max(`PLAN_AT_LOCAL`, 12:30), goes in one Message Batch per pass and is read on later passes; `plans/worker-scale.md`).
- Web app in `web/` (`plans/web-app.md`), run by Node 25+ (`.ts` runs as is; tests use `node --test`, no test library). Packages, exact versions in `web/package.json`, locked in `web/package-lock.json`: `react` and `react-dom` 19.3.1, `recharts` 3.11.3 (with its own dependencies and the `react-is` peer), and dev only `vite` 8.4.4, `typescript` 7.0.2, `@types/react` 19.3.4, `@types/react-dom` 19.3.0. Nothing else: no `@vitejs/plugin-react` (Vite 8 builds JSX itself through its `oxc` setting in `web/vite.config.ts`) and no `@types/node` (`web/src/node-shims.d.ts` declares the few Node names the tests and lint use).
- Claude credentials are the SDK's own, never a setting of ours: `ANTHROPIC_API_KEY` in `.env`, or a profile from `ant auth login`. The worker never reads, logs or stores a key. Tests never call the network.
- Paid calls: the worker with `PLANNER=claude` bills `ANTHROPIC_API_KEY`, not the Claude plan (one Messages call or Message Batch request per model plan). A default run (`PLANNER` unset or `none`) and every test reach none. Nothing else costs money.

## Style

- A new user-owned table is: a migration, a model, an `XInput` with `Normalize()` and `Args()`, a `tableSpec`, a field in `store.Store`, and one `mount(...)` line in `internal/api/server.go`. Never hand-write CRUD handlers or CRUD SQL. Exception: tables that hold secrets (`api_tokens`, `user_logins`, `auth_emails`) are never mounted; their stores are hand-written and no route returns their rows. The worker-only tables (`plan_runs`, `plan_batch_requests`) are never mounted either: only the worker writes them.
- The five sign-in routes register through `s.handleAuth` (`internal/api/email_auth.go`), which refuses any other pattern.
- Routes that need a token register through `s.handle` (path has `/v1/users/{userID}`; the owner is checked). The four token-only routes with no id (`GET /v1/me`, `GET /v1/me/login`, `POST /v1/me/logout`, `POST /v1/me/password`) use `s.handleSelf`, which refuses any other pattern.
- All input checks live in `Normalize()`, built from the helpers in `internal/store/validate.go` (`required`, `oneOf`, `validTZ`, `validDay`, `utcRange`, `trimPtr`, `utcPtr`, `jsonObject`, `validEmail`, `validPassword`, `validCode`).
- A bad input returns `*store.ValidationError`. The API turns it into a 400 that names the field.
- Errors go out through `writeError` / `writeStoreError` as `{"error": {"code", "message", "field"}}`. Never `http.Error`.
- Nullable columns are pointer fields (`*int32`, `*string`, `*time.Time`). Dates are `YYYY-MM-DD` strings.
- Enums are `text` with a `CHECK (x IN (...))`, mirrored by `oneOf` in `Normalize()`. No Postgres enum types.
- Every user-owned table has `user_id ... REFERENCES users (id) ON DELETE CASCADE` and an `updated_at` trigger.
- Comments say why, briefly. Every package has a doc comment.
- Tests use the standard `testing` package only. No assertion library.
- Unit tests sit in the package (`package store`). HTTP tests are black-box (`package api_test`) against a real Postgres through `newTestServer`, which skips when `TEST_DATABASE_URL` is unset. Each test makes its own user and deletes it.
- Tests in `gateway/cmd/gateway` start with every gateway setting unset: `TestMain` clears `configEnv`, since `make` exports the person's `.env` (`plans/fix-loadmail-env.md`). A new setting goes in `configEnv`, or `TestConfigEnvCleared` fails.

- Web app: logic lives in `web/src/lib/` as plain functions with no React, tested under `node --test`; screens in `web/src/ui/` stay thin. What to show right now (`plans/day-plan.md` phase 3) is `src/lib/now.ts`: `pickCurrent` (last night's plan until its bedtime, then tonight's), `dayStrip` (the code day items always, plus advice; `joins` puts an advice item on a code row of its topic at the same minute), `nowCard`, `whyLines` (a busy block shows its start and end only). The tonight card's warning list is `warningLines` in `src/lib/plan.ts`: the four "already passed" codes, then the late-busy and early-start lines, in the plan's own zone. Imports name the `.ts`/`.tsx` file. All API calls go through `createApi` in `src/lib/api.ts`. Times show in the person's zone (`src/lib/time.ts`), 24-hour. A missing number shows as `DASH`, never 0. `make lint` refuses `localStorage`, `document.cookie`, `console.`, `dangerouslySetInnerHTML` and any URL off this machine, in comments too.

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
- With a model planner, a night's plans hold at most one model answer: a re-plan calls a model only when no plan of that night came from one (`plan->'engine'->'model_call'` null on all of them; `plans/one-plan-a-day.md`).
- A person whose every API token went unused for 14 days (`api_tokens.last_used_at`, database clock) is inactive: no scheduled fetch, no night build, no plan (`plans/worker-scale.md`). A night is sent in a batch at most once (`plan_batch_requests` unique on `(user_id, night)`), and its `custom_id` is random, never a user id.
- `raw_payloads` is append-only. No UPDATE, ever. Rows go only when their user is deleted.
- `busy_blocks` hold start, end and `tz` only. No title, attendees, location or description, in any column.
- OAuth tokens are stored only AES-GCM encrypted, in `access_token_enc` / `refresh_token_enc`. The key comes from the environment. Tokens are never returned by the API and never logged. The API exposes only `has_tokens`.
- Request logs hold method, route pattern, status and duration. Never bodies, IDs, query strings or health values.
- Deleting a user deletes every row they own, `raw_payloads` included.
- Unknown JSON fields in a request are rejected with a 400.
- Passwords are stored only as PBKDF2-HMAC-SHA256 (600000 rounds, 16-byte salt), email codes only as salted SHA-256. Neither is returned or logged. Emails are stored lowercase, ASCII, one login per address (`plans/email-auth.md`).
- The `/v1/auth/` routes never tell whether an email has an account: signup and forgot answer the same bytes and send one mail either way, login has one 401 body, every bad code is one 400 body, none answers 409. At most 4 password hashes run at once (429 past that). A password reset revokes every other token of that user.
- A missing value stays null. Never fill it with zero or a guess.
- A person whose `settings.ai_advice` is not missing or `true` is never sent to a model. The prompt holds the recap's lines, never a per-night table (`plans/recap-advice.md`).
- `POST /v1/me/logout` revokes exactly the calling token, no other (`plans/web-app.md`).
- The web page keeps its token only in `sessionStorage`: never in a URL, a log, a cookie or `localStorage`. Text from a plan or a model shows only as plain text, never as HTML.
- Every API route but `GET /healthz`, the Oura callback, the Google Calendar callback (`plans/day-plan.md` Q3) and the five `POST /v1/auth/` routes needs a Bearer token (`plans/api-auth.md`, `plans/email-auth.md` D1), but there is no TLS. The gateway listens on `127.0.0.1` only, and compose publishes every port on `127.0.0.1` only, until TLS exists.

## Models

Which model runs each step of a session (`AGENTS.md` → Sessions). The three agents live in the user's agent kit, linked into `~/.claude/agents/`, not in this repo; each one's model is set in its own file there. Change both together.

| Step | Who | Model |
|---|---|---|
| Plan, decide findings | `planner` | opus |
| Grade the plan | `plan-grader` | sonnet |
| Gates, build, fixes, pull request | main session | opus (the user's `~/.claude/settings.json`) |
| Review the build | `build-reviewer` | sonnet |

The worker's planner model is a product setting, not an agent's: `PLANNER_MODEL` (see Stack). A costlier default there is a Stop-and-ask item.

## Skills

The shared workflows (`triage`, `feature`, `investigate`, `project-status`, `research`) live in the user's agent kit, linked into `~/.claude/skills/`; they are not in this repo, and read this project's facts from this file (Commands → Verify, Databases, Routes). A skill for this repo only goes in `.claude/skills/<name>/SKILL.md`, with a name no shared skill uses: a shared skill wins a name clash. Claude picks one by its `description` line; typing `/<name>` forces it. Each follows `AGENTS.md`, which wins if they disagree.

| Skill | Use for | Changes code |
|---|---|---|
| `triage` | Any request; always when one message asks for several things. Picks a skill per task and decides what runs in parallel. First moves the main folder to an up-to-date `main` when safe. | No |
| `feature` | Build or change behavior, plan to pull request. | Yes |
| `investigate` | "Why does X happen?", a failing test, an error. | No |
| `project-status` | "What is left?", "What blocks the front end?", "What next?" | No |
| `research` | "Find ideas for X": searches the web and connected tools, answers with sources. | No |
| `test` (this repo only) | "Run the tests", a full regression. Brings worker and web packages up to date (`make worker-setup`; `make web-setup` only when the lock file changed), then `make build`, `vet`, `lint`, `test-full`, and reports each. | No |
