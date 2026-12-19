# short-night-warning

_Status: draft 2026-12-19._ Asked by the user, 2026-12-19: "I think it should have a feature such that it sees how later your last "meeting"/last thing to do is, and see how early your next day is, and warns you about it". Before that, in the same chat: "does our app build recommendations built on when the calendar tells us we're busy such as for example telling you the meeting is ending late or something, and it will affect your sleep".

## Goal

1. **A late block is silent.** A busy block tonight, such as 22:00–23:30, sets no fact (`facts.first_commitment` reads only 04:00–12:00 on the wake date) and moves nothing. It shows only in the recap's `busy_today` line, which only the model reads. The person gets no warning that it eats their wind-down or their sleep.
2. **The page has nowhere to say it.** `Dashboard.tsx` shows `plan.warnings` only. Those are the four "already passed" codes, checked against the plan's times (`checks._times_within_rules`, last line).

**Done when** every stored plan has `late_busy`: null, or the latest busy block tonight that ends after the plan's own wind-down start, as `{warning, start_utc, end_utc}`. The page shows it in plain words with the block's start and end only. Plan times do not move.

## Design

### 1. Find tonight's last block — `worker/sleepworker/late_busy.py` (new, pure)

`late_busy(plan, busy, tz, rules) -> dict | None`:

- **Tonight's blocks**: a block whose local start is at or after `calendar_morning_start_minutes_after_midnight` (04:00) on `plan["evening_of"]`, and whose local end is at or before that same knob on `plan["night"]`. So the day runs 04:00 to 04:00. It is the same knob and the same wall-clock-to-zone step as `runner.read_day_inputs`. A block starting 04:00 or later on the wake date belongs to the morning (`first_commitment`), so the two never overlap. Why both bounds: an all-day block (00:00–00:00) or an all-night one (22:00–06:00) is not "a late meeting". Shift work is out of scope already (the prompt says so).
- **Last**: the block with the greatest `(end_at, start_at)`.
- **Warning**, compared as aware instants with `rule_plan.instant(plan[key], tz)`. The plan is the final one, rule or LLM, so its own times count:
  - end > `bedtime_target_local` → `busy_past_bedtime`
  - else end > `wind_down_start_local` → `busy_into_wind_down`
  - else None. Ending exactly at a time does not warn.
- **Out**: `{"warning", "start_utc", "end_utc"}`, each a string. The times are RFC 3339 with Z, as `day_plan._utc`. Nothing else is read from a block, so no other field can leak (busy_blocks invariant).

`add_late_busy(plan, busy, tz, rules)` sets `plan["late_busy"]` and changes no other key.

**Why this test.** It needs no new knob. Bedtime already counts back from tomorrow's start: wake = target wake (first commitment minus `prep_minutes`, `facts._target_wake`), bed = wake − sleep need − time to fall asleep, wind-down = bed − 60 min. So "busy past wind-down or bedtime" is "the last thing tonight ends too late for how early tomorrow starts". A separate "end + wind-down + latency + need > wake" test gives the same answer on a rule plan, up to the 5-min floor. On an LLM plan it would disagree with the times the person sees.

**Why the times do not move.** The wake is fixed by tomorrow, and the plan keeps wake times steady (F117). A later bedtime would only mean less sleep, which the warning already says. Moving times would also change the 9 checks and the prompt. The user asked for a warning.

### 2. Where it is stored, and who adds it

`runner._make`: right after `day_plan.add_day(...)`, call `late_busy.add_late_busy(out["plan"], inp.busy, inp.tz, setup.rules)`. Both the direct path and the batch path (`_apply`) go through `_make`, so rule plans, LLM plans and batch answers all get it from code. `inp.busy` already holds every block from 04:00 on the evening to 12:00 on the wake date.

**A new key, not `warnings`.** The model writes `warnings`, and `_times_within_rules` requires it to equal `rule_plan.warnings_for(...)`. Putting the calendar codes there would mean either the model computes them (it sees `busy_today` clipped at 24:00, so a 23:00–00:30 block reads "23:00–24:00"), or every LLM plan fails its checks and falls back to a rule plan, losing its advice. A code-added key, like `day`, keeps the checks, the prompt (prompt-9), the answer schema and `template.explain` unchanged. `late_busy` sits outside the 9 checks the same way `day` and `advice` do.

No change to `read_day_inputs` or the hashes, so shipping this re-plans no one. A new or changed evening block already changes `replan_hash` and re-plans under today's rules: at most 2 plans a night, before bedtime, and with a model planner only while no plan of the night came from one.

### 3. The page — `web/src/lib/plan.ts`, `web/src/ui/Dashboard.tsx`

- `plan.ts`: `interface LateBusy { warning: string; start_utc: string; end_utc: string }`; `Plan.late_busy?: LateBusy | null` (older rows have no key).
- `lateBusyText(plan: Plan, tz: string): string | null`. It reads only `warning`, `start_utc` and `end_utc`. Clocks come from `clock(utc, tz)`, plan times from `hhmm(...)`, the gap from `duration((wake_time_utc − end_utc) / 1000)`:
  - `busy_past_bedtime`: `Busy {start}–{end} tonight. That is past your bedtime ({bed}). Only {gap} are left until your alarm at {wake}.`
  - `busy_into_wind_down`: `Busy {start}–{end} tonight. That runs into your wind-down ({wind}). Keep a few calm minutes before bed at {bed}.`
  - Missing key, null, or an unknown code → null.
- `Dashboard.tsx`, TonightCard: the `warnings` list renders when `isTonight && (plan.warnings.length > 0 || late !== null)`. The late line is one more `<li>`, as a text node. It is code-made, so it shows when AI advice is off too.

## Invariants this keeps

- **busy_blocks hold start, end, tz only**: `late_busy` copies start and end only. The page reads only those (G3, G9).
- **A missing value stays null**: no block tonight, or no calendar, gives `late_busy: null`, never a made-up time. Old rows have no key and show nothing.
- **UTC**: stored times are `*_utc` with Z.
- **A re-plan inserts a new row; plans never overwritten**: the key is set before the insert, in `_make`.
- **One model answer a night**, **`settings.ai_advice`**: no new call. The prompt and `PROMPT_VERSION` do not change. The model never sees `late_busy`.
- **Plan or model text shows only as plain text**: React text node, fixed strings.
- No migration, no dependency, no new knob (`rules-2` unchanged), no new log field.

## Gates

Fixture: `web/tests/fixtures/day-plan.json`. It is America/Toronto (UTC−5), evening 2026-12-15, wind-down 22:35, bed 23:35, wake 2026-12-16T07:45. Blocks are made with `day_fixtures.block`. `B` is `dx.blocks()`. Stubs: `late_busy` returns None, `add_late_busy` does nothing, `lateBusyText` returns null.

- **G1** (unit, `worker/tests/test_late_busy.py`). One assert over the whole list, so the None rows cannot pass alone. `late_busy(plan, B + extra, TZ, rules)` for each `extra`:
  `[]` → None; 21:00–22:35 → None; 22:00–23:00 → `busy_into_wind_down`, `2026-12-16T03:00:00Z`, `2026-12-16T04:00:00Z`; 22:00–23:35 → into, end `04:35:00Z`; 23:00–00:30 (+1 day) → `busy_past_bedtime`, `04:00:00Z`, `05:30:00Z`; 21:30–22:00 plus 23:00–23:50 → past, `04:00:00Z`, `04:50:00Z`; wake date 01:00–02:00 → past, `06:00:00Z`, `07:00:00Z`; wake date 04:00–05:00 → None; evening 00:00 to wake date 00:00 → None; wake date 00:00 to the next 00:00 → None; 22:00 to wake date 06:00 → None; evening 03:00–23:00 → None.
- **G2** (unit). The plan's own times count. Block 22:30–23:20 gives `busy_into_wind_down` on the fixture. It gives `busy_past_bedtime` (`03:30:00Z`, `04:20:00Z`) on a copy with bed `2026-12-15T23:05` and wind-down `2026-12-15T22:05`.
- **G3** (unit). Blocks carrying an extra `"title": "SENTINEL"` key: the result's keys are exactly `{"warning", "start_utc", "end_utc"}`, and `"SENTINEL"` is not in `json.dumps(result)`. `add_late_busy` on a deep copy: every key but `late_busy` equals the original's, `warnings` and `explanation` included.
- **G4** (unit, `worker/tests/test_web_plan_fixture.py`). The top-keys test moves to `set(real) | {"day", "late_busy"}`. The three fixtures get `"late_busy": null`. New `web/tests/fixtures/late-busy-plan.json` = day-plan.json with `late_busy` `{busy_past_bedtime, 2026-12-16T04:00:00Z, 2026-12-16T05:30:00Z}`. One test asserts each fixture's `late_busy` equals `late_busy.late_busy(...)` on its own blocks: `[]`, `dx.blocks()`, `rx.blocks()`, and `dx.blocks()` + 23:00–00:30.
- **G5** (database, `worker/tests/test_late_busy_runner.py`, `NoModel`, helpers from `test_day_runner`). The person has blocks 09:30–10:00 (evening) and 08:30–09:00 (wake date). At 05:00, one row with `plan.get("late_busy", "missing") is None`. Add 22:00–23:00, run at 05:40: 2 rows. Row 2 has `late_busy` == into, `03:00:00Z`, `04:00:00Z`; bed `2026-12-15T23:35`; `warnings == []`. Row 1 is unchanged.
- **G6** (database, sync claude, `test_worker_scale.run(..., batch=False)`). A `person()` plus 23:00–00:45 (+1 day). Their plan is bed 00:30, wind-down 23:30. The reply is `test_advice_runner.answer`. Stored: `engine.kind == "llm"`, `late_busy` == past, `2026-12-16T04:00:00Z`, `2026-12-16T05:45:00Z`.
- **G7** (database, batch). Same person and block, sent at 05:00 and ended with that answer, applied at 05:20. `engines == [("llm", None, True)]` and the same `late_busy`.
- **G8** (web, `web/tests/late_busy.test.ts`). One `deepEqual` over a list. late-busy-plan.json, `America/Toronto` → `Busy 23:00–00:30 tonight. That is past your bedtime (23:35). Only 7 h 15 min are left until your alarm at 07:45.` With late_busy set to into, `03:00:00Z`, `04:00:00Z` → `Busy 22:00–23:00 tonight. That runs into your wind-down (22:35). Keep a few calm minutes before bed at 23:35.` Key missing → null; null → null; warning `"x"` → null.
- **G9** (web, same file). A late_busy with an extra `title: "SENTINEL"`: the text does not contain `SENTINEL`.

## Order of work

1. Gates G1–G9, the stubs, and the fixture edits, in one commit. Run them and show each failing.
2. `late_busy.py`, plus the one call in `runner._make`.
3. `plan.ts` and `Dashboard.tsx`.
4. Docs. In `docs/project.md`, the worker line becomes "code adds the day items (`plan->'day'`) and the late-busy warning (`plan->'late_busy'`)", and the web style line names `lateBusyText`. Also `BACKLOG.md`, and `handoff.md`.

## Assumptions

- A1: "Last thing tonight" is the latest-ending block that both starts and ends inside 04:00 to 04:00. Google merges overlapping busy times, so a meeting merged into an all-day block is not seen (a missed warning, never a false one).
- A2: "How early the next day is" is the plan's wake, which already moves for a first commitment, at most 120 min earlier.
- A3: The text lives on the page, like the four existing codes. The worker stores codes and times, not sentences.
- A4: Only TonightCard shows it. The Now card and the strip are unchanged.

## Out of scope (to `BACKLOG.md`)

- With `PLANNER=claude` and AI on, a block added after a model plan makes no re-plan (one-plan-a-day), so that night shows no warning. Fixing it means refreshing code-made keys without a model call. That touches the "never overwritten" and "one model answer" invariants, so it needs its own plan.
- Telling the model about the late block, so its advice can answer it.
- A night-time block that crosses 04:00, and shift work.

## Open questions

- Q1 (not blocking; for the pull request): is the gap in the first Out of scope item acceptable for now? With `PLANNER=none` (the default), a block added before bedtime re-plans and gets the warning.
