# AGENTS.md

Read fully before writing code.

## Files

- `AGENTS.md` — these rules.
- `plans/<feature>.md` — spec for the current work. Plan findings go in the same file, under `## Review`. What was done with each finding goes under `## Decisions`, after it.
- `handoff.md` — where the work stands, next step. Overwritten each session.
- `BACKLOG.md` — work not yet started.
- `README.md` — human setup.
- `docs/gotchas.md` — known issues, symptom → fix. Read it if it exists. Delete entries whose cause is fixed.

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
make run                                         # gateway on :8080
make smoke                                       # curl every endpoint (gateway must be running)
make worker-run                                  # worker loop: a pass now, then one a minute; Ctrl-C stops it
make worker-once                                 # one worker pass, then exit
```

`.env` is loaded by the Makefile only. A bare `go test` does not see it, so database tests skip. Run tests through `make`.

## Sessions

One session takes a feature from plan to pull request. Do not stop between steps. Stop only for "Stop and ask" below.

| Step | Who | Reads | Writes |
|---|---|---|---|
| Plan | main agent | `AGENTS.md`, `handoff.md`, code | `plans/<feature>.md` |
| Grade the plan | fresh subagent | plan, code | `plans/<feature>.md` — `## Review` section only |
| Decide findings | main agent | plan, `## Review` | `plans/<feature>.md`, then it is frozen |
| Write the gates | main agent | frozen plan | failing tests only |
| Build | main agent | frozen plan, failing tests | code, `handoff.md` |
| Review the build | fresh subagent | plan, diff | `plans/<feature>.impl-review.md` |
| Fix and ship | main agent | build review | code, `handoff.md`, the pull request |

- Read `handoff.md` first. Rewrite it whole before ending. Never append to it.
- Write all output to disk as you go. A session can stop at a usage limit. `handoff.md` must let the next session pick up from there.
- Grading is done by a fresh subagent (the Agent tool). Give it the file paths to read, not your reasoning. Never grade in the context that wrote the artifact.
- Grading output: severity, location, why it breaks, smallest fix. No praise, no summary of the artifact.
- A grader never edits the body of what it grades. Grading the plan writes back to the plan file, but only by replacing its `## Review` section — append that section if absent, overwrite it whole if present, leave every other line untouched.
- The main agent decides every finding: apply it, or reject it with a reason. Log each one under `## Decisions` in the plan. A finding that hits "Stop and ask" goes to the user.
- The plan freezes once its findings are decided. Never edit the plan while building against it.
- Plan is wrong mid-build → stop building. Fix the plan, have a fresh subagent grade the change, log it under `## Decisions`, then go on. Do not work around it in code.
- Commit after each step: plan, review, gates, each build chunk, fixes. A bad step must be easy to undo.
- Same failure after 3 fix attempts → stop. Open a draft pull request that names the failure, pastes the output and says what was tried.

## Stop and ask

Stop and ask the user before any of these. Say what you need and why, in one message. Everything else: decide, log it, go on.

- Security: login, auth, sessions, permissions, OAuth tokens, keys, encryption, CORS, anything that could leak user data, anything that makes the API reachable beyond localhost.
- Money: anything that can charge. A paid API call (the worker with `PLANNER=claude` bills `ANTHROPIC_API_KEY`, not the Claude plan). A costlier model or a higher token limit as a default. A new paid service.
- Dependencies: add, upgrade or remove one.
- Data loss: a migration that drops or rewrites columns or rows, or deleting data.
- Invariants: changing any rule under "Invariants" below.
- Product direction: a choice the plan does not settle and a user would notice. A small assumption is not one: state it, log it, go on.
- Anything "Boundaries" says never to do.

## Tests first

- After the plan freezes, the first code written is its gates. Commit them alone, before any implementation.
- Derive gates from the plan's invariants, not from an implementation.
- Run each gate. Show it failing. Confirm it fails for missing behavior — not a typo, missing import, or unbuilt fixture.
- A gate that passes before the work exists is not a gate. Treat it as a plan defect: fix the plan, re-grade, log it.
- Never relax, skip, or delete a gate to reach green.
- Assert the invariant, not the shape.

## Verification

Done requires all of: gates observed failing before the change, then `make test-full`, `make vet`, `make lint`, `make build` pass.

A clean review is not verification.

Handing off with a failure: name it, paste the output.

When all of that passes: push the feature branch and open a pull request. Its body lists what changed, every finding with its decision, every assumption made, and what is still open. The pull request is where the user checks the work.

**Without asking:** read files, read-only diagnostics, any command above, start or restart the dev server.

**Ask first:** writes outside the repo, spending money, publishing (except pushing a feature branch and opening a pull request), deploying, production data.

## Scope

- No product-direction change without a user decision. Need an assumption → state it, continue.
- Smallest change that fully satisfies the task.
- No drive-by renames, unrelated refactors, or reformatting.
- Match surrounding idiom, naming, and comment density.
- No new dependency where ~20 lines of local code would do.
- Secrets stay server-side. Never in client code, bundles, or logs.
- Out-of-scope findings → `BACKLOG.md`, under "Found while working".

## Libraries

Check the lockfile and read the installed source, vendored docs, or `--help` before calling any library API. Never write a call from memory.

## Assertions

Assert on numbers: widths, counts, timings, actual output. Never on whether something looks right or resembles an expected shape.

## Before ending a session

Update what your work invalidated:

- decision made, or plan deviated from → `handoff.md`
- direction, scope or rules changed → `handoff.md`
- setup, commands, routes or env vars changed → `README.md`
- something cost over ten minutes and the cause was non-obvious → `docs/gotchas.md`, one line, symptom → fix. Create the file if it doesn't exist.

## Replies

Talk to me like I am five years old. Small words. Short sentences.

- Lead with the answer. No preamble, no restating the question.
- One idea per sentence. Most sentences under fifteen words.
- Use the plainest word that is still correct. "Use" not "utilize". "Fix" not "remediate". "Slow" not "suboptimal performance".
- A name from the code (a file, a function, a flag, an error) stays exactly as it is. Never simplify a real name. Say what it means right after, in plain words.
- A hard idea gets a small everyday picture, one line: "A cache is a box where we keep the answer so we don't have to go get it again."
- Match length to the question. A yes/no gets a yes/no, then the one thing that matters.
- Prose for connected reasoning. Bullets only for parallel items. Tables only for three or more things.
- Cut filler openers, hedges, and any closing paragraph that re-summarizes.
- Say the hard thing plainly: "This won't work. Here is why: X."
- Simple words, not baby talk. No "oopsie", no cheering, no emoji, no talking down. Say the real thing in easy words.
- Never make the answer less true to make it simple. If a thing is truly complicated, say so, then take it one small step at a time.

After a task, tell me three things in plain words:

1. What changed — which files, and what is different now.
2. What was checked — what you ran, and what it said.
3. What is still open — stubs, things skipped, things that do not work yet.

If a test failed, say so and paste what it printed. If you skipped a step, say so. If it works, just say it works.

---

## Stack

- Go 1.25+ (`go.mod` says `go 1.25.0`). Module `sleepplanner/gateway`, in `gateway/`. Run Go commands from there, or through `make`.
- Go dependencies: `github.com/jackc/pgx/v5` v5.13.0 (`pgxpool`, `pgx.NamedArgs`) and `github.com/google/uuid` v1.6.0. Nothing else. Lockfile is `gateway/go.sum`; source is under `$(go env GOMODCACHE)`.
- HTTP is the standard library `net/http` ServeMux with method and wildcard patterns (`"GET /v1/users/{userID}"`, `r.PathValue`). No router or framework.
- Logging is `log/slog`, JSON to stdout.
- Postgres 16. Docker compose maps it to host port 55432; Homebrew Postgres uses 5432. `.env.example` points at 55432.
- The pool forces every session to UTC and scans `timestamptz` as UTC (`internal/db/db.go`).
- Migrations are plain SQL in `db/migrations/NNNN_name.up.sql` and `.down.sql`, run by the gateway (`gateway migrate`, `gateway migrate down`). Database tests apply them on start.
- `time/tzdata` is embedded in the binary, so zone checks work in a bare container.
- Python worker in `worker/` (package `sleepworker`), Python 3.14. It shares the database and the migrations folder; the gateway runs the migrations, the worker never does. Each pass builds `nights` (`plans/oura-nights.md`), then makes tonight's plan in `recommendations` (`plans/sleep-plan.md`). With `PLANNER=claude`, Claude proposes the plan and up to 3 tips, and code checks them (`plans/llm-planner.md`); otherwise it is a rule plan and no LLM is called.
- Worker dependencies: `psycopg[binary]`, `pandas`, `pytest`, `anthropic` (the Claude SDK, 2.x; approved in `plans/llm-planner.md` L3). Nothing else. Pinned, with what they pull in, in `worker/requirements.txt`; installed in `worker/.venv`, source under `worker/.venv/lib`.
- Worker settings from the environment: `DATABASE_URL`, `PLAN_AT_LOCAL` (HH:MM, each person's own zone), `RESEARCH_DIR` (default `data/research`), `RULES_FILE` (default `worker/rules/rules-1.toml`), `PLANNER` (`none` or `claude`; default `none`), `PLANNER_MODEL` (default `claude-haiku-5-5`; `plans/llm-prompt-3.md` D1).
- Claude credentials are the SDK's own, never a setting of ours: `ANTHROPIC_API_KEY` in `.env`, or a profile from `ant auth login`. The worker never reads, logs or stores a key. Tests never call the network.

## Style

- A new user-owned table is: a migration, a model, an `XInput` with `Normalize()` and `Args()`, a `tableSpec`, a field in `store.Store`, and one `mount(...)` line in `internal/api/server.go`. Never hand-write CRUD handlers or CRUD SQL.
- All input checks live in `Normalize()`, built from the helpers in `internal/store/validate.go` (`required`, `oneOf`, `validTZ`, `validDay`, `utcRange`, `trimPtr`, `utcPtr`, `jsonObject`).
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
- A missing value stays null. Never fill it with zero or a guess.
- The API has no auth. It must stay on localhost until auth exists.

## Boundaries

- You may commit, push a feature branch, and open a pull request. Never push to `main`, merge, tag, or force-push.
- Before opening a pull request: `make test-full`, `make vet`, `make lint`, `make build` all pass, and `handoff.md` is current.
- Never modify CI config, deploy manifests, or release tooling. Here that means `deploy/compose.yaml` and `gateway/Dockerfile`.
- Never add, upgrade, or remove a dependency without approval.
- Never rewrite git history.
- Never write to `AGENTS.md`. Ask.
- Never touch production data or non-local environments.
