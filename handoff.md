# Handoff

_Last updated: 2026-12-18 (advice-time-fixes built, verified, reviewed; PR #29 open, base `main`; PR #28 merged). Older detail: `git show prompt-size-test:handoff.md` (prompt size test), `git show 78b581a:handoff.md` (advice-fixes)._

## Current work: advice-time-fixes (branch `advice-time-fixes`, stacked on `advice-numbers`; plan `plans/advice-time-fixes.md`, frozen)

- Asked by the user, 2026-12-18, after the real prompt-8 run found two check conflicts: "Yes, fix them".
- Built (prompt-9): `advice._time_ok` compares with the plan time cut to the local minute (the prompt shows "plan made at" as HH:MM). New helper `advice._at_own_cutoff`: a caffeine or exercise item at its own cutoff whose text names it passes `advice_free` inside a busy block (`advice_deadline` forces it there). One new prompt line, `prompt.BUSY_CUTOFF_RULE`. A1 in the plan says why `advice_free` gives way, not `advice_deadline`.
- Gates G1–G4 in `worker/tests/test_advice_time_fixes.py`, seen failing in commit e4a007f.
- Verified 2026-12-18: `make test-full TEST_DATABASE_URL=postgres://localhost:5432/sleep_planner_test?sslmode=disable` exit 0 (Go all ok, worker 226 passed, web 50); `vet`, `lint`, `build` exit 0.
- Build review: no findings (`plans/advice-time-fixes.impl-review.md`). Pushed; PR #29 opened, then moved to base `main` after the user merged PR #28 (2026-12-18, merge ebb322c; its branch was not deleted, so GitHub kept the old base). The first push attempts failed on the network; a retry outside the sandbox worked.
- **Next:** the user merges PR #29, then restarts the worker so it runs prompt-9. If PR #28 merges first, GitHub moves the base to `main`; merge `origin/main` in if needed, never rebase or force-push.

## Merged PR #28: advice-numbers (branch `advice-numbers`, from `origin/main`; plan `plans/advice-numbers.md`)

- Fixed advice dropped for numbers: a number counts if written in a recap line or a Suggested action the item cites (prompt-8); new check `advice_caffeine_time`. Gates in `worker/tests/test_advice_numbers.py`. Build review: no findings.
- Real paid run, 2026-12-18 (the user ran it; `scripts/prompt_size_test.py` variant A, 5 calls, prompt-8, on local branch `prompt-test-8`): LLM plan kept 5/5, advice kept 22 of 24, worst line answered 4/5, 0 `advice_numbers` drops. The same 24 items under the old number check: 6 dropped, worst answered 1/5. The 2 drops are what advice-time-fixes fixes. About 80 s and 20,000 output tokens per call, ~95% thinking. Details in `plans/prompt-size-test.md` on `prompt-test-8`.

## Local branches: prompt-size-test, prompt-test-8 (not pushed)

- `prompt-test-8` = `advice-numbers` plus `scripts/prompt_size_test.py` and `plans/prompt-size-test.md` with the real prompt-8 results. `prompt-size-test` is the older copy on prompt-7. Variants C and D of the script still list `param_low`/`param_high` as allowed numbers; fix `compact_block` before running them.
- A test gateway (127.0.0.1:8090) and web page (localhost:5176) on the scratch database `sleep_planner_try` may still run from this session; `.claude/launch.json` was left behind (the sandbox would not delete it).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`. A paid test run uses its own scratch database (`sleep_planner_try`).
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it; `api.anthropic.com` is blocked and `.env` cannot be read (`docs/gotchas.md`).

## Needs the user

1. Merge PR #29; restart the worker so it runs prompt-9. A real run shows whether the two time conflicts are gone.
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
