# Handoff

_Last updated: 2026-12-18 (worker-scale built, verified, reviewed; pull request open). Older detail: `git show origin/main:handoff.md`._

## Current work: worker-scale (branch `worker-scale`, worktree `.claude/worktrees/worker-scale`, from `origin/main`; plan `plans/worker-scale.md`, frozen)

- Asked by the user, 2026-12-18: cost at ~10k people. They picked: skip people inactive 14 days (no fetch, no night build, no plan; a `last_used_at` on API tokens, approved), at most 2 plans a night re-planned only on busy blocks or last night, and the Batch API for the night's first plan, `PLANNER_BATCH` on by default (asked about Anthropic keeping batch data 29 days: "On by default").
- Plan graded (0 high, 5 medium, 5 low), all decided (`## Decisions` in the plan).
- Gates G1–G11 committed in f0c00f3, seen failing (missing column), then again with only 0010 applied (on numbers). One gate passed early (G9 sync-first: "nothing batched" is trivially true) and was fixed in 2de70a1: an unlocked second person must be batched in the same pass.
- Built: 9e79cbf (migration 0010; `APITokens.Lookup` stamps `last_used_at` at most hourly; `syncPersonSQL` skips inactive people; `TestAPITokenHashOnly` moved to 8 columns) and 0bb22d4 (worker: `ACTIVE_SQL`, wide catch-up in `read_state`, `replan_hash`, `MAX_PLANS = 2`, the batch path: `_submit`, `poll_batches`, `_apply`, `claude_planner.BatchAnswer`, `config.planner_batch`).
- Build review: 3 findings (2 medium, 1 low), all applied (`plans/worker-scale.impl-review.md`): a flaky gate fixed, one bad person no longer stops a batch pass, `_apply` never waits on a busy lock.
- Verified 2026-12-18 after the fixes, on `sleep_planner_test_worker_scale`: `make test-full` exit 0 (Go all ok, worker 237 passed, web 50, 0 skipped); `vet`, `lint`, `build` exit 0.
- Not run: a real paid batch. Gates use a fake batch client.
- **Next:** the user reviews and merges the pull request. After merge: `make migrate` (0010), restart the gateway and the worker. Expect small merge conflicts in docs with `advice-time-fixes`.
- In this worktree the sandbox blocks git writes: commits run outside it (`docs/gotchas.md`).

## Other branches

- `advice-time-fixes` (main folder, not pushed: GitHub was unreachable) and `advice-numbers` are unmerged. They edit `planner.py`, `prompt.py`, `advice.py`; worker-scale does not.
- `prompt-size-test` (local only).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`. A worker pass plans for every user in a database, so a paid test run uses its own scratch database.
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it; Vite needs a restart after edits (`docs/gotchas.md`).

## Needs the user

1. An untracked `.env.swp` sits in the repo root. It may be a vim copy of `.env` with secrets. Agents never add it. Delete it if vim is closed.
2. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password.
3. For email sign-in: the `SMTP_*` settings in `.env`. No real mail has been sent yet.
4. Google Calendar: reconnect about 2026-12-23 (Testing mode ends it every 7 days).
5. On or after 2026-12-22: claim the Max plan's API credits.
6. Old merged branches on GitHub may be deleted.

## Open work

- `BACKLOG.md` "Found while working".
- Phase 4 of `plans/day-plan.md`: the real run against the real calendar.
