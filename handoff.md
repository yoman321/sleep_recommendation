# Handoff

_Last updated: 2026-12-20 (oura-fetch-times PR #40 open; sleep-focus-page PR #38 open; trim-rules PR #39 merged as 08d2934, shared-skills PR #37 as 92406c9). Older detail: `git show 08d2934:handoff.md` (trim-rules), `git show 92406c9:handoff.md` (shared-skills), `git show e510ce2:handoff.md` (short-night-warning), `git show caf0b85:handoff.md` (test-skill, fix-loadmail-env), `git show f3fe6f1:handoff.md` (one-plan-a-day), `git show 1adfe2b:handoff.md` (worker-scale)._

## Current work: oura-fetch-times (branch `oura-fetch-times`, worktree `.claude/worktrees/oura-fetch-times`, from `origin/main` 92406c9; plan `plans/oura-fetch-times.md`, frozen)

- Asked by the user, 2026-12-20: "every user should then have a data fetch 2 times a day, once at 6pm to help plan next day, and once at 5 am to plan the current day". Agreed sequence: fix the date bug; fetch and plan after the person wakes (latest 12:00 fetch, 12:30 plan); fetch at 18:00 and rule re-plan from 18:30 only after a change.
- Found first: last night's `sleep` arrived a day late (the gateway sent `end_date` = today). `sleep` now asks one day more, with a fallback to the old date on a 400/422. Other types unchanged (BACKLOG).
- User answers (`## Answers`): fixed times; evening rule re-plan allowed with claude (morning advice leaves the page for the evening, no extra call); batch kept (same cost); about 39 Oura requests a day (was 23) is fine.
- Graded: 0 high, 6 medium, 5 low; all decided (`## Decisions`). No invariant changed.
- Gates and replaced tests in 8fea9b9, each seen failing on its value. Built in af989a1, 70f4370, b6808fa (a replaced test counts first pages, as the file's others do), bb22a1a; docs 02f5849. Gates and build written by a subagent on the main session's model; checked here.
- Verified 2026-12-20 on `sleep_planner_test`: `make test-full` (Go all ok, worker 280 passed, web 60 pass, 0 skipped); `vet`, `lint`, `build` exit 0.
- Build review: 2 low, decided (`plans/oura-fetch-times.impl-review.md`). Merged `origin/main` (trim-rules) in; the scheduler and worker lines moved to `docs/architecture.md`, where main put them. PR #40.
- **Next:** the user reviews and merges PR #40. After merge: restart the gateway and the worker (no migration); check one real morning in `sync_runs` (probes as `hourly`, then a `daily`).

## Open: sleep-focus-page (PR #38)

- The page shows only what can change sleep. Detail: the PR and `plans/sleep-focus-page.md`. After merge: `make web-setup` in the main folder (`recharts` removed), restart `make web-dev`.

## Done: trim-rules (PR #39, merged as 08d2934)

- `AGENTS.md` is the kit's trimmed copy; `docs/project.md` trimmed, part detail in `docs/architecture.md`. Detail: `git show 08d2934:handoff.md`.

## Done: shared-skills (PR #37, merged as 92406c9)

- Asked by the user, 2026-12-19: "move my skills to the .claude directory for skills, and then remove the skills from this repo".
- `triage`, `feature`, `investigate`, `project-status` now come from the user's agent kit (`~/Desktop/agent-kit/.claude/skills/`), linked into `~/.claude/skills/` with `research`. This repo's copies are removed. The repo's project-only fixes to them were first merged back into the kit, made project-neutral (kit commits 974bc60, f7fc87a).
- The kit skills read this repo's facts from `docs/project.md`, so it gains Commands → Verify, Databases, Routes (taken from the removed copies). The Skills section says where the shared skills live.
- `test` stays here: it is this repo's own. `AGENTS.md` is unchanged.
- Second ask, same day: "remove them from this repo, and move them to the base ~/.claude/agents". `planner`, `plan-grader`, `build-reviewer` now come from the kit, linked into `~/.claude/agents/`; `.claude/agents/` is removed here. The `feature` skill calls them by name. This repo's `build-reviewer` had a project security list; every item is already under Invariants, which the kit's reads. Its paid-call fact moved to a new Stack → "Paid calls" line, which the kit's reads.
- No planner or grader: no behavior changes, only agent tooling and docs. Verified 2026-12-19 on `sleep_planner_test`: `make test-full` (Go all ok, worker 262 passed, web 60 pass); `vet`, `lint`, `build` exit 0.
- Merged. Nothing to restart.

## Done: short-night-warning (PR #36, merged as e510ce2)

- `plan->'late_busy'` and `plan->'early_start'` warnings, shown on the page. Detail: `git show e510ce2:handoff.md`. After it: restart the worker (no migration). Open: with `PLANNER=claude`, a block added after the night's model plan gets no warning that night (BACKLOG).

## Done: fix-loadmail-env (PR #34, merged) and test-skill (PR #35, merged as fbf26a3)

- `TestMain` clears `configEnv`; `/test` skill added. Detail: `git show caf0b85:handoff.md`.

## Done: one-plan-a-day (PR #32, merged as f3fe6f1)

- One model answer a night. Detail: `git show f3fe6f1:handoff.md`. After it: restart the worker.

## Done: oura-fewer-calls (PR #33, merged as 0ac2f47)

- One Oura run each morning before the plan, one on page open, no hourly timer. Detail: `git show e510ce2:handoff.md`. After it: restart the gateway (it now reads `PLAN_AT_LOCAL`).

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
- Shared skills and agents live in the agent kit, not this repo (shared-skills). A change to them is made in `~/Desktop/agent-kit` and committed there, never by PR here.

## Needs the user

1. After PR #30, #32, #33 and #36 (merged): `make migrate` (0010) on the real database, restart the gateway and the worker.
2. The paid speed run on `prompt-test-9` (above), to see if thinking off gets near 10 s with good advice.
3. An untracked `.env.swp` sits in the repo root. It may be a vim copy of `.env` with secrets. Agents never add it. Delete it if vim is closed.
4. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password.
5. For email sign-in: the `SMTP_*` settings in `.env`. No real mail has been sent yet.
6. Google Calendar: reconnect about 2026-12-23 (Testing mode ends it every 7 days).
7. On or after 2026-12-22: claim the Max plan's API credits.
8. Old merged branches on GitHub may be deleted.
9. Done: `AGENTS.md` line 14 now names `~/.claude/skills/` and `~/.claude/agents/`, the same line as the kit (kit 0048542). The user made the edit (`.claude/settings.json` denies agents `Edit(./AGENTS.md)`). Checked 2026-12-19: a fresh headless Claude in this repo (no `.claude/agents/` here) lists `planner`, `plan-grader`, `build-reviewer` and the five shared skills plus `test`.
10. For the kit's `AGENTS.md` to load from `~/.claude/CLAUDE.md` too (not done): `echo '@~/Desktop/agent-kit/AGENTS.md' >> ~/.claude/CLAUDE.md`. Not needed while this repo keeps its own `AGENTS.md`.

## Open work

- `BACKLOG.md` "Found while working": wait for last night before the morning plan; AI off after 2 plans; calendar fetch cadence; print the difference from usual in a recap line; a clockless "last coffee" still passes; `warnings_for` compares to the second; store a dropped item's category; cut the research list in the prompt; "Daylight" label on an evening dim-lights item; no retry when the worst line is missed; no code nap item; `PlanSetup.legend` and `load_legend` unused.
- The worker checks once a minute (`TICK_SECONDS = 60`); a direct call takes ~80 s.
- Phase 4 of `plans/day-plan.md`: the real run against the real calendar.
- Cloud sessions and other clones do not see the shared skills or agents (they live in `~/.claude`). Copy them in if that is ever needed (`KIT.md` in the kit).
