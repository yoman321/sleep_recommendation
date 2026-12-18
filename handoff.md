# Handoff

_Last updated: 2026-12-16 (advice-fixes built, reviewed, folded into PR #26; real prompt-7 run done). Older detail: `git show 297d8fa:handoff.md` (recap-advice)._

## Current work: advice-fixes (branch `advice-fixes`, stacked on `recap-advice`; plan `plans/advice-fixes.md`, frozen)

- Asked by the user, 2026-12-16, after one real prompt-6 run on a scratch database (one fake person, Asia/Dubai; the user ran `make worker-once ... PLANNER=claude` themself). The run kept all 5 advice items, but: no item answered the short night or the 2-of-5 rating; the page hid the code day items ("07:45 Wake, get daylight") whenever there was advice; "last coffee by 13:30" sat at 08:00. The user: "Yes, plan them".
- **Folded into PR #26** (2026-12-16, the user asked): the commits were pushed onto `recap-advice` (fast-forward), and PR #27 was closed. One PR to review and merge.
- **Real prompt-7 run** (the user ran it, scratch database, same fake person; database deleted after): 3 of 5 items kept. `advice_deadline` dropped one (fix 3 works). Code day items stay in the plan (fix 2). But no kept item cites `sleep`: `advice_answered_worst` false (fix 1 not shown to work). One item failed `advice_numbers`; its category is not stored, so we can't tell if it was the sleep item. Also seen: Claude's coffee item says "last coffee at 13:30" while the plan cutoff is 14:30; strip rows double at 13:30 and 22:30.
- **Plan** 9cd67f2 → d7674da: grader found 6 (2 medium, 4 low), all applied (one another way). Decisions 7, made while building: one G5 case could never pass (the cutoff row's own reason and the advice both cite F005); it now asserts the row's lines equal its own exactly. Re-graded by a fresh grader: approved.
- **Gates** b64a3c4: G1–G6, seen failing for missing behavior; list in `/private/tmp/claude-501/s/147176141579/scratchpad/af-gates-fail.txt`. Moved, not relaxed: six `prompt-6` pins, `test_g1_missing_stays_missing` (`"off": False`), the G9 strip cases in `now.test.ts`.
- **Build** adb6e61:
  - `recap.py`: each line has `off`; `OFF` limits, `WORST_ORDER`, `worst()`; `_rested` returns `off` too.
  - `advice.py`: new item check `advice_deadline` (an item naming a cutoff's clock sits at it); `check_advice` returns `advice_worst`, `advice_answered_worst`.
  - `prompt.py` prompt-7: the worst-first line after the recap, `WORST_RULE` (when any), `DEADLINE_RULE` (always).
  - `planner.py`: both fields in `engine` (null on a rule plan); log `advice_answered_worst` (a bool).
  - `web/src/lib/now.ts`: `joins`; the strip always shows code rows; joined advice shows its sentence and whys on the code row. `Dashboard.iconFor`: code icon first.
  - `web/tests/fixtures/advice-plan.json` remade through `make_plan` (only the 3 engine fields changed).
- **Verified** 2026-12-16: `make test-full` on `sleep_planner_test` exit 0 (Go all ok, 217 worker, 50 web); `vet`, `lint`, `build` exit 0.
- **Browser look** on `sleep_planner_test` only (gateway 127.0.0.1:18383, Vite 15174; both stopped, test user deleted): 8 strip rows at 1280 and 390 px, code labels and icons kept, the screens advice on its own row; `scrollWidth` 390 at 390.
- Build review: 1 low finding, decided (`plans/advice-fixes.impl-review.md`).
- Next: store each dropped advice item's category (never its text), so a real run shows whether Claude tried the worst line. Not started; the user has not decided.

## Decisions made while building (for the PR)

- Branch from `origin/recap-advice`, not `origin/main` (the skill's default), because the fixed code is unmerged.
- Off is judged on the numbers the line shows (`round(value, 1)` and `round(usual)`).
- Plan Decisions 7 (above).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`. A worker pass plans for every user in a database, so a paid test run uses its own scratch database.
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it; Vite needs a restart after edits (`docs/gotchas.md`); a server started inside one Bash call dies with it, so run it as a background task.

## Needs the user

1. Merge PR #26 (`recap-advice`, now with the advice fixes). Then restart the worker so it runs prompt-7.
2. A real prompt-7 run (paid; agents never run it). Check `engine.advice_answered_worst` in the stored plan: it says whether Claude answered the worst line.
3. An untracked `.env.swp` sits in the repo root. It may be a vim copy of `.env` with secrets. Agents never add it. Delete it if vim is closed.
4. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password.
5. For email sign-in: the `SMTP_*` settings in `.env`. No real mail has been sent yet.
6. Google Calendar: reconnect about 2026-12-23 (Testing mode ends it every 7 days).
7. On or after 2026-12-22: claim the Max plan's API credits.
8. Old merged branches on GitHub may be deleted.

## Open work

- `BACKLOG.md` "Found while working": cut the research list in the prompt (~121,000 characters, 76 s per call); "Daylight" label on an evening dim-lights item; no retry when the worst line is missed; no code nap item; `PlanSetup.legend` and `load_legend` unused.
- Phase 4 of `plans/day-plan.md`: the real run against the real calendar.
