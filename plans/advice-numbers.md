# Plan: advice numbers and the second caffeine time (prompt-8)

_Status: frozen 2026-12-18._ Branch `advice-numbers`, from `origin/main` (has PR #26: prompt-7, `recap.worst`, `advice_deadline`). Asked by the user, 2026-12-18: "there is work to be done to analyze why claude haiku keep giving wrong or not full recommendations". After the investigation: "Yes, build the fix".

## Goal

1. **Good advice is dropped for its numbers.** prompt-7 says an advice `text` may hold "a finding's own numbers". The prompt shows each finding's "Suggested action" line (`recommendation`). But `advice._numbers` accepts only `param_low` / `param_high`, which the prompt never shows. 23 of the 76 citable findings have a Suggested-action number it refuses. The natural answer to the worst line `sleep` is "a 10 to 20 minute nap, under 30 minutes" (F055): dropped, so `advice_answered_worst` is false. The real prompt-7 run lost one item to `advice_numbers`. Why it matters: the check throws away the items the worst-line rule asks for.
2. **A second "last coffee" time.** caffeine 13:30 "Have your last coffee at 13:30." passes while `caffeine_cutoff_local` is 14:35. The real run showed "last coffee at 13:30" next to a 14:30 cutoff. Why it matters: two different stop times on one screen. The person can't tell which one is real.

**Done when** G1–G5 pass, each seen failing first. The moved pins pass. `make test-full`, `vet`, `lint`, `build` pass. Whether Claude now answers the worst line is shown only by `engine.advice_answered_worst` and `advice_checks` in the user's own real run (paid; agents never run it). A green build does not prove it.

## Design

### 1. Numbers (`advice._numbers`, `prompt.answer_rules`)

**Check.** A non-clock number in an item's `text` is allowed when it is written in a recap line the item cites, or in the `recommendation` of a finding it cites. Clocks are stripped first, the same as for lines now. `param_low` / `param_high` no longer count. Digits and number words (`checks.NUMBER_WORDS`) count the same way in the item, the lines and the recommendation. One helper, `_said(text) -> list[float]`, does this (clocks stripped, then digits plus words). A cited finding with an empty recommendation adds nothing (`_empty`); `_cites` already fails it. The clock rule does not change.

Why the Suggested action: the prompt shows it. `_stored` shows it to the person as the item's research reason. So every number in kept advice can be seen in a reason next to it. Why drop the params: the prompt never shows them. Some are in no reason text either (F006 13.2: its recommendation says 13; F030 1 lux; F075 15.84; F079 4). Keeping them makes the check wider than the prompt says.

**Worked-out numbers are forbidden, by the prompt; the check stays as it is.** "70 minutes less than usual" is 440 − 370. To allow it, the check would have to accept sums or differences of a cited line's numbers. A line has about 6 numbers, so dozens of new numbers would pass, most of them meaningless. Model arithmetic is also what the check guards against. If the difference is wanted, code should print it in the recap line (BACKLOG). **Numbers between two given numbers are forbidden too**: "a 15 minute nap" for "10 to 20". Exact copying keeps the rule one sentence long and testable.

**Prompt.** The last advice line keeps its first two sentences. Its last sentence becomes two (`prompt.answer_rules`; the test copy is `test_llm_prompt3.ADVICE_AFTER`):

```
Its `text` has no clock time but its own, one of the plan's five times, or one in a line it cites. Every other number in its `text`, in digits or words ("two"), is written in a recap line it cites or in the "Suggested action" line of a finding it cites: copy it as written there, and never work one out (a difference, a sum, a rounded value) or pick one between two numbers given there.
```

### 2. One caffeine time (`advice.check_item`, `prompt._advice_rules`)

New item check `advice_caffeine_time`. It fails a `caffeine` item whose `text` (finding ids stripped) names its own `at_local` clock, unless that clock is `caffeine_cutoff_local`'s. It runs inside `if t is not None:`, after `advice_deadline`.

Why this narrow rule: `_numbers` already allows only three kinds of clocks: the item's own, a plan time, or one from a cited line. A "stop" time that is the item's own clock is the real-run case. The cutoff itself is fine (`advice_deadline` puts it at the cutoff). A clock from a cited line is context ("before your 09:30 meeting", G3 of `plans/advice-fixes.md`). Why no word list ("last", "final"): it would drop good items, like G1e "your last should be about 9 hours before bed" (that is the cutoff). The cost: a caffeine item that names its own time at a non-cutoff time is dropped even when harmless (G3d). The prompt says so. Caffeine only: the run showed it there, and the workout cutoff means "finish by", where an earlier finish does not contradict it.

Prompt: one line, always, right after `DEADLINE_RULE` (`prompt.CAFFEINE_TIME_RULE`). It says exactly what the check does, no wider:

```
- A `caffeine` item's `text` names its own `at_local` time only if that time is `caffeine_cutoff_local`.
```

### 3. prompt-8

`planner.PROMPT_VERSION = "prompt-8"`. Only the two changes above. `TASK`, `OUTPUT_SHAPE`, `WORST_RULE`, `DEADLINE_RULE` and every other rule line stay byte for byte. No schema change (`claude_planner.SCHEMA`), no migration, no `data/research` change. The re-plan hash (`runner.read_day_inputs`) has no version, so shipping re-plans no one and makes no paid call. The prompt grows by one line and about 40 words.

### Order of work

Gates and moved pins (one commit, seen failing) → `_said`, `_numbers` → `advice_caffeine_time` → prompt-8 (advice line, `CAFFEINE_TIME_RULE`, version) → remake `web/tests/fixtures/advice-plan.json` through `make_plan` (only `engine.prompt_version` should change: its 3 items pass both new rules) → docs: `docs/project.md` Stack (prompt-8, what an advice number may be), `README.md` line naming prompt-7, `BACKLOG.md`, `handoff.md`.

## Invariants this keeps

- A re-plan inserts a new row; plans are never overwritten. Shipping prompt-8 makes no new rows (no version in the hash). Already held: `test_advice_runner.test_g7_hash` pins the hash to exactly its four keys (`busy`, `last_night`, `prep_minutes`, `timezone`), so adding a version to `read_day_inputs` fails it. No new gate.
- A person whose `settings.ai_advice` is not missing or `true` is never sent. The prompt holds recap lines, never a per-night table: unchanged.
- Model text shows only as plain text: no web code changes.
- Worker logs: the same 3 keys (`model_stop_reason`, `reasons_dropped`, `advice_answered_worst`). New check names go only into `engine.advice_checks`.
- A missing value stays null: an empty recommendation adds no number. It is never read as 0.

## Gates

New file `worker/tests/test_advice_numbers.py`, unit, no database. `REAL` = `research.load_research(<repo>/data/research)` (138 rows; the 17-row fixture has no F055). The context is `test_advice.ctx()`'s person (plan 05:00, wake 07:45, cutoff 14:35, bed 23:35, busy 09:30–10:00), with `research=REAL` (`dataclasses.replace`). `S` = recap why `sleep`.

| # | Asserts |
|---|---|
| G1 | One list of `check_item(...)["failed"]` for 10 items (`E` = 2026-12-15) equals exactly: a nap 13:00 "After your short night, take a 10 to 20 minute nap and keep it under 30 minutes." (S, F055) `[]`; b nap 13:00 "Take a 15 minute nap after lunch." (S, F055) `["advice_numbers"]`; c nap 13:00 "You slept 70 minutes less than usual, so take a short nap after lunch." (S, F055) `["advice_numbers"]`; d light 07:45 "Get 15 to 30 minutes of outdoor light soon after waking." (S, F116) `["advice_numbers"]`; e caffeine 07:45 "Have your coffee early; your last should be about 9 hours before bed." (S, F005) `[]`; f caffeine 14:35 "Make today's last coffee by 14:35, about 107 mg." (F005) `[]`; g nap 13:00 "Take a 20 minute nap after lunch to make up for the short night." (S, F055) `[]`; h caffeine 07:45 "Have your coffee early and keep any nap under 30 minutes." (F005) `["advice_numbers"]`; i caffeine 07:45 "Take any pre-workout caffeine at least 13.2 hours before bed." (F006) `["advice_numbers"]`; j light 07:45 "Get outside into daylight soon after you wake." (S, F118) `[]`. 5 empty lists. Before: a, e, f, i differ (a, e, f fail numbers; i passes). |
| G2 | The 76 citable findings of `REAL` (`recommendation` not empty, factor not in `BLOCKED_FACTORS`): the count is 76. For each one, an item light 07:45, `text` = its recommendation, `why` = that finding only. The number of items whose `failed` holds `advice_numbers` is 0 (before: 23, per the investigation; the builder records the real count). The number holding `advice_shape` or `advice_cites` is 0. The same 76 with " Do it 997 times." added: the count holding `advice_numbers` is 76. The 76 is asserted. If the real citable count is not 76, stop: plan defect, fix the plan, re-grade. The "before" count of `advice_numbers` failures is not asserted; the builder records it in the gate commit message and `handoff.md`. |
| G3 | Fixture research. One list equals exactly: a caffeine 13:30 "Have your last coffee at 13:30." (F005) `["advice_caffeine_time"]`; b caffeine 14:35 "Last coffee by 14:35." (F005) `[]`; c `GOOD_2` `[]`; d caffeine 09:00 "Have a coffee at 09:00, before your 09:30 meeting." (busy_today, F005) `["advice_caffeine_time"]`; e light 07:45 "Step outside at 07:45." (S) `[]`; f caffeine 08:00 "Make today's last coffee by 14:35." (F005) `["advice_deadline"]`. Before: a and d are `[]`. |
| G4 | `planner.PROMPT_VERSION == "prompt-8"`. The test file holds the rule line above as a literal string (`CAFFEINE_TIME_RULE`, like `test_recap.DEADLINE_RULE`); it never imports `prompt.CAFFEINE_TIME_RULE`, so before the work it fails on a missing line, not an `AttributeError`. In each of 3 prompts (`test_recap.build()`, the calm recap, `recap=[]`): that literal appears once, on the line right after `test_recap.DEADLINE_RULE`. `"a finding's own numbers"` appears 0 times. `"Suggested action\" line of a finding it cites"` appears once. In `build()`'s rules section, the lines starting with `- ` are 14 (prompt-7: 13; the builder confirms 13 when it is seen failing). |
| G5 | `planner.make_plan` with `research=REAL`, `rx` facts, recap and `rx.blocks()`; the proposal is `rx.code_plan()` plus the items (as `test_advice.answer`). FakePlanner items [G1a, `GOOD_2`, G3a]. First it asserts `engine.kind == "llm"` and `engine.fallback_reason is None` under `REAL`. This precondition passes before the work; if it does not, stop: plan defect, re-grade. So the gate fails only on the advice fields below: `advice_checks` failed lists are `[[], [], ["advice_caffeine_time"]]`. Kept categories are `["nap", "caffeine"]`. `engine.advice_answered_worst` is `True`, `engine.prompt_version` is `"prompt-8"`, `engine_version` is `"llm-fake-prompt-8"`. The nap's stored why texts are the `sleep` line and F055's recommendation, and the nap text's non-clock numbers {10, 20, 30} are all among the numbers in those texts. `set(log)` has the same 3 keys. Before: kept `["caffeine", "caffeine"]`, answered `False`. |

**Moved, not relaxed** (same commit as the gates): the `prompt-7` pins become `prompt-8` (`test_llm_prompt3.py` Q1, `test_recap.py` `test_g2_prompt_6` and `test_af_g2_prompt_7_worst_lines`, `test_day_plan.py`, `test_reason_text.py` R7, `test_advice.py` G6 `llm-fake-prompt-8`, `test_checks_flow.py`, `test_web_plan_fixture.py` G6). `test_llm_prompt3.ADVICE_AFTER` becomes the new last two sentences (Q6, Q9 unchanged otherwise). If any other existing test turns out to rely on a param number in advice text, that is a plan defect: stop, fix the plan, re-grade.

## Assumptions

- A1. Numbers are copied exactly. A number between two given ones fails (G1b).
- A2. Worked-out numbers stay refused. The prompt forbids them plainly (G1c).
- A3. A finding's allowed numbers are those in its recommendation only, not its params (G1i).
- A4. Number words in a recommendation count like digits, as they already do in the item.
- A5. `advice_caffeine_time` covers clocks only. A clockless "have your last coffee now" at 13:30 is not caught (BACKLOG). Caffeine only, not exercise.
- A6. A harmless caffeine item that names its own non-cutoff time is dropped (G3d). The prompt tells the model.
- A7. No cost change: one more prompt line, no default changes, no paid call by agents.

## Out of scope

To `BACKLOG.md`, "Found while working":
- Print the difference from usual in the recap line ("70 min less"), so advice can cite it.
- Catch a clockless "last coffee" before the cutoff; the same rule for exercise.
- Still open from before: store each dropped item's category (never its text); retry when the worst line is missed (paid); cut the research list in the prompt.
- `scripts/prompt_size_test.py` lives only on branch `prompt-size-test`. It measures prompt size and is not touched here. It calls `build_prompt`, so after a rebase it measures prompt-8, which is about one line longer.
- New research findings (for daylight, for example). F116 and F118 already support it; new rows need real sources.

## Open questions

None that block. Nothing here hits "Stop and ask": no dependency, no schema, no data change, no invariant change, no paid call. A1–A6 are small choices; the user can see them in the pull request.

## Review

1. **medium** — Gates, G4. It reads `prompt.CAFFEINE_TIME_RULE`. Before the work that name does not exist, so the gate fails with an `AttributeError`, not for missing behavior (AGENTS.md "Tests first"). The repo's pattern is a literal copy of the rule line inside the test (`test_recap.DEADLINE_RULE`). Fix: G4 holds the exact line as a string in the test file, and never imports the new name.
2. **low** — Invariants, "Shipping prompt-8 makes no new rows (no version in the hash)". No gate holds it. A later edit that puts `PROMPT_VERSION` into `runner.read_day_inputs` would re-plan everyone and make paid calls, and nothing would fail. Fix: add one assertion to G4 that `inputs_hash` is the same for `PROMPT_VERSION` "prompt-7" and "prompt-8" (it passes before the work; say so, as a guard, not a gate), or drop the claim from the plan.
3. **low** — Gates, G5. It runs `make_plan` with `research=REAL`, but the fake plan's reasons (`lf.proposal()`) were built against the 17-row fixture. The plan does not say the 9 plan checks still pass under `REAL`. If one fails, the plan falls back to rules and there is no advice, so "Before: kept `["caffeine", "caffeine"]`" would fail for the wrong reason. Fix: say in G5 that the builder first shows `engine.kind == "llm"` under `REAL` before the new asserts, and that they fail only on the advice fields.
4. **low** — Gates, G2. "Before: 23" and "76" are counts taken from the investigation, not from a run. If the real count differs, the gate does not say whether that is a plan defect. Fix: say that the builder records the 76 and the "before" count in the gate commit, and that a different citable count (not 76) stops the build and sends the plan back to be re-graded.

## Decisions

1. Applied. Checked: `prompt.CAFFEINE_TIME_RULE` does not exist yet, and `test_recap.py` keeps `DEADLINE_RULE` as a literal copy. G4 now holds the rule as a literal in the test and never imports the new name.
2. Applied another way. The claim is already held: `test_advice_runner.test_g7_hash` pins `inputs_hash` to the SHA-256 of exactly `busy`, `last_night`, `prep_minutes`, `timezone`, so a version key in `read_day_inputs` fails it. The invariant line now names that test. No new assertion (it would pass before the work, so it is no gate).
3. Applied. G5 now asserts `engine.kind == "llm"` and `fallback_reason is None` under `REAL` first, passing before the work, with a stop if it does not. Correction: G5's proposal is `rx.code_plan()` (as `test_advice.answer`), not `lf.proposal()`; the plan now names it.
4. Applied. G2 asserts 76; a different citable count stops the build as a plan defect for re-grade. The "before" count is recorded in the gate commit message and `handoff.md`, not asserted.
