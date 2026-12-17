# Handoff

_Last updated: 2026-12-16 (recap-advice built, reviewed, verified; PR next). Older detail: `git show beab448:handoff.md` (day-plan phase 3)._

## Current work: recap-advice (branch `recap-advice`, from `origin/main` at beab448; plan `plans/recap-advice.md`, frozen)

- Asked by the user, 2026-12-16: "what we need basically is an algo so that the output is given to the AI, and that is what the llm ingest and gives recommendations against". Answers R1–R4 and Q1–Q3 are in the plan (actions today plus the evening times; exact numbers; fixed menu, free text; a per-person switch, default on; busy start–end, caffeine and alcohol, and the rested rating all go to Claude).
- **Plan** e049976 → c8d4498: grader found 12, all applied (`## Decisions` in the plan).
- **Gates** c197571: G1–G10, seen failing for missing behavior (45 worker, 6 web, 1 Go). List in `/private/tmp/claude-501/s/147176141579/scratchpad/gates-fail.txt`.
- **Build** 1d7e716:
  - `worker/sleepworker/recap.py`: `build_recap(..., rules=)` → 16 lines `{key, text, citable}`.
  - `prompt.py` prompt-6: recap section, no nights table or legend; advice task and rules. `tips.py` deleted.
  - `advice.py`: 8 item checks plus list rules; `day_plan.wake_today` shared with `make_day`.
  - `planner.py`: `PersonOff` / `PersonAiOff`, advice checked only on an LLM plan that passed; new rows store `tips: []` and `advice`.
  - `claude_planner.SCHEMA`: `advice` in place of `tips`.
  - `runner.py`: `read_intake` (never the note), `DayInputs.ai_on`, hash gains `ai_advice: false` only when off, the rule plan made once, log `advice_kept`.
  - Gateway: `jsonBoolKey` in `validate.go`; `settings.ai_advice` must be true or false.
  - Web: `lib/settings.ts` (`aiAdviceOn`, `withAiAdvice`, `adviceShown`), `now.ts` (advice on the strip, card, why), Dashboard category icons (`Glass`, `Screen` new), Settings "AI advice" card.
  - `test_reason_text.py` R7: version pin moved to prompt-6 (missed in the gates commit; the rule lines it checks are unchanged).
  - Web fixtures `plan.json`, `day-plan.json` gained `advice: []`; `advice-plan.json` remade through `make_plan` with a fake model (3 items, all checks passed).
- **Verified** 2026-12-16: `make test-full` on `sleep_planner_test` exit 0 (Go all ok, 194 worker, 46 web); `vet`, `lint`, `build` exit 0.
- **Browser look** on `sleep_planner_test` only (own gateway 127.0.0.1:18383, Vite 15174; both stopped, test user deleted). At 1280 and 390 px: strip of 7 with advice icons, the screens item as "Right now", "Why now" shows the recap line; Settings card turns it off (stored `{"ai_advice": false, ...}`, other keys kept), and the page then shows the code day items at once. No sideways scroll at 390.
- **Build review** `plans/recap-advice.impl-review.md`: 4 findings (2 medium, 2 low), all applied (one by logging the gate-file changes). Fixes: a non-string `source` fails the item instead of raising; tips hide too when the switch is off; README paragraph order. New tests seen failing first.
- **Verified again** after the fixes: `make test-full` exit 0 (Go ok, 197 worker, 47 web); `vet`, `lint`, `build` exit 0.
- Next: push the branch, open the PR.

## Decisions made while building (for the PR)

- `build_recap` takes `rules=` as a keyword (the busy_today window needs the morning knob). The plan's signature did not list it.
- The R7 pin in `test_reason_text.py` moved with the version; nothing else in that test changed.
- The Settings card says "Claude" by name and lists what is sent in plain words.
- Port 18080 on this machine was taken by another program during the look; it was left alone.

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`.
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it; Vite needs a restart after edits (`docs/gotchas.md`).

## Needs the user

1. Merge the recap-advice PR when it is open. Then restart the worker so it runs prompt-6 (it keeps old code until restarted).
2. An untracked `.env.swp` sits in the repo root. It may be a vim copy of `.env` with secrets. Agents never add it. Delete it if vim is closed.
3. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password.
4. For email sign-in: the `SMTP_*` settings in `.env`. No real mail has been sent yet.
5. Google Calendar: reconnect about 2026-12-23 (Testing mode ends it every 7 days).
6. On or after 2026-12-22: claim the Max plan's API credits.
7. Not run yet: a real prompt-6 plan with `PLANNER=claude` (paid; agents never run it).
8. Old merged branches on GitHub may be deleted.

## Open work

- `BACKLOG.md` "Found while working": `PlanSetup.legend` and `load_legend` unused since prompt-6; a wake after 11:30 nulls the day; others listed there.
- Phase 4 of `plans/day-plan.md`: the real run against the real calendar.
