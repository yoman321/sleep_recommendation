# Plan: advice fixes after the first real prompt-6 run

_Status: frozen 2026-12-16._ Branch `advice-fixes`, stacked on `recap-advice` (PR #26, not merged; its plan `plans/recap-advice.md` is frozen). Asked by the user, 2026-12-16. They ran one real prompt-6 pass (`PLANNER=claude`, scratch database, one fake person in Asia/Dubai) and asked whether the advice looked ok. The assistant named three problems and three fixes; the user answered: "Yes, plan them".

## Goal

1. **Advice ignores the biggest fact.** Sleep was 370 vs 440 min, rested 2 of 5, readiness 62 vs 76. None of the 5 kept items cites `sleep`, `rested` or `readiness`. No daylight, no nap. Advice that skips the worst thing is not worth sending.
2. **The code day items vanish.** With any advice, `dayStrip` (`web/src/lib/now.ts`) shows advice in place of `plan.day.items`, so "07:45 Wake, get daylight" was gone. The strip also showed "Wind down 22:30" next to "Start winding down 22:30".
3. **A deadline sits at a reminder time.** "Make today's last coffee by 13:30" was placed at 08:00, so the strip said "Coffee 08:00". Same for "finish by 19:30" at 17:30.

**Done when** G1–G6 pass, seen failing first; moved tests pass; `make test-full`, `vet`, `lint`, `build` pass; a browser look (test database, 1280 and 390 px, no sideways scroll) shows code day items and advice together; the user's own real run (agents never set `PLANNER=claude`) stores a `prompt-7` plan. Goal 1 (Claude answers the worst line) has no gate: G2 shows the prompt asks, G4 shows the flag measures. Only `advice_answered_worst` in the user's real run tells whether it worked; a green build is not that fix.

## Design

### 1. The worst lines (`recap.py`, `prompt.py`, `advice.py`, `planner.py`)

**Code picks them, by numbers.** `build_recap` adds `"off": bool` to each line. A line is off by the fixed rule below, in code (`recap.OFF`), on the numbers the line shows (last value, usual rounded). A null value or null usual is never off. How `off` gets there: `add(key, text, citable, off=False)` takes it. `pair` computes it from `value` and `round(usual_value)`, the same numbers it prints. `_rested` returns `(text, citable, off)`, `off` from the same newest rating it prints. Every other line passes no `off`, so it is `False`. `recap.worst(lines) -> [keys]` lists the off keys in `recap.WORST_ORDER`:

| order | key | off when |
|---|---|---|
| 1 | `sleep` | last ≤ usual − 30 min |
| 2 | `rested` | rating ≤ 2 (of 5) |
| 3 | `readiness` | last ≤ usual − 10 |
| 4 | `efficiency` | last ≤ usual − 5 points |
| 5 | `fall_asleep` | last ≥ usual + 10 min |
| 6 | `hrv` | last ≤ 0.85 × usual |
| 7 | `resting_hr` | last ≥ usual + 3 bpm |

Why code, not the model: a gate can assert it, and every run ranks the same. Why a fixed order, not a size score: the units differ (minutes, points, a 1–5 rating); the order puts how long and how well they slept, and how they feel, first (the user's own three facts). Only outcome lines: behaviours (workouts, caffeine, alcohol) were already answered in the real run. Why constants in code, not the rules file: rules-file numbers must come from a finding or be a `user_choice` knob, each change is a new rules file, and every `user_choice` knob is listed to Claude as a citable `rule` (`answer_rules`). These choose a topic; they set no time.

**The prompt names them.** In the recap section, after the lines, one of (`prompt.WORST_LEAD`, `WORST_NONE`):

```
Biggest changes from usual, worst first: `sleep`, `rested`, `efficiency`.
Biggest changes from usual: none.
```

One of the two always prints, right after the recap lines. An empty recap (`recap=[]`, as in `test_llm_prompt3.py`) has `worst` = `[]`, so it prints `WORST_NONE` after `(none)`, and no `WORST_RULE`.

When `worst` is non-empty, one rule line in `_advice_rules` (`prompt.WORST_RULE`, `<first>` = `worst[0]`, ticked):

```
- One advice item answers `<first>`, the biggest change: it cites that line in its `why` and says what to do today about it, such as daylight soon after waking or a short nap early in the afternoon.
```

**Code checks it, drops nothing.** `advice.check_advice` also returns `advice_worst` (`recap.worst(actx.recap)`) and `advice_answered_worst`: `true` if a kept item has a recap why on `advice_worst[0]`, `false` if not, `null` if `advice_worst` is `[]`. `make_plan` stores both in `engine`; a rule plan stores both `null`. `logged["advice_answered_worst"]` is set on a kept LLM plan (a bool: no key names in logs). Why not drop: every kept item passed all checks, and with Design 2 the code day items always show, so a miss loses nothing. The flag measures how often Claude misses; a retry would be a second paid call (out of scope).

### 2. Code day items always show (`web/src/lib/now.ts`, `Dashboard.tsx`)

`dayStrip` = `plan.day.items` + advice that joins no row (keys `advice:<i>`) + the 4 evening times, sorted by UTC, stable in that input order.

**Joins.** An advice item joins a code row when its category matches and its `at_utc` is equal: `light` → `wake_daylight`; `caffeine` → `coffee_by`, `caffeine_cutoff`; `meal` → `lunch_by`; `exercise` → `workout_cutoff`; `wind_down` → `wind_down_start`. New `joins(plan) -> Record<codeKey, adviceIndex>`. A joined row keeps its code key, label and icon. At most one item can join a row (`advice_duplicate` already forbids two of one category at one time). An item joins at most one row: the first it matches in strip input order (`day.items`, then the evening times). So when `coffee_by` falls at the caffeine cutoff (`day_plan` can pick the cutoff), a `caffeine` item there joins `coffee_by` only, and `caffeine_cutoff` stays a plain code row. `screens`, `nap`, `alcohol` never join.

Why join, not two rows: two rows at one minute on one topic read as a repeat (the real run's 22:30). Why keep the code label: "Last caffeine 13:30" says what the time means; "Coffee 13:30" was problem 3.

- `adviceAt(plan, key)`: `advice:<i>` → that item; a joined code key → its item; else undefined.
- `nowCard`: unchanged rules; `before()` shows the advice text when `adviceAt` gives one. A passed joined row keeps its `AFTER` words.
- `whyLines`: a joined code key → the advice's why texts, then the code row's own lines. An `advice:` key → why texts, as now.
- `Dashboard.iconFor`: `STRIP_ICONS[key]` first, else the category icon.
- Switch off: `adviceShown` empties `advice`, so code rows only, as now.
- The stored plan is not changed; this is how the page reads it.

### 3. A deadline sits at its deadline (`advice.py`, `prompt.py`)

New item check `advice_deadline`: if the item's `text` (finding ids stripped, as `_numbers`) holds the `HH:MM` of `caffeine_cutoff_local` or `workout_cutoff_local`, the item's `at_local` must be that time. A failed item is dropped, as every other check.

Why only the two cutoffs: they are the plan's "by" times, the two the run got wrong. Bedtime and wind-down are named as context ("so you can be in bed at 23:30") and stay allowed. Why drop, not move: code checks model output and never edits it; a moved item could land in a busy block or need other checks re-run. The cutoff still shows as the code row.

Prompt, one rule line in `_advice_rules`, always (`prompt.DEADLINE_RULE`):

```
- If an advice item's `text` names the time of `caffeine_cutoff_local` or `workout_cutoff_local`, its `at_local` is that time.
```

The line says exactly what `advice_deadline` checks, no wider (`answer_rules` is "exactly what the checks accept"): a general "by" or "last" time elsewhere is not checked, so it is not asked.

The real run's caffeine (08:00, names 13:30) and exercise (17:30, names 19:30) fail it; its other three pass.

### 4. prompt-7

`planner.PROMPT_VERSION = "prompt-7"`. The prompt changes in two places; `OUTPUT_SHAPE`, `TASK` and every existing rule line stay byte for byte. The re-plan hash (`runner.read_day_inputs`) does not include the version, so shipping re-plans no one and makes no paid call. No schema change (`claude_planner.SCHEMA`).

### Order of work

Gates and moved tests (one commit, seen failing) → `recap.OFF`, `worst` → `advice_deadline`, `advice_answered_worst` → prompt-7 lines → `make_plan` engine and log → `now.ts`, `Dashboard.tsx` → regenerate `web/tests/fixtures/advice-plan.json` through `make_plan` (prompt-7, new engine keys; same 3 items) → docs (`docs/project.md` Stack: prompt-7, the strip; README if it names prompt-6; `BACKLOG.md`) → browser look → the user's real run.

## Invariants this keeps

- A missing value stays null: a null value or usual is never off; `not recorded` lines are never in `worst`.
- Plans are never overwritten: joins are page-side only.
- Model text shows only as plain text.
- A person whose `ai_advice` is not missing or `true` is never sent; the page shows code rows only.
- Worker logs: names, counts and one bool; never a line key, a time or advice text.
- `busy_blocks` start and end only: unchanged.

## Gates

Fixed example: `recap_fixtures` (Toronto, evening 2026-12-15, plan 05:00, wake 07:45, caffeine 14:35, workout 19:35, wind-down 22:35, bed 23:35; busy 09:30–10:00 for G3).

| # | File, kind | Asserts |
|---|---|---|
| G1 | `test_recap.py`, unit | `recap.worst(rx.lines())` = `["sleep", "rested", "efficiency", "fall_asleep", "hrv", "resting_hr"]` (6; readiness has no usual). Edges, one change each: sleep 410 in, 411 out; rating 3 out; efficiency 85 in, 86 out; fall_asleep 20 in, 19 out; hrv 38 in, 39 out; resting_hr 57 in, 56 out; older nights readiness 76 → last 66 in, 67 out. `total_sleep_minutes` null → `sleep` not in. Every line whose key is not in `WORST_ORDER` has `off` `False`. |
| G2 | `test_recap.py`, unit | `prompt-7`. Fixture prompt holds the worst-first line with the 6 keys of G1, in that order, once, and `WORST_RULE` with `` `sleep` `` once. A night with none off: `Biggest changes from usual: none.` once, 0 lines starting with `- One advice item answers`. `recap=[]` (as `test_llm_prompt3.py`): `Biggest changes from usual: none.` once, `Biggest changes from usual, worst first` 0 times, 0 `- One advice item answers` lines. `DEADLINE_RULE` once in all three, and it holds neither the word `by` nor `last` (it says only what `advice_deadline` checks). Every pre-existing rule line (Q2–Q9) unchanged. |
| G3 | `test_advice.py`, unit | Fail with exactly `["advice_deadline"]`: `caffeine` 08:00 "Make today's last coffee by 14:35." (F005); `exercise` 17:30 "Finish hard training by 19:35." (F021); `light` 07:45 "Get daylight now, and keep coffee before 14:35." Pass: `caffeine` 14:35 "Last coffee by 14:35." (F005); `caffeine` 09:00 "Have your coffee before your 09:30 meeting, and keep it to one cup." (`busy_today`, F005); `wind_down` 22:35 "Start winding down at 22:35 so you are in bed at 23:35." (F028). |
| G4 | `test_advice.py`, unit | Fake LLM flow: items [base with why `sleep`+F116, `GOOD_2`] → `engine.advice_worst` = G1's 6, `advice_answered_worst` `true`, `log["advice_answered_worst"]` `true`; the log's keys are exactly the prompt-6 keys plus `advice_answered_worst` (`model_stop_reason`, `reasons_dropped`, `advice_answered_worst`: 3), no value is a list or dict, and `json.dumps(log)` holds none of the 7 `WORST_ORDER` keys in quotes. `[GOOD_2]` → `false`, 1 kept. A `sleep`-citing item that fails `advice_time` plus `GOOD_2` → `false`, 1 kept. Recap with none off → `[]`, `null`. `NoModel` → both `null`. |
| G5 | `now.test.ts`, node | `advice-plan.json` at 08:00: strip keys `wake_daylight, coffee_by, lunch_by, caffeine_cutoff, workout_cutoff, advice:2, wind_down_start, bedtime_target` (8); next `coffee_by`; `nowCard` = `{key: "coffee_by", text: advice[1].text}`; `whyLines(coffee_by)` = advice[1]'s 2 why texts then `Slept 6 h 10 min`, `Busy 09:30–10:00` (4). Caffeine moved to 14:35 (19:35Z): 8 keys, `caffeine_cutoff` card at 14:00 = its text, `coffee_by` card at 08:00 = `Have your coffee by 09:00`; at 16:00 `No more coffee today. Decaf only.` Caffeine moved to 10:30: 9 keys, `advice:1` among them. Caffeine advice and `coffee_by` both moved to 14:35 (19:35Z, the cutoff): `joins` = `{wake_daylight: 0, coffee_by: 1}` (2 entries, no `caffeine_cutoff`), 8 keys, `whyLines(caffeine_cutoff)` equals its own lines exactly (`whyLines` of the same plan with `advice: []`), and holds no recap line text of advice[1]. (Changed while building: Decisions 7.) Switch off: 7 code keys. `day-plan.json`: N1–N3 unchanged. |
| G6 | `test_web_plan_fixture.py`, unit | `advice-plan.json` = what `make_plan` keeps (as now), plus `engine.prompt_version` `prompt-7`, `advice_worst` and `advice_answered_worst` equal `make_plan`'s (`false`: no item cites `sleep`). |

**Moved, not relaxed:** the `prompt-6` pins (`test_llm_prompt3.py` Q1, `test_recap.py` G2, `test_day_plan.py`, `test_reason_text.py` R7, `test_advice.py` G6 `llm-fake-prompt-6`, `test_checks_flow.py`); `test_g1_missing_stays_missing`'s dicts gain `"off": False`; G9's strip-of-7 and `advice:0/1` cases in `now.test.ts` move to G5's keys.

## Assumptions

- A1. The off thresholds and order in Design 1 are a first choice, not research; tune later from real runs.
- A2. A miss on the worst line keeps the advice and sets `advice_answered_worst: false`.
- A3. Only kept items count as answering.
- A4. Joins need the same category and the same minute; the advice sentence shows on the joined row's card, the code label stays. One item joins one row at most, the first in strip input order.
- A8. An empty recap still prints the worst line, as `none`.
- A9. The deadline rule line asks only what `advice_deadline` checks; a "by 09:30" item at 09:00 is allowed.
- A5. `advice_deadline` covers the two cutoffs only. A busy block starting exactly at a cutoff and named in a text fails it; rare, accepted.
- A6. Up to 12 strip items; the grid already wraps (`styles.css` `.strip`). No CSS change unless the browser look shows a problem.
- A7. Cost: the prompt grows by about 3 lines. No default changes.

## Out of scope

To `BACKLOG.md`: cut the research list in the prompt (the real run sent ~121,000 characters, 76 s); `CATEGORY_LABELS.light` says "Daylight" for an evening dim-the-lights item; a retry or fallback when Claude misses the worst line (paid); a code nap item.

## Open questions

None that block. Design 1's thresholds (A1) and the join rule (A4) are visible on the page; the user can change them after the real run.

## Review

1. Medium. Design 3, `prompt.DEADLINE_RULE` vs `advice_deadline`. The rule's first sentence ("says 'by' or 'last' for a time is placed at that time") is wider than the check, which covers the two cutoff times only. `answer_rules` is documented as "exactly what the checks accept". An item "by 09:30" at 09:00 obeys the check but breaks the sentence. Fix: drop the first sentence, or narrow it to the two cutoff times.
2. Medium. Design 1 and Gates: nothing asserts that `worst` is computed from the numbers the line shows when the line is not a `pair` line. `rested` is built in `_rested` from text only, and `add` gets no value. The plan does not say how `off` reaches `add` (a new argument, or the value re-parsed from the text). Fix: say that `add` takes `off`, and that `_rested` returns the rating as well. G1's rating 3 out / 2 in edge already covers the behaviour.
3. Low. Design 1, prompt: the `WORST_LEAD` / `WORST_NONE` line is not specified for an empty recap. `test_llm_prompt3.py` builds the prompt with `recap=[]`, and those pins are only moved from prompt-6 to prompt-7. Fix: state that an empty recap prints neither line, or print `none`; G2 should assert the choice.
4. Low. Design 2, joins: `caffeine` can join both `coffee_by` and `caffeine_cutoff`. If two code rows share a time with one advice item, the one item is shown on both, and "at most one item joins a row" does not cover this. Fix: state that an item joins only the first code row it matches, in `day.items` then evening order.
5. Low. Invariants, "Worker logs: ... never a line key, a time or advice text". G4 asserts the logged bool but no gate asserts the log dict holds no `advice_worst` key or text. Fix: add to G4: the log dict's keys are the old keys plus `advice_answered_worst`, and no value is a list or a string.
6. Low. Goal 1 has no gate on the outcome (the model answers the worst line). G4 only measures it, and the real run is outside the agents' reach. Fix: write in Done-when that goal 1 is checked only by the flag in the user's real run, not by a gate, so a green build is not read as the fix.

## Decisions

1. **Applied.** True: `answer_rules` (`prompt.py`) says "exactly what the checks accept", and the first sentence asked more. `DEADLINE_RULE` is now only the cutoff sentence (Design 3). G2 checks it has neither the word `by` nor `last`. A9 added.
2. **Applied.** True: `_rested` (`recap.py`) returns `(text, citable)` only, and `add` has no value. Design 1 now says `add` takes `off=False`, `pair` computes it from the numbers it prints, and `_rested` returns `(text, citable, off)`. G1's rating edges already test it.
3. **Applied.** True: `build_prompt` prints `(none)` for `recap=[]`, and `test_llm_prompt3.py` `case()` uses that. The line always prints, so an empty recap gets `WORST_NONE` and no `WORST_RULE` (Design 1, A8). G2 asserts it.
4. **Applied.** True: `day_plan.py` puts `coffee_by` at the caffeine cutoff when the cutoff is earliest, so both rows can share a minute. An item joins only the first row it matches, in strip input order (Design 2, A4). A new G5 case asserts `joins` has 2 entries and no `caffeine_cutoff`.
5. **Applied another way.** "No value is a string" would fail on a real log: `model_stop_reason` is a string such as `end_turn` (`planner.py`). G4 now asserts the exact 3 keys, no list or dict value, and none of the 7 `WORST_ORDER` keys in `json.dumps(log)`.
6. **Applied.** Done-when now says goal 1 has no gate. Only `advice_answered_worst` in the user's real run shows it.
7. **Plan fixed while building (2026-12-16).** G5's "`whyLines(caffeine_cutoff)` holds none of advice[1]'s why texts" cannot pass on `advice-plan.json`: the cutoff row's own reason is research F005, and advice[1] also cites F005, so the same text is in both by design, not by a join. The gate now asserts the row's lines equal its own lines exactly (the same plan with `advice: []`) and hold no recap text of advice[1]. That is stricter than before, not looser: any advice text joined onto the row fails it. Re-graded by a fresh `plan-grader`.

## Review (change 7)

1. Approved. The claim holds: `advice-plan.json` has F005 in `reasons` for `caffeine_cutoff_local` and in `advice[1].why`, with the same text, so `whyLines` (`codeWhy` gives that F005 line) returns it with no join and the old assertion could never pass. The new assertion is correct and at least as strict. Any join adds `adviceWhy` in front of the row's lines, so the lines differ from the `advice: []` run in content or length, even if the only added text were F005 again. The recap-text check names the one thing a join would add.
