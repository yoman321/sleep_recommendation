# Handoff

_Last updated: 2026-12-16 (day-plan phase 2 built, reviewed, verified; PR next). Older detail: `git show d5b1563:handoff.md` (phase 1), `git show 81d2574:handoff.md` (phase 1 build log), `git show a57e301:handoff.md` (web-app)._

## Current work: advice all day, phase 2, the worker (branch `day-plan-2`, from `origin/main` at ed948fe; plan `plans/day-plan.md`, frozen)

- Asked by the user, 2026-12-16: "Yes, start phase 2". Phase 1 (calendar in, PR #22) is merged.
- **Gates** `dfe876b`: D1–D5 and D7 (prompt) in `worker/tests/test_day_plan.py`, D6 and D7 (logs) in `worker/tests/test_day_runner.py`, 0009 round trip in `gateway/internal/db/migrate_0009_test.go`. Each was seen failing for missing behavior (15 failures: a missing fact key, a `None` day, `prompt-4`, the 15:00 default, no `inputs_hash` column, no 0009).
- **Build** `0281e9e`, `8720eb2`, then docs. What it does:
  - `facts.py`: `first_commitment_minutes_after_6pm`, `target_wake_minutes_after_6pm`, `wake_today_minutes_after_6pm`, `last_night_total_sleep_minutes`.
  - `rule_plan.py` wakes at the target wake and cites the commitment when it moved it. `checks.py`: the 60-minute band is round the target wake, and never after it when moved (Q6); reason texts may name the two new clocks.
  - `day_plan.py`, `day_checks.py`: `wake_daylight`, `coffee_by`, `lunch_by` in `plan->'day'`, 7 checks in `engine.day_checks`; a failing day is `null`, the plan is kept.
  - `plan_schedule.due_night`: first plan at 05:00, re-plans on a changed `inputs_hash` (30 min apart, at most 6 `ok` + `skipped`, not after bedtime; a null hash counts as unchanged, A6). `runner.read_day_inputs` reads and hashes the inputs. Log line gains `replan`.
  - `rules-2.toml` (the default), migration `0009_plan_inputs`, `prompt-5`.
  - `__main__.load_plan_setup` turns the plan step off, with one ERROR line, when `RULES_FILE` has no day knobs (`rules.require_day_knobs`).
- **Verified** 2026-12-16: `make test-full` (on `sleep_planner_test_dayplan2`), `vet`, `lint`, `build` all exit 0; 176 worker tests, 32 web tests; `TestMigration0009RoundTrip` ran (not skipped).
- **Build review** `plans/day-plan-2.impl-review.md`: 5 findings (1 medium, 4 low): 3 applied (one another way), 2 rejected. The medium one added the wake-band line to prompt-5 (`prompt._wake_rule`).
- Next: push `day-plan-2`, open the PR, the user merges it. Then phase 3 (`day-plan-3`, web: N1–N4) from `origin/main` once this merges.

## Decisions made while building (for the PR)

- `rules-2.toml` and the F116 fixture row went in the gates commit, so D2–D6 fail on logic, not on a missing file. D1 still failed first, on the `RULES_FILE` default.
- `plan_fixtures.load()` now loads rules-2, so old asserts of `rules-1` moved to `rules-2`. `test_r7_prompt4`'s rule count (4 → 12) was missed in the gates commit and moved in `0281e9e`.
- `make_day` takes `research` too (for F116's text); the plan's signature lacked it.
- The day is added by the runner after `planner.make_plan`, so `make_plan`'s keys are unchanged and W5 (web fixture) still holds until phase 3 moves it.
- Day items keep the plan's order; `in_order` fails a day whose lunch falls before wake (backlog).
- `coffee_by` cites the block when 30 min before it is the chosen time, ties included.
- The prompt's clock line now names the target wake and first commitment, matching `check_reason`; prompt-5 also states the wake band (build review 1).
- `.env.example` sets `RULES_FILE` to rules-2.

## Where things stand

- `main` has PRs #10 to #23: gateway, research, worker (nights, plans, Claude), skills, email sign-in, web app, Google Calendar free/busy (phase 1).
- The main folder is on `day-plan-2` now. The user's gateway and worker still run what they started with.
- Claude plans from the main checkout (`make worker-run`; about 1.1 cents a plan). After phase 2 ships: up to 6 plans a night, so up to about 7 cents a day (Q8, approved).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only.
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test` (this branch: `sleep_planner_test_dayplan2`).
- API auth: 404 for another user's id; tokens `slp_…`, 90 days.
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it (`docs/gotchas.md`).

## Needs the user

1. **Before running this branch's worker:** check `.env`. If it says `RULES_FILE=worker/rules/rules-1.toml`, change it to `rules-2.toml` or delete the line; else the plan step stays off (one ERROR line). If `PLAN_AT_LOCAL` is set (say `15:00`), clear it to get the 05:00 morning plan. Then `make migrate` (0009) and restart the worker. Agents cannot read `.env`.
2. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password.
3. For email sign-in: the `SMTP_*` settings in `.env`. No real mail has been sent yet.
4. Google Calendar: reconnect about 2026-12-23 (Testing mode ends it every 7 days). An unused token `gcal-setup` can be revoked.
5. For the web app: `CORS_ORIGINS=http://localhost:5173` and `WEB_APP_URL=http://localhost:5173` in `.env`, restart the gateway, then `make web-dev`.
6. On or after 2026-12-22: claim the Max plan's API credits (reminder `claim-max-api-credits`).
7. Not run yet: the first scheduled `daily` sync check; `make up`; a real Oura connect through the web app; the phase 4 real run (day plan against the real calendar).
8. The subagent rule for `AGENTS.md` (proposed in chat earlier) is not in the file yet.
9. Old branches `email-auth`, `web-app`, `day-plan` are merged and still on GitHub; you may delete them.

## Open work

- `BACKLOG.md`: new under "Found while working": a wake after 11:30 nulls the day; the 8 day knobs in the prompt's rule list. Older: TLS, mail queue, web follow-ups, generic connections route resets `status`, error logs, LLM wind-down vs the 60-minute rule, `CORS_ORIGINS` port range.
