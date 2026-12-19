# Handoff

_Last updated: 2026-12-19 (test-skill and fix-loadmail-env PRs open; PR #32 one-plan-a-day, #33 oura-fewer-calls, #31 MIT license, #30 worker-scale merged). Older detail: `git show f3fe6f1:handoff.md` (one-plan-a-day), `git show 1adfe2b:handoff.md` (worker-scale), `git show e66a22e:handoff.md` (advice-time-fixes, advice-numbers)._

## Current work: fix-loadmail-env (branch `fix-loadmail-env`, worktree `.claude/worktrees/fix-loadmail-env`, from `origin/main` f3fe6f1; plan `plans/fix-loadmail-env.md`, frozen)

- Asked by the user, 2026-12-19: "Yes, fix it", for `TestLoadMail` failing in `make test-full` with their `.env` (`WEB_APP_URL ... is not in CORS_ORIGINS`). Found by the new `/test` skill.
- Cause: `make` exports `.env` into `go test`; the config tests in `gateway/cmd/gateway` cleared only some settings. Four tests leaked (`TestLoadMail`, `TestListenDefault`, `TestCORSOriginsConfig`, `TestCLIProcess`).
- Fix, test code only: `configEnv` (28 settings) in `main_test.go`; `TestMain` unsets them before `m.Run()`.
- Plan graded (0 high, 0 medium, 2 low), both applied (`## Decisions`).
- Gates G3 `TestConfigEnvCleared`, G4 `TestConfigEnvIgnoresOuterEnv` and a stub committed in 74b6c42, seen failing: G1 (command) `TestLoadMail` with the reported message; G2 (command) 4 FAIL, 1 PASS; G3 28 settings missing; G4 child exit 1, 3 FAIL. G2's `TestCLIProcess` failure re-checked with the tables present: still fails before the fix.
- Built in 462a1ec. Verified 2026-12-19 on `sleep_planner_test_fix_loadmail_env`, outside the sandbox so the real `.env` loaded: `make test-full` (Go all ok, worker 252 passed, web 57 pass, 0 skipped); `vet`, `lint`, `build` exit 0.
- **Next:** the user reviews and merges the PR. Nothing to restart (test code only).

## Current work: test-skill (branch `test-skill`, main folder, from `main` f3fe6f1, with `fix-loadmail-env` merged in)

- Asked by the user, 2026-12-19: "do I have a test command?" meaning a Claude `/test` skill, then "do full regression, so if there are some builds like workers build that needs to be re-run, do that", then "Yes, open a PR".
- `.claude/skills/test/SKILL.md`: `make worker-setup`; `make web-setup` only when `web/package-lock.json` is newer than the last install, run outside the sandbox (in it npm fails after wiping `node_modules`); then `make build`, `vet`, `lint`, `test-full`; if Go fails, it runs the worker and web tests by hand so every result shows. Its row is in the Skills table of `docs/project.md`.
- Tried once on `main` 2026-12-19: every step passed but `TestLoadMail` (the fix-loadmail-env bug). The run found the two gaps above, both fixed in the skill.
- `fix-loadmail-env` is merged into this branch so `make test-full` passes before the PR (`AGENTS.md`). **Next:** merge PR #34 first, then this PR; its diff is then the skill and docs row only. The main folder is on `test-skill`, not `main`, until then; the triage skill's step 0 moves it back.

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
