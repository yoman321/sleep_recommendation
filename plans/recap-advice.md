# Plan: a recap in, advice out

_Status: draft 2026-12-16._ Branch `recap-advice`, from `origin/main` at beab448. Asked by the user, 2026-12-16: "the ai ... should not necessarily see the data, but given a recap of what has happened yesterday (workout, time of sleep, how well sleep went, etc), recommend what to do today to maximize better sleep"; "people are sensitive about their data, and does not want like an ai to see it"; "what we need basically is an algo so that the output is given to the AI, and that is what the llm ingest and gives recommendations against". Settled in chat the same day: **R1** actions + nudge the evening (the 9 checks stay); **R2** exact numbers; **R3** fixed menu, free text, a why per item; **R4** a per-person AI switch, default on, under `PLANNER`. Q1 and Q2 answered (`## Questions for the user`).

## Goal

1. **Claude sees 28 nights of raw columns** (a ~50-column CSV). People do not want that, and advice does not need it.
2. **The day is rigid.** Code makes the same three day items; Claude's tips have no time.
3. **No one can say no.** `PLANNER=claude` sends everyone's data (`BACKLOG.md`, per-person consent).

**Done when** G1–G10 pass; `make test-full`, `vet`, `lint`, `build` pass; a browser look (test database, 1280 and 390 px) shows advice with icons and the Settings switch; the user's own real run (agents never set `PLANNER=claude`) stores an `llm` plan with `advice`.

## Design

### 1. The recap (`worker/sleepworker/recap.py`, new, pure)

`build_recap(nights_rows, ratings, intake, busy, tz, night, facts, code_plan) -> [{"key", "text", "citable"}]`, 16 lines in this order. "Last night" is the `nights` row for day `evening_of`. "Usual" is its `labels.baseline_28_days.<m>.median` (null under 7 nights, as `baselines.py`); readiness's usual is the median over usable nights in the 28 days, same floor. Clocks from minutes after 6 pm are floored to the minute.

| key | from | example text |
|---|---|---|
| `sleep` | `total_sleep_minutes` | `sleep: last night 370 min (6 h 10 min); usual 440 min (7 h 20 min)` |
| `fall_asleep` | `minutes_to_fall_asleep` | `fall_asleep: last night 22 min; usual 10 min` |
| `bedtime`, `wake` | `main_sleep_start/end_local_time`; usual `bedtime/wake_minutes_after_6pm` | `wake: last night 07:45; usual 08:40` |
| `efficiency`, `hrv`, `resting_hr` | `sleep_efficiency_percent`, `average_hrv_ms`, `lowest_heart_rate_bpm` | `hrv: last night 38 ms; usual 45 ms` |
| `readiness` | `oura_readiness_score` | `readiness: last night 62; usual not recorded` |
| `workouts` | the 4 workout labels, no sport | `workouts: yesterday 1, 55 min in all; last one hard, ended 1.5 h before bed` |
| `naps` | `nap_count`, `nap_sleep_minutes` | `naps: 0` |
| `rested` | rating dated `evening_of` (as `facts.compute_facts`) | `rested: 2 of 5 this morning` |
| `caffeine` | `manual_logs` kind `caffeine` dated yesterday | `caffeine: yesterday 2, 190 mg in all, last at 15:10` |
| `alcohol` | `manual_logs` kind `alcohol` dated yesterday | `alcohol: yesterday 2, 3 units in all, last at 21:40` |
| `busy_today` | `DayInputs.busy` blocks overlapping 04:00–24:00 local on `evening_of`, by start | `busy_today: 09:30–10:00, 14:00–16:00` |
| `first_commitment` | the fact | `first_commitment: tomorrow 08:30` |
| `code_plan` | the rule plan | `code_plan: in bed 23:35, wake 07:45` |

Intake: `runner.read_plan_inputs` also reads `kind, occurred_at, tz, value` (never `note`) of `manual_logs` rows of kind `caffeine` or `alcohol` with `occurred_at` in [`evening_of` − 2 d, `evening_of` + 1 d) UTC. A row counts when `occurred_at` in its own `tz` (as ratings) is on `evening_of` − 1. Last = the latest, local `HH:MM`. `value` is caffeine mg (optional) or alcohol units (required, ≥ 0; `store/core.go`); the sum shows only when every counted row has one. Blocks: local start–end `HH:MM` only.

Why: the user's "workout, time of sleep, how well sleep went", as exact numbers (R2), against the person's own usual. Missing → `not recorded` / `not logged` / `none`, never 0, and `citable: false`. No name, id, email, block title, `note`, sport, or other night's date.

### 2. prompt-6 (`prompt.py`; `planner.PROMPT_VERSION`)

`build_prompt(night, tz, plan_time, facts, recap, research, rules)`: Task, Tonight's facts (unchanged; reasons cite them), `## Yesterday and last night`, Research findings, Answer shape, Rules. **Gone:** the CSV, its legend, `recent_flat`. The task adds "up to 5 things to do today"; the rules add one line per advice check, the menu and the citable keys.

**Advice replaces tips.** Tips cite table cells Claude no longer sees; advice is the same idea with a time and a category; two lists would repeat each other. New rows keep `tips: []` and `engine.tip_checks`/`tips_dropped_reason` null, so the stored shape stays; old rows' tips still show. `tips.py` goes; its blocked factors move to `advice.py`.

`claude_planner.SCHEMA`: `tips` → `advice`: `{category: enum, at_local, text, why: [anyOf {source "recap", line: enum of the 16 keys} | {source "research", finding_id}]}`, within L5's limits.

### 3. Advice checks (`worker/sleepworker/advice.py`, new, pure)

`CATEGORIES` = `caffeine, exercise, nap, light, meal, alcohol, screens, wind_down`; `MAX_ADVICE` = 5. Per item, each must pass:

- `advice_shape`: exactly `category`, `at_local`, `text` (non-empty), `why` (1–3 of the two shapes).
- `advice_category`: in `CATEGORIES`.
- `advice_time`: `YYYY-MM-DDTHH:MM`, a real local time, date = `evening_of`, ≥ today's wake (as `day_plan.make_day`), ≥ plan time, < the final plan's bedtime.
- `advice_cutoffs`: `caffeine` ≤ caffeine cutoff; `exercise` ≤ workout cutoff.
- `advice_free`: not in a busy block `[start, end)`. Claude sees `busy_today` (Q1), but code still guards.
- `advice_cites`: the line exists and is citable; the finding exists, has a `recommendation`, factor not `referral`, `wearable_accuracy`, `shift_work`, `jet_lag`.
- `advice_numbers`: a clock is the item's time, a plan time, or in a cited line (so citing `busy_today` or `caffeine` allows their clocks). Any other number (digits or `checks.NUMBER_WORDS`; finding ids stripped) is in a cited line or a cited finding's `param_low`/`param_high`. R2's "numbers match the recap", made checkable.
- `advice_wording`: no `banned_words`.

List: > 5 → none kept, `too_many`; not a list → `not_a_list`; same `category` and `at_local` twice → the later fails `advice_duplicate`.

`planner.make_plan(..., recap, busy)` (replaces `nights_flat`): pop `advice`, run the 9 checks; only if they pass, check advice against the LLM plan's times. A kept item is stored `{category, at_local, at_utc, text, why}`; code adds each why's `text` (the line's text, or the finding's `recommendation`). A rule plan has `advice: []`, `engine.advice_checks` null (L6). `engine.advice_dropped_reason` as tips had. Log `tips_kept` → `advice_kept`. The code `day` is still made for every plan.

### 4. Per-person switch (`users.settings.ai_advice`, no migration)

- Gateway `UserInput.Normalize()` (`store/users.go`): `ai_advice`, if present, is `true` or `false`, else `invalid("settings.ai_advice", ...)`.
- Worker `runner.read_day_inputs` reads `settings->'ai_advice'`; `DayInputs.ai_on` = key missing or `true` (anything else is off: fail closed). The hash gains `"ai_advice": false` **only when off**, so every stored hash still matches: no deploy re-plan, no paid call. Turning it off re-plans under the existing 30-min rule and cap of 6.
- `runner._make`, off: no recap, no prompt; `make_plan` gets `planner.PersonOff()` (kind `none`; `propose` raises `PersonAiOff`) → rule plan, `fallback_reason` `ai_off_for_person`, code `day`.

### 5. The page (`web/`)

- `plan.ts`: `Advice`; `Plan.advice?`. `now.ts`: `dayStrip` = `advice` (keys `advice:<i>`) + the 4 evening times when `advice` is non-empty, else as now. `nowCard` shows the item's `text`; `whyLines` its `why[].text`. `CATEGORY_LABELS`, 8 keys.
- `Dashboard.tsx`: an icon per category (`Icons.tsx`: existing Coffee, Bolt, Moon, Sun, Bowl, Leaf; new `Glass`, `Screen`).
- `Settings.tsx`: an "AI advice" card, one switch, saying what is sent to Claude (Anthropic): a summary of last night and yesterday as numbers, logged caffeine and alcohol, today's busy start and end times; off sends nothing. `lib/settings.ts`: `aiAdviceOn(settings)`, `withAiAdvice(settings, on)` (keeps other keys).

### Order of work

Gates (one commit, seen failing) → `recap.py`, `advice.py`, prompt-6, `make_plan`, `SCHEMA` → switch (gateway, runner) → web → docs (README switch; `docs/project.md` Stack and the new invariants; `BACKLOG.md` drops per-person consent and "day items proposed by Claude") → browser look → the user's real run.

## Invariants this keeps

- A missing value stays null: `not recorded`, never cited, never 0.
- `busy_blocks` start, end, `tz` only; the recap and advice use start and end only. `manual_logs.note` is never read.
- Re-plans insert; plans are never overwritten. Timestamps UTC (`at_utc` by code).
- Worker logs: names and counts only.
- **New (stated in the PR):** a person whose `ai_advice` is not missing or `true` is never sent to a model. The prompt holds no per-night table: facts, recap, research only.

## Gates

Fixed example: `plans/day-plan.md`'s (Toronto, evening 2026-12-15, plan 05:00, bed 23:35, wake 07:45, caffeine 14:35, workout 19:35), 18 older nights, last night's labels and baselines as the table, rating 2. Blocks 12-15 09:30–10:00, 14:00–16:00, 12-16 08:30–09:00. Caffeine 12-14 08:10 (90) and 15:10 (100), alcohol 12-14 19:00 (1) and 21:40 (2), all `America/Toronto`; plus caffeine 12-13 23:00 and 12-15 07:00, which must not count.

| # | File, kind | Asserts |
|---|---|---|
| G1 | `test_recap.py`, unit | 16 lines, keys in order; the 13 example texts byte for byte (`busy_today` has no 08:30). No last night → `sleep: last night not recorded; usual 440 min (7 h 20 min)`, not citable; no `0` in a null line. No rating → `rested: not logged`; no logs → `caffeine: not logged`, `alcohol: not logged`; no blocks → `busy_today: none`; each not citable. A third 12-14 caffeine row with null value → `caffeine: yesterday 3, last at 15:10`. |
| G2 | `test_recap.py`, unit | `prompt-6`. Prompt holds the 16 lines; 0 of `NIGHTS_HEADER`, `LEGEND_HEADER`, `` `tips` ``; 0 of the 18 older dates; an older night's `4321.5` 0 times; `Finding F` count = research rows. |
| G3 | `test_checks_flow.py` (P8 moved), database | 30 nights, yesterday's caffeine row with note `SENTINEL-NOTE`, name `Zebulon Quartz`: prompt holds `caffeine: yesterday 1`, and prompt has no uid, session id, name, `SENTINEL-NOTE`, `refs`, or date before `evening_of`. |
| G4 | `test_llm_claude.py`, unit | `SCHEMA` required = `REQUIRED` + `advice`, no `tips`; 8 categories; the 16 line keys; L5's walk passes. |
| G5 | `test_advice.py`, unit | Busy 09:30–10:00 only. Base (`light` 07:45, why `wake` + F116) passes. Each change fails exactly: `supplements` → category; 12-16 08:00, 23:40, 06:30, `25:00`, 13:00 at plan 15:00 → time; `caffeine` 14:36, `exercise` 19:36 → cutoffs (14:35 passes); 09:45 → free (10:00 passes); `rested` unlogged, `weather`, F999, F100, F003 → cites; citing `sleep`: "6 h 10 min" passes, "5 h", "HRV 38", "three", "by 09:00" fail, "at 07:45" passes → numbers; citing `busy_today`, "before 09:30" passes; "insomnia" → wording; 0 or 4 whys, extra key → shape. 6 valid → 0 kept, `too_many`; repeat → `advice_duplicate`; `"x"` → `not_a_list`. |
| G6 | `test_advice.py`, unit | Fake: plan + 2 good + 1 bad → `llm`, `advice` = the 2 in order, `at_utc` and why texts set by code; checks `[passed, failed, passed]`; `tips` `[]`; `llm-fake-prompt-6`. Bad caffeine cutoff → `check_failed`, `advice` `[]`, `advice_checks` null. `NoModel`, a raise → `advice` `[]`. |
| G7 | `test_advice_runner.py`, database | One pass, `ClaudePlanner` on `FakeClient`: `{}` → 1 call, `llm` with advice; `{"ai_advice": false}`, `{"ai_advice": "no"}` → 0 calls, 0 `build_prompt` calls, `ai_off_for_person`, `advice` `[]`, 3 day items. `{}`'s hash = SHA-256 of the canonical JSON with no `ai_advice` key. On at 05:00, off, 05:30 → 2nd row. Logs: `advice_kept`; no `HH:MM`, no advice text. |
| G8 | `validate_test.go`, unit | `ai_advice` `true`, `false`, absent → ok; `"no"`, `1`, `null` → `ValidationError` field `settings.ai_advice`. |
| G9 | `now.test.ts`, `settings.test.ts`, node | `advice-plan.json` (`light` 07:45, `caffeine` 09:00, `screens` 21:30): strip 7, 0 `day.items` keys, UTC order; 08:00 `nowCard` = the caffeine text; `whyLines` = its 2 why texts. `day-plan.json`: N3 unchanged. `aiAdviceOn` `{}`/`true` → true, `false`/`"no"` → false; `withAiAdvice` keeps `onboarding_step`. `CATEGORY_LABELS` = the 8. |
| G10 | `test_web_plan_fixture.py` (W5 moved), unit | Every fixture's keys = `make_plan` keys + `day`; `advice-plan.json`'s `advice` = what `make_plan` keeps for its answer. |

Moved to the new spec, not relaxed: `test_llm_tips.py` (each case → a G5/G6 case), the 4 `prompt-5` asserts, L9, L5's `tips`.

## Assumptions

- A1. Advice replaces tips (Design 2).
- A2. With advice, the page shows it in place of the code day items; the code `day` is still stored.
- A3. 8 categories, at most 5 items, 1–3 whys each.
- A4. `ai_advice` missing = on (R4); any value but `true` = off.
- A5. Cost: input drops (no CSV), output grows by ≤ 5 items; no default changes; the real run measures it.
- A6. Advice covers the rest of today (≥ wake, ≥ plan time).
- A7. The rested rating goes to Claude: it is "how well sleep went".
- A8. `PlanSetup.legend`, `load_legend` stay, unused → `BACKLOG.md`.
- A9. "Yesterday" for intake is the log's own-zone date `evening_of` − 1, so a drink at 00:30 before last night's bed counts as today. Intake is not in the re-plan hash: no form writes it yet.

## Out of scope

A manual-log form; intake in the re-plan hash; the eval suite; nap and dinner code items; notifications.

## Questions for the user

- **Q1. Send today's busy times to Claude?** (security: more user data; `plans/day-plan.md` Q9 allowed only tomorrow's first commitment.) **Answered 2026-12-16: "Yes, start–end only".** → the `busy_today` line; `advice_free` stays.
- **Q2. Send caffeine and alcohol logs?** (security: a new kind of health data to Anthropic.) **Answered 2026-12-16: "Yes, now".** → the `caffeine` and `alcohol` lines.
