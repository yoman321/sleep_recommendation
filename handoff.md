# Handoff

_Last updated: 2026-12-15 (feature-branch-from-origin). The full old file is `git show 889565f:handoff.md`: every build decision, gate API, real-call log and verification up to then._

## Current work: `feature` skill branches from `origin/main` (branch `feature-branch-from-origin`)

- Found while building `email-auth` (PR #19): step 1 of `.claude/skills/feature/SKILL.md` said `git checkout -b <feature> main`. Local `main` was 2 commits behind GitHub, so the feature started from old code. In the sandbox, `git checkout -b` without `--no-track` also prints "could not lock config file .git/config".
- Fix: step 1 is now `git fetch origin`, then `git checkout --no-track -b <feature> origin/main`. Step 9's review diff is `git diff origin/main...<feature>`, for the same reason. One gotcha line in `docs/gotchas.md`. Docs only; `triage` had no branch command.
- Next: the user reviews the PR.

## Done: rename the `status` skill to `project-status` (PR #17, merged)

- Claude Code has a built-in `/status`, which wins over a skill of the same name. Rule for new skills: never use a built-in command's name.

## Done: skills and a shorter `AGENTS.md` (PR #16, merged)

- Four skills in `.claude/skills/` (`triage`, `feature`, `investigate`, `project-status`); the user wrote the new `AGENTS.md` (`bf21bbc`). Details under "How agents work now" below. Still to try: `/triage` with two tasks at once in a new chat.

## Done: the API is usable from a browser front end (`plans/fe-ready.md`, PR #15, merged)

- Asked by the user, 2026-12-15: "fix all 3 things stopping the FE from being built, and also the good fix". Their request is the approval for the security items (CORS, a token route, the Oura connect route).
- **Built.** `CORS_ORIGINS` (exact local origins only; a bad one stops the gateway and the CLI) and `withCORS` (`gateway/internal/api/cors.go`). `GET /v1/me` (the token's own user; `handleSelf` takes only that pattern). The Oura authorize route answers 200 `{"authorize_url"}`, not 302. `missing_scopes` is on the public connection. The generic connections route refuses `status: "active"`.
- Gates G1 to G7 and G5b seen failing before the code (commit `107ed03`): e.g. `loadCORSOrigins("*") = [], <nil>; want an error`, `/v1/me ... status 404, want 200`, `authorize: status 302, want 200`, `POST status active: status 201, want 400`.
- Verified 2026-12-15: `make test-full` (Go all ok; worker 157 passed), `make vet`, `make lint`, `make build` exit 0. Sandbox note: `make` prints `stat: .env: Operation not permitted`; harmless (`docs/gotchas.md`).
- Old tests that asserted the 302 or set `active` by hand were moved to the new spec in the gates commit (listed in the plan, Design 2 and 5).
- Build review (`plans/fe-ready.impl-review.md`): 0 high, 0 medium, 3 low. Applied 1 (a Style line in `docs/project.md`), logged 1 (`CORS_ORIGINS` port range, `BACKLOG.md`), no change 1. Merged as PR #15.

## Where things stand

- On `main` (PRs #10 to #15 merged; #15 is `plans/fe-ready.md`; #14 is `plans/log-ids-localhost.md`; #12 is API auth, `plans/api-auth.md`): the Go gateway (schema, CRUD, Oura OAuth and 19-type sync, hourly scheduler, night read routes), research tables in `data/research/`, and the Python worker: `nights`, then one plan per person per evening, by Claude when `PLANNER=claude`, checked by code (`plans/llm-planner.md`, `plans/llm-prompt-3.md`). Both plans are **done** (user, 2026-12-15).
- **Claude plans every evening.** The main checkout's `.env` has `PLANNER=claude`, `PLANNER_MODEL=claude-haiku-5-5`. `make worker-run` runs in a Terminal tab of the Claude app (only while it is open and the Mac awake; not a service). Plans from 15:00 Toronto time. About 1.1 cents per evening. The worker talks to Postgres directly, so API auth does not touch it.
- Also on `main` since this branch started: PR #11, `plans/oura-keep-failed.md` (a sample type with a failed window stays `failed` after a later scope refusal, so the run is undone); PR #13, `plans/reason-text-check.md` (an LLM plan reason whose text has a wrong number is dropped, the plan kept; the prompt is `prompt-4`, so `engine_version` ends `-prompt-4`). Merged into `api-auth` on 2026-12-15.

## How agents work now (user, 2026-12-15)

- `AGENTS.md`: one session goes plan → grade → gates → build → review → pull request. Stop only for its "Stop and ask" list.
- Skills (user, 2026-12-15, PR #16): `.claude/skills/` holds `triage`, `feature`, `investigate`, `project-status` (listed in `docs/project.md`, Skills). The user will lean mainly on `triage` and `feature`. `triage` starts each request and splits several tasks: different files → parallel sessions, each in its own worktree with its own plan and PR; same files → one after another; read-only → subagents. `feature` runs the session above, with the `planner` agent writing the plan and deciding findings, and stops before building if its plan touches another running task's files.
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

6. When the front end's dev server exists: set `CORS_ORIGINS` in `.env` to its origin (e.g. `http://localhost:5173`). Agents cannot edit `.env`.
7. The user asked (2026-12-15) for a rule in `AGENTS.md`: several different tasks in one chat may each get a subagent. Agents may not edit `AGENTS.md`; the proposed text was given in chat for the user to paste.

## Open work

- From `fe-ready`: after the Oura connect the browser ends on the callback's JSON (no way back to the page yet); a generic connection write with no `status` still resets a connected row to `pending` (plan Decision 4). Both in `BACKLOG.md`.
- `BACKLOG.md`: three follow-ups from `reason-text-check`; the panic value and `err` still in error logs (`plans/log-ids-localhost.md` A1, A2).
