# Handoff

_Last updated: 2026-12-15. Cut down from 40 KB to the current state only. The full old file is `git show 889565f:handoff.md`: every build decision, gate API, real-call log and verification up to then._

## Where things stand

- On `main` (PR #8 merged): the Go gateway (schema, CRUD, Oura OAuth and 19-type sync, hourly scheduler, night read routes), research tables in `data/research/`, and the Python worker: `nights`, then one plan per person per evening, by Claude when `PLANNER=claude`, checked by code (`plans/llm-planner.md`, `plans/llm-prompt-3.md`, prompt-3). Both plans are **done** (user, 2026-12-15). No `build-reviewer` pass will be run on them.
- **Claude plans every evening.** The main checkout's `.env` has `PLANNER=claude`, `PLANNER_MODEL=claude-haiku-5-5`. `make worker-run` runs in a Terminal tab of the Claude app (only while it is open and the Mac awake; not a service). Plans from 15:00 Toronto time. About 1.1 cents per evening.
- First real run on `sleep_planner` (2026-12-15): Claude plan stored, 9 of 9 checks, 1 tip kept; 52,642 tokens in, 11,795 out. Migrations `0004`, `0005` applied there.
- Branch `oura-keep-failed` (`plans/oura-keep-failed.md`, frozen): a sample type with a failed window now stays `failed` after a later scope refusal, so the run is undone (D5). Gate `TestOuraSyncKeepsFailedAfterScope`. Full checks pass; PR open.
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

- Branch `reason-text-check` (`plans/reason-text-check.md`, 2026-12-15, user picked "drop" and prompt-4): an LLM plan's `rule` or `your_nights` reason whose text has a wrong number (digits or words) is dropped, the plan kept; `engine.reason_checks`, log `reasons_dropped`. The prompt is now `prompt-4` (shows rule values), so `engine_version` ends `-prompt-4`. Built, all checks pass; PR open, needs the user's review and merge. Three follow-ups in `BACKLOG.md`.
