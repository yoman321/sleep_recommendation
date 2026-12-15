# Handoff

_Last updated: 2026-12-15. The full old file is `git show 889565f:handoff.md`: every build decision, gate API, real-call log and verification up to then._

## Current work: API auth (`plans/api-auth.md`, branch `api-auth`)

- Plan frozen, findings decided (`## Decisions` in the plan). User answers U1 to U6 (2026-12-15): per-user Bearer tokens stored as SHA-256; users and tokens made by a CLI (`gateway user|token ...`); default `HTTP_ADDR` 127.0.0.1:8080; Oura connect by a curl step; tokens expire after 90 days; owner may still `DELETE` their own user.
- Done: plan, review, decisions, gates G1 to G16 (commit `c53b67c`), phase 1 storage (migration `0006_api_tokens`, `auth.NewAPIToken`, `store.APITokens`). G1, G9, G13 pass.
- Phase 1 failure record (gates failing on behavior once fixtures worked): G2 `POST .../connections: status 201, want 401`; G3 `no header: status 200, want 401`; G4 `... with A's token: status 200, want 404`; G6 `authorize with no header: status 302, want 401`; G7 `POST /v1/users: status 201, want 404`; G8 `after revoking T1: T1 200, want 401`; G11 `no header: status 200, want 401`; G12 `made 90 days ago: status 200, want 401`; G10 `cli: not built`; G16 `199 bytes on stdout, want 0`; G14 `httpAddr = ":8080"`; G15 `no panic`. G5 passes (regression guard, as planned).
- Next: phase 2 (CLI: `internal/cli`, `main.go` CLI path, `make admin`; G10, G16), phase 3 (HTTP auth + the six test edits; G2 to G8, G11, G12, G15), phase 4 (address, `.env.example`, `smoke.sh`, README, BACKLOG; G14), then `make test-full TEST_DATABASE_URL=...`, vet, lint, build, `build-reviewer`, PR.
- Tests in the sandbox: `make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"` works (a make variable beats the hidden `.env`).

## Where things stand

- On `main` (PR #8 merged): the Go gateway (schema, CRUD, Oura OAuth and 19-type sync, hourly scheduler, night read routes), research tables in `data/research/`, and the Python worker: `nights`, then one plan per person per evening, by Claude when `PLANNER=claude`, checked by code (`plans/llm-planner.md`, `plans/llm-prompt-3.md`, prompt-3). Both plans are **done** (user, 2026-12-15). No `build-reviewer` pass will be run on them.
- **Claude plans every evening.** The main checkout's `.env` has `PLANNER=claude`, `PLANNER_MODEL=claude-haiku-5-5`. `make worker-run` runs in a Terminal tab of the Claude app (only while it is open and the Mac awake; not a service). Plans from 15:00 Toronto time. About 1.1 cents per evening.
- First real run on `sleep_planner` (2026-12-15): Claude plan stored, 9 of 9 checks, 1 tip kept; 52,642 tokens in, 11,795 out. Migrations `0004`, `0005` applied there.
- Last full check on the PR #8 code: `make test-full` 148 passed, `vet`, `lint`, `build` exit 0.

## How agents work now (user, 2026-12-15)

- `AGENTS.md`: one session goes plan → grade → gates → build → review → pull request. Stop only for its "Stop and ask" list.
- `.claude/agents/`: `planner` (opus) writes plans and decides findings. `plan-grader` and `build-reviewer` (sonnet) grade with fresh eyes. The main session runs on Opus (user, 2026-12-15: "main session to coordinate is fine on opus"; set by `"model": "opus"` in the user's own `~/.claude/settings.json`) and does gates, build, fixes and the PR.
- `.claude/settings.json` denies: push to `main`, force-push, any command with `PLANNER=claude`, reading or editing `.env`, editing `deploy/`, `gateway/Dockerfile`, `AGENTS.md`.
- It turns on the Bash sandbox: writes only in the repo and the Go caches; `api.anthropic.com` blocked for agent commands (the user's own worker tab is not affected). Other sites are not blocked yet (needs `strictAllowlist` in the user's own settings).
- Sandbox limits (`make test-full`, git checkouts that touch `AGENTS.md`, `gh`): see `docs/gotchas.md`. `test-unit`, `vet`, `lint`, `build` pass in it.

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md` D1 to D4).
- The API key goes only in `Authorization: Bearer <key>` (`plans/llm-planner.md` L9).
- `PLANNER` unset or `none` → rule plans only, no LLM call.
- `sleep_planner` holds the user's real Oura data. Tests use `sleep_planner_test` and never touch it.

## Needs the user

1. Paste the "Models" section into `AGENTS.md` (text given in chat, 2026-12-15).
2. On or after 2026-12-22 (7 days after starting Claude Max): claim the Max plan's $100/month API credits on claude.ai (Settings → Billing → API credits), linked to the Console organization of the `.env` key. In the Console keep auto-reload off and buy no credits, so calls stop (rule plans, `model_error`) instead of charging. Set a $20 monthly spend limit (Spending → Spend limits). A one-time app reminder, `claim-max-api-credits`, fires 2026-12-22 09:00.
3. Pick a fix for the `make test-full` sandbox clash (suggested: non-secret values in a second file the Makefile also loads).
4. Read the evening plans and say whether times, reasons and tips make sense. Look at `label_runs` and `nights` once the loop has run a while (the `oura-nights` and `sleep-plan` phase 5 checks).
5. Not run yet: the first scheduled-sync `daily` run check; `make up` (the Docker image has never run, and the worker is not in it).

## Open work

- `BACKLOG.md`: the wind-down reason text says three hours, the rule is 60 minutes; no check catches reason texts.
