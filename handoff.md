# Handoff

_Last updated: 2026-12-25 (public-api built, in review). Older detail: `git show 5a92c39:handoff.md` (fix-flaky-second-runner), `git show b54159a:handoff.md` (sleep-focus-page), `git show 61b9df6:handoff.md` (oura-fetch-times), `git show 08d2934:handoff.md` (trim-rules), `git show 92406c9:handoff.md` (shared-skills), `git show e510ce2:handoff.md` (short-night-warning), `git show caf0b85:handoff.md` (test-skill, fix-loadmail-env), `git show f3fe6f1:handoff.md` (one-plan-a-day), `git show 1adfe2b:handoff.md` (worker-scale)._

## Current work: public-api (branch `public-api`, plan `plans/public-api.md`, risk high)

- Asked by the user, 2026-12-25, through the top session: "no make an open api for everybody, make it secure, make no mistake"; "the data should be living in the server now".
- User decisions (asked here, 2026-12-25): Caddy on a DuckDNS name (U2); invite-only signup with codes the owner makes (U3, then "I will generate to you a code that you can use on sign up"); demo on (U4); the new edge invariant and the worker image approved (U1, U5); the invite invariant sentence approved (U6). Plan `## User decisions`.
- "add also the invite only sign up with the code for the website too": `web/` is not this session's. Handed to the top session as an exact change (BACKLOG "Public API follow-ups", first line).
- Plan: three grading rounds, every finding decided, frozen 2026-12-25. Gates G1–G13 red in 04bfc22 (37 gate tests failed on values).
- Build: limiter hook (4bb66c0); edge part (client IP, limits, headers) and invite part (migration 0012, codes, store, signup/verify, CLI) by two build agents; `cmd/gateway` wiring, `deploy/homeserver/`, `worker/Dockerfile` and docs by this session.
- homeserver has no Go or Node: tests run in a dev container (`sp-dev`, toolchain only) on dev's rootless Docker, with Postgres in container `sp-pg` on network `spdev`.
- Build commits: 8708004 (edge), 15d7cac (invites), 0c7e566 (wiring, deploy, worker image), 62f5d15 (docs).
- Verified 2026-12-26 in the dev container on `sleep_planner_test` (migrated to 0012): `make test-full` exit 0 (Go all ok, no SKIP or FAIL in `go test -v ./...`; worker 283 passed; web 105 pass); `vet`, `lint`, `build` exit 0. B1: worker image builds, runs as 10001:10001, finds its rules and research; gateway image builds; `docker compose -f deploy/homeserver/compose.yaml config -q` passes with dummy values. Live: the gateway image with `PUBLIC_URL` and `SIGNUP=invite` sends HSTS and the headers, answers a wrong invite 403, and the 11th login from one address 429 with `Retry-After`.
- Build review round 1 reviewers: security `a8b91bcb085449c57`, gates-plan `af64d5c6da02da637`, rules `a4b3038ec7e8289c9`.
- Build review round 1 (three lenses, cross-checked, verified): 5 confirmed (1 medium: the data move used `/tmp` on a shared host; 4 low: runbook count, two doc lines, `.env.example` redirects), all fixed in be1723d; 1 rejected (plan D7 and G11 fix the 400 for a code over 64 characters). Round 2 (fresh lenses, since 22cc1e8): 0 findings. Files: `plans/public-api.impl-review.md`, `.r2.md`.
- Verified again after be1723d: `make test-full`, `vet`, `lint`, `build` all exit 0.
- Pull request open from `public-api` to `main`. Auto-merge off: `docs/project.md` has no `## Auto-merge` section, and Stop-and-ask items came up. The user checks and merges.
- After merge, the user runs the runbooks in order: `deploy/homeserver/EDGE.md` (DuckDNS, router, Caddy), `DEPLOY.md` (stack, `.env`, OAuth redirect URIs, invite codes, checks from outside), `DATA-MOVE.md` (Mac data into the stack). Agents cannot: `dev` has no sudo and no `/data/clients`.

## Done: option-e-screen (PR #44, merged as eecc301) (branch `option-e-screen`, plan `plans/option-e-screen.md`, risk high)

- Asked by the user, 2026-12-25, through the top session: option E main screen, and the whole app coloured by time of day (bright noon, dark midnight, sunrise at wake, sunset at dusk). Mockup copy: `plans/option-e-screen.mockup.html`.
- Plan: three grading rounds, all findings decided, frozen in 653b8ba.
- Gates G1–G13 committed red in dc79d22 (23 gate tests failed on values; red lines in the top session's notes folder, `option-e-screen-gates-red.txt`).
- Built: lib in 4fb1005 (theme, sky, coach, dayline, 14-night debt card, Look setting, previous plan); screen, stylesheet and Settings Look card in 41e7805. Small build choices: plan `## Build notes`.
- Verified 2026-12-25 on `sleep_planner_test`: `make test-full` (Go all ok with database tests, worker 283 passed, web 105 pass); `vet`, `lint`, `build` exit 0.
- Not checked in a browser: macOS refused the dev server's read of the Desktop folder (BACKLOG).
- Build review round 1 (three lenses, cross-checked, verified): 3 confirmed, all low, fixed in 718f730; 1 rejected. Detail: `plans/option-e-screen.impl-review.md`. Nothing high or medium, so no round 2.
- Verified again on 718f730: `make test-full` (database tests ran), `vet`, `lint`, `build` all exit 0.
- Pull request open from `option-e-screen` to `main`. Auto-merge off: `docs/project.md` has no `## Auto-merge` section. The user checks and merges.
- After merge: in the main folder, restart `make web-dev` (no package change, no migration, gateway and worker unchanged).
- Worktree setup: `web/node_modules` copied from the main checkout, `worker/.venv` linked to it.

## Done: demo-account (PRs #42 and #43, merged; main at 4d59f26)

- Detail: `git show 4d59f26:handoff.md`, `plans/demo-account.md`. After merge: `make demo-snapshot` once (user), `make migrate` (0011), restart gateway and worker.

## Done: fix-flaky-second-runner (PR #41, merged as 5a92c39)

- `imported_at` commits with the import. Detail: `git show 5a92c39:handoff.md`, `plans/fix-flaky-second-runner.md`. After the merge: restart the gateway.

## Done: sleep-focus-page (PR #38, merged as b54159a)

- The page shows only what can change sleep. Detail: `git show b54159a:handoff.md`, `plans/sleep-focus-page.md`. **After merge:** in the main folder, `make web-setup`, then restart `make web-dev`.

## Done: oura-fetch-times (PR #40, merged as 61b9df6)

- `sleep` asks Oura one day more, so last night arrives the same morning; a sleep-only probe from `PLAN_AT_LOCAL` until last night is in, the 14-date daily then (12:00 latest), the first plan after it (12:30 latest), an 18:00 fetch and a rule re-plan from 18:30 after a change. Detail: `git show 61b9df6:handoff.md`, `plans/oura-fetch-times.md`. **After merge:** restart the gateway and the worker (no migration); check one real morning in `sync_runs`.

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

## Auto-merge (branch `auto-merge`, plan `plans/auto-merge.md`, risk normal)

- Asked by the user, 2026-12-26: "I want to allow auto merge for this project, set it up", then "Rules plus CI. Add the rules and GitHub tests, then require those tests before any merge". They chose to build it next to PR 45, so shared files get only new, separate lines.
- Built: the GitHub job `checks` (`.github/workflows/ci.yml`), `## Auto-merge` in `docs/project.md`, a README line. Plan: three grading rounds, every finding applied.
- The user runs, in the worktree: `cp /home/dev/agent-kit/AGENTS.md AGENTS.md` (agents are denied that file). Until that line is on `main`, auto-merge stays off.
- GitHub settings, both on since 2026-12-26: the ruleset "main needs checks" (id 30544011, no bypass) and `allow_auto_merge`. Proved on the throwaway PR #48: a skipped test turned `checks` red, and `main` then refused the merge. How to undo them: `docs/project.md`, "Auto-merge".
- Pull request #47 is open. The user merges it: it changes the rules and `.github/`.
- After PR 45: add `Auto-merge` to the "read this file by heading" line in `docs/project.md`. PR 45 needs `origin/main` merged in once, or `checks` never starts on it.

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `PLANNER_BATCH` on by default: the night's first plan goes in a batch (stored by ~90 min after `PLAN_AT_LOCAL` at worst).
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`. A paid test run uses its own scratch database (`sleep_planner_try`).
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it; `api.anthropic.com` is blocked and `.env` cannot be read (`docs/gotchas.md`). `git worktree add` and git writes in a worktree run outside the sandbox.
- Shared skills and agents live in the agent kit, not this repo (shared-skills). A change to them is made in `~/Desktop/agent-kit` and committed there, never by PR here.

## Needs the user

- public-api: merge the PR, then run `deploy/homeserver/EDGE.md`, `DEPLOY.md`, `DATA-MOVE.md`. Update the `~/SERVER.md` line "the sleep planner's real Oura data stays on the Mac" once the data has moved (Q6; agents cannot edit it). Hand out invite codes with `docker compose exec gateway /gateway invite create`.
0. After demo-account PR A merges: `make demo-snapshot` once in the main folder (reads `sleep_planner` read only; writes `demo/snapshot.jsonl`, never committed). After PR B merges: `make migrate` (0011), then restart the gateway and the worker.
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
