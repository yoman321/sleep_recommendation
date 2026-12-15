# Plan: check the numbers in a plan's reason texts

_Status: **picked by the user 2026-12-15 (U1: A, drop; U2: yes, prompt-4); being graded.** Written 2026-12-15 on branch `reason-text-check`, from `main` at 407d4ff. Worker only (`worker/sleepworker`, `worker/tests`)._

## Goal

`BACKLOG.md`, "Found while working", last item: an LLM plan's reason `text` is never checked against the plan's values. Decide whether to check it, and if so, build the check.

**Done when** the user has picked U1 and U2, the gates below pass, and `make test-full`, `make vet`, `make lint`, `make build` pass.

## The real case (2026-12-15)

The first real Claude plan on `sleep_planner` (night 2026-12-16, `llm-claude-haiku-5-5-prompt-3`) passed all 9 checks. One of its 14 reasons (from the `handoff.md` of commit a951d14):

```json
{"about": "wind_down_start_local", "source": "rule", "rule": "wind_down_minutes_before_bedtime",
 "text": "Wind-down starts three hours before the target bedtime, as the rule sets"}
```

The plan's times: bed 00:30, wind-down 21:30. So the text is true about the plan (3 hours), but false about the rule it cites: `wind_down_minutes_before_bedtime` is 60 in `rules-1`. The 3 hours come from F028 ("Dim the lights for at least the last 3 hours before bedtime"), which the plan also cites.

What this shows, read against the code:

1. **No check reads a reason's `text`** except `wording` (banned words). `reasons_cited` checks the `rule` name, the `fact` and `value`, and the `finding_id`. Never the sentence.
2. **The number is a word.** `explanation_matches` reads only digits (`_NUMBER` = `\d+(?:\.\d+)?`). Run on this text, a digits-only check finds nothing and passes. So "check as `explanation_matches` does" would **not** catch the real case. A useful check must read number words too.
3. **The model could not know the value.** prompt-3 lists the rule names a `rule` reason may cite, but on purpose never shows their values (`plans/llm-prompt-3.md`, Design: "rule values are not shown"). Asked to explain a rule it cannot see, the model filled in the nearest number in view (F028's 3 hours). So the root cause is in the prompt, and a check alone only catches it after the fact.

## Options

### U1. What happens to a reason whose text has a wrong number?

| | Option | What the user sees | Cost |
| --- | --- | --- | --- |
| A | **Drop that reason** (as a bad tip is dropped today). The plan is kept; only the bad sentence goes. | The LLM plan, its tips, and every reason but the bad one. In the real case: the F028 reason ("dim the lights 3 hours before bed") stays and explains 21:30. | Small. A true sentence that the check misreads is lost, nothing else. |
| B | **Reject the plan**: a 10th check, `reason_numbers`. Any bad reason fails the whole LLM plan; the rule plan is stored (`fallback_reason` `check_failed`). | A rule plan that evening: no LLM times, no tips. | Large. One sentence throws away a plan whose times passed every check, and the ~1.1 cents spent. Any misread true sentence does the same. |
| C | **Flag only**: store the result in `engine`, keep every reason. | The wrong sentence, as today. | None, but nothing changes for the reader. |
| D | **Accept it**: no check. Close the backlog item. | As today. | None. |

**Recommended: A (drop).** A false sentence is worse than a missing one, and dropping it costs almost nothing. B punishes the whole plan for one sentence, and the check has known false fails (see "Limits"), so B would turn some good plans into rule plans. C and D leave the wrong sentence in front of the reader.

### U2. Also tell the model (prompt-4)?

**Recommended: yes.** Show each rule's value next to its name on the existing rule line, and add one line saying what numbers a reason text may hold. This fixes the cause (point 3 above); the check then catches what slips through. It costs about 40 more prompt tokens (well under 0.01 cents a call) and changes `PROMPT_VERSION` to `prompt-4`, so `engine_version` becomes `llm-claude-haiku-5-5-prompt-4`.

Without it, the check works the same, but the model keeps guessing rule values it cannot see, and those reasons keep getting dropped. It would also break prompt-3's invariant 1 ("the prompt offers exactly what the checks accept").

The rest of this plan is written for **A + yes**. "Other picks" at the end says what changes for B, C, D or no prompt change.

## Scope

In:

- `checks.py`: a pure function `check_reason(reason, plan, ctx) -> str` (`passed`, `failed` or `not_checked`). It is **not** one of the 9 checks; `NAMES` and `run_checks` do not change.
- `planner.py`: after the 9 checks pass, run `check_reason` on each reason, drop the failed ones, store the results in `engine.reason_checks`. `PROMPT_VERSION` = `prompt-4`.
- `prompt.py`: the rule line shows values; one new line for reason texts.
- The `plan attempt` log line gains `reasons_dropped` (a count), through `make_plan`'s `log` dict, which `runner._store` already merges into that line. `runner.py` does not change.
- Tests in `worker/tests/`. `README.md` only if it names the prompt version (it does not today; checked by grep).

Out:

- **`research` reasons.** Their text paraphrases a finding's free text, which holds many numbers (`F005`: "about 107 mg", "8.8 hours", "about 9 hours"; 38 of the 138 real recommendations have digits). An allowed set built from all of that would be large and catch little. `not_checked`. To `BACKLOG.md`.
- **Number words in `explanation`.** `explanation_matches` stays digits only, unchanged. The same gap exists there ("three hours" in the explanation passes). To `BACKLOG.md`.
- **Whether the plan follows the rule it cites.** The real plan's wind-down is 3 hours before bed while it cites a 60-minute rule. No check ties `wind_down_start_local` to `wind_down_minutes_before_bedtime` for an LLM plan (`times_within_rules` checks caffeine, workout, hours in bed, wake shift only). Whether it should is a product question. To `BACKLOG.md`.
- The 9 checks, the tip checks, the rule plan, `rules-1.toml`: unchanged.
- The gateway: `plan` is stored as JSON; a new `engine` key needs no Go change.

## Design

### Reading numbers in a reason's text

In this order, on `reason["text"]`:

1. **Clock times**: `checks._CLOCK` (`\b(\d{1,2}):(\d{2})\b`), each made `HH:MM`, then cut out of the text (as `explanation_matches` does).
2. **Digits**: `checks._NUMBER` on what is left, each as a float.
3. **Number words**, whole word, any case: `two` to `twenty`, `thirty`, `forty`, `fifty`, `sixty`, `ninety`, as their values. Not `one` (it is far more often a pronoun: "one of your nights") and not `a`/`an`/`half` ("an hour", "half an hour" pass unread). A new constant `NUMBER_WORDS` in `checks.py`.

### What a reason's text may hold

| `source` | Allowed clock times | Allowed numbers |
| --- | --- | --- |
| `rule` | the plan's five times as `HH:MM` | the knob's value `v`; if the knob name has `_minutes`, also `v / 60`; if it has `_hours`, also `v * 60`. A knob whose value is not a number (`banned_words`) allows none. |
| `your_nights` | the plan's five times; and, when `fact` is `usual_wake_minutes_after_6pm`, the reason's `value` as a clock (`rule_plan.local_time(any date, value)[11:16]`) | the reason's own `value`; every non-null value in `ctx.facts`; `sleep_need_hours`; and `facts.WINDOW_DAYS` (28) |
| `research` | — | — (`not_checked`) |

Numbers are compared as floats, exactly, like `explanation_matches`. A reason passes when every clock and every number it holds is allowed. A reason with no numbers passes.

Why each allowance:

- Unit pairs: the rule plan writes the 60-minute rule as "an hour"; a model may write "60 minutes" or "1 hour". All three must pass. The real "three hours" (3) is not 60 or 1: it fails.
- Other facts and 28 in `your_nights`: the rule plan's own wake reason is "Your usual wake time over 18 usable nights in the last 28 days is 08:40." It cites `usual_wake_minutes_after_6pm` but holds another fact (18) and the window (28). The rule plan's reasons must pass (invariant 3).
- The usual wake as a clock: an LLM plan may move wake up to 60 minutes from the usual wake (`llm_max_wake_shift_minutes`). "Your usual wake time is 08:46" is then true but not a plan time.

`check_reason(reason, plan, ctx)` reads `ctx.rules` (knob values), `ctx.facts`, and the plan's five times and `sleep_need_hours`. It is only called on a plan that passed all 9 checks, so the shape is known good.

### Flow (`planner.make_plan`)

Unchanged up to `checks.all_passed(llm_checks)`. Then, only on that path:

```python
reason_checks = [{"about": r["about"], "source": r["source"], "result": checks.check_reason(r, proposal, ctx)}
                 for r in proposal["reasons"]]
proposal["reasons"] = [r for r, c in zip(proposal["reasons"], reason_checks) if c["result"] != "failed"]
```

`engine` gains `reason_checks`: that list on an LLM plan; `null` on every rule plan (no model, model error, check failed). A rule plan's reasons are the template's and are never dropped (gate R2 holds them to the check instead).

The 9 checks run on the reasons as the model gave them, and `engine.checks` / `engine.llm_checks` record that. Dropping a reason after cannot make a stored plan wrong: a dropped `rule` reason adds nothing any check uses; a dropped `your_nights` reason's `fact` and `value` already passed `reasons_cited`, so a number the explanation took from it is still a true fact.

`make_plan`'s returned `log` gains `reasons_dropped`, the count of `failed`, on an LLM plan only; it is absent on a rule plan (as `model_stop_reason` is absent when no model was asked). `runner._store` already merges `out["log"]` into the `plan attempt` line, so the runner does not change. A count only, never text (`AGENTS.md`, logs).

### prompt-4 (`prompt.py`)

1. The rule line shows each value in parentheses after its name:

   ```text
   - A `rule` reason's `rule` is one of: `wind_down_minutes_before_bedtime` (60), `personal_sleep_need_min_rested_nights` (10), `min_usable_nights` (7), `llm_max_wake_shift_minutes` (60).
   ```

   Built from `rules.value(k)`, so a new rules file shows its own values. The backticked names after the lead-in are unchanged, so gate Q3 still holds as written.

2. One new line, right after the rule line, fixed text:

   ```text
   - In a `rule` or `your_nights` reason's `text`, numbers count whether written as digits or words ("three"). A `rule` reason's only number is its rule's value, in its own unit or turned into hours or minutes ("an hour" for 60 minutes). A `your_nights` reason's numbers are values under "Tonight's facts", `sleep_need_hours`, or the 28 days the facts look back. A clock time in either is one of the plan's five times, or the usual wake time.
   ```

`PROMPT_VERSION` = `prompt-4`. Every other line of prompt-3 stays word for word.

## Invariants

1. A stored LLM plan holds no `rule` or `your_nights` reason whose text has a number or clock time outside its allowed set (table above).
2. Reasons are only ever removed, never changed or reordered. A `passed` or `not_checked` reason is always kept.
3. The rule plan's own reasons pass `check_reason` (with and without a personal sleep need).
4. The 9 checks, their order and their results are unchanged; `engine.checks` still has 9 entries.
5. `engine.reason_checks` is a list on an LLM plan and `null` on a rule plan. It and the log hold names and results only, never reason text.
6. The prompt offers what the check accepts: every rule name on the rule line shows its `rules.value`.
7. Tests never call the network.

## Gates (for "Write the gates")

`pytest`, in a new `worker/tests/test_reason_text.py`, on `plan_fixtures.py` and the research fixture (Toronto, night 2026-12-15: bed 00:30, wake 08:40, wind-down 23:30). No database.

| # | Gate | Asserts | Inv. |
| --- | --- | --- | --- |
| R1 | **The real case** | Start from the P3 proposal (`llm_fakes`, the fixture rule plan). Move wind-down to `2026-12-14T21:30` (3 h before bed, as the real plan; its explanation clock moves with it). Set the `rule` reason's text to the real one, word for word: "Wind-down starts three hours before the target bedtime, as the rule sets". Through `make_plan` with a fake planner: `engine.kind` `llm`; `engine.checks` 9 entries, all `passed`; the stored `reasons` has one fewer entry than the proposal, has no `rule` reason, and still has the F028 reason; `engine.reason_checks` has exactly one `failed`, the `rule` / `wind_down_start_local` entry. | 1, 2, 4 |
| R2 | Rule plan passes | Fixture facts, no ratings (F042 reason) and with 10 rested ratings (personal need reason): `check_reason` on each reason of the rule plan → `passed` for `rule` and `your_nights`, `not_checked` for `research`. | 3 |
| R3 | Rule texts | `rule` `wind_down_minutes_before_bedtime` (60) on the fixture plan. Pass: "Start winding down an hour before bed.", "60 minutes before bed", "1 hour before bed", "Start at 23:30." Fail: "two hours before bed", "90 minutes before bed", "Start at 21:00.", "THREE hours". `min_usable_nights` (7): "at least 7 nights" and "at least seven nights" pass, "at least ten nights" fails. `banned_words`: "no words" passes, "13 words" fails. | 1 |
| R4 | `your_nights` texts | The rule plan's wake reason text passes. With the plan's wake moved to `2026-12-15T09:30` (its explanation clock moved too; 50 minutes from the usual 08:40, so all 9 checks still pass), "Your usual wake time is 08:40." still passes (usual-wake clock). "Your usual wake time is 09:00." fails. `usual_minutes_to_fall_asleep` reason: "about 10 minutes" passes, "about twenty minutes" and "about 25 minutes" fail. | 1 |
| R5 | Research never checked | A `research` reason with "seventeen hours, 99 mg, at 03:00" → `not_checked`, kept in the stored plan. | 2 |
| R6 | Where `reason_checks` is null | Through `make_plan`: `NoModel` → `engine.reason_checks` `None`; a fake raising an error → `None`; the R1 proposal with caffeine at `2026-12-14T23:00` (fails `times_within_rules`) → rule plan, `None`, and the stored reasons are the rule plan's, all of them. | 5 |
| R7 | prompt-4 | `planner.PROMPT_VERSION == "prompt-4"`. On the fixture prompt: the rule line's text after its lead-in is exactly `` `name` (value) `` per user-choice knob (minus `banned_words`), joined by `, `, then `.`; each value is `rules.value(name)`. The reason-text line follows the rule line, word for word as in Design. | 6 |
| R8 | Log | Through `make_plan`: the R1 fake → `out["log"]["reasons_dropped"] == 1`, and no value in `out["log"]` or in `engine.reason_checks` contains the word `three` or the R1 text. The P3 proposal unchanged → `0`. `NoModel` → no `reasons_dropped` key. | 5 |

Changed on purpose (not relaxed): `test_llm_prompt3.py` Q1 and `test_llm_tips.py` line 210 (`prompt-3` → `prompt-4`); `test_checks_flow.py` line 159 and `test_llm_tips.py` line 158 (`llm-fake-prompt-3` → `llm-fake-prompt-4`). Every other existing gate is a regression guard and stays as it is.

Expected failures before the build: R1 to R6 on `AttributeError: module 'sleepworker.checks' has no attribute 'check_reason'` or on the missing `reason_checks` key; R7 on `'prompt-3' == 'prompt-4'`; R8 on the missing `reasons_dropped` field. A gate that passes before the build is a plan defect.

## Assumptions

- **A1. "one" is not read as a number.** "Wind-down starts one hour before bed" passes for any rule. The pronoun use is far more common in plain sentences.
- **A2. Known false fails are accepted under A.** "over the past four weeks" (4) and "half the nights" pass or fail by accident of the list; a true sentence with a number outside the table is dropped. Under A that costs one sentence.
- **A3. Only digits and the listed words are read.** "a dozen", "several", "a few hours" are not.
- **A4. The real reason text is taken from the a951d14 handoff, not read from `sleep_planner`.** Agents do not read the user's real data for tests.

## Other picks

- **B (reject):** `reason_numbers` becomes check 10 in `NAMES`, after `explanation_matches`, needing `shape`. No dropping, no `engine.reason_checks`. Every `NAMES` list and "9 checks" in tests and docstrings change. R1: rule plan, `fallback_reason` `check_failed`, `llm_checks` `reason_numbers` `failed`. R8 goes.
- **C (flag):** as A, but no reason is removed. R1: the stored reasons are all of the proposal's.
- **D (accept):** no code. The backlog item is closed with the reason. This plan is kept as the record.
- **No prompt change:** R7 goes, `PROMPT_VERSION` stays `prompt-3`, invariant 6 goes.

## Review

_Not graded yet._

## Decisions

| # | Question | Answer |
| --- | --- | --- |
| U1 | What happens to a reason whose text has a wrong number? | **A: drop that reason** (the user, 2026-12-15: "Drop that reason (Recommended)"). |
| U2 | Also tell the model (prompt-4)? | **Yes** (the user, 2026-12-15: "Yes, prompt-4 (Recommended)"). |
