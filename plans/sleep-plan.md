# Plan: tonight's sleep plan (nights + research → recommendations)

_Status: **frozen 2026-12-14 by the user** ("freeze the plan now and start building, I overwrite the command"). Written 2026-12-14 by a Plan session. Part 2 of 2: it builds on `plans/oura-nights.md` (part 1) and on the research tables in `data/research/` (branch `claude/sleep-research-4f312b`, its own PR, not merged yet). Then graded ("Review", R1 to R29). The user answered R2 (add UTC copies) and R5 (loosest research limits) and chose "apply each smallest fix, then freeze"; the body below carries those fixes, marked "(Review Rn)"._

## Goal

Each afternoon, for each person, write **one plan for tonight** into `recommendations`: when to be in bed, when to start winding down, the last time for caffeine, and the last time to finish a hard workout. Each time comes with its reasons, and each reason points to a research finding or to a value from the person's own nights.

The user wants an **LLM to pick the times**, from the research plus the person's night summaries, with **code checking** what it says. No model is chosen yet. So this plan builds everything up to the model call: the prompt, the checks, and a **rule plan** that is used whenever there is no model or a check fails. Until a model is chosen, **every stored plan is a rule plan**, and nothing leaves the Mac.

**Done when** the worker, left running against the user's real data, writes one `recommendations` row per evening at the set time, each passing every check; and every gate below passes.

## Decisions (the user, 2026-12-14)

Asked by this session unless marked "relayed" (the user's words, passed on by the parent session).

| # | Question | Answer |
| --- | --- | --- |
| S1 | What is the feature? | Relayed: "we need to use the data the user has given us to make recommendations". The goal is rows in `recommendations`, not only clean data. |
| S2 | Who picks the times? | **The LLM picks, code checks.** Relayed first ("option 2"), then confirmed by the user here. This **replaces the architecture doc's rule** "Code and statistics decide the plan; the LLM only explains it", and its "the LLM never chooses times". On a failed check: a rule plan. |
| S3 | Where does the LLM get its knowledge? | Relayed: "We need this llm to have access to some amount of research data". The research tables `data/research/findings.csv` and `sources.csv`. The rule plan's numbers come from the same file, not from invented defaults. |
| S4 | Which LLM, and where? | **Decide later.** Build up to the model call with a stub, plus the rule fallback. A later plan picks the model and settles what leaves the machine (BACKLOG: "LLM plan ... A privacy decision"). |
| S5 | What may the LLM see? | **Night summaries + research.** The last 28 nights' labels and flags (no `refs`), tonight's facts and the research findings. No heart-rate series, no raw documents, no ids, no name. |
| S6 | What does a plan say? | **Bedtime target, wind-down time, caffeine cutoff, training cutoff.** All four. |
| S7 | Wake time for tomorrow (no calendar yet) | **The person's usual wake time**: median wake of their usable nights in the last 28 days. |
| S8 | Where do the rules come from? | **Fixed rules, tuned by the user.** Here they are the fallback's rules: a short list in one file, each number taken from a research finding, each approved by the user (table "Rule numbers", below). |
| S9 | When is a plan made? | **Each afternoon at a set local time** (default 15:00). |
| S10 | Language and packages | Python with pandas (part 1, D5). No LLM SDK: none approved yet (S4). |
| S11 | Local times vs `AGENTS.md` "timestamps are UTC in API output" (Review R2) | **Add UTC copies.** Every `*_local` time in the plan object gets a `*_utc` twin (RFC 3339, `Z`). The local copy stays for people and the LLM. |
| S12 | Hard limits on an LLM plan (Review R5) | **The loosest research values.** Caffeine at least 4 h before bedtime (F007), workout at least 1 h (F014), at least 7 h from bedtime to wake (F044), wake within 60 min of the usual wake, `timezone` = the user's, `warnings` = the ones code computes. |

## What exists today (read before building)

- `recommendations` (0001): `id`, `user_id`, `night` date, `engine_version`, `plan` jsonb (an object), `confidence` (`low`, `moderate`, `high`), `explanation`, `explanation_source` (`llm`, `template`), timestamps. No unique key: a re-plan adds a row, the newest row for a night is current (`AGENTS.md` invariant). CRUD mounted: `GET /v1/users/{id}/recommendations?from=&to=` already reads them, filtered on `night`.
- `manual_logs` can hold `rested_rating` (1 to 5) and `caffeine`, but nothing fills it. The real database has none.
- `users.timezone`, `users.default_sleep_need_minutes` (default 480), `users.settings` (jsonb). v1 does not read `default_sleep_need_minutes`: the rules file's `sleep_need_default_hours` wins (S8; Review R19).
- `busy_blocks` exists; no calendar is connected.
- After part 1: `nights` rows with the v1 labels and flags (`plans/oura-nights.md`, "Night rules v1"), `docs/label-spec.md` with one sentence per key, the Python worker with its loop, lock pattern and `label_runs`.
- Research (on branch `claude/sleep-research-4f312b`, read 2026-12-14): `findings.csv` has 80 rows, `sources.csv` 50, joined on `source_id`. Columns: `finding_id, source_id, factor, exposure, outcome, direction, effect_size, effect_unit, ci_low, ci_high, param_name, param_low, param_high, param_unit, evidence_level, summary, caveats, recommendation`. A blank cell means "not given", never zero. 25 rows carry a `param_name`, among them `caffeine_cutoff_h` (F005 8.8 h, F007 4 h, F008 12 h, F010 6 h, F006 13.2 h), `workout_cutoff_h` (F014 1 h, F016 2 to 4 h, F021 4 h), `sleep_need_default_h` (F042 7 to 9 h for adults, F044 at least 7 h), `evening_dim_light_start_h` (F028 3 h). Its `README.md` shows the pandas load and a row-to-text function.
- The architecture doc's "Recommendation engine" Layer 1 (required wake, sleep need from rested nights with a default until 10 of them, bedtime = wake − need − latency, cutoffs = bedtime − buffer, a plan that says so when the numbers don't fit) and its plan JSON shape. The rule plan below follows Layer 1.

### What the real data gives a plan today

About 16 usable main sleeps (2026-11-25 to 2026-12-13), median wake about 08:45 local, no rested ratings, so sleep need is the research default. The first plans will be rule plans with confidence `low`.

## Scope

In:

- Migration `0005_plan_runs`: table `plan_runs`.
- Reading the research tables, and a rules file whose numbers are checked against them.
- The rule plan (pure).
- The LLM side, without a model: the prompt (pandas → text), the output shape, the checks, a `Planner` interface with a "no model" stub, the fallback.
- The template explanation.
- The plan loop in the worker, after the night builds.
- `README.md`, `.env.example`, `BACKLOG.md`.

Out (to `BACKLOG.md` by the build session):

- **Choosing and calling a model**, and what may leave the machine. Next LLM plan (S4).
- **The offline eval suite** (50 to 100 cases, pass rate). Needs a model.
- **Delivery**: calendar events, notifications.
- **Re-plans in the evening** (calendar change). No calendar yet: one plan per night.
- **Calendar wake time** (first commitment − prep time). No calendar.
- **Personal statistics (Layer 2) and experiments (Layer 3).**
- **A way to log rested ratings and caffeine.** `POST .../manual-logs` exists; no form.

## Design

### Migration `0005_plan_runs`

```sql
-- 0005_plan_runs: one row per attempt to make a person's plan for one night (plans/sleep-plan.md).
-- Written once and never updated, like sync_runs and label_runs.
CREATE TABLE plan_runs (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    night           date        NOT NULL,
    outcome         text        NOT NULL CHECK (outcome IN ('ok', 'skipped', 'failed')),
    reason          text        CHECK (reason IN ('not_enough_nights', 'rule_plan_failed_checks', 'error')),
    engine_version  text,
    started_at      timestamptz NOT NULL,
    finished_at     timestamptz NOT NULL,
    CHECK ((outcome = 'ok') = (reason IS NULL))
);
CREATE INDEX plan_runs_user_night_idx ON plan_runs (user_id, night, started_at DESC);
```

`.down.sql` drops it. No change to `recommendations`.

### Night and dates

`recommendations.night` uses the same rule as `nights.day` (part 1, D6): the **wake date**. A plan made on the afternoon of 2026-12-14 is for night `2026-12-15`. The plan object also says `evening_of: "2026-12-14"`, so a reader never has to work it out.

### Research (`research.py`)

- `load_research(dir) -> DataFrame`: reads `findings.csv`, left-joins `sources.csv` on `source_id`, with pandas. Blank cells stay `NaN`/`null`. A missing column, or a duplicate `finding_id`, is an error naming it.
- `RESEARCH_DIR` (env), default `data/research`. A relative path resolves from the repo root, the parent of `worker/` (Review R24). The worker reads the files at start. No file, or a rules check that fails → the worker logs one ERROR line naming the file or key and turns **only the plan step** off; night builds go on (Review R23).
- The worker never writes these files.

### Rules file (`worker/rules/rules-1.toml`, read with stdlib `tomllib`)

Each knob has a value, the research `param_name` it stands for, and the finding it comes from. A knob with no research behind it says `user_choice = true`. Changing any number means a new file and a new `rules_version`. The file is chosen by `RULES_FILE` (env), default `worker/rules/rules-1.toml`, resolved like `RESEARCH_DIR` (Review R24).

**Rule numbers (approved by the user 2026-12-14: "Keep them", including `PLAN_AT_LOCAL` 15:00):**

| Key | Value | From | Why this one |
| --- | --- | --- | --- |
| `sleep_need_default_hours` | 8.0 | F042 (`sleep_need_default_h`, 7 to 9, high evidence) | Middle of the adult range. Used until 10 rested nights exist. |
| `caffeine_cutoff_hours_before_bedtime` | 9.0 | F005 (`caffeine_cutoff_h`, 8.8, moderate) | F005 is a regular coffee (about 107 mg); 8.8 rounded up. |
| `workout_cutoff_hours_before_bedtime` | 4.0 | F021 (`workout_cutoff_h`, 4, moderate); F016 says 2 to 4 | The cautious end. |
| `wind_down_minutes_before_bedtime` | 60 | `user_choice` | No finding gives it. F028 says dim lights from 3 hours before bed; that goes in as a reason, not as this number. |
| `personal_sleep_need_min_rested_nights` | 10 | `user_choice` | The architecture doc's number. |
| `min_usable_nights` | 7 | `user_choice` | Same floor as the part 1 baselines. |
| `banned_words` | list | `user_choice` | "No medical advice" (architecture doc): `diagnose`, `diagnosis`, `disease`, `disorder`, `insomnia`, `apnea`, `cure`, `treat`, `treatment`, `prescribe`, `medication`, `causes`, `you have`. |
| `llm_min_caffeine_hours_before_bedtime` | 4.0 | F007 (`caffeine_cutoff_h`, 4) | S12: the loosest research cutoff. A limit on an LLM plan, not the rule plan's number. |
| `llm_min_workout_hours_before_bedtime` | 1.0 | F014 (`workout_cutoff_h`, 1) | S12. |
| `llm_min_hours_bedtime_to_wake` | 7.0 | F044 (`sleep_need_default_h`, at least 7) | S12. |
| `llm_max_wake_shift_minutes` | 60 | `user_choice` | S12. |

Check at load (`rules.py`): every knob not marked `user_choice` names a finding that exists, whose `param_name` matches, and whose range holds the value: `param_low ≤ value ≤ param_high`; `value ≥ param_low` when `param_high` is blank; `value ≤ param_high` when `param_low` is blank (Review R18). Otherwise the error names the key, and the plan step stays off (Review R23).

### Personal facts (`facts.py`, pure)

For the target night `N` (wake date), from the person's `nights` rows and `manual_logs`. Part 2 reads these part 1 keys (Review R26): flag `usable_for_baseline`; labels `wake_minutes_after_6pm`, `minutes_to_fall_asleep`, `total_sleep_minutes`; `nights.flatten_night` and the `## Flat columns` table of `docs/label-spec.md`. Every fact is rounded to 1 decimal, half away from zero (part 1's rule), before it is used or shown (Review R20).

| Fact | Rule |
| --- | --- |
| `usable_nights_last_28_days` | count of nights with `usable_for_baseline` and `day` in `[N − 28, N − 1]` |
| `usual_wake_minutes_after_6pm` | median `wake_minutes_after_6pm` of those nights (S7) |
| `usual_minutes_to_fall_asleep` | median `minutes_to_fall_asleep` of those nights (nights with it null left out) |
| `rested_nights_count` | usable nights whose next-morning `rested_rating` (a `manual_logs` row whose local date, in the log's own `tz`, is the night's `day`; Review R22) is 4 or 5, any time back |
| `personal_sleep_need_hours` | median `total_sleep_minutes` ÷ 60 of those rested nights, rounded to 1 decimal half away from zero (Review R4); `null` below `personal_sleep_need_min_rested_nights` |

Fewer than `min_usable_nights` usable nights, or a `null` usual wake or latency → **no plan**: `plan_runs` `skipped`, `not_enough_nights`.

### The rule plan (`rule_plan.py`, pure)

Layer 1 of the architecture doc, all positions in minutes after 6 pm on `evening_of`, in `users.timezone`:

1. `wake` = `usual_wake_minutes_after_6pm`.
2. `sleep_need_hours` = `personal_sleep_need_hours`, else `sleep_need_default_hours`.
3. `bedtime` = `wake − sleep_need_hours × 60 − usual_minutes_to_fall_asleep`, **rounded down** to a multiple of 5 minutes.
4. `wind_down_start` = `bedtime − wind_down_minutes_before_bedtime`; `caffeine_cutoff` = `bedtime − caffeine hours × 60`; `workout_cutoff` = `bedtime − workout hours × 60`.
5. Each position becomes a local date-time: 18:00 on `evening_of` plus that many minutes of wall clock, floored to the minute (Review R20), written `YYYY-MM-DDTHH:MM`. Each also gets its UTC twin, that local time in `users.timezone` as an instant, written `YYYY-MM-DDTHH:MM:SSZ` (S11).
6. `warnings`: `caffeine_cutoff_already_passed` / `workout_cutoff_already_passed` / `wind_down_already_passed` when that time is before the plan's own local time; `bedtime_already_passed` likewise.
7. `confidence`: `moderate` if the personal sleep need was used and `usable_nights_last_28_days ≥ 14`, else `low`. Never `high` in v1.
8. `reasons`, in this order: wake (personal), sleep need (research F042 or personal), time to fall asleep (personal), wind-down (rule, user choice; plus F028 as a research reason), caffeine (F005), workout (F021). A research reason's `text` is its finding's `recommendation` (Review R28). A reason's `source` is one of `research` (with `finding_id`), `your_nights` (with `fact` and `value`) or `rule` (with `rule`, a rules-file key marked `user_choice`) (Review R10).

### The plan object (`recommendations.plan`)

One shape, whoever made it. Every name is plain words; every time is local.

```json
{
  "night": "2026-12-15",
  "evening_of": "2026-12-14",
  "timezone": "America/Toronto",
  "wake_time_local": "2026-12-15T08:40",
  "bedtime_target_local": "2026-12-15T00:30",
  "wind_down_start_local": "2026-12-14T23:30",
  "caffeine_cutoff_local": "2026-12-14T15:30",
  "workout_cutoff_local": "2026-12-14T20:30",
  "wake_time_utc": "2026-12-15T13:40:00Z",
  "bedtime_target_utc": "2026-12-15T05:30:00Z",
  "wind_down_start_utc": "2026-12-15T04:30:00Z",
  "caffeine_cutoff_utc": "2026-12-14T20:30:00Z",
  "workout_cutoff_utc": "2026-12-15T01:30:00Z",
  "sleep_need_hours": 8.0,
  "reasons": [
    {"about": "wake_time_local", "source": "your_nights", "fact": "usual_wake_minutes_after_6pm", "value": 880.0,
     "text": "Your usual wake time over 18 usable nights in the last 28 days is 08:40."},
    {"about": "sleep_need_hours", "source": "research", "finding_id": "F042",
     "text": "Adults should aim for 7 to 9 hours of sleep per night."}
  ],
  "warnings": [],
  "explanation": "Aim to be in bed by 00:30 to wake around 08:40 ...",
  "engine": {"kind": "rules", "rules_version": "rules-1", "prompt_version": null,
             "fallback_reason": "no_model_configured",
             "checks": [{"name": "shape", "passed": true}, "... all 9 ..."],
             "llm_checks": null}
}
```

The row: `night` as above, `engine_version` = `rules-1` (or `llm-<model>-<prompt_version>` later), `confidence`, `explanation` (same text as in the object), `explanation_source` = `template` for a rule plan, `llm` for an LLM plan that passed.

`fallback_reason`: `no_model_configured`, `model_error`, `check_failed`, or `null` (an LLM plan that passed).

The **proposal** is the object without `engine` and without the `*_utc` keys: what an LLM answers and what the checks see. Code adds the `*_utc` keys and `engine` after the checks pass (Review R9). `engine.checks` holds the stored plan's own results (all passed). `engine.llm_checks` holds the LLM proposal's results, or `null` when no model answered (`no_model_configured`, `model_error`).

### The LLM side, without a model

**`Planner` interface** (`planner.py`): `propose(prompt: str) -> str` (the model's raw text). `NoModel` raises `NoModelConfigured`. Tests pass a fake. The next LLM plan adds a real one; nothing else changes.

**Prompt** (`prompt.py`, `PROMPT_VERSION = "prompt-1"`), built with pandas, plain text in this order:

1. The task: propose tonight's four times and a short explanation, for wellness, not medicine; cite a finding id or a personal fact for every reason; answer with JSON in the given shape only.
2. Tonight's facts: `evening_of`, `night`, `timezone`, the plan's local time, and every personal fact above with its value.
3. The night summaries: the last 28 `nights` rows (newest last), each through part 1's `nights.flatten_night` (no `refs`; nested baselines as `baseline_28_days.<metric>.median` and the like; lists `;`-joined), as CSV text (`DataFrame.to_csv(index=False)`). Then the legend: each column's sentence from the `## Flat columns` table of `docs/label-spec.md` (Review R8).
4. The research: every finding, as the research README's row-to-text form (finding id, summary, exposure, outcome, effect, recommendation, caveats, source).
5. The output shape: the proposal's keys (no `engine`, no `*_utc`), with one line each.

Never in the prompt: user id, row ids (`refs`, `main_sleep_id`), `display_name`, tokens, raw documents, `time_series` values (S5).

**Checks** (`checks.py`, pure, each returns pass or fail with a name; 9 in all). They run in the order below. A check that needs a value an earlier check rejected is reported `not_run`, not failed (Review R1): `shape` failed → every other check `not_run`; `times_valid` failed → `times_in_order`, `times_in_bounds` and `times_within_rules` `not_run`; `night_matches`, `times_in_order` or `times_in_bounds` failed → `times_within_rules` `not_run`. Times are read in `users.timezone`.

| Name | Fails when |
| --- | --- |
| `shape` | not a JSON object, a required key missing, a value of the wrong type, an unknown key, a reason `source` other than `research` / `your_nights` / `rule` (Review R10) |
| `night_matches` | `night` ≠ target night, or `evening_of` ≠ `night − 1` |
| `times_valid` | a time is not `YYYY-MM-DDTHH:MM`, or not a real local time |
| `times_in_order` | not `caffeine_cutoff < bedtime_target`, `workout_cutoff < bedtime_target`, `wind_down_start < bedtime_target < wake_time` |
| `times_in_bounds` | bedtime before 19:00 on `evening_of` or after 04:00 on `night`; `wake − bedtime` under 4 h or over 12 h; wake not on `night` (the proposal's own `evening_of` and `night`) |
| `reasons_cited` | a reason with `source = research` names a `finding_id` not in `findings.csv`; a reason with `source = your_nights` names a `fact` not in tonight's facts, or a `value` not equal to it; a reason with `source = rule` names a key not in the rules file or not marked `user_choice` |
| `explanation_matches` | Clock times are found first with `\b\d{1,2}:\d{2}\b`, zero-padded to `HH:MM`, and taken out of the text; one that is not the `HH:MM` part of one of the plan's five time strings fails (compared as text, so it needs no parse). Then numbers `\d+(\.\d+)?` are compared as floats; one that is not `sleep_need_hours`, a reason's `value`, or the `param_low` / `param_high` of a finding a reason cites fails (so "8 hours", "8.0 hours" and "7 to 9 hours" with F042 pass). It checks that each value is in the plan, not which time it is tied to (Review R3). |
| `wording` | a `banned_words` entry appears in `explanation` or any reason `text` (whole word, any case) |
| `times_within_rules` | S12: `caffeine_cutoff` later than bedtime − `llm_min_caffeine_hours_before_bedtime`; `workout_cutoff` later than bedtime − `llm_min_workout_hours_before_bedtime`; wake − bedtime under `llm_min_hours_bedtime_to_wake`; wake more than `llm_max_wake_shift_minutes` from the usual wake; `timezone` ≠ `users.timezone`; `warnings` ≠ the warnings code computes for the plan time (Review R5). |

**Flow** (`make_plan`): build the prompt → `planner.propose` → parse → run every check. All pass → store the LLM plan (`engine.kind` `llm`). Anything else (no model, model error, a failed check) → make the rule plan, run **the same checks on it**, store it with `fallback_reason`, its own results in `engine.checks` and the LLM's in `engine.llm_checks`. If the rule plan itself fails a check → no row, `plan_runs` **`skipped`**, `rule_plan_failed_checks`, so that evening stops (Review R6). Real data can do this: a usual wake after about 12:10 or before about 03:10 (`times_in_bounds`), a bedtime in a spring-forward gap (`times_valid`), or a personal sleep need under 7 h (`times_within_rules`).

The model's raw text is not stored in v1.

### Template explanation (`template.py`, pure)

Built only from the plan object. For the example above:

"Aim to be in bed by 00:30 to wake around 08:40 with about 8.0 hours of sleep. Start winding down at 23:30. Have your last caffeine by 15:30 and finish hard workouts by 20:30."

Plus one sentence per warning, e.g. "Your caffeine cutoff (15:30) has already passed today." It must pass `explanation_matches` and `wording`. `sleep_need_hours` is written with 1 decimal, which is exact because it is already rounded (Review R4).

### When a plan is made (`plan_schedule.py`, pure, and the runner)

`PLAN_AT_LOCAL` (env, `HH:MM`, default `15:00`).

Entry point `plan_due(conn, now, planner, after_due_check=None)` in `runner.py` (Review R12). A worker pass is part 1's `run_due(conn, now)`, then `plan_due`. For each person with at least one `nights` row: let `local_now` be now in `users.timezone`, `evening_of` = its date, `N` = `evening_of + 1`. Only night `N` is ever considered, so an evening the worker missed gets no plan (Review R13). **Due** when:

- `local_now`'s time of day ≥ `PLAN_AT_LOCAL`, and
- no `plan_runs` row for `(user, N)` is `ok` or `skipped`, and
- the newest `failed` row for `(user, N)`, if any, started at least 1 hour ago.

One person, one transaction, as part 1 does it: take the **session-level** `pg_advisory_lock(7402219, hashtext(user_id::text))` (`planLockClass`) before the transaction; re-check due inside it; call `after_due_check()` if given (a test hook); read, make the plan, insert the `recommendations` row and the `plan_runs` row, commit. An error → roll back, insert `failed` / `error` on its own, **then** `pg_advisory_unlock` in a `finally`, so a second worker cannot slip in between (Review R27). `skipped` rows are written in the same transaction as the check that skipped. `started_at` is the injected `now`.

Logs: one line per attempt: `time` (the formatter's own), `level`, `msg`, `outcome`, `engine_kind`, `fallback_reason`, `duration_ms`. No user id, date, time of day or value in any other field (Review R11).

## Invariants

1. A plan is made only from at least `min_usable_nights` usable nights in the 28 days before the night. Otherwise no `recommendations` row and one `skipped` row.
2. Every stored plan passed all 9 checks, rule plans included.
3. Every reason in a stored plan cites a finding id that exists in `findings.csv`, a personal fact with its exact value, or a rule marked `user_choice`.
4. Every rule number not marked `user_choice` lies in the range of the finding it cites, with a matching `param_name`. The worker does not start otherwise.
5. The scheduler writes at most one `recommendations` row per person per night, on the evening before it, at or after `PLAN_AT_LOCAL`. Existing rows are never updated.
6. The prompt never holds a user id, row id, name, token, raw document or sample value.
7. In v1 no model is called: `fallback_reason` is `no_model_configured` on every real plan, and nothing is sent anywhere.
8. Every clock time and number in an explanation appears in its plan.
9. The rule plan is pure: the same facts, rules and plan time give the same plan object.
10. A failed attempt leaves no `recommendations` row; the next try is at least an hour later, the same evening, also with two workers.
11. Worker log lines hold no user id, date, time or value.
12. Deleting a user deletes their `plan_runs` and `recommendations`.
13. The worker never writes `data/research/`, `nights`, or any source table while making plans.
14. Every `*_local` time in a stored plan has a `*_utc` twin that is the same instant (S11).
15. A stored LLM plan keeps the S12 limits: caffeine ≥ 4 h and workout ≥ 1 h before bedtime, ≥ 7 h bedtime to wake, wake within 60 min of the usual wake.

## Gates (for the "Write the gates" session)

`pytest` in `worker/tests/`, fixture CSVs in `worker/tests/fixtures/research/` with the real header (not the live files, which are still changing). Clock injected. DB gates seed `nights` rows directly, for users with no `sleep_sessions`, and call `plan_due`, never part 1's `run_due` (Review R12). The gates session fixes the exact signatures of `facts`, `rule_plan`, `template`, `checks`, `prompt` and `make_plan` and records them in `handoff.md` as "Gate APIs to keep".

Fixed example: zone `America/Toronto`, evening `2026-12-14`, night `2026-12-15`, plan time `2026-12-14T15:00` local. 18 usable nights in `[2026-11-17, 2026-12-14]`, median wake 880.0 (08:40), median time to fall asleep 10.0, no rested ratings.

| # | Gate | Asserts | Inv. |
| --- | --- | --- | --- |
| P1 | Research load | The fixture loads; `F005` has `param_low` 8.8 and `param_high` null (not 0); joined `first_author` present. A file missing `param_name` → error naming it. Two rows `F001` → error naming `F001`. | — |
| P2 | Rules match research | `rules-1.toml` against the fixture: loads, `llm_*` knobs included. Copies with caffeine 8.0 (below 8.8), sleep need 9.5 (above 9), finding `F999`, or `param_name` swapped → each an error naming the key. A knob citing a fixture finding with only `param_high` 30: value 40 → error naming the key, value 20 → loads (Review R18). A `user_choice` knob with no finding loads. | 4 |
| P2b | Rules match the real research | Runs only when `data/research/findings.csv` exists (skips otherwise): `rules-1.toml` loads against it (Review R25). | 4 |
| P3 | Rule plan numbers | The fixed example → `wake_time_local` `2026-12-15T08:40`, `bedtime_target_local` `2026-12-15T00:30`, `wind_down_start_local` `2026-12-14T23:30`, `caffeine_cutoff_local` `2026-12-14T15:30`, `workout_cutoff_local` `2026-12-14T20:30`; `wake_time_utc` `2026-12-15T13:40:00Z`, `bedtime_target_utc` `2026-12-15T05:30:00Z`, `wind_down_start_utc` `2026-12-15T04:30:00Z`, `caffeine_cutoff_utc` `2026-12-14T20:30:00Z`, `workout_cutoff_utc` `2026-12-15T01:30:00Z`; `sleep_need_hours` 8.0, `confidence` `low`, `warnings` []. Reasons cite F042, F005, F021, F028 (each `text` = that finding's `recommendation`), the facts `usual_wake_minutes_after_6pm` 880.0 and `usual_minutes_to_fall_asleep` 10.0, and `source` `rule` with `rule` `wind_down_minutes_before_bedtime`. Latency 12.0 → bedtime `00:25` (388 rounded down to 385), caffeine `15:25`. Plan time 16:00 → `caffeine_cutoff_already_passed`. Same input twice → equal objects. | 9, 14 |
| P4 | Sleep need and confidence | 10 usable rested nights (rating 4 or 5) with total sleep 420, 430, ..., 510 → `sleep_need_hours` 7.8 (465 ÷ 60 = 7.75, half away from zero; Review R4), reason `your_nights`, bedtime `2026-12-15T00:40` (880 − 468 − 10 = 402 → 400); its template passes all 9 checks. With 18 usable nights → `confidence` `moderate`; with 13 usable → `low` (Review R17). 9 such nights → 8.0, F042. A rating of 3 does not count. A rating logged at `2026-12-15T00:30-05:00` with `tz` `-05:00` counts for night `2026-12-15`'s day, not by `users.timezone` (Review R22). | 1, 9 |
| P5 | Not enough nights | 6 usable nights → no plan, `not_enough_nights`. 7 → a plan. | 1 |
| P6 | Checks | The P3 proposal as a fake LLM answer passes all 9. Then one change each; when a time moves, the explanation's matching clock time moves with it. Each case: the named check fails, every other check passes or is `not_run` (Review R1). (a) `warnings` removed → `shape`. (b) reason `source` `made_up` → `shape`. (c) `night` 2026-12-16, `evening_of` 2026-12-15, every time one day later → `night_matches`. (d) bedtime `2026-12-15T25:00` → `times_valid`. (e) caffeine `2026-12-15T01:00` → `times_in_order`. (f) bedtime `2026-12-15T04:30` → `times_in_bounds`. (g) `F999` → `reasons_cited`. (h) personal value 881.0 for 880.0 → `reasons_cited`. (i) `source` `rule` with `rule` `sleep_need_default_hours` (not `user_choice`) → `reasons_cited`. (j) "21:00" added to the explanation → `explanation_matches`. (k) "insomnia" → `wording`. (l) caffeine `2026-12-14T23:00` → `times_within_rules`. (m) wake `2026-12-15T10:00`, bedtime `2026-12-15T01:50` → `times_within_rules` (80 min from the usual wake). (n) `timezone` `UTC` → `times_within_rules`. (o) `warnings` [`caffeine_cutoff_already_passed`] at plan time 15:00 → `times_within_rules`. Passing cases: "about 8 hours" for "about 8.0 hours"; "7 to 9 hours" added with F042 cited; "8:40" for "08:40" (Review R3). `times_within_rules` is `not_run` when `times_in_order` or `times_in_bounds` failed. | 2, 3, 8, 15 |
| P7 | Flow | Fake planner with a valid answer → stored plan `engine.kind` `llm`, `explanation_source` `llm`, `fallback_reason` null, `*_utc` keys added. Fake with a bad answer → the rule plan, `fallback_reason` `check_failed`, the failed check named in `engine.llm_checks`, `engine.checks` all passed. Fake that raises → `model_error`, `llm_checks` null. `NoModel` → `no_model_configured`, `llm_checks` null. | 2, 7, 14 |
| P8 | Prompt | Built from seeded DB data: holds 28 night rows (or all, if fewer), every fixture finding id, every legend sentence. Holds none of: the user id, any `sleep_sessions` id, any `refs` key, the `display_name`, a seeded heart-rate value (173.25). Every CSV column is a key in the `## Flat columns` table of `docs/label-spec.md` (Review R8). | 6 |
| P9 | Template | The fixed example → exactly the sentence in "Template explanation". It passes all 9 checks. | 8 |
| P10 | Scheduler | User A with seeded nights. `plan_due` at 14:59 local → no row. 15:00 → one `recommendations` row (night `2026-12-15`, `rules-1`, `template`, `engine.kind` `rules`, `fallback_reason` `no_model_configured`, `*_utc` keys) and one `ok` `plan_runs` row (Review R14). 16:00 → nothing new, and the first row's `plan`, `created_at` and `updated_at` unchanged (Review R15). Next day 15:00 → a row for `2026-12-16`. User B, seeded alike, no plan yet: `plan_due` at 00:10 on `2026-12-15` → nothing for `2026-12-15` (Review R13). User C with 6 usable nights: 15:00 → one `skipped` `not_enough_nights` row, no `recommendations` row; 16:00 → nothing new (Review R16). User D with usual wake 13:30: 15:00 → one `skipped` `rule_plan_failed_checks` row; 16:00 → nothing new (Review R6). | 1, 5 |
| P11 | Failure | A trigger on `recommendations` that raises: at 15:00 → `failed` / `error`, no row. 15:30 → nothing. 16:01 (trigger dropped) → `ok`, one row. | 10 |
| P12 | Two workers | Two threads, each on its own connection, run `plan_due` at 15:00 for one due person, each with `after_due_check` = one shared `threading.Barrier(2)` wait with a 2 s timeout (timeout ignored) (Review R7) → one `recommendations` row, one `ok` row. The gates session shows once that it fails with the plan lock replaced by a no-op (monkeypatch), then removes that. | 5, 10 |
| P13 | Logs | Captured across P10 to P12, each line parsed as JSON, the `time` key dropped (Review R11): no string value holds the user id, a `YYYY-MM-DD` or an `HH:MM`; no value other than `duration_ms` equals 880 or 880.0. One line per attempt with `outcome`. | 11 |
| P14 | Nothing else written | Around P10: row counts and `max(updated_at)` of `nights`, `sleep_sessions`, `daily_scores`, `manual_logs` unchanged; the research fixture files' bytes unchanged. A regression guard: it passes with a no-op `plan_due`, kept as the user kept scheduled-sync G6, G9 and G17 (Review R29). | 13 |
| P15 | Cascade and migration | Delete the user: 0 `plan_runs`, 0 `recommendations`. Go: `0005` up, down, up on a scratch DB, with a copy of the migrations up to `0005` (part 1, "Migration round trips"); after down, `plan_runs` does not exist. | 12 |

## Phases (build one at a time, stop at each boundary)

Before phase 1: `plans/oura-nights.md` phase 1 built (the worker skeleton). Before phases 2 to 4: its phases 1 to 3 built. Before phase 5: the research PR merged to `main` (the files must exist at `data/research/`). Phases 1 to 4 use only the fixtures (Review R26).

1. **Storage, research, rules.** Migration `0005_plan_runs`, `research.py`, `rules.py`, `worker/rules/rules-1.toml`, `RESEARCH_DIR` and `RULES_FILE` in `.env.example`. Gates P1, P2, P2b, P15.
2. **Rule plan and template (pure).** `facts.py`, `rule_plan.py`, `template.py`. Gates P3, P4, P5, P9 (P4's and P9's "passes all 9 checks" parts wait for phase 3's `checks.py`; they are written in phase 2 and fail until then).
3. **LLM side without a model.** `planner.py` (`Planner`, `NoModel`), `prompt.py`, `checks.py`, `make_plan`. Gates P6, P7, P8.
4. **Plans run by themselves.** `plan_schedule.py`, `plan_due`, the runner step, `PLAN_AT_LOCAL`, logs. README: the plan, `plan_runs` SQL, the env vars. BACKLOG: the "Out" items. Gates P10 to P14.
5. **Real run (needs a human).** Worker running past 15:00 local. In `psql`: one `recommendations` row for tomorrow's night, `rules-1`, `low`, `no_model_configured`; wake near 08:45 and bed near 00:30 on the real data; `GET /v1/users/{id}/recommendations` returns it. The user reads the plan and its reasons and says whether they make sense.

## Assumptions (stated, building goes on)

- **B1.** `recommendations.night` is the wake date, as `nights.day` (part 1, D6). The plan for "tonight, Dec 14" is night `2026-12-15`.
- **B2.** One plan per night from the scheduler. Any later re-plan adds a row and never edits one, as `AGENTS.md` says.
- **B3.** A missed evening (worker off all afternoon and evening) gets no plan.
- **B4.** The wake time is the usual one (S7) every day, weekends included, until a calendar exists.
- **B5.** The rule numbers in "Rule numbers" are the user's (S8, approved 2026-12-14). Any change is a new rules file and a new `rules_version`.
- **B6.** The LLM sees all 80 findings, not a filtered set. About 80 short paragraphs fits any current model; filtering can come with the model choice.
- **B7.** "Usable night" is part 1's `usable_for_baseline`.
- **B8.** The rested rating for night `N` is a `rested_rating` log whose local date is `N` (the morning after). Several → the newest.
- **B9.** Times use wall-clock minutes from 18:00 local. On a daylight-saving night a planned time can be off by the jump (one hour); the plan does not correct it.
- **B10.** Plans are made only for people with `nights` rows. A person with no ring data gets nothing, and no `plan_runs` row.
- **B11.** The architecture doc is not edited by this plan (it lives outside the repo). S2 replaces its "LLM only explains" rule; the next LLM plan should record that in the doc.
- **B12.** `PLAN_AT_LOCAL` is one value for everyone. With the real data, 15:00 leaves about 30 minutes before a 15:30 caffeine cutoff; a later bedtime moves it later, an earlier one can make it already passed (then the plan says so).
- **B13.** Night labels count minutes after 6 pm in the main sleep's own `tz` (part 1, A6); plan times are placed in `users.timezone`. After travel the usual wake mixes zones; v1 does not correct it (Review R21).
- **B14.** A research or rules error turns off only the plan step; night builds go on (Review R23).

## Review

_Graded 2026-12-14 by a Grade session that did not write this plan. Checked against `AGENTS.md`, `handoff.md`, `plans/oura-nights.md`, `db/migrations/0001`–`0003`, and `findings.csv` / `sources.csv` / `README.md` on `claude/sleep-research-4f312b`. Research facts confirmed: 80 findings, 50 sources, 25 rows with `param_name`; F005 `caffeine_cutoff_h` 8.8 / blank, F021 `workout_cutoff_h` 4 / blank, F042 `sleep_need_default_h` 7 / 9, F028 `evening_dim_light_start_h` 3 / blank, and F014, F016, F044, F006–F010 as cited. P3 recomputed: 880 − 480 − 10 = 390 → 00:30; wind-down 330 → 23:30; caffeine −150 → 15:30; workout 150 → 20:30; latency 12 → 388 → 385 → 00:25, caffeine −155 → 15:25. All match._

Counts: 2 blocker, 10 major, 17 minor.

### Blockers

**R1. Blocker. Gate P6, "only that check fails".** Several one-field changes break more than one check, so a correct build cannot pass P6 as written.
- Bedtime `2026-12-14T17:00`: wind-down 23:30 and workout 20:30 are now after bedtime (`times_in_order` fails too), and "00:30" in the explanation is no longer a plan time (`explanation_matches` fails too).
- Caffeine after bedtime: "15:30" in the explanation is no longer a plan time (`explanation_matches`).
- `night` 2026-12-16 with times unchanged: wake is not on `night` (`times_in_bounds`).
- Missing key, or `25:00`: the plan never says what later checks do with a value that is missing or cannot be parsed (fail, skip, or crash).

Fix: for each case, say which fields change together. For example, the bounds case uses bedtime `2026-12-15T04:30` (order still holds, 4 h 10 min before wake) with the explanation's "00:30" changed to "04:30"; the night case moves every date by one day. Add one rule: a check that needs a value an earlier check rejected is reported as not run, not failed. Then reword P6 to "that check fails; every other check passes or is not run".

**R2. Blocker. "The plan object" vs `AGENTS.md` invariant "Every timestamp is timestamptz and UTC: stored, ... and in API output".** `recommendations.plan` stores full local date-times with no offset (`bedtime_target_local` `2026-12-15T00:30`). `GET .../recommendations` returns them. A build session must stop on a plan that breaks an `AGENTS.md` invariant, and agents may not edit `AGENTS.md`. Fix (the user decides): either add a UTC instant beside each time (`bedtime_target_utc`, RFC 3339 with `Z`) and keep the local copy for reading, or the user rules that local wall-clock times inside `plan` are allowed and updates `AGENTS.md`.

### Major

**R3. Major. `explanation_matches` is not defined well enough, and it fails good text while passing bad text.**
- Not defined: how numbers are found. "00:30" also holds the numbers 00 and 30. Is "8.0" compared to 8.0 as a number or as a string, so is "8 hours" fine? Does "8:40" match the plan's "08:40"? Does "12:30 am" match "00:30"?
- Good text fails: "7 to 9 hours" (F042), "dim the lights 3 hours before bed" (F028), "over 18 nights", "the last 28 days". None of these is a plan time, `sleep_need_hours` or a reason `value`.
- Bad text passes: "have your last caffeine by 20:30" (the workout time). Also any reason value, e.g. "880".

Fix: define it. Take out clock times first (`\b\d{1,2}:\d{2}\b`, compared as `HH:MM` after zero-padding). Then match numbers `\d+(\.\d+)?` and compare them as floats. Say plainly that invariant 8 checks that each value appears in the plan, not which time it is tied to. Add P6 cases: "about 8 hours" passes; the user decides whether "7 to 9" must pass.

**R4. Major. `sleep_need_hours` has no rounding rule. The template and the check then disagree.** The personal need is "median `total_sleep_minutes` ÷ 60". P4's own fixture (10 nights, 420 to 510 in steps of 10) gives 465 ÷ 60 = 7.75. The template writes "about 7.8 hours" (it shows 1 decimal: "8.0"). `explanation_matches` compares 7.8 to 7.75 and fails. Then the rule plan fails its own checks and no plan is stored. P9 only tests 8.0, so no gate sees this. Fix: round `personal_sleep_need_hours` to 1 decimal, half away from zero (part 1's rule), before it is used anywhere. Extend P4 to run the template and all checks on the personal-need plan.

**R5. Major. "Checks": a bad plan passes all 8.** None of the checks touches the numbers that matter. All of these pass: caffeine cutoff 30 minutes before bed; workout cutoff 10 minutes before bed; bed 04:00 with wake 08:40 (4 h 40 min); `sleep_need_hours` 3; a wake time far from the usual one; `timezone` "UTC" for a Toronto user; `warnings` empty when a cutoff has already passed. S2 says code checks the LLM, and invariant 2 says every stored plan passed every check, but the checks do not check this. Fix: add a 9th check, `times_within_rules`. Caffeine at least X h before bed. Workout at least Y h before bed. Wake − bed at least 7 h (F044). `wake_time_local` within Z minutes of the usual wake. `timezone` = `users.timezone`. `warnings` = the warnings the code computes. The user picks X, Y, Z: the rule numbers, or the lowest research values (F007 4 h, F014 1 h). Add a P6 case for each.

**R6. Major. "Flow" calls a rule plan that fails checks "a bug, never expected", but real data can cause it, and then it fails every hour.** With 8 h need and 10 min latency, `times_in_bounds` rejects anyone whose usual wake is after about 12:10 (bed after 04:00) or before about 03:10 (bed before 19:00). `times_valid` rejects a bedtime that falls in the spring-forward gap (B9). The run is written as `failed`, so the due rule retries every hour. The rule plan is pure, so each retry fails the same way, up to about 9 times an evening. Fix: write it as `skipped` with reason `rule_plan_failed_checks`, so that evening stops (the `CHECK` already allows it). Add a gate: usual wake 13:30 → one `skipped` row, nothing more that evening.

**R7. Major. P12 cannot show the lock is needed.** Two threads that call `run_due` "at once" with no forced overlap mostly run one after the other. A build with no lock and no re-check would likely pass. Go G18 used an `AfterLock` hook for this reason. Fix: inject a pause point (e.g. a barrier after the due check and before the insert) that holds worker A until worker B has made its due check. State that P12 must fail with the lock taken out.

**R8. Major. P8 "Every column name is a key in `docs/label-spec.md`" conflicts with flattening.** In part 1, `baseline_28_days` and `difference_from_baseline` are objects keyed by metric. `missing_scores` and `unusable_reasons` are lists. The night's `day` is not a label key. Any flattening gives columns like `baseline_28_days.total_sleep_minutes.median`, which the spec does not list. Or it drops `day`, and the LLM cannot tell which night a row is. Fix: define the flattened names (e.g. `<key>.<metric>.median`, lists as `;`-joined text), say `day` is a column with its own legend sentence, and have the gate map each column to its top-level key.

**R9. Major. "Flow" and "The plan object": what the checks see, and what `engine.checks` holds, is unclear.**
- If checks run on the rule plan after `engine` is added, `shape` rejects `engine` as an unknown key. Then every rule plan fails and no plan is ever stored.
- `engine.checks` is said to hold "the LLM plan's check results". With `NoModel` there are none. But the example shows `times_valid: passed` on a `no_model_configured` plan.

Fix: checks run on the object without `engine`. Then define `engine.checks` as the stored plan's own results (all passed), plus a separate `llm_checks` that is `null` when no model ran. Any explicit choice works.

**R10. Major. A reason's `source` has no defined values.** Rule step 8 includes a wind-down reason, a "rule, user choice". Invariant 3 allows "a rule marked `user_choice`". But `reasons_cited` only knows `research` and `your_nights`, and `shape` lists no allowed values. So either the wind-down reason fails, and every rule plan fails, or an unknown `source` skips `reasons_cited`, and the LLM can cite nothing. Fix: `source ∈ {research, your_nights, rule}`. A `rule` reason names a key that exists in the rules file with `user_choice = true`. `shape` rejects any other value. Add a P6 case.

**R11. Major. P13 vs a normal log line.** A JSON log line usually carries its time ("2026-12-14T15:00:01Z"), which contains both `YYYY-MM-DD` and `HH:MM`. Part 1's `jsonlog.py` does not say whether lines have a time. So either P13 (and part 1's W17) fails a correct formatter, or the build drops timestamps without anyone deciding to. Also, "no 880" can match a `duration_ms` of 880 or 1880, so the gate can fail at random. Fix: say whether log lines carry a time field. If they do, the gate skips that field. Apply the number check to every field except `duration_ms`.

**R12. Major. Gates P10–P14 call `run_due`, which is already part 1's night build entry point.** If `run_due` also runs the night builds ("after the night builds"), any seeded user with `sleep_sessions` gets their seeded `nights` rebuilt or deleted, and P14's "nights unchanged" fails. If it does not, the gates session and the build must guess the plan step's name and signature. The same goes for `make_plan`, the facts, rule-plan and template functions, and the checks. Fix: name the plan-step entry point (e.g. `plan_due(conn, now, planner)`) and the pure signatures the gates call. Say P10–P14 seed `nights` directly, for users with no `sleep_sessions`.

### Minor

**R13. Minor. P10, "00:10 on 2026-12-15 with no plan made yet".** This clashes with the same gate's earlier step: 15:00 on 12-14 already made the 12-15 plan. Fix: use a second user with no plan. Also, "`local_now` is still on `evening_of`" is always true, because `evening_of` is `local_now`'s date. The missed-evening rule really comes from `N = evening_of + 1`. Say so.

**R14. Minor. Invariant 7 has no gate on the real wiring.** P7 tests `NoModel` alone. P10 checks `rules-1` / `template`, but not `engine.kind = rules` and `fallback_reason = no_model_configured`. Nothing shows the runner uses `NoModel`. Fix: add both values to P10.

**R15. Minor. Invariant 5 "Existing rows are never updated" has no gate.** Fix: in P10/P11, check that the first row's `plan`, `created_at` and `updated_at` are unchanged after the later passes.

**R16. Minor. Invariant 1 has no gate on the scheduler side.** P5 is pure. No DB gate writes `skipped` / `not_enough_nights` and checks that no retry follows that evening. Fix: add a P10 user with 6 usable nights: one `skipped` row at 15:00, nothing at 16:00, no `recommendations` row.

**R17. Minor. Confidence `moderate` is never gated.** Fix: in P4, 10 rested nights and 14 usable nights → `moderate`; 10 rested and 13 usable → `low`.

**R18. Minor. "Check at load" misses the `param_high`-only case.** The research README says `param_high` alone means "at most". F029 and F030 have only `param_high`. A later knob citing them would compare against `NaN`, and either be refused without a clear reason or crash. Fix: add "`value ≤ param_high` when `param_low` is blank", plus a P2 case.

**R19. Minor. "What exists today" lists `users.default_sleep_need_minutes`, but the plan never uses it.** The schema says it is "Used by the rules engine until there are enough rested nights". The plan uses `sleep_need_default_hours` 8.0 from the rules file. A build could pick either. Fix: say the rules file wins and the column is unused in v1, or the reverse.

**R20. Minor. Rounding and formatting of facts and times are not set.** A median of 1-decimal values can be x.x5. `wake_time_local` from 870.5 could be 08:30 or 08:31. This matters for `reasons_cited`, which compares values exactly, and for `explanation_matches`. Fix: round facts to 1 decimal, half away from zero (part 1's rule). Turn a position into `HH:MM` by flooring to the minute.

**R21. Minor. Zones are mixed.** Part 1 counts `wake_minutes_after_6pm` in the main sleep's own `tz` (A6). This plan places times in `users.timezone`. After travel, the median wake mixes zones. Fix: state it as an assumption next to B9.

**R22. Minor. B8 uses `users.timezone` for the rested-rating date, but `manual_logs` has its own `tz` column.** Fix: say which zone is used (the log's own `tz` is the natural choice).

**R23. Minor. "Research": a missing or mismatched research file stops the whole worker.** That includes part 1's night builds, since both run in one worker. The plan itself says the research files are "still changing", so a research edit (e.g. renumbering F042) would also stop night labelling. Fix: on a research or rules error, log once and turn off only the plan step. Or say plainly that stopping everything is intended.

**R24. Minor. Some paths and file choices are not set.** How does the worker pick `rules-1.toml`: an env var, or the newest file? How does it find "the repo root" for `RESEARCH_DIR` when it runs from `worker/`? Fix: add a `RULES_FILE` env var with a default, and resolve paths from the parent of `worker/`.

**R25. Minor. No gate checks `rules-1.toml` against the real `data/research/findings.csv`.** P2 uses only the fixture. Phase 5 is the first time a mismatch would show. Fix: add a gate that runs only when the real file exists, or a phase 4 step that does the same.

**R26. Minor. "Before phase 1" sets the wrong order.** Phase 1 (storage, research, rules) needs neither part 1's nights nor the merged research, because its gates use fixtures. Phases 2 to 4 do need part 1: the `usable_for_baseline` flag, the labels `wake_minutes_after_6pm`, `minutes_to_fall_asleep`, `total_sleep_minutes`, `docs/label-spec.md`, part 1's pytest wiring in the `Makefile`, and the worker loop. Part 1 is still a draft under review. Fix: freeze part 1 before this plan, and list the part 1 keys this plan reads, so a change in part 1 is caught. Only phase 5 needs the research PR merged.

**R27. Minor. Two workers can both retry after a failure.** The `failed` row goes in after the rollback, when the lock is already free. A second worker can take the lock, see no `failed` row, and try again right away. That breaks invariant 10's "at least an hour later". This is the same gap as Go scheduled-sync decision 7. Fix: accept it in the Assumptions, or write the `failed` row while still holding a session-level lock.

**R28. Minor. `wording` vs the research text.** Where a reason's `text` comes from is not set. If it comes from the `recommendation` column, F007 ("If you have caffeine ...") hits the banned phrase "you have", F031 and F052 hit "treat", and F071 and F072 hit "insomnia". The prompt also feeds these words to the LLM. Fix: say where reason text comes from. The user decides whether "you have" is too broad.

**R29. Minor. P14 passes with a no-op stub.** It fails only because the function does not exist yet. `AGENTS.md` calls that a plan defect. Fix: mark it a regression guard, as the user did for scheduled-sync G6, G9 and G17. Or fold its asserts into P10, which fails before the work exists.

### Arbitration (the user, 2026-12-14)

The user: "freeze the plan now and start building, I overwrite the command". R2: add UTC copies (S11). R5: the loosest research limits (S12). Every other finding accepted with its smallest fix, applied in the body and marked "(Review Rn)". R6 is now `skipped`, not `failed`. P14 kept as a regression guard.
