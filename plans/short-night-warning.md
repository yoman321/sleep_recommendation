# short-night-warning

_Status: frozen 2026-12-19._ Asked by the user, 2026-12-19: "I think it should have a feature such that it sees how later your last "meeting"/last thing to do is, and see how early your next day is, and warns you about it". Before that, in the same chat: "does our app build recommendations built on when the calendar tells us we're busy such as for example telling you the meeting is ending late or something, and it will affect your sleep".

## Goal

1. **A late block is silent.** A busy block tonight, such as 22:00–23:30, sets no fact (`facts.first_commitment` reads only 04:00–12:00 on the wake date) and moves nothing. It shows only in the recap's `busy_today` line, which only the model reads. The person gets no warning that it eats their wind-down or their sleep.
2. **A too-early start is silent.** `facts._target_wake` moves the wake at most `calendar_max_wake_earlier_minutes` (120) before the usual wake. Usual wake 08:00, first commitment 06:00, prep 60 min: the plan wakes at 06:00, not 05:00, and says nothing.
3. **The page has nowhere to say it.** `Dashboard.tsx` shows `plan.warnings` only. Those are the four "already passed" codes, checked against the plan's times (`checks._times_within_rules`, last line).

**Done when** every plan made after this ships has `late_busy` and `early_start`, each null or a warning (below). The page shows them in plain words, with block start and end only. Plan times do not move. Rows made before this have neither key and show nothing. One known gap: with a model planner, a block added after the night's model plan makes no re-plan, so that night keeps a stale null and shows no warning (Out of scope).

## Design

### 1. Code-made warnings — `worker/sleepworker/busy_warnings.py` (new, pure)

`late_busy(plan, busy, tz, rules) -> dict | None`:

- **Tonight's blocks**: a block whose local start is at or after `calendar_morning_start_minutes_after_midnight` (04:00) on `plan["evening_of"]`, whose local end is at or before that same knob on `plan["night"]`, and whose start is before the plan's wake (`wake_time_local`). So the day runs 04:00 to 04:00, cut at the wake. It is the same knob and the same wall-clock-to-zone step as `runner.read_day_inputs`. A block starting at the wake or 04:00 or later on the wake date belongs to the morning. Why both bounds: an all-day block (00:00–00:00) or an all-night one (22:00–06:00) is not "a late meeting". Shift work is out of scope already (the prompt says so).
- **Last**: the block with the greatest `(end_at, start_at)`.
- **Warning**, compared as aware instants with `rule_plan.instant(plan[key], tz)`. The plan is the final one, rule or LLM, so its own times count:
  - end > `bedtime_target_local` → `busy_past_bedtime`
  - else end > `wind_down_start_local` → `busy_into_wind_down`
  - else None. Ending exactly at a time does not warn.
- **Out**: `{"warning", "start_utc", "end_utc"}`, each a string, RFC 3339 with Z, as `day_plan._utc`. Nothing else is read from a block (busy_blocks invariant).

`early_start(plan, busy, tz, rules, prep_minutes) -> dict | None`:

- **First block**: the earliest local start in the `facts.first_commitment` window: from `calendar_morning_start_minutes_after_midnight` (incl.) to `calendar_morning_end_minutes_after_midnight` (excl.) on `plan["night"]`. None → None.
- **Warning** when `start − instant(wake_time_local) < prep_minutes` minutes. Equal does not warn. The plan's own wake counts, so an LLM wake set earlier clears it.
- **Out**: `{"start_utc", "prep_minutes"}`. Only the block's start is read.

`add_warnings(plan, busy, tz, rules, prep_minutes)` sets `plan["late_busy"]` and `plan["early_start"]` and changes no other key.

**Why this test for late blocks.** It needs no new knob. Bedtime already counts back from tomorrow's start: wake = target wake, bed = wake − sleep need − time to fall asleep, wind-down = bed − 60 min. So "busy past wind-down or bedtime" is "the last thing tonight ends too late for how early tomorrow starts". On an LLM plan a separate formula would disagree with the times the person sees. The one case the wake does not follow tomorrow's start is the 120-min clamp, and `early_start` names it.

**Why the times do not move.** The wake is fixed by tomorrow and kept steady (F117). A later bedtime would only mean less sleep, which the warning already says. Moving times would also change the 9 checks and the prompt. The user asked for a warning.

### 2. Where it is stored, and who adds it

`runner._make`: right after `day_plan.add_day(...)`, call `busy_warnings.add_warnings(out["plan"], inp.busy, inp.tz, setup.rules, inp.prep_minutes)`. Both the direct path and the batch path (`_apply`) go through `_make`, so rule plans, LLM plans and batch answers all get them from code. `inp.busy` already holds every block from 04:00 on the evening to 12:00 on the wake date.

**New keys, not `warnings`.** The model writes `warnings`, and `_times_within_rules` requires it to equal `rule_plan.warnings_for(...)`. Putting the calendar codes there would mean either the model computes them (it sees `busy_today` clipped at 24:00), or every LLM plan fails its checks and falls back to a rule plan, losing its advice. Code-added keys, like `day`, keep the checks, the prompt (prompt-9), the answer schema and `template.explain` unchanged.

No change to `read_day_inputs` or the hashes, so shipping this re-plans no one. A new or changed evening block already changes `replan_hash` and re-plans under today's rules.

### 3. The page — `web/src/lib/plan.ts`, `web/src/ui/Dashboard.tsx`

- `plan.ts`: `LateBusy { warning: string; start_utc: string; end_utc: string }`, `EarlyStart { start_utc: string; prep_minutes: number }`; `Plan.late_busy?: LateBusy | null`, `Plan.early_start?: EarlyStart | null` (older rows have no key).
- Each text function takes only `plan`. Clocks are `clock(utc, plan.timezone)`, the zone the plan's local times are in, so all times in a line agree. Plan times are `hhmm(...)`, gaps `duration(seconds)`.
- `lateBusyText(plan): string | null`, reading only `warning`, `start_utc`, `end_utc`:
  - `end_utc >= wake_time_utc` (either code): `You are busy {start}–{end}. That is past your bedtime ({bed}) and your alarm at {wake}.`
  - `busy_past_bedtime`: `You are busy {start}–{end}. That is past your bedtime ({bed}). Only {gap} are left until your alarm at {wake}.`, gap = wake_time_utc − end_utc.
  - `busy_into_wind_down`: `You are busy {start}–{end}. That runs into your wind-down ({wind}). Keep a few calm minutes before bed at {bed}.`
  - Missing key, null, or an unknown code → null.
- `earlyStartText(plan): string | null`, reading only `start_utc`, `prep_minutes`; gap = start_utc − wake_time_utc:
  - gap > 0: `Your first thing tomorrow starts at {start}. Your alarm at {wake} leaves {gap} to get ready, not the {prep} you set.`
  - gap ≤ 0: `Your first thing tomorrow starts at {start}. Your alarm is at {wake}, so set an earlier one.`
  - Missing or null → null.
- `warningLines(plan): string[]`: `plan.warnings` as `warningText(w) || w`, then the late line, then the early line, each when not null.
- `Dashboard.tsx`, TonightCard: `const lines = warningLines(plan)`; the list renders when `isTonight && lines.length > 0`, one `<li>` text node per line. Code-made, so it shows when AI advice is off too.

## Invariants this keeps

- **busy_blocks hold start, end, tz only**: `late_busy` copies start and end only, `early_start` start only. The page reads only those (G3, G9).
- **A missing value stays null**: no block, or no calendar, gives null, never a made-up time. Old rows have no key and show nothing.
- **UTC**: stored times are `*_utc` with Z.
- **A re-plan inserts a new row; plans never overwritten**: the keys are set before the insert, in `_make`.
- **One model answer a night**, **`settings.ai_advice`**: no new call. The prompt and `PROMPT_VERSION` do not change. The model never sees the keys.
- **Plan or model text shows only as plain text**: React text nodes, fixed strings.
- No migration, no dependency, no new knob (`rules-2` unchanged), no new log field.

## Gates

Fixture: `web/tests/fixtures/day-plan.json`: America/Toronto (UTC−5), evening 2026-12-15, wind-down 22:35, bed 23:35, wake 2026-12-16T07:45 (`12:45:00Z`). Blocks from `day_fixtures.block`; `B` is `dx.blocks()` (first commitment 08:30). Stubs: `late_busy` and `early_start` return None, `add_warnings` does nothing, `lateBusyText` and `earlyStartText` return null, `warningLines` returns the code lines only (today's behavior). Every gate below fails on the stubs.

- **G1** (unit, `worker/tests/test_busy_warnings.py`). One assert over the whole list. `late_busy(plan, B + extra, TZ, rules)` for each `extra`:
  `[]` → None; 21:00–22:35 → None; 22:00–23:00 → `busy_into_wind_down`, `2026-12-16T03:00:00Z`, `2026-12-16T04:00:00Z`; 22:00–23:35 → into, end `04:35:00Z`; 23:00–00:30 (+1 day) → `busy_past_bedtime`, `04:00:00Z`, `05:30:00Z`; 21:30–22:00 plus 23:00–23:50 → past, `04:00:00Z`, `04:50:00Z`; wake date 01:00–02:00 → past, `06:00:00Z`, `07:00:00Z`; wake date 04:00–05:00 → None; evening 00:00 to wake date 00:00 → None; wake date 00:00 to the next 00:00 → None; 22:00 to wake date 06:00 → None; evening 03:00–23:00 → None.
- **G1b** (unit). A copy with wake `2026-12-16T03:30`, bed `2026-12-15T20:15`, wind-down `2026-12-15T19:15`. One assert over: wake date 03:00–03:45 → past, `08:00:00Z`, `08:45:00Z`; 03:30–03:50 → None; 02:00–03:00 → past, `07:00:00Z`, `08:00:00Z`; 02:00–03:00 plus 03:30–03:50 → past, `07:00:00Z`, `08:00:00Z`.
- **G2** (unit). The plan's own times count. Block 22:30–23:20 gives `busy_into_wind_down` on the fixture, and `busy_past_bedtime` (`03:30:00Z`, `04:20:00Z`) on a copy with bed `2026-12-15T23:05` and wind-down `2026-12-15T22:05`.
- **G11** (unit). One assert over `early_start(plan, busy, TZ, rules, prep)`: `(B, 45)` → None; `(B, 46)` → `{"start_utc": "2026-12-16T13:30:00Z", "prep_minutes": 46}`; `(B + wake date 07:30–08:00, 45)` → `{12:30:00Z, 45}`; `(B + wake date 03:30–03:50, 45)` → None; `([evening 09:30–10:00, wake date 12:00–13:00], 45)` → None; `([], 45)` → None.
- **G3** (unit). Blocks carrying an extra `"title": "SENTINEL"` key: `late_busy`'s keys are exactly `{"warning", "start_utc", "end_utc"}` and `early_start`'s (prep 46) exactly `{"start_utc", "prep_minutes"}`; `"SENTINEL"` is in neither `json.dumps`. `add_warnings` on a deep copy: every key but `late_busy` and `early_start` equals the original's, `warnings` and `explanation` included.
- **G4** (unit, `worker/tests/test_web_plan_fixture.py`). The top-keys test moves to `set(real) | {"day", "late_busy", "early_start"}`, and the three fixtures get both keys as null. That part is a shape check only: it passes before the work. The gate part: new `web/tests/fixtures/late-busy-plan.json` = day-plan.json with `late_busy` `{busy_past_bedtime, 2026-12-16T04:00:00Z, 2026-12-16T05:30:00Z}`, and one test asserts each fixture's two keys equal `late_busy(...)` and `early_start(...)` on its own blocks and prep: `[]`/60, `dx.blocks()`/45, `rx.blocks()`/`dx.PREP`, and `dx.blocks()` + 23:00–00:30 / 45. G5–G7 and G10 gate that the worker stores the keys.
- **G5** (database, `worker/tests/test_busy_warnings_runner.py`, `NoModel`, helpers from `test_day_runner`). The person (`seed`, prep 45) has blocks 09:30–10:00 (evening) and 08:30–09:00 (wake date). At 05:00, one row with `plan.get("late_busy", "missing") is None` and `plan.get("early_start", "missing") is None`. Add 22:00–23:00, run at 05:40: 2 rows. Row 2 has `late_busy` == into, `03:00:00Z`, `04:00:00Z`; bed `2026-12-15T23:35`; `warnings == []`. Row 1 is unchanged.
- **G10** (database, same file). A `seed` person, prep 45, blocks 09:30–10:00 (evening) and 07:00–07:30 (wake date). At 05:00, one row: wake `2026-12-16T06:40` (the clamp: 08:40 − 120), `early_start == {"start_utc": "2026-12-16T12:00:00Z", "prep_minutes": 45}`, `late_busy` None.
- **G6** (database, sync claude, `test_worker_scale.run(..., batch=False)`). A `person()` plus 23:00–00:45 (+1 day). Their plan is bed 00:30, wind-down 23:30. The reply is `test_advice_runner.answer`. Stored: `engine.kind == "llm"`, `late_busy` == past, `2026-12-16T04:00:00Z`, `2026-12-16T05:45:00Z`, and `"early_start" in plan`.
- **G7** (database, batch). Same person and block, sent at 05:00 and ended with that answer, applied at 05:20. `engines == [("llm", None, True)]`, the same `late_busy`, and `"early_start" in plan`.
- **G8** (web, `web/tests/late_busy.test.ts`). One `deepEqual` over a list. late-busy-plan.json → `You are busy 23:00–00:30. That is past your bedtime (23:35). Only 7 h 15 min are left until your alarm at 07:45.` With late_busy into, `03:00:00Z`, `04:00:00Z` → `You are busy 22:00–23:00. That runs into your wind-down (22:35). Keep a few calm minutes before bed at 23:35.` A copy with wake local `2026-12-16T03:30`, wake utc `2026-12-16T08:30:00Z`, bed local `2026-12-15T20:15`, late_busy past `08:00:00Z`–`08:45:00Z` → `You are busy 03:00–03:45. That is past your bedtime (20:15) and your alarm at 03:30.` Key missing → null; null → null; warning `"x"` → null. `earlyStartText` on day-plan.json with `{13:30:00Z, 60}` → `Your first thing tomorrow starts at 08:30. Your alarm at 07:45 leaves 45 min to get ready, not the 1 h you set.`; with `{12:30:00Z, 45}` → `Your first thing tomorrow starts at 07:30. Your alarm is at 07:45, so set an earlier one.`; missing → null; null → null.
- **G9** (web, same file). late_busy and early_start each with an extra `title: "SENTINEL"`: each text equals the G8 string for the same values and does not contain `SENTINEL`.
- **G12** (web, same file). `warningLines`: late-busy-plan.json (`warnings: []`) → exactly `[the G8 past line]`; day-plan.json → `[]`; day-plan.json with `warnings: ["bedtime_already_passed"]` and early_start `{12:30:00Z, 45}` → `["Your bedtime has passed. Head to bed when you can.", the G8 "set an earlier one" line]`.

## Order of work

1. Gates G1–G12, the stubs, and the fixture edits, in one commit. Run them and show each failing.
2. `busy_warnings.py`, plus the one call in `runner._make`.
3. `plan.ts` and `Dashboard.tsx`.
4. Docs. In `docs/project.md`, the worker line becomes "code adds the day items (`plan->'day'`) and the calendar warnings (`plan->'late_busy'`, `plan->'early_start'`)", and the web style line names `warningLines`. Also `BACKLOG.md`, and `handoff.md`.

## Assumptions

- A1: "Last thing tonight" is the latest-ending block that starts and ends inside 04:00 to 04:00 and starts before the plan's wake. Google merges overlapping busy times, so a meeting merged into an all-day block is not seen (a missed warning, never a false one).
- A2: "How early the next day is" is the plan's wake, which moves for a first commitment at most 120 min earlier; when that leaves less than `users.prep_minutes` before the first commitment, `early_start` says so.
- A3: The text lives on the page, like the four existing codes. The worker stores codes and times, not sentences.
- A4: Only TonightCard shows them. The Now card and the strip are unchanged.
- A5: Clocks show in `plan.timezone`, not `me.timezone`, so they match the plan's own times.

## Out of scope (to `BACKLOG.md`)

- With `PLANNER=claude` and AI on, a block added after a model plan makes no re-plan (one-plan-a-day), so that night keeps a stale null. Fixing it means refreshing code-made keys without a model call. That touches the "never overwritten" and "one model answer" invariants, so it needs its own plan.
- Telling the model about the late block or the short prep, so its advice can answer them.
- A night-time block that crosses 04:00, and shift work.
- Changing the 120-min clamp itself.

## Open questions

- Q1 (not blocking; for the pull request): is the gap in the first Out of scope item acceptable for now? With `PLANNER=none` (the default), a block added before bedtime re-plans and gets the warning.

## Review

1. **medium** — Design 1 / Design 3 (`busy_past_bedtime` text) and G1/G8. The wake can sit before 04:00: a first commitment at 04:00 minus up to 120 min of prep gives wake 02:00. A block ending 03:00 is inside the 04:00–04:00 window, ends after the bedtime, and ends after the wake. `(wake_time_utc − end_utc)` is then negative and `duration` prints "-30 min" ("Only -30 min are left"). Fix: when `end_utc >= wake_time_utc`, `lateBusyText` uses a different line with no gap (for example "Busy {start}–{end} tonight. That is past your alarm at {wake}."), or the worker bound is `min(night 04:00, plan wake)`. Add one G1 row and one G8 row for it.
2. **low** — Done when. "Every stored plan has `late_busy`" is false for old rows (no key) and for the Out of scope case (a model plan, then a later block: `late_busy` stays null and the person is told nothing, which reads as "no problem"). Fix: say "every plan made after this ships", and name the stale-null case in the same line, not only in Out of scope.
3. **low** — Gates G8/G9. They test `lateBusyText` only. The Dashboard condition `plan.warnings.length > 0 || late !== null` and the plain-text `<li>` have no gate, and `warnings` empty plus `late_busy` set is exactly the case that would be missed. Fix: one `node --test` that renders TonightCard (or pulls the condition into a small `lib/` function such as `showWarnings(plan, late, isTonight)`) and asserts the list shows with `warnings: []`.
4. **low** — Gate G4. The top-keys assert (`set(real) | {"day", "late_busy"}`) and the three `"late_busy": null` fixture edits pass before any implementation, so that part is not a gate. The fixture-equals-`late_busy()` part does fail on the stub, so the test as a whole is fine. Fix: state in the plan that the key-set assert is a shape check only, and that G5-G7 are the gates for "the worker stores the key".
5. **low** — Design 3. `lateBusyText(plan, tz)` names `tz` but not where `Dashboard.tsx` gets it. Fix: say it is `plan.timezone`, the zone the plan's own local times are in, so the clock times and `bed`/`wind` agree.
6. **low** — Design 3 text. "tonight" is wrong for a block that runs past midnight (23:00–00:30), and the plan's own G8 string shows it. Fix: drop "tonight" from both lines, or word it "this evening".

## Decisions

1. Applied, both ways: the worker drops blocks that start at or after the plan's wake, and `lateBusyText` uses a no-gap line when `end_utc >= wake_time_utc`; G1b and one G8 row added.
2. Applied: Done when now says "every plan made after this ships", names old rows, and names the stale-null gap in the same paragraph.
3. Applied (the `lib/` option): `warningLines(plan)` builds the list; TonightCard renders it when `isTonight && lines.length > 0`; G12 asserts `warnings: []` plus `late_busy` gives exactly one line.
4. Applied: G4 says the key-set assert is a shape check only; G5–G7 and G10 gate that the worker stores the keys.
5. Applied another way: the text functions take only `plan` and use `plan.timezone` inside, so no caller can pass a zone that disagrees (A5).
6. Applied: both lines start "You are busy {start}–{end}." with no "tonight"; G8 strings updated.
7. (main session) Applied: the clamp is the "how early your next day is" half of the request and is silent today; new code-made key `early_start` warns when the plan's wake leaves less than `prep_minutes` before the first commitment, gated by G11 (unit), G10 (database, wake 06:40 vs 07:00 with prep 45), G8, G9, G12. Changing the clamp itself goes to Out of scope.
