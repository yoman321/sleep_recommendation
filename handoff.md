# Handoff

_Last updated: 2026-12-26 (phone-section-tabs built, reviewed, PR #49 open). Older detail: `git show 5a92c39:handoff.md` (fix-flaky-second-runner), `git show b54159a:handoff.md` (sleep-focus-page), `git show 61b9df6:handoff.md` (oura-fetch-times), `git show 08d2934:handoff.md` (trim-rules), `git show 92406c9:handoff.md` (shared-skills), `git show e510ce2:handoff.md` (short-night-warning), `git show caf0b85:handoff.md` (test-skill, fix-loadmail-env), `git show f3fe6f1:handoff.md` (one-plan-a-day), `git show 1adfe2b:handoff.md` (worker-scale)._

## Current work: phone-section-tabs (branch `phone-section-tabs`, plan `plans/phone-section-tabs.md`, risk high)

- Asked by the user, 2026-12-26, through the top session: "we shouldn't need to scroll, make bottom sections icons to click which navigates to the corresponding section". Plus two phone bugs: "See the night" made the page 415 px wide on 360–390 px phones; the day line's Now tag covered the wind-down/bed time (about 22:35–00:30).
- User answers, 2026-12-26 (Stop-and-ask, product direction): 5 tabs (Now, Sleep, Day, Today, Why); a tap switches the view; Now always first; tab bar at width <= 1024 px.
- Plan: three grading rounds (round 1: 9 findings, round 2: 5, all applied; round 3: none). Frozen in 2a4adf3.
- Gates G1–G5 committed red in 447eda1 (17 new tests failed on values). Built: lib (tabs.ts, dayline nowTag), CSS/HTML/theme/icon, screen. Build notes in the plan.
- Verified 2026-12-26 in Docker (`sleepplanner-dev`, own Postgres `tabs-testdb` on 127.0.0.1:55434): `make test-full` 0 (Go all ok, no skips; worker 283; web 122; phone 48), `vet`, `lint`, `build` 0.
- Browser check (headless Chromium, Playwright image, fake gateway on 127.0.0.1:5180, harness in the session scratch area): 360x800, 390x844, 430x932, 844x390: no sideways or page scroll on any tab, tabs 56 px tall, bar on screen, tag clear. 1280x800: old layout, no bar.
- Build review round 1 (three lenses, cross-checked, verified): 2 confirmed, both low, both fixed (BACKLOG line; PR body note). Detail: `plans/phone-section-tabs.impl-review.md`. No round 2.
- Pull request #49 open from `phone-section-tabs` to `main` (CI check `checks` running at open). The user checks and merges.
- Auto-merge: off. The diff edits `web/index.html` (on the `## Auto-merge` list) and a Stop-and-ask (product direction) came up.
- After merge: restart `make web-dev` in the main folder. No package, migration, gateway or worker change.

## Done (PR #45 merged as 1f313f3): mobile-app (branch `mobile-app`, plan `plans/mobile-app.md`, risk high)

- Asked by the user, 2026-12-25, through the top session: "build the phone app ... reacdt-native". Chose React Native (Expo) over a web app. Runs next to the `public-api` session (gateway HTTPS), which owns the gateway and deploy files.
- User answers, 2026-12-25: packages approved (expo 58.1.5, react 19.3.0, react-native 0.88.2, expo-secure-store 58.0.4, react-native-safe-area-context 5.11.1; dev typescript 7.0.2, @types/react 19.3.4). Token in the phone keychain through expo-secure-store, kept until sign-out (new invariant). Add "Delete my account" (approves one `deleteUser` method in `web/src/lib/api.ts`) and a Privacy screen. Others get the app free: an Android APK later, iPhone users the web app from a link (no paid Apple account).
- This server has no Node or Go. Tools run in Docker: `node:26-bookworm`, `golang:1.25-bookworm`, `postgres:16-alpine`.
- Plan: three grading rounds, all decided; frozen 2026-12-25. Build-time choices under `## Build notes` (note 1 is a plan defect: the I1 cite, sent to the build review).
- Gates G1–G14 committed red (0b7e6ef; output in the PR body). Built: phone lib, lint, `deleteUser`, app root, five screen files, Dashboard (04942d9).
- Build review round 1 (`plans/mobile-app.impl-review.md`): 9 low findings, 0 high or medium; 8 fixed (82dbc07: lint counts widened, `globalThis` banned, `Linking` only on Privacy, password dropped after Verify/Reset, docs and plan text), 1 rejected (G9's no-copy guard). No round 2 needed.
- Verified again after the fixes, 2026-12-25, in Docker: `make test-full` 0 (Go 10 packages ok, 100 API database tests passed and 0 skipped, worker 283 passed, web 105, phone 48); `vet`, `lint`, `build` 0. `expo export` for Android and iOS bundles both (637/635 modules) and both hold web's "Can't reach the sleep planner right now".
- public-api (merged in #46, and merged into this branch 2026-12-26): sign-up gains `invite_code` (403 `invalid_invite`), auth routes answer 429 `rate_limited`, big bodies 413 `too_large`. The phone already shows 429/413/403 messages; the invite field is in BACKLOG (needs web's `signup` type).
- Next: the PR is open for the user. After merge: the user tries it in Expo Go (README "Phone app"), and checks Hermes `Intl` times on a real phone (A6). Nothing was checked on a real phone yet.
- Baseline on main, in the Docker dev image (`sleepplanner-dev`: make, Go 1.25, Node 26, Python 3.14; Postgres container `mobileapp-testdb` on 127.0.0.1:55433): `make test-full`, `vet`, `lint`, `build` all exit 0. The dev wrapper mounts the main repo so git works in the worktree (`TestSnapshotIgnored` needs it).
- Packages installed in `mobile/node_modules` (471, Node 26 container). Checked: RN 0.88 `URLSearchParams(obj).toString()` encodes like the browser; `expo start` has `--port`, `--localhost`, `--offline`.

## Done: public-api (PR #46, merged as 11dcab0)

- Public HTTPS edge (Caddy on a DuckDNS name), per-IP limits on the auth routes and `POST /v1/demo/start` (429 with `Retry-After`), a 1 MiB body cap (413), security headers, invite-only signup (`SIGNUP=invite`, migration 0012, `gateway invite create`), the homeserver stack and worker image, and runbooks. Detail: `git show 9501ad1:handoff.md`, `plans/public-api.md`.
- After merge, the user runs the runbooks in order: `deploy/homeserver/EDGE.md`, `DEPLOY.md`, `DATA-MOVE.md`. Agents cannot: `dev` has no sudo and no `/data/clients`.
- The invite code field for web (and now the phone) is in BACKLOG.

## Done: option-e-screen (PR #44, merged as eecc301)

- Option E main screen, colours by time of day. Detail: `git show 3dc25b7:handoff.md`, `plans/option-e-screen.md`. After merge: restart `make web-dev`.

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
- Pull request #47 merged 2026-12-26 (d14fb86).
- After PR 45: add `Auto-merge` to the "read this file by heading" line in `docs/project.md`. PR 45 has `origin/main` merged in (2026-12-26), so `checks` runs on it.

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `PLANNER_BATCH` on by default: the night's first plan goes in a batch (stored by ~90 min after `PLAN_AT_LOCAL` at worst).
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`. A paid test run uses its own scratch database (`sleep_planner_try`).
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it; `api.anthropic.com` is blocked and `.env` cannot be read (`docs/gotchas.md`). `git worktree add` and git writes in a worktree run outside the sandbox.
- Shared skills and agents live in the agent kit, not this repo (shared-skills). A change to them is made in `~/Desktop/agent-kit` and committed there, never by PR here.

## Needs the user

- public-api: run `deploy/homeserver/EDGE.md`, `DEPLOY.md`, `DATA-MOVE.md`. Update the `~/SERVER.md` line "the sleep planner's real Oura data stays on the Mac" once the data has moved (Q6; agents cannot edit it). Hand out invite codes with `docker compose exec gateway /gateway invite create`.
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
