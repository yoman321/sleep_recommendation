# Handoff

_Last updated: 2026-12-15 (agent-skills). The full old file is `git show 889565f:handoff.md`: every build decision, gate API, real-call log and verification up to then._

## Current work: no ids in error logs, Postgres on 127.0.0.1 (`plans/log-ids-localhost.md`, branch `log-ids-localhost`)

- **Built.** `internalError` and the panic line in `withMiddleware` log `pattern` (`r.Pattern`), not `path`, so no user id reaches the logs. `deploy/compose.yaml` publishes Postgres on `127.0.0.1:55432` only. `docs/project.md`: the auth invariant now says every route but `/healthz` and the Oura callback needs a token, and the gateway and compose ports stay on `127.0.0.1` until TLS (user approved the change and confirmed the exact text, 2026-12-15: "Wording is OK"). Commands list `make admin`.
- Gates G1, G2 (`gateway/internal/api/log_ids_test.go`), G3 (`gateway/cmd/gateway/compose_test.go`) seen failing before the code: G1 and G2 `log line holds id 6f1c…` and `pattern = <nil>`; G3 `published port "55432:5432" is not bound to 127.0.0.1`.
- Verified 2026-12-15: `make test-full` (Go all ok; worker 157 passed), `make vet`, `make lint`, `make build` exit 0.
- **Not run:** `make db-up` (Docker Desktop was off). Tested instead: `localhost` falls back from `::1` to `127.0.0.1` in libpq and pgx (`plans/log-ids-localhost.impl-review.md`, decision 1). Run `make db-up` once by hand.
- Build review: 1 medium (applied another way), 1 low (no change). Next: the PR, then the user reviews it. Real database: migration 0006 applied to `sleep_planner` (Homebrew, port 5432) on 2026-12-15, at the user's request; `api_tokens` is empty. The user makes their own token (Needs the user, 2), so it never passes through an agent.

## Where things stand

- On `main` (PRs #10 to #13 merged; #12 is API auth, `plans/api-auth.md`): the Go gateway (schema, CRUD, Oura OAuth and 19-type sync, hourly scheduler, night read routes), research tables in `data/research/`, and the Python worker: `nights`, then one plan per person per evening, by Claude when `PLANNER=claude`, checked by code (`plans/llm-planner.md`, `plans/llm-prompt-3.md`). Both plans are **done** (user, 2026-12-15).
- **Claude plans every evening.** The main checkout's `.env` has `PLANNER=claude`, `PLANNER_MODEL=claude-haiku-5-5`. `make worker-run` runs in a Terminal tab of the Claude app (only while it is open and the Mac awake; not a service). Plans from 15:00 Toronto time. About 1.1 cents per evening. The worker talks to Postgres directly, so API auth does not touch it.
- Also on `main` since this branch started: PR #11, `plans/oura-keep-failed.md` (a sample type with a failed window stays `failed` after a later scope refusal, so the run is undone); PR #13, `plans/reason-text-check.md` (an LLM plan reason whose text has a wrong number is dropped, the plan kept; the prompt is `prompt-4`, so `engine_version` ends `-prompt-4`). Merged into `api-auth` on 2026-12-15.

## How agents work now (user, 2026-12-15)

- `AGENTS.md`: one session goes plan → grade → gates → build → review → pull request. Stop only for its "Stop and ask" list.
- Skills (user, 2026-12-15, branch `agent-skills`): `.claude/skills/` holds `triage`, `feature`, `investigate`, `status` (listed in `docs/project.md`, Skills). The user will lean mainly on `triage` and `feature`. `triage` starts each request and splits several tasks: different files → parallel sessions, each in its own worktree with its own plan and PR; same files → one after another; read-only → subagents. `feature` runs the session above, with the `planner` agent writing the plan and deciding findings, and stops before building if its plan touches another running task's files.
- `AGENTS.md` for the skills (written by the user, 2026-12-15, commit `bf21bbc`): start with `triage`, build with `feature`; `planner` plans and decides findings, the main agent checks; the parallel-task and overlap rules. "Sessions" is short now: the step details (commit each step, plan wrong mid-build, 3 failures → draft PR, how graders write) live in `.claude/skills/feature/SKILL.md` and `.claude/agents/`. Keep each rule in one place.
- Split (user, 2026-12-15): `AGENTS.md` holds only fixed rules; agents never change it. `docs/project.md` holds what changes (commands, stack, style, invariants, models); agents keep it current. Changing or removing an invariant there is still Stop-and-ask. `CLAUDE.md` loads both.
- `.claude/agents/`: `planner` (opus) writes plans and decides findings. `plan-grader` and `build-reviewer` (sonnet) grade with fresh eyes. The main session runs on Opus (set by `"model": "opus"` in the user's own `~/.claude/settings.json`).
- `.claude/settings.json` denies: push to `main`, force-push, any command with `PLANNER=claude`, reading or editing `.env`, editing `AGENTS.md`. The Bash sandbox writes only in the repo and the Go caches; `api.anthropic.com` is blocked for agent commands.
- In the sandbox, `make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"` works (a make variable beats the hidden `.env`). Other limits: `docs/gotchas.md`.

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md` D1 to D4).
- `PLANNER` unset or `none` → rule plans only, no LLM call.
- `sleep_planner` holds the user's real Oura data. Tests and smoke runs use `sleep_planner_test` and never touch it.
- API auth: 404 (not 403) for another user's id; tokens look like `slp_…` (`plans/api-auth.md`). User, 2026-12-15, left both to the agent: kept as built.

## Needs the user

1. ~~Move in the new `AGENTS.md`~~: done by the user, 2026-12-15 (`AGENTS.md` keeps only fixed rules; the rest is in `docs/project.md`).
2. After the auth PR: (`.env` done by the user, 2026-12-15) (`deploy/compose.yaml` now publishes `127.0.0.1:8080:8080`; user lifted the deploy-file locks, 2026-12-15) make a token for your real user (`make admin ARGS='token create --user <id> --name laptop'`), and a new one every 90 days.
3. On or after 2026-12-22: claim the Max plan's $100/month API credits on claude.ai (Settings → Billing → API credits), linked to the Console organization of the `.env` key. Keep auto-reload off, buy no credits, set a $20 monthly spend limit. A one-time app reminder, `claim-max-api-credits`, fires 2026-12-22 09:00.
4. Read the evening plans and say whether times, reasons and tips make sense. Look at `label_runs` and `nights` once the loop has run a while.
5. Not run yet: the first scheduled-sync `daily` run check; `make up` (the Docker image has never run, and the worker is not in it).

## Open work

- `BACKLOG.md`: three follow-ups from `reason-text-check`; the panic value and `err` still in error logs (`plans/log-ids-localhost.md` A1, A2).
