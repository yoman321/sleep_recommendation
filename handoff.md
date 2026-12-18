# Handoff

_Last updated: 2026-12-18 (advice-numbers built, verified, reviewed; pull request open). Older detail: `git show prompt-size-test:handoff.md` (prompt size test), `git show 78b581a:handoff.md` (advice-fixes)._

## Current work: advice-numbers (branch `advice-numbers`, from `origin/main`; plan `plans/advice-numbers.md`, frozen)

- Asked by the user, 2026-12-18: "there is work to be done to analyze why claude haiku keep giving wrong or not full recommendations", then, after the investigation, "Yes, build the fix".
- What the investigation found: the check `advice._numbers` allowed only a finding's `param_low`/`param_high`, which the prompt never shows, while the prompt said "a finding's own numbers". Haiku copies numbers from the Suggested action line. 23 of the 76 citable findings had a Suggested-action number the check refused (F055's "under 30 minutes" nap, F005's "about 9 hours" and "107 mg"). The natural answer to the worst line `sleep` (a short nap, F055) was dropped. Also "Have your last coffee at 13:30" passed with a 14:35 cutoff.
- Built (prompt-8): a number in advice text must be written in a recap line or a Suggested action the item cites (params no longer count; worked-out numbers stay refused and the prompt now says so). New item check `advice_caffeine_time`: a caffeine item names its own clock only at the caffeine cutoff. One new prompt line, `prompt.CAFFEINE_TIME_RULE`. No schema, data, dependency or default change.
- Gates G1–G5 in `worker/tests/test_advice_numbers.py`, seen failing in commit 237ffec. "Before" count for G2: 23 of 76 failed `advice_numbers` (now 0).
- Verified 2026-12-18: `make test-full TEST_DATABASE_URL=postgres://localhost:5432/sleep_planner_test?sslmode=disable` exit 0 (Go all ok, worker 222 passed 0 skipped, web 50); `vet`, `lint`, `build` exit 0.
- Build review: no findings (`plans/advice-numbers.impl-review.md`). Branch pushed, pull request opened against `main`.
- **Next:** the user reviews and merges the pull request, then restarts the worker.
- Real paid run, 2026-12-18 (the user ran it; `scripts/prompt_size_test.py` variant A, 5 calls, prompt-8, on local branch `prompt-test-8`): LLM plan kept 5/5, advice kept 22 of 24, worst line answered 4/5, 0 `advice_numbers` drops. The same 24 items under the old number check: 6 dropped, worst answered 1/5. The 2 drops were `advice_time` (item at the plan's own minute) and `advice_free` (cutoff inside a busy block): both in `BACKLOG.md`. About 80 s and 20,000 output tokens per call, ~95% thinking. Details in `plans/prompt-size-test.md` on `prompt-test-8`.
- I was wrong in the investigation about morning light: F116 and F118 are citable and mention it. No research change.

## Other branch: prompt-size-test (local only, not pushed)

- Holds `plans/prompt-size-test.md` and `scripts/prompt_size_test.py`: four prompt sizes, 5 paid calls each, to see if prompt length hurts Haiku. Waits on the user's paid run. It was stacked on `recap-advice`, which is now merged (PR #26). After advice-numbers merges, rebase it so it measures prompt-8.

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`. A paid test run uses its own scratch database (`sleep_planner_try`).
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it; `api.anthropic.com` is blocked and `.env` cannot be read (`docs/gotchas.md`).

## Needs the user

1. After this pull request merges: restart the worker so it runs prompt-8. Then one real run shows whether the worst line is answered.
2. The paid prompt size run (`plans/prompt-size-test.md`, "How to run"), if still wanted after prompt-8.
3. An untracked `.env.swp` sits in the repo root. It may be a vim copy of `.env` with secrets. Agents never add it. Delete it if vim is closed.
4. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password.
5. For email sign-in: the `SMTP_*` settings in `.env`. No real mail has been sent yet.
6. Google Calendar: reconnect about 2026-12-23 (Testing mode ends it every 7 days).
7. On or after 2026-12-22: claim the Max plan's API credits.
8. Old merged branches on GitHub may be deleted.

## Open work

- `BACKLOG.md` "Found while working": print the difference from usual in a recap line; a clockless "last coffee" still passes; store a dropped item's category; cut the research list in the prompt; "Daylight" label on an evening dim-lights item; no retry when the worst line is missed; no code nap item; `PlanSetup.legend` and `load_legend` unused.
- Phase 4 of `plans/day-plan.md`: the real run against the real calendar.
