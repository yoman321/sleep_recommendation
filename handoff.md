# Handoff

_Last updated: 2026-12-19 (sleep-focus-page PR open; short-night-warning PR #36 merged as e510ce2). Older detail: `git show c82b7c4:handoff.md` (short-night-warning), `git show caf0b85:handoff.md` (test-skill, fix-loadmail-env), `git show f3fe6f1:handoff.md` (one-plan-a-day), `git show 1adfe2b:handoff.md` (worker-scale)._

## Current work: sleep-focus-page (branch `sleep-focus-page`, worktree `.claude/worktrees/sleep-focus-page`, from `origin/main` e510ce2; plan `plans/sleep-focus-page.md`, frozen)

- Asked by the user, 2026-12-19: the page should show only details that can affect sleep, not generic data such as steps.
- Web only. Removed: steps, calories, activity score, the steps chart, the heart-rate chart, `activity.ts`, `kcal`, and the `recharts` package (with `react-is`; removal approved, Q4). "Today, before bed" judges today's workouts (only hard ones past the cutoff warn, Q1) and naps (7 h, F053) against tonight's plan. "How you slept" adds bed and wake vs usual, "Far from your usual" (mirrors `recap.py`, readiness and the rested rating included, Q3), and sleep debt with extra sleep on its own line, never netted (Q2). All logic in `web/src/lib/focus.ts`.
- Graded twice: Review 1 (0 high, 3 medium, 3 low) and Review 2 (0 high, 2 medium, 3 low), all applied (`## Decisions`, `## Decisions 2`).
- Gates G1–G13 committed alone in 2f22650, all 20 gate tests seen failing on a value. Built in a6ad7c4.
- Verified 2026-12-19 on `sleep_planner_test`: `make test-full` (Go all ok, worker 262 passed, web 74 pass, 0 skipped); `vet`, `lint`, `build` exit 0.
- `web/node_modules` in this worktree is now a real install (from the npm cache), not the link to the main folder's. The main folder's `web/node_modules` still has `recharts` until `make web-setup` runs there after the merge.
- Build review: 0 high, 1 medium, 2 low, all fixed on the screen (`plans/sleep-focus-page.impl-review.md`); checks rerun, all exit 0.
- **Next:** the user reviews and merges the PR. After the merge: in the main folder, `make web-setup`, then restart `make web-dev`. No gateway, worker or migration change.
- Proposed separately (a card, not started): fetch today's Oura daily docs. Today's `daily_activity` never arrives the same day (gateway sends `end_date` = today). BACKLOG has it too.
- Parked: `demo-account` (worktree `.claude/worktrees/demo-account`, plan draft 0796802, not graded). The user said they do not need it.

## Done: short-night-warning (PR #36, merged as e510ce2)

- `plan->'late_busy'` and `plan->'early_start'` from `busy_warnings.py`, shown by `warningLines`. Detail: `git show c82b7c4:handoff.md`. After it: restart the worker.

## Done: fix-loadmail-env (PR #34, merged) and test-skill (PR #35, merged as fbf26a3)

- `TestMain` clears `configEnv`; `/test` skill added. Detail: `git show caf0b85:handoff.md`.

## Done: one-plan-a-day (PR #32, merged as f3fe6f1)

- One model answer a night. Detail: `git show f3fe6f1:handoff.md`. After it: restart the worker.

## Done: oura-fewer-calls (PR #33, merged) (branch `oura-fewer-calls`, worktree `.claude/worktrees/oura-fewer-calls`, from `origin/main` 1adfe2b; plan `plans/oura-fewer-calls.md`, frozen)

- Asked by the user, 2026-12-18: "add also this feature to lower the oura api calls", after: one fetch in the morning before the plan, one on page open, no hourly timer.
- Plan graded (1 high, 3 medium, 4 low), all applied (`## Decisions` in the plan). The high one: StrictMode would drop the page's first refresh result; fixed with `oneRefresh`.
- Gates G1–G12 and the replaced hourly gates with compile-only stubs, committed in b68e05c, each seen failing on a number (G5: 460 requests a day, want 23). Built in c7d6c98 (store), 874f30f (oura), 3fb3e00 (route `POST .../connections/oura/refresh`, `main.go` reads `PLAN_AT_LOCAL`), 22dd027 (web), docs in 0d78ba8. Gates and build written by a subagent on the main session's model; checked here (test files unchanged since b68e05c, no stubs left).
- Verified 2026-12-18 on `sleep_planner_test_oura`: `make test-full` (Go all ok, worker 246, web 57 pass); `vet`, `lint`, `build` exit 0.
- `web/node_modules` here is a symlink to the main folder's (not committed). On a brand-new test database the first `make test-full` once failed `TestCLIProcess` ("relation users does not exist"), then passed every run.
- Build review: no findings (`plans/oura-fewer-calls.impl-review.md`).
- Merged as PR #33 (0ac2f47). After it: restart the gateway (it now reads `PLAN_AT_LOCAL`).

## Done: MIT license (PR #31, merged)

- `LICENSE` (MIT) and a README "License" section saying the plans and advice are not medical advice. Detail: `git show 49f37af:handoff.md`.

## Local branches: prompt-test-9, prompt-size-test, prompt-test-8 (not pushed)

- `prompt-test-9` = `advice-time-fixes` (prompt-9) plus `scripts/prompt_size_test.py` with `--effort off,low,medium,high` (`off` = thinking disabled). The user's speed question: a call is ~80 s, ~95% thinking at effort `high`; they want ~10 s. Paid run not done yet: `run --paid --variants A --runs 5 --effort off,low` (see `plans/prompt-size-test.md` on that branch).
- `prompt-test-8` has the real prompt-8 results (LLM plan kept 5/5, advice kept 22 of 24). `prompt-size-test` is the older copy on prompt-7.

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `PLANNER_BATCH` on by default: the night's first plan goes in a batch (stored by ~90 min after `PLAN_AT_LOCAL` at worst).
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`. A paid test run uses its own scratch database (`sleep_planner_try`).
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it; `api.anthropic.com` is blocked and `.env` cannot be read (`docs/gotchas.md`). `git worktree add` and git writes in a worktree run outside the sandbox.

## Needs the user

1. After PR #30, #32 and #33 (merged): `make migrate` (0010) on the real database, restart the gateway and the worker.
2. The paid speed run on `prompt-test-9` (above), to see if thinking off gets near 10 s with good advice.
3. An untracked `.env.swp` sits in the repo root. It may be a vim copy of `.env` with secrets. Agents never add it. Delete it if vim is closed.
4. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password.
5. For email sign-in: the `SMTP_*` settings in `.env`. No real mail has been sent yet.
6. Google Calendar: reconnect about 2026-12-23 (Testing mode ends it every 7 days).
7. On or after 2026-12-22: claim the Max plan's API credits.
8. Old merged branches on GitHub may be deleted.

## Open work

- `BACKLOG.md` "Found while working": wait for last night before the morning plan; AI off after 2 plans; calendar fetch cadence; print the difference from usual in a recap line; a clockless "last coffee" still passes; `warnings_for` compares to the second; store a dropped item's category; cut the research list in the prompt; "Daylight" label on an evening dim-lights item; no retry when the worst line is missed; no code nap item; `PlanSetup.legend` and `load_legend` unused.
- The worker checks once a minute (`TICK_SECONDS = 60`); a direct call takes ~80 s.
- Phase 4 of `plans/day-plan.md`: the real run against the real calendar.
