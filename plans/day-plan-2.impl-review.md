# Build review: day-plan phase 2 (branch `day-plan-2`)

## Gates
No findings. `git diff dfe876b HEAD` on `test_day_plan.py`, `test_day_runner.py`, `day_fixtures.py` and `migrate_0009_test.go` is empty (b60aa6b put the file back byte for byte; the moved test lives in `test_rules_day_knobs.py`). Other old tests changed only for rules-2 / prompt-5 values, in the gates commit and in `0281e9e` (`test_r7_prompt4` 4 to 12, asserts the real count). No gate skipped or loosened.

## Plan
1. **Medium** - `worker/sleepworker/prompt.py` (REASON_TEXT_RULE and the rules block; no wake-band line anywhere). Q6 makes `times_within_rules` fail an LLM wake that is later than `target_wake` on a meeting morning, but the prompt never tells Claude that. A Claude plan that keeps the usual wake fails the check and the rule plan is stored, after a paid call, and up to 6 times a night on every meeting morning (Q8 cost bought plans, not fallbacks). Already in `BACKLOG.md`. Smallest fix: one rule line in the prompt ("wake within 60 minutes of `target_wake_minutes_after_6pm`, and no later than it when `first_commitment_minutes_after_6pm` is set"), as prompt-6 or folded into prompt-5 before release.
2. **Low** - `worker/sleepworker/runner.py:_bedtime`, `plan_schedule.py:due_night`. With only `skipped` rows, no recommendation exists, `bedtime` is `None`, and the "not after bedtime" rule does not apply: a person with `not_enough_nights` can re-plan (up to 6) late into the evening. Harmless (no paid call on a skipped run), but it breaks "not after bedtime" in Q7. Fix: when `bedtime` is `None`, stop re-planning at local 24:00, or note it as accepted in the plan.
3. **Low** - `worker/sleepworker/day_plan.py` / `day_checks.py` (`in_order`). A wake after 11:30 puts `lunch_by` before wake, so the whole day is `null`. Known, in `BACKLOG.md`. Fix: `lunch = max(lunch, wake)` or drop the lunch item when it would precede wake.
4. **Low** - `docs/gotchas.md` diff. The rewritten `AGENTS.md` unlink entry is unrelated to phase 2 (drive-by edit). Fix: drop that hunk from this PR, or state it in the PR body.
5. **Low** - `worker/sleepworker/prompt.py`, `REASON_TEXT_RULE` last two lines. Continuation lines are indented 17 spaces, the others 20; style drift. Fix: align them.

## Security
No findings. Log line gains only `replan` (bool). No hash, block time, token or ID logged. `why` calendar entries hold `start_utc` and `end_utc` only, and `day_checks.shape` rejects any other key. The prompt gets two numbers from the calendar (Q9), no titles. No migration touches secrets; 0009 adds a nullable text column to `plan_runs` (cascade unchanged).

## Money
No findings beyond item 1. `PLANNER` still defaults to `none`; model and token limit are unchanged. Tests use fakes. Re-plan cap of 6 `ok`+`skipped` per night and 30-minute spacing are enforced in `due_night`; a null hash counts as unchanged (A6, A8), so deploy makes no paid call.

## Rules
No findings. No new dependency. Pure modules stay pure; the day is added by the runner after `make_plan` (so web fixture W5 holds). `rules-2.toml` keeps every rules-1 value and adds the 8 knobs, all `user_choice`. Invariants untouched (re-plan inserts a new row; old rows untouched; null stays null: `last_night_total_sleep_minutes` is omitted from `why` when missing).

## Decisions

1. **Applied.** Checked `prompt.answer_rules`: no line names the wake band, so a Claude plan could keep the usual wake on a meeting morning and fall back after a paid call. `prompt._wake_rule` adds one line, only when `target_wake_minutes_after_6pm` is set: at most `llm_max_wake_shift_minutes` (60) from the target wake, and no later than it when it is earlier than the usual wake. Folded into prompt-5 (not yet released). Tested in `worker/tests/test_prompt_wake_line.py` (the line, and 06:45/07:45 pass, 06:44/07:46 fail on the check). The `BACKLOG.md` entry is gone.
2. **Rejected.** With only `skipped` runs there is no plan, so no bedtime to stop at. A skipped run makes no model call and stores no plan, the cap of 6 still holds, and at local midnight the candidate night moves on. Nothing a person sees changes.
3. **Rejected for now.** Whether a late riser gets lunch at wake, no lunch item, or a null day is a product choice the plan does not settle. It stays in `BACKLOG.md` and is named in the PR.
4. **Applied another way.** The gotcha entry is kept: the sandbox left `.claude/skills/triage/SKILL.md` at its old text when this branch was cut (the same cause as the `AGENTS.md` entry). The PR body names it.
5. **Applied.** `REASON_TEXT_RULE` continuation lines aligned at 20 spaces; the text is unchanged.
