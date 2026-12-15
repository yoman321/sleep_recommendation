# Plan: prompt-3 (tell Claude what it may cite), Haiku by default, room to think

_Status: **frozen 2026-12-15 by the user** ("ok freeze, grade, and build"; findings decided the same day, D5 and D6). Written 2026-12-15 by a Plan session, on branch `llm-planner-plan`, after `plans/llm-planner.md` (frozen, phases 1 and 2 built). Graded the same day ("Review", PR1 to PR6). The body below carries every finding's smallest fix, marked "(Review PRn)". **Done** (user, 2026-12-15): built and merged in PR #8._

## Goal

Two real calls on the test fixture (`handoff.md`, "First real call", "Second real call") showed that Claude's plan fails the checks because **the prompt never tells it what the checks accept**. This plan changes the prompt text so that an answer that does what the prompt says can pass every check. It also moves the default model to Haiku and gives the model more room to think.

**Done when** gates Q1 to Q9 pass, `make test-full`, `make vet`, `make lint`, `make build` pass, and (phase 2, needs the user) one Haiku call on the fixture passes all 9 checks.

## Decisions (the user, 2026-12-15)

| # | Question | Answer |
| --- | --- | --- |
| D1 | Default model when `PLANNER_MODEL` is not set? | **Haiku: `claude-haiku-5-5`.** Replaces `plans/llm-planner.md` L5 (Sonnet). Haiku passed 8 of 9 checks for about 0.6 cents; Sonnet passed 6 of 9 for about 4.5 cents. |
| D2 | Effort? | **Keep `high`.** No change to `output_config.effort`. A month of `high` on Haiku is about 20 cents; `medium` might save about 8 cents, and a failed check wastes the whole call. |
| D3 | `max_tokens`? | **Raise from 16000 to 32000.** Haiku used 10,276 output tokens on the 16-finding fixture; the real table has 138 findings. A cut-off answer (`stop_reason` `max_tokens`) is a rule plan. Unused room costs nothing. Changes the request field in `plans/llm-planner.md` L3. |
| D4 | Tips? | **No push for more tips.** Keep "Skip a tip rather than guess". Add only one line: a tip cites a finding that has a "Suggested action" line. Test tips on a real run, with real nights (phase 2). Widened by D5. |
| D5 | Review PR2: let the one tip line say more? | **Yes, a longer tip line** ("Yes, longer tip line"). Still one line, still no push for more tips: it names the blocked factors, the number rule and the cell rule, so a tip that follows it passes the tip checks. New gate Q9. |
| D6 | Review PR1, PR3, PR4, PR5, PR6? | **Apply all five smallest fixes** ("Apply all five"). |

`plans/llm-planner.md` stays frozen and is not edited. Where this plan and that one differ (L5, the `max_tokens` value in its Design and gate L3, the `prompt-2` text), this plan wins once it is frozen.

## What the real calls showed, and why (checked against the code)

All three failures come from the same gap: the checks accept a narrow set of names and numbers, and the prompt does not say which. Read from `worker/sleepworker/checks.py`, `prompt.py`, `rules/rules-1.toml`, and a prompt built from the test fixture (`plan_fixtures.py`, Toronto, night 2026-12-15).

### `reasons_cited` (Haiku and Sonnet)

`checks._reasons_cited` accepts:

- `your_nights`: `fact` must be a key of the facts dict (`facts.compute_facts`: `usable_nights_last_28_days`, `usual_wake_minutes_after_6pm`, `usual_minutes_to_fall_asleep`, `rested_nights_count`, `personal_sleep_need_hours`), its value not null, and `value` equal to it as a float.
- `rule`: `rule` must be a knob with `user_choice = true`: in `rules-1`, `wind_down_minutes_before_bedtime`, `personal_sleep_need_min_rested_nights`, `min_usable_nights`, `banned_words`, `llm_max_wake_shift_minutes`.
- `research`: `finding_id` must be an id in the table.

What the prompt says: only "`fact` and `value` (your_nights, the exact value given), or `rule` (rule)". Three gaps:

1. **Facts.** "Tonight's facts" lists 9 lines. Four of them (`evening_of`, `night`, `timezone`, `plan made at`) are not in the facts dict, so citing them fails. In the fixture `personal_sleep_need_hours` is `null`, so citing it fails too. The source is named `your_nights` and the CSV header is "Your recent nights", so a column of that table looks like a fact. Haiku cited `total_sleep_minutes` = 450, a column. This is the failure seen.
2. **Rules.** The prompt names no knob, so any `rule` reason is a guess. (The rule plan cites both the rule `wind_down_minutes_before_bedtime` and `F028` for the wind-down, `rule_plan.py` lines 101 to 103.) A likely cause of Sonnet's failure (not proven: the answer was not kept) (Review PR5).
3. **Research ids** are shown as `Finding F005 (...)`, so this gap is small. One line costs little.

### `explanation_matches` (Sonnet)

The check (`checks._explanation_matches`):

- Every `H:MM` or `HH:MM` in the text must be one of the plan's five times as `HH:MM`. "10:30 pm" is read as `10:30`, which is not `22:30`, so it fails.
- Every other number must be `sleep_need_hours`, the `value` of a `your_nights` reason, or `param_low` / `param_high` of a cited finding. **The prompt never shows `param_low` or `param_high`** (`prompt._finding_text` does not print them), so the model cannot know those numbers. A date (`2026-12-15` gives 2026, 12, 15), "60 minutes", "4 hours before bed" or "9 hours" all fail.

The prompt says only: "Every clock time and number in it must appear in the plan." Too loose for this check.

### `wording` (Sonnet)

The check fails on any of the 13 `banned_words` in `rules-1` (`diagnose`, ..., `causes`, `you have`), whole word, any case, in the explanation or any reason `text`. **The prompt never lists them.** It says "no diagnosis, no medical advice", which does not cover "causes", "treat" or "you have". And the research text in the prompt itself holds `apnea` (5 times), `diagnosis` (2), `diagnose`, `disease`, `disorder`, `you have` (counted on the fixture prompt), so the model can copy one in.

### No tips (both models)

Not a prompt fault on this data. The fixture's 18 usable nights are all the same (`total_sleep_minutes` 450, wake 880, `minutes_to_fall_asleep` 10, every other column empty). There is no pattern to point at, and the prompt says "Skip a tip rather than guess". Skipping is the right answer. Tips can only be judged on real nights (phase 2, D4).

One small real gap: a tip fails `tip_finding` when the finding has no `recommendation` or a blocked factor. The prompt shows the recommendation as "Suggested action: ..." only when there is one, but never says to cite only those. One line fixes that.

### Cost

From `claude-api` (cached 2026-11-03) and the two calls:

| | Sonnet 5.5 | Haiku 5.5 |
| --- | --- | --- |
| Price per million tokens, in / out | $2 / $10 | $0.10 / $0.50 (prompts up to 100K tokens) |
| Fixture call, tokens in / out | 12,688 / 1,958 | 12,688 / 10,276 |
| Cost of that call | about 4.5 cents | about 0.6 cents |
| Default effort if not sent | `high` | `medium` (we send `high`) |

Most of Haiku's cost is output (thinking): about 0.5 of the 0.6 cents. The real table (138 findings) roughly doubles the input, about 0.25 cents more. One call per person per evening: about 20 cents a month on Haiku at `high`.

## Scope

In:

- `prompt.py`: `prompt-3` (new section "## Rules for the answer", one tip line). `build_prompt` gains a required keyword `rules`.
- `planner.py`: `PROMPT_VERSION` = `prompt-3`.
- `runner.py`: pass `rules` to `build_prompt` (one call, line 266).
- `config.py`: `planner_model()` default `claude-haiku-5-5`.
- `claude_planner.py`: `max_tokens` 32000.
- `README.md`, `.env.example`: the default model.

Out:

- The 9 checks and the tip checks: unchanged. The prompt is fixed to match them, not the other way.
- Effort, `thinking`, `SCHEMA`, the other request fields: unchanged (D2).
- Showing `param_low` / `param_high` in the prompt. The explanation rule below forbids those numbers instead; smaller, and no research text changes.
- A tips push (D4). Streaming. Prompt caching.
- `AGENTS.md` Stack says `PLANNER_MODEL` (default `claude-sonnet-5-5`). That line becomes wrong. Agents never write `AGENTS.md`: the build session asks the user and changes it only on a yes.

## Design

### `prompt-3` (`prompt.py`)

`build_prompt(*, night, tz, plan_time, facts, nights_rows, research, legend, rules)`: `rules` is the loaded `rules.Rules`, required (no default, so no caller can leave the rules out by mistake).

The prompt keeps every part it has today, in the same order, word for word: `TASK`, "Tonight's facts", the CSV, the legend, the findings, `OUTPUT_SHAPE`. It adds one section **at the end**, after `OUTPUT_SHAPE`, built by a new function `answer_rules(facts, rules) -> str`:

```text
## Rules for the answer

These rules add to the answer shape above.

- A `your_nights` reason's `fact` is one of: `usable_nights_last_28_days`, `usual_wake_minutes_after_6pm`, `usual_minutes_to_fall_asleep`, `rested_nights_count`. Its `value` is that fact's number exactly as given under "Tonight's facts". Nothing else is a fact: not a column of the nights table, and not `evening_of`, `night`, `timezone` or `plan made at`.
- A `rule` reason's `rule` is one of: `wind_down_minutes_before_bedtime`, `personal_sleep_need_min_rested_nights`, `min_usable_nights`, `llm_max_wake_shift_minutes`.
- A `research` reason's `finding_id` is an id exactly as written under "Research findings", such as `F005`.
- In `explanation`, write each clock time as one of the plan's five times, `HH:MM` on a 24-hour clock (`22:30`, not `10:30 pm`). The only other numbers allowed are `sleep_need_hours` and the `value` of one of your `your_nights` reasons. No dates. Write "an hour", not "60 minutes". No finding ids in `explanation` (`F005` holds a number), and no other number, such as the 28 days the facts look back.
- Never use these words in `explanation`, in a reason's `text` or in a tip's `text`, even where a research finding uses them: `diagnose`, `diagnosis`, `disease`, `disorder`, `insomnia`, `apnea`, `cure`, `treat`, `treatment`, `prescribe`, `medication`, `causes`, `you have`.
- A tip cites only a finding that has a "Suggested action" line and whose factor is not `jet_lag`, `referral`, `shift_work` or `wearable_accuracy`. Its `text` has no number except a `value` from its own evidence. Evidence cells are never empty, and a `True` or `False` cell is cited as JSON `true` or `false`.
```

The text above is the fixture's case. What is built, line by line:

| Line | Fixed text | Built from |
| --- | --- | --- |
| facts | lead-in `` - A `your_nights` reason's `fact` is one of: `` and the two sentences after the list | the keys of `facts` whose value is not `None`, in dict order, each in backticks, joined by `, `, then `.` |
| rule | lead-in `` - A `rule` reason's `rule` is one of: `` | the knobs of `rules.knobs` with `rules.is_user_choice(k)` true, except `banned_words`, in file order, same format |
| opening | the line `These rules add to the answer shape above.` (Review PR6: `TASK` says the shape is "at the end") | — |
| research | all fixed | — |
| explanation | all fixed (its last sentence is Review PR1) | — |
| words | lead-in `` - Never use these words in `explanation`, in a reason's `text` or in a tip's `text`, even where a research finding uses them: `` | `rules.value("banned_words")`, in file order, same format |
| tip | lead-in `` - A tip cites only a finding that has a "Suggested action" line and whose factor is not `` and the two sentences after the list, fixed (Review PR2, D5) | `sorted(tips.TIP_BLOCKED_FACTORS)`, each in backticks, joined by `, ` with ` or ` before the last |

`banned_words` is left out of the rule list: it is a list of words, not a reason for a time. (Citing it would pass the check; the prompt just does not offer it.)

Why at the end, as a new section (its opening line points back to the answer shape, Review PR6): the old lines stay byte for byte, so gate L9's `TASK_TIPS` and `SHAPE_TIPS` asserts and P8 still hold. A model also reads the last part of a long prompt well, right before it answers.

The values themselves are not repeated in the rules section (they are under "Tonight's facts"), and rule values are not shown. Fewer numbers in the prompt, fewer numbers copied into the explanation.

What the prompt may hold (S5, L8, P8): this adds fact names, knob names and the banned words. All fixed text from the code and the rules file; nothing about the person.

### `PROMPT_VERSION` (`planner.py`)

`prompt-3`. An LLM plan's `engine_version` becomes `llm-claude-haiku-5-5-prompt-3` with the new default.

### Runner (`runner.py`)

`_make` passes `rules=setup.rules` to `build_prompt` (the same rules it already passes to `facts.compute_facts` and `make_plan`). Nothing else changes.

### Settings (`config.py`)

`planner_model()`: `PLANNER_MODEL` unset or empty → `claude-haiku-5-5` (D1). Set → that value, as today.

### Request (`claude_planner.py`)

`max_tokens` 32000 (D3). Every other field as today: `model`, `thinking` `{"type": "adaptive"}`, `output_config` `{"effort": "high", "format": {...}}`, `messages`. Still non-streaming.

Checked in the installed SDK (`anthropic` 2.21.0, this session): `messages.create` raises `ValueError` ("Streaming is required ...") when `max_tokens` would take over 10 minutes (`_base_client._calculate_nonstreaming_timeout`: `3600 * max_tokens / 128000 > 600`, so above 21,333), **but only when the client's timeout is the SDK default** (`resources/messages/messages.py` line 1277: `self._client.timeout == DEFAULT_TIMEOUT`, which is `httpx2.Timeout(600, connect=5.0)`). `ClaudePlanner` builds its client with `timeout=600` (a float). That is not equal to `DEFAULT_TIMEOUT` (checked: `False`), so 32000 is sent without the error. If the model really wrote 32000 tokens: Haiku's rate on the fixture (10,276 in 43.6 s) gives about 140 s; Sonnet's (1,958 in 16.9 s) about 280 s. Both under the 600 s timeout.

The catch: **gate L3b's own test client is built with the default timeout**, so with 32000 it would raise. L3b's client must be built with `timeout=600, max_retries=1`, as `ClaudePlanner` builds its own (gate Q7). And Q7 pins that `ClaudePlanner`'s own client keeps `timeout` 600, so a later change to the default timeout shows up in a test, not on a real evening.

## Invariants

1. **The prompt offers exactly what the checks accept.** Every fact name the prompt lists passes `reasons_cited` with the value under "Tonight's facts", and every fact the check would accept is listed. Same for rule names (except `banned_words`, never listed). Every word in `rules.value("banned_words")` is listed. Every factor in `tips.TIP_BLOCKED_FACTORS` is named on the tip line (Review PR2).
2. The old prompt text is kept word for word; only the new last section and nothing else is added.
3. The prompt holds nothing about the person beyond what S5 and L8 allow (P8 still passes).
4. The request sends the same keys as today (`model`, `max_tokens`, `thinking`, `output_config`, `messages`). Only `max_tokens` changes, to 32000. Effort stays `high`.
5. With `PLANNER_MODEL` unset the model is `claude-haiku-5-5`.
6. The 9 checks and the tip checks do not change.
7. Tests never call the network. A real call is a phase with the user's yes, never a gate.

## Gates (for the "Write the gates" session)

`pytest` in `worker/tests/`, using `plan_fixtures.py` and the research fixture. No database needed except where an existing gate already uses one (P8). No network: Q7 uses the local transport, as L3b does.

| # | Gate | Asserts | Inv. |
| --- | --- | --- | --- |
| Q1 | Version | `planner.PROMPT_VERSION == "prompt-3"`. | — |
| Q2 | Facts line | Build the prompt from the fixture (`fx.nights_rows()`, no ratings, so `personal_sleep_need_hours` is `None`). The text after `## Rules for the answer` has exactly one line that starts with the facts lead-in. The backticked names between the lead-in and the first `.` after the list, as a set, equal `{k for k, v in facts.items() if v is not None}` (4 names here). `total_sleep_minutes`, `personal_sleep_need_hours` and `evening_of` are not among them. Again with 10 rated-rested nights (`fx.rating(..., 5)`, so the need is not `None`): the set now holds `personal_sleep_need_hours` too (5 names). | 1 |
| Q3 | Rule line | Same prompt. The backticked names **after the lead-in** on the rule line (Review PR3), as a set, equal `{k for k in rules.knobs if rules.is_user_choice(k)} - {"banned_words"}` (4 names in `rules-1`). | 1 |
| Q4 | Words line | The backticked words **after the lead-in** on the words line (Review PR3), as a list, equal `rules.value("banned_words")` (13, same order). | 1 |
| Q5 | What the prompt offers passes the check | Base: the rule plan's own proposal (`rule_plan.make_rule_plan(...)["proposal"]`, which passes all 9 checks). For each fact name read from the Q2 line: replace `reasons` with one `your_nights` reason citing it, `value` = `facts[name]` → `reasons_cited` `passed`. For each rule name read from the Q3 line: one `rule` reason → `passed`. The Haiku answer's reason (`fact` `total_sleep_minutes`, `value` 450) → `failed`, and that name is not on the line. | 1, 6 |
| Q6 | Fixed lines and old text | The section `## Rules for the answer` comes after `## Answer shape` and is the last section. It opens with `These rules add to the answer shape above.` (Review PR6) and holds the research and explanation lines word for word as in Design (the explanation line with its PR1 sentence), and the tip line's fixed text. L9's `TASK_TIPS` and `SHAPE_TIPS` are still found (squashed), and `TASK` and `OUTPUT_SHAPE` appear in the prompt unchanged (`prompt.TASK in text`, `prompt.OUTPUT_SHAPE in text`). | 2 |
| Q7 | Request | `ClaudePlanner(lf.MODEL, client=fake).propose("PROMPT-TEXT")` → kwargs as L3 lists them, with `max_tokens` 32000 and `output_config.effort` `high`. L3b's real-SDK client is built with `timeout=600, max_retries=1` and the same request goes through the local transport without `ValueError`; the JSON body has `max_tokens` 32000. | 4, 7 |
| Q8 | Default model | `PLANNER_MODEL` unset → `config.planner_model() == "claude-haiku-5-5"`; `""` → the same; set → that value. | 5 |
| Q9 | Tip line (Review PR2, D5) | Same prompt as Q2. Exactly one line starts with the tip lead-in. The backticked names after the lead-in, up to the first `.`, as a set, equal `tips.TIP_BLOCKED_FACTORS`. The two fixed sentences after the list follow word for word. | 1 |

Changed on purpose, not relaxed (the gates session edits them and says so in `handoff.md`):

- L2 (`test_llm_claude.py` line 60): default `claude-sonnet-5-5` → `claude-haiku-5-5` (D1). Q8 replaces this line.
- L3 / L3b `check_request`: `max_tokens` 16000 → 32000 (D3). L3b's client gains `timeout=600, max_retries=1` (Q7).
- L9 `test_l9_prompt_version`: `prompt-2` → `prompt-3`. L9's `build` helper and P8's `build_prompt` call gain `rules=r`.
- `test_checks_flow.py` line 159 and `test_llm_tips.py` line 158: `llm-fake-prompt-2` → `llm-fake-prompt-3`.

Expected failures before the build: Q1 on `'prompt-2' == 'prompt-3'`; Q2 to Q6 and Q9 on `TypeError: build_prompt() got an unexpected keyword argument 'rules'`; Q7 on `16000 == 32000`; Q8 on `'claude-sonnet-5-5' == 'claude-haiku-5-5'`. If any part passes before the build, it is a plan defect: stop and report it.

Regression guards, kept as they are: P8 (only the `rules=r` argument added), P10 to P13, L1, L4 to L8, L10 to L13.

New regression guard **G-timeout** (Review PR4; passes today, so not a gate): with `ANTHROPIC_API_KEY` set to the sentinel key (no call made), `ClaudePlanner("claude-haiku-5-5").client.timeout == 600` and `.max_retries == 1`. It pins what lets 32000 go without streaming (Design, "Request").

## Phases (build one at a time, stop at each boundary)

1. **prompt-3, Haiku, 32000.** Everything in "Scope, In". `README.md` and `.env.example`: default model `claude-haiku-5-5`. Ask the user before changing the `AGENTS.md` Stack line. Gates Q1 to Q9, guard G-timeout.
2. **Real calls (needs the user's yes; costs money).**
   a. One Haiku call on the test fixture, the same way as the second real call (`make_plan` with `build_planner()`, `PLANNER=claude`, nothing stored, the answer printed to the session only). About 0.7 cents. Report the 9 check results, the token counts, and `stop_reason`. Expected: 9 of 9 passed. Any failure: report which reason or sentence broke it; a new plan, not a quick fix.
   b. Then `plans/llm-planner.md` phase 3 (the real run on `sleep_planner`, the user's real nights). Read the newest `recommendations` row: `engine.kind`, `engine.llm_checks`, `engine.model_call`, `tips`, `engine.tip_checks`. The user reads the times, reasons and tips and says whether they make sense. This is where D4 (tips) is judged.

## Assumptions (stated, building goes on)

- **A1. The two failed Sonnet checks are explained by these gaps.** The answer was never stored, so this is a reading of the checks against the prompt, not proof. Phase 2a tests it on Haiku only.
- **A2. Listing the banned words does not make the model use them.** The list is told as words never to use; the `wording` check still runs on every answer.
- **A3. Haiku stays on the structured-outputs path.** The second real call showed the API accepts `SCHEMA`, adaptive thinking and effort `high` on `claude-haiku-5-5`.
- **A4. `timeout=600` on our client is a supported way to skip the SDK's 10-minute guard.** The SDK applies the guard only when the caller kept the default timeout (Design, "Request"). If a later SDK changes this, Q7 fails.

## Review

_Grade the plan, 2026-12-15. A separate session; it did not write this plan. Read against `checks.py`, `tips.py`, `prompt.py`, `rule_plan.py`, `facts.py`, `rules.py`, `rules-1.toml`, `claude_planner.py`, `config.py`, `runner.py`, the named tests and the research fixture. SDK checked in `anthropic` 2.21.0 (the main checkout's `worker/.venv`), with a local mock transport; no paid call._

### PR1. The explanation rule still lets through numbers the check rejects (Medium)

- **Where:** Design, `prompt-3`, the explanation line. Invariant 1.
- **Why it breaks:** `checks._NUMBER` is `\d+(?:\.\d+)?` with no word boundary. It finds digits inside words. Three likely ways to fail that the prompt does not forbid in plain words:
  - A finding id in the explanation. "Based on F005, ..." gives `005`, which is 5. The prompt shows ids everywhere and the research line itself says "such as `F005`". Models often cite ids in prose.
  - "in the last 28 days". The fact is named `usable_nights_last_28_days`, and the rule plan's own reason text says "over 18 usable nights in the last 28 days". 28 is not allowed.
  - "24-hour". The explanation line itself says "`HH:MM` on a 24-hour clock". An echo of that fails on 24.
  Checked: `_NUMBER` on "Based on F005, stop caffeine by 13:30." finds `['005']`; on "18 usable nights in the last 28 days" finds `['18', '28']`. Phase 2a expects 9 of 9; this is the most likely way to miss it.
- **Smallest fix:** Add one sentence to the explanation line: "No finding ids in `explanation` (`F005` holds a number), and no other number, such as the 28 days the facts look back." Q6 checks it word for word, as it does the rest of the line.

### PR2. The tip line still offers tips that the tip checks reject (Medium)

- **Where:** Design, the tip line; Goal ("an answer that does what the prompt says can pass every check"); D4.
- **Why it breaks:** Invariant 1 covers facts, rules and words only. The tip checks reject three things the prompt allows:
  - `tip_numbers`: a number in a tip's `text` must be a numeric evidence `value` or the finding's `param_low`/`param_high`. The prompt never shows those params and never says this. "Keep your bedtime within 30 minutes" fails unless 30 is an evidence value.
  - `tip_finding`: a finding whose factor is in `TIP_BLOCKED_FACTORS` fails even with a recommendation. In the research fixture, `F100` (factor `referral`) has a "Suggested action" line, so the new tip line offers it. The `TASK` text says "referral, the ring's accuracy, shift work or jet lag" in words, not the factor names the prompt shows (`wearable_accuracy`, `shift_work`, `jet_lag`).
  - `tip_evidence`: a cell must be non-empty, and a bool cell needs a JSON `true`/`false`, not the CSV's `True`. Most columns are empty on the fixture.
  Tips only get dropped (the plan is still stored), so this is not a plan failure. But phase 2b judges tips on real nights, and these drops will look like "no tips".
- **Smallest fix:** Needs the user, since D4 says one tip line only. Extend that one line: "A tip cites only a finding that has a "Suggested action" line and whose factor is not `referral`, `wearable_accuracy`, `shift_work` or `jet_lag`. Its `text` has no number except a `value` from its own evidence. Evidence cells are never empty." Build the factor list from `tips.TIP_BLOCKED_FACTORS`, sorted. Add one gate: the factor names on the tip line, as a set, equal `tips.TIP_BLOCKED_FACTORS`.

### PR3. Q3 and Q4 read backticked words from the lead-in too (Low)

- **Where:** Gates Q3, Q4.
- **Why it breaks:** The rule lead-in has `` `rule` `` twice. The words lead-in has `` `explanation` ``, `` `text` `` and `` `text` ``. "The names on the rule line" and "the words on the words line", read literally, take those too. Q3's set then holds `rule` (5, not 4); Q4's list has 16 items, not 13. The gate fails after a correct build, and the gates or build session has to bend it. Q2 already avoids this ("between the lead-in and the first `.`").
- **Smallest fix:** Q3 and Q4 read the backticked names **after the lead-in**, as Q2 does.

### PR4. Q7's timeout part passes before the build (Low)

- **Where:** Gate Q7, and "Expected failures before the build".
- **Why it breaks:** `AGENTS.md`: "A gate that passes before the work exists is not a gate." The plan says so itself ("a guard: it passes today"). If the gates session writes it as its own test function, that test is green before the build, which reads as a plan defect by the plan's own rule.
- **Smallest fix:** Move "`ClaudePlanner("claude-haiku-5-5").client.timeout == 600` and `.max_retries == 1`" out of Q7 into "Regression guards" as its own named guard. Q7 keeps the 32000 parts, which fail today on `16000 == 32000`.

### PR5. One claim in "What the real calls showed" is wrong (Low)

- **Where:** "`reasons_cited`", gap 2: "the model has no research id for the wind-down either, so it is pushed to guess a rule name". A1 leans on it.
- **Why it breaks:** The research has one. The rule plan cites `F028` (factor `light`, `evening_dim_light_start_h`) for `wind_down_start_local` (`rule_plan.py` line 103), right after the `wind_down_minutes_before_bedtime` rule reason. `F028` is in the fixture and in the prompt. A guessed rule name is still a likely cause of Sonnet's failure; the reason given is not. No gate changes.
- **Smallest fix:** Replace the sentence with: "The prompt names no knob, so any `rule` reason is a guess. (The rule plan cites both the rule and `F028` for the wind-down.)"

### PR6. `TASK` now points at the wrong end of the prompt (Nit)

- **Where:** Design, "Why at the end"; invariant 2.
- **Why it breaks:** `TASK` says "Answer with JSON in the shape at the end". After prompt-3 the answer shape is second to last; the rules section is last. Invariant 2 keeps `TASK` word for word, so the text stays slightly wrong. Unlikely to break a check.
- **Smallest fix:** Open the new section with one fixed line, "These rules add to the answer shape above.", and check it in Q6. Or accept it as is.

### Checked, no finding

- **`max_tokens` 32000 without streaming: confirmed.** `messages.create` calls `_calculate_nonstreaming_timeout` only when `self._client.timeout == DEFAULT_TIMEOUT` (`resources/messages/messages.py` line 1277; `DEFAULT_TIMEOUT = httpx2.Timeout(timeout=600, connect=5.0)`, `_constants.py` line 10). It raises when `3600 * max_tokens / 128000 > 600`. Run locally (mock transport, no network): a default client sends 21,333 and raises `ValueError` at 21,334 and at 32,000. A client built with `timeout=600, max_retries=1` has `timeout` `600` (`== DEFAULT_TIMEOUT` is `False`) and sends 32000 in the body. `anthropic.Anthropic(api_key=..., timeout=600, max_retries=1)`, as `ClaudePlanner` builds it, gives `client.timeout == 600`. L3b's current client (an `httpx2.Client` with no timeout of its own) gets `DEFAULT_TIMEOUT` (`_base_client.py` lines 1216 to 1220), so it would raise at 32000, as the plan says. `MODEL_NONSTREAMING_TOKENS` lists only Opus 4 ids, so no per-model cap applies to Haiku or Sonnet 5.5. The claude-api reference (cached 2026-11-03) gives Haiku 5.5 a 128K output limit, adaptive thinking, and effort `high` as valid (its default is `medium`).
- **Facts and rules lines match `_reasons_cited`.** The check accepts a key of `facts` with a non-null value, equal as a float, and a knob with `user_choice` true. The plan builds the lists from the same two sources. In `rules-1` the user-choice knobs are the plan's four plus `banned_words`. On the fixture with no ratings, `rested_nights_count` is 0, not null, so Q2's 4 names are right.
- **Expected failures.** `build_prompt` takes keywords only and has no `**kwargs`, so Q2 to Q6 fail on `TypeError` before the build, not on a typo. Q1 fails on `'prompt-2' == 'prompt-3'`, Q8 on the unset case, Q7 (without the guard, PR4) on `16000 == 32000`.
- **Tests changed on purpose: the list is complete.** A search for `prompt-2`, `sonnet`, `16000`, `build_prompt`, `PROMPT_VERSION` and `planner_model` under `worker/` finds only: `test_llm_claude.py` lines 60 and 72 and the L3b client (line 108); `test_llm_tips.py` lines 158, 205 and 210; `test_checks_flow.py` lines 159 and 234 (P8, `test_p8_prompt`). The other hits (`llm_fakes.MODEL`, the L3 and L3b model asserts, L4's canned `output_tokens=16000`) do not depend on the default model or the request value, so they need no change. P8's "not in text" list (`refs`, `nap_sleep_ids`, ids, `173.25`) does not occur in the new section.

## Arbitration

_The user, 2026-12-15, in the Plan session (Decisions D5, D6)._

| Finding | Decision |
| --- | --- |
| PR1 | Apply: the explanation line gains its last sentence; Q6 checks it. |
| PR2 | Apply, widening D4 (D5): the tip line names the blocked factors and the number and cell rules; gate Q9. |
| PR3 | Apply: Q3 and Q4 read names after the lead-in. |
| PR4 | Apply: the timeout check leaves Q7 and becomes guard G-timeout. |
| PR5 | Apply: gap 2's sentence corrected (`F028`). |
| PR6 | Apply: the section opens with "These rules add to the answer shape above."; Q6 checks it. |
