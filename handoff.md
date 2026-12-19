# Handoff

_Last updated: 2026-12-18 (MIT license added on branch `add-mit-license`; worker-scale merged as PR #30). Older detail: `git show e66a22e:handoff.md` (advice-time-fixes, advice-numbers)._

## Current work: MIT license (branch `add-mit-license`, worktree `.claude/worktrees/add-mit-license`, from `origin/main`)

- Asked by the user, 2026-12-18: the public repo had no license. The goal is visibility (LinkedIn, Instagram), so they picked MIT.
- Added `LICENSE` (MIT, Philip Luo, 2026) and a README "License" section that also says the plans and advice are not medical advice. No code changed.
- Verified on `sleep_planner_test_worker_scale`: `make test-full` exit 0 (Go all ok, worker 246 passed, web 50, 0 skipped); `vet`, `lint`, `build` exit 0.
- **Next:** the user reviews and merges the license PR.
- Separately, branch `one-plan-a-day` (plan `plans/one-plan-a-day.md`) is being built in the main folder, with uncommitted edits to `runner.py` and `plan_schedule.py`.

## Done: worker-scale (branch `worker-scale`, worktree `.claude/worktrees/worker-scale`, from `origin/main`; plan `plans/worker-scale.md`, frozen)

- Asked by the user, 2026-12-18: cost at ~10k people. They picked: skip people inactive 14 days (no fetch, no night build, no plan; a `last_used_at` on API tokens, approved), at most 2 plans a night re-planned only on busy blocks or last night, and the Batch API for the night's first plan, `PLANNER_BATCH` on by default (asked about Anthropic keeping batch data 29 days: "On by default").
- Plan graded (0 high, 5 medium, 5 low), all decided (`## Decisions` in the plan).
- Gates G1–G11 committed in f0c00f3, seen failing (missing column), then again with only 0010 applied (on numbers). One gate passed early (G9 sync-first: "nothing batched" is trivially true) and was fixed in 2de70a1: an unlocked second person must be batched in the same pass.
- Built: 9e79cbf (migration 0010; `APITokens.Lookup` stamps `last_used_at` at most hourly; `syncPersonSQL` skips inactive people; `TestAPITokenHashOnly` moved to 8 columns) and 0bb22d4 (worker: `ACTIVE_SQL`, wide catch-up in `read_state`, `replan_hash`, `MAX_PLANS = 2`, the batch path: `_submit`, `poll_batches`, `_apply`, `claude_planner.BatchAnswer`, `config.planner_batch`).
- Build review: 3 findings (2 medium, 1 low), all applied (`plans/worker-scale.impl-review.md`): a flaky gate fixed, one bad person no longer stops a batch pass, `_apply` never waits on a busy lock.
- Verified 2026-12-18 after the fixes, on `sleep_planner_test_worker_scale`: `make test-full` exit 0 (Go all ok, worker 237 passed, web 50, 0 skipped); `vet`, `lint`, `build` exit 0.
- Not run: a real paid batch. Gates use a fake batch client.
- `origin/main` (PR #28 advice-numbers, PR #29 advice-time-fixes, prompt-9) merged into this branch: only docs clashed (`README.md`, `docs/project.md`, `handoff.md`), kept both sides.
- **Next:** the user reviews and merges PR #30. After merge: `make migrate` (0010), restart the gateway and the worker.
- In this worktree the sandbox blocks git writes: commits run outside it (`docs/gotchas.md`).

## Local branches: prompt-size-test, prompt-test-8 (not pushed)

- `prompt-test-8` = `advice-numbers` plus `scripts/prompt_size_test.py` and `plans/prompt-size-test.md` with the real prompt-8 results (LLM plan kept 5/5, advice kept 22 of 24). `prompt-size-test` is the older copy on prompt-7. Variants C and D still list `param_low`/`param_high` as allowed numbers; fix `compact_block` before running them.

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`. A paid test run uses its own scratch database (`sleep_planner_try`).
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it; `api.anthropic.com` is blocked and `.env` cannot be read (`docs/gotchas.md`). Git writes in a worktree run outside the sandbox.

## Needs the user

1. PR #30 is merged: `make migrate` and restart the gateway and the worker (prompt-9 and worker-scale). A real run shows whether the two prompt-8 time conflicts are gone.
2. Shorter prompt variants (`plans/prompt-size-test.md`), only if wanted: size did not stop Haiku in the prompt-8 run.
3. An untracked `.env.swp` sits in the repo root. It may be a vim copy of `.env` with secrets. Agents never add it. Delete it if vim is closed.
4. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password.
5. For email sign-in: the `SMTP_*` settings in `.env`. No real mail has been sent yet.
6. Google Calendar: reconnect about 2026-12-23 (Testing mode ends it every 7 days).
7. On or after 2026-12-22: claim the Max plan's API credits.
8. Old merged branches on GitHub may be deleted.

## Open work

- `BACKLOG.md` "Found while working": print the difference from usual in a recap line; a clockless "last coffee" still passes; `warnings_for` compares to the second; store a dropped item's category; cut the research list in the prompt; "Daylight" label on an evening dim-lights item; no retry when the worst line is missed; no code nap item; `PlanSetup.legend` and `load_legend` unused.
- Phase 4 of `plans/day-plan.md`: the real run against the real calendar.
