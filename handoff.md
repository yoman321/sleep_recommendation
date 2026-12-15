# Handoff

_Last updated: 2026-12-15. The full old file is `git show 889565f:handoff.md`: every build decision, gate API, real-call log and verification up to then._

## Current work: API auth (`plans/api-auth.md`, branch `api-auth`)

- **Built.** Every route but `GET /healthz` and the Oura callback needs `Authorization: Bearer <token>`. A token reaches only its own user's routes; another user's id answers 404. Tokens are `slp_` + 43 base64url chars, stored only as SHA-256 in `api_tokens` (migration `0006`), and expire 90 days after they are made. `POST /v1/users` and `GET /v1/users` are gone; the CLI makes users and tokens: `make admin ARGS='user create|list'`, `'token create|list|revoke'`. Default `HTTP_ADDR` is `127.0.0.1:8080`.
- User answers U1 to U6 (2026-12-15): Bearer tokens hashed; CLI for users and tokens; localhost default; Oura connect by a curl step; 90-day expiry; the owner may still `DELETE` their own user.
- Commits: plan, review, decisions, gates G1 to G16 (`c53b67c`), phase 1 storage, phase 2 CLI, phase 3 HTTP auth (with the plan's test edits (a) to (f)), phase 4 address and docs.
- Gates seen failing before the code (phase 1 record): G2 `POST .../connections: status 201, want 401`; G3 `no header: status 200, want 401`; G4 `... with A's token: status 200, want 404`; G6 `authorize with no header: status 302, want 401`; G7 `POST /v1/users: status 201, want 404`; G8 `after revoking T1: T1 200, want 401`; G11 `no header: status 200, want 401`; G12 `made 90 days ago: status 200, want 401`; G10 `cli: not built`; G16 `199 bytes on stdout, want 0`; G14 `httpAddr = ":8080"`; G15 no panic; G1, G9, G13 failed on the stubs. G5 passed throughout (regression guard, as planned).
- Verified 2026-12-15: `make test-full` (Go all ok; worker 148 passed), `make vet`, `make lint`, `make build` exit 0. `scripts/smoke.sh` passed against a gateway on `sleep_planner_test` (port 18080); its log held no token and no user id.
- One edit beyond the plan's list (f): `newSchedUser` (`oura_sched_helpers_test.go`) also keeps a token, because `TestOuraSchedulerHandRouteSetsNothing` calls the hand sync route. It is a request helper carrying a token, the kind (f) names.
- Build review done (`plans/api-auth.impl-review.md`: 1 medium, 3 low; 1 and 2 fixed, 3 and 4 are for the user). After the fixes: `make test-full`, `vet`, `lint`, `build` pass again. Next: the PR is open; the user reviews it. The PR body must list, as items for the user: the `AGENTS.md` paste (text in the plan's "Needs the user"), the Style exception (`api_tokens` has no routes, like `oauth_states`), and the choices 404-over-403 and the `slp_` form.

## Where things stand

- On `main` (PRs #10, #11, #13 merged): the Go gateway (schema, CRUD, Oura OAuth and 19-type sync, hourly scheduler, night read routes), research tables in `data/research/`, and the Python worker: `nights`, then one plan per person per evening, by Claude when `PLANNER=claude`, checked by code (`plans/llm-planner.md`, `plans/llm-prompt-3.md`). Both plans are **done** (user, 2026-12-15).
- **Claude plans every evening.** The main checkout's `.env` has `PLANNER=claude`, `PLANNER_MODEL=claude-haiku-5-5`. `make worker-run` runs in a Terminal tab of the Claude app (only while it is open and the Mac awake; not a service). Plans from 15:00 Toronto time. About 1.1 cents per evening. The worker talks to Postgres directly, so API auth does not touch it.
- Also on `main` since this branch started: PR #11, `plans/oura-keep-failed.md` (a sample type with a failed window stays `failed` after a later scope refusal, so the run is undone); PR #13, `plans/reason-text-check.md` (an LLM plan reason whose text has a wrong number is dropped, the plan kept; the prompt is `prompt-4`, so `engine_version` ends `-prompt-4`). Merged into `api-auth` on 2026-12-15.

## How agents work now (user, 2026-12-15)

- `AGENTS.md`: one session goes plan → grade → gates → build → review → pull request. Stop only for its "Stop and ask" list.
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

- `BACKLOG.md`: three follow-ups from `reason-text-check`. Handler 500s and panics still log `r.URL.Path` (holds user ids); the token check never does.
