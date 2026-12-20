# sleep-focus-page

_Status: frozen 2026-12-19, after two gradings (`## Decisions`, `## Decisions 2`) and the user's answers (`## Answers`)._ Asked by the user, 2026-12-19: "I feel like there are a lot of info that aren't needed on this webpage, like the only things that should be on the webpage after the login and the setup are details that can affect sleep, not some generic data such as steps, do research if needed". The main session checked `data/research/findings.csv` and proposed a cut/keep/change/add list; the user answered "Yes, plan it" to exactly that list (below).

## Goal

1. **Data with no link to sleep.** `TodayCard` (`web/src/ui/Dashboard.tsx`) shows steps, calories, activity score, a 7-day steps chart and a daytime heart-rate chart. No finding links them to sleep; they push sleep facts down.
2. **Workouts say nothing about tonight.** Only timing matters: ending 4 h or more before sleep has no measured effect (F021); late and hard does (F014, F020).
3. **Sleep facts the app has are not shown.** Bed and wake vs usual (F038, F117), sleep debt and extra sleep (F040, F073–F079), what was far from usual (`recap.OFF`, all 7 keys), naps near bed (F053).

**Done when** the page reads no steps, calories, activity score or heart-rate series; the two new card bodies are exactly what `todayView` and `lastNightView` return (Design 1, G10, G11); every new number comes from an existing route; a missing value shows `DASH` or no line, never 0; `recharts` is gone from `web/package.json` and its lock. Things the app cannot see (light, screens, room heat, alcohol unless logged) stay plan items and advice, not stats. No worker, gateway, model or migration change.

## Design

### 1. The page after the change

| Card | Shows | From |
|---|---|---|
| Right now (`NowCard`) | unchanged | plan |
| Tonight (`TonightCard`) | unchanged, warnings included | plan |
| Today, before bed (replaces `TodayCard`) | `todayView(plan, workouts, naps, today)` | workouts read, night detail `naps`, current plan |
| How you slept (`LastNightCard`) | the 7 stats as today; then `lastNightView(detail, rows, logs, needHours, today)` | night detail, nights read, manual-logs read, plan |

"Current plan" is `tonight.data.plan?.plan` (`pickCurrent`), never `latest`: an old night's bedtime says nothing about today. `needHours` is the `sleep_need_hours` of the row `TonightCard` shows (`plan ?? latest`), so the two cards agree; null when there is no row.

`Line = {text, warn}`, `Section = {heading: string | null, lines: Line[]}`. A null heading shows no heading.

**`todayView(plan: Plan | null, workouts, naps, today) -> Section[]`**, `today` = D:
- `plan?.night === addDays(today, 1)` (a plan for tonight): `[{heading: "Workouts", lines: workoutLines(...)}, {heading: "Naps", lines: napLines(...)}]`; an empty list becomes the one line `"No workouts recorded today."` / `"No naps recorded today."` (warn false).
- `plan?.night === today` (after midnight, before last night's bedtime; `pickCurrent`): the bed is earlier today, so today's workouts and naps all sit after it and the evening ones it concerns are not read. One section, heading null, one line `"Last night's plan runs until its {bed} bedtime. Today's workouts and naps show here after that."` warn false. Nothing is judged.
- else (no plan): heading null, one line `"No plan for tonight yet, so there is no bedtime to compare."` warn false.

**`lastNightView(detail, rows, logs, needHours, today) -> {schedule, sections}`**, `labels = detail?.night.labels ?? null`:
- `schedule` = `labels ? scheduleRows(labels) : null` (the screen shows it under "Bed and wake").
- With labels: `{heading: "Far from your usual", lines}`, `{lines, compared, known} = offLines(labels, readinessUsual(rows ?? [], today), restedToday(logs ?? [], today))`: the lines when there are any. Else, only when `rows !== null` and `logs !== null` (both reads loaded; otherwise readiness or rested may be missing, so no all-clear is claimed and the section is left out): `compared > 0` → `"Nothing far from your usual last night."`; else `known` → `"Last night's numbers are not in yet."`; else `"Not enough nights yet to know your usual."`. Warn false.
- With `rows !== null` (null = the read failed or is loading; the screen shows its error): `{heading: "Sleep debt", lines: debtLines(...)}` (1 or 2 lines), warn false.

All new logic is plain functions in **`web/src/lib/focus.ts`** (new, no React), tested under `node --test`. The screen only renders their strings. Clocks use `plan.timezone`, as `plan.ts` does. Lines are plain text; a line with `warn: true` uses the `.warnings li` look.

### 2. Reads — `web/src/lib/api.ts`, `reads.ts`

- `readUrls` drops `steps` and `heartRate`, adds:
  - `nights: ${u}/nights?from=D−28&to=D+1&limit=29` (the mounted nights list; rows carry `day`, `labels`, `flags`). D = today in the person's zone; night D is last night (a night's date is its wake date). Nights D−6..D feed the debt; D−28..D−1 feed readiness's usual (`recap._readiness_usual`: `[evening − 28, evening − 1]`, evening = D). One read, not two.
  - `logs: ${u}/manual-logs?from=D−1&to=D+2&limit=100` (mounted; filter on `occurred_at`, dates as UTC midnight, `respond.go:160`). The list has no `kind` filter (`store.ListFilter`: from, to, limit), so the page keeps `kind === "rested_rating"` and drops the rest unread; no note is ever shown. D−1..D+2 UTC holds every instant whose local date is D in any zone (UTC−12..+14).
- `Api` drops `stepsWeek` and `heartRate`; adds `recentNights(me, now): Promise<NightRow[]>` and `restedLogs(me, now): Promise<ManualLog[]>`. `NightRow = {day, labels, flags}`; `ManualLog = {kind, occurred_at, tz, value}`. Both map each reply item to exactly those keys, so `note` and every other column are dropped at the call (G13). `NightDetail.night` gains `labels: Record<string, unknown> | null`.
- `reads.ts`: `Read` = `tonight | workouts | last | nights | logs`; after a kept refresh `workouts`, `last`, `nights` read again. `logs` does not: a refresh fetches Oura, not manual logs.
- No gateway change: night detail already returns `night.labels` (`store.Reads.NightDetail`); `/nights` and `/manual-logs` are mounted (`server.go:122-123`).

### 3. Workouts (Goal 2) — `workoutLines(workouts, plan) -> {text, warn}[]`

Sorted by `start_at`. `cutoff = plan.workout_cutoff_utc`, `bed = plan.bedtime_target_utc`. The 4-h rule's source is the plan's own cutoff: a rule plan sets it at bed − `workout_cutoff_hours_before_bedtime` (4.0, F021, `rules-2.toml`); an LLM plan may set it later (≥ 1 h, F014, `checks.py`). Comparing to the plan keeps the line in step with "Finish hard workouts HH:MM" on the timeline, and puts no 4 in a second place. **Hard** = Oura `intensity` exactly `"hard"` (Oura gives `easy`, `moderate`, `hard`; `db/migrations/0001_init.up.sql`). `Desc` = `Intensity sport` (`Hard cycling`), or `Sport` when intensity is null; `_` → space.

- `end ≤ cutoff`: `"{Desc} ended {end}, by your {cutoff} cutoff. No effect on tonight expected."` warn false.
- `cutoff < end < bed`, hard: `"{Desc} ended {end}, {gap} before bed. That is past your {cutoff} cutoff, so sleep may come later."` warn true.
- same, easy or moderate: `"{Desc} ended {end}, {gap} before bed. That is past your {cutoff} cutoff, but a lighter workout matters less than a hard one."` warn false (Q1: only hard ones warn; F020: later and harder is worse, "choose a lighter session"; F021 says nothing of lighter ones inside 4 h, so no "only").
- same, intensity null: `"{Desc} ended {end}, {gap} before bed. Hard workouts should end by {cutoff}; the ring did not say how hard this was."` warn false.
- `end ≥ bed`: `"{Desc} ended {end}, after your {bed} bedtime."` warn = hard.

`gap` = `duration(bed − end)`. No kcal, heart rate or length.

### 4. Naps (Goal 3d) — `napLines(naps, plan) -> {text, warn}[]`

Naps are night detail D's `naps`: the worker's own split of day D's sessions (`nights._core`), so the page does not re-decide what a nap is. `NAP_CUTOFF_HOURS = 7` (F053, `nap_cutoff_h`; the only copy: no rules knob has it), measured from nap end to `bed`.

- `bed − end ≥ 7 h`: `"Nap {start}–{end}, {gap} before bed. Early enough: no effect on tonight expected."` warn false.
- `0 < bed − end < 7 h`: `"Nap {start}–{end}, {gap} before bed. A nap this close to bed can make it harder to fall asleep."` warn true.
- `end ≥ bed`: `"Nap {start}–{end}, after your {bed} bedtime."` warn true (as workouts; no negative gap).

### 5. Bed and wake (Goal 3a) — `scheduleRows(labels) -> {label, last, usual, diff}[]`

Two rows, `In bed` and `Woke`, all from the night's `labels` (one source, same zones as the medians): `last` = `main_sleep_start_local_time` / `main_sleep_end_local_time`; `usual` = `after6pm(baseline_28_days.{bedtime|wake}_minutes_after_6pm.median)` (`after6pm` exported from `now.ts`, floors like `recap._clock`); `diff` from `difference_from_baseline.*`: `m = Math.round(Math.abs(d))`, sign from `d` (so ±0.5 rounds alike and no `-0`): `"50 min later"`, `"20 min earlier"`, `"same as usual"` when m = 0, `""` when null. Missing → `DASH`. No "far" flag: the worker has no threshold for bed or wake and this plan makes none.

### 6. Far from usual (Goal 3c) — `offLines(labels, readinessUsual, rested) -> {lines, compared, known}`

**Reuses the worker's definition, mirrored, with a parity gate.** The plan does not carry it: the recap is built only when AI is on, and `engine.advice_worst` holds keys only, on model plans only. A new plan key would go stale: with a model planner a night gets no re-plan after its model answer (`runner._due`), so it could disagree with the night detail beside it. So the page judges the same data the worker's recap reads.

`focus.ts` mirrors `recap.py`: `WORST_ORDER` (7: sleep, rested, readiness, efficiency, fall_asleep, hrv, resting_hr), `OFF_RULES` (6, one per `recap.OFF` entry), `RESTED_OFF_AT = 2`, `READINESS_WINDOW_DAYS = 28`, `READINESS_MIN_NIGHTS = 7`. Lines come out in `WORST_ORDER`.

| Key | Last | Usual | Off when |
|---|---|---|---|
| sleep | `labels.total_sleep_minutes` | `baseline_28_days.total_sleep_minutes.median` | ≤ usual − 30 |
| rested | `restedToday(logs, today)` | none | ≤ 2 (`RESTED_OFF_AT`) |
| readiness | `labels.oura_readiness_score` | `readinessUsual(rows, today)` | ≤ usual − 10 |
| efficiency | `labels.sleep_efficiency_percent` | `baseline_28_days.….median` | ≤ usual − 5 |
| fall_asleep | `labels.minutes_to_fall_asleep` | same | ≥ usual + 10 |
| hrv | `labels.average_hrv_ms` | same | ≤ 0.85 × usual |
| resting_hr | `labels.lowest_heart_rate_bpm` | same | ≥ usual + 3 |

As `recap.pair`: last rounded to 1 decimal, usual rounded **half to even** (Python `round`; `Math.round(22.5)` is 23, Python gives 22), so `roundHalfEven` in `focus.ts`. Missing last or usual → no line.

- **`readinessUsual(rows, today) -> number | null`** mirrors `recap._readiness_usual` (`recap.py:92`): rows with `today − 28 ≤ day < today` and `flags.usable_for_baseline` truthy; their `labels.oura_readiness_score`, nulls dropped; at least 7 → median as Python `statistics.median` (even count: mean of the two middle, unrounded); else null. Night D itself never counts.
- **`restedToday(logs, today) -> number | null`** mirrors `recap._rested` (`recap.py:128`) and `runner.read_plan_inputs`: logs with `kind === "rested_rating"` and `value !== null` whose local date in their own `tz` (`zonedToday(log.tz, new Date(log.occurred_at))`, so a fixed offset like `-05:00` works too) is `today`; the newest by `occurred_at`; else null.

Lines (usual shown as the rounded number the rule used): `"Slept 6 h 20 min; usual 7 h"`, `"Rested rating 2 of 5 this morning"`, `"Readiness 68; usual 78"`, `"Sleep efficiency 82%; usual 88%"`, `"Took 32 min to fall asleep; usual 22 min"`, `"HRV 35 ms; usual 42 ms"`, `"Lowest heart rate 61 bpm; usual 55 bpm"`. Numbers print as `recap.py` does: sleep minutes floored to the minute as `_hm` (`int(minutes)`; not `duration`, which rounds), so 380.6 → `6 h 20 min`; every other last as `_n` (1 decimal, no `.0`), so 82.4 → `82.4%`; usuals are the rounded whole numbers. `compared` = the number of pairs with both last and usual not null, plus 1 when rested is not null: what an all-clear rests on. `known` = some usual (the five medians or readiness's) is not null; rested has no usual and does not set it. A night row with medians but every last null gives `compared` 0, `known` true: never "Nothing far". The empty-state lines are `lastNightView`'s (Design 1).

### 7. Sleep debt and extra sleep (Goal 3b) — `sleepDebt(rows, today, needHours)`, `debtLines(...)`

Window: nights `today−6 .. today` (7). A night counts when its row exists and `labels.total_sleep_minutes` is not null (null is never 0). Over counted nights: debt = Σ max(0, need × 60 − sleep); extra = Σ max(0, sleep − need × 60), with `k` = nights with sleep > need × 60. The two are **not netted**: extra sleep helps some (F040, F073, F077), but recovery is slow and partial (F073, F078, F079), and no finding gives a payback rate. The window rolling forward is what clears debt (Q2). Need minutes = `Math.round(needHours × 60)` (so 7.3 h is 438, not 437.99…). Sleep labels have 1 decimal (`nights.round1`), so each sum is rounded to 1 decimal, then floored to the minute, as `_hm` floors; the lines below go by the floored values (debt that floors to 0 is "met"; extra that floors to 0 gives no line 2).

Line 1:
- `"Last 7 nights: {debt} short of your {need} need."`, plus ` ({n} of 7 nights recorded)` before the period when n < 7.
- debt 0: `"Last 7 nights: you met your {need} need each night recorded."`

Line 2, only when extra > 0: `"{extra} extra over {k} night(s). That helps, but making up short nights takes several nights."` (`1 night`, `2 nights`).

Alone, no line 2: n = 0 → `"Last 7 nights: no sleep recorded yet."`; need null (no plan at all) → `"Sleep debt shows once your first plan is made."`.

### 8. Removed (nothing else uses them)

`web/src/lib/activity.ts` (whole file: `activitySummary`, `stepsWeek`, `hrPoints`, `Document`, `SeriesPoint`); `stepsWeek`, `heartRate`, `ReadUrls.steps/heartRate` in `api.ts`; `kcal` in `format.ts`; `Steps`, `Flame` in `Icons.tsx`; CSS `.chart-block`, `.chart`, `.wo-*`; the `recharts` import in `Dashboard.tsx`. **`recharts` leaves `web/package.json` and `web/package-lock.json`** by `npm uninstall recharts` in `web/` (approved, Q4), so its own packages leave the lock too. `react-is` goes with it: it is not in `web/package.json`, sits in the lock as `"peer": true` (`package-lock.json:1394-1399`), and only `recharts` asks for it (`package-lock.json:1451`). Never hand-edit the lock. Tests of removed or changed code go in the gates commit: the 3 activity tests in `plan_activity.test.ts`, the 2 `kcal` asserts in `time_format.test.ts`; `api.test.ts` "the dashboard reads exactly these URLs" (its `steps` and `heartRate` keys) is rewritten as G1; the 3 G12 tests in `reads.test.ts` (`repeat` with `"steps"`, `"hr"`) are rewritten as G2.

## Invariants this keeps

- A missing value stays null: `DASH` or no line, never 0; a night with null sleep is not counted as 0 sleep or 0 extra (G9); a null readiness is dropped from the usual (G12); missing lasts, or a read not loaded, never give "Nothing far from your usual" (G7, G11).
- `busy_blocks` start and end only: no new block read; `whyLines` and the warning lines are untouched.
- Plan or model text shows only as plain text; new lines are code-made strings. Manual-log notes come with the list but are dropped at the call and never shown (G13).
- Token only in `sessionStorage`; every call through `createApi` with Bearer; no URL off this machine (`make lint`).
- Times UTC from the API, shown in the plan's zone.
- `settings.ai_advice` and the model path are untouched.

## Gates

All unit, `node --test`, new file `web/tests/focus.test.ts` unless named. Fixture plan: `web/tests/fixtures/plan.json` (America/Toronto, bed 00:30 = 05:30Z, workout cutoff 20:30 = 01:30Z).

- **G1** (`api.test.ts`, cut proof) `readUrls(BASE, UID, "America/Toronto", 2026-12-15T17:00Z)` deep-equals exactly `{tonight, latest, workouts, lastNight, nights, logs, connections}`, `nights` = `U + "/nights?from=2026-11-17&to=2026-12-16&limit=29"`, `logs` = `U + "/manual-logs?from=2026-12-14&to=2026-12-17&limit=100"`; no value contains `daily_activity`, `time-series` or `heart_rate`. `createApi(...)`: `"stepsWeek" in api` and `"heartRate" in api` false; `recentNights` and `restedLogs` are functions.
- **G2** (`reads.test.ts`) `readDeps` for `workouts`, `last`, `nights` has length 3 ending in fresh; `tonight` and `logs` length 2; reads changed by fresh 3→4 are exactly `["workouts","last","nights"]` (3).
- **G3** (cut proof) `web/src/lib/activity.ts` does not exist; across `web/src/**` the counts of `stepsWeek`, `heartRate`, `hrPoints`, `activitySummary`, `from "recharts"`, `Steps, last 7 days`, `Heart rate today`, `activity score`, `kcal(` are each 0 (`kcal(`, not `kcal`: `Workout.energy_kcal` stays in the API type). `JSON.parse(web/package.json).dependencies` has no `recharts` key (3 keys before, 2 after: `react`, `react-dom`); `JSON.parse(web/package-lock.json).packages` has no `node_modules/recharts` and no `node_modules/react-is` key.
- **G4** `workoutLines`, input newest first: hard running 19:50Z–20:40Z; hard cycling 01:20Z–02:10Z; easy walking 02:00Z–02:40Z; strength_training (intensity null) 02:15Z–03:00Z (Dec 14–15). Output, in this order, exactly: `"Hard running ended 15:40, by your 20:30 cutoff. No effect on tonight expected."` (false); `"Hard cycling ended 21:10, 3 h 20 min before bed. That is past your 20:30 cutoff, so sleep may come later."` (true); `"Easy walking ended 21:40, 2 h 50 min before bed. That is past your 20:30 cutoff, but a lighter workout matters less than a hard one."` (false); `"Strength training ended 22:00, 2 h 30 min before bed. Hard workouts should end by 20:30; the ring did not say how hard this was."` (false). Boundaries: hard ending 01:30Z → `"Hard running ended 20:30, by your 20:30 cutoff. No effect on tonight expected."` false; ending 01:31Z → `"…3 h 59 min before bed. That is past…"` true; ending 05:40Z → `"Hard running ended 00:40, after your 00:30 bedtime."` true. Plan null → `[]`.
- **G5** `napLines`, naps on Dec 14: 18:00Z–18:40Z → `"Nap 13:00–13:40, 10 h 50 min before bed. Early enough: no effect on tonight expected."` false; 23:00Z–23:40Z → `"Nap 18:00–18:40, 5 h 50 min before bed. A nap this close to bed can make it harder to fall asleep."` true; 22:00Z–22:30Z → `"Nap 17:00–17:30, 7 h before bed. Early enough…"` false; 22:00Z–22:31Z → `"Nap 17:00–17:31, 6 h 59 min before bed. A nap this close…"` true; Dec 15 04:50Z–05:30Z (ends at bed) → `"Nap 23:50–00:30, after your 00:30 bedtime."` true; Dec 15 05:00Z–05:40Z → `"Nap 00:00–00:40, after your 00:30 bedtime."` true; `[]` → `[]`.
- **G6** `scheduleRows`: start `"00:40"`, end `"07:55"`, medians 350 and 810, diffs 50 and 25 → `[{In bed, 00:40, 23:50, "50 min later"}, {Woke, 07:55, 07:30, "25 min later"}]`; diff −20 → `"20 min earlier"`; 0.4 and −0.4 → `"same as usual"`; 0.5 → `"1 min later"`; −0.5 → `"1 min earlier"`; all null → both rows `DASH`, `DASH`, `""`.
- **G7** `offLines`: last 380/82/32/35/57 vs medians 420/88/22.5/42/55, readiness last null, `readinessUsual` null, rested null → exactly `["Slept 6 h 20 min; usual 7 h", "Sleep efficiency 82%; usual 88%", "Took 32 min to fall asleep; usual 22 min", "HRV 35 ms; usual 42 ms"]` (4; resting HR 57 < 58 is not off; fall asleep is off only with half-even rounding), `compared` 5, `known` true. Same with sleep 380.6 and efficiency 82.4 → first two lines `"Slept 6 h 20 min; usual 7 h"` (floored; `duration` would say 6 h 21 min) and `"Sleep efficiency 82.4%; usual 88%"`. Medians as the first case, every last null, `readinessUsual` null, rested null → `{lines: [], compared: 0, known: true}`. Same with readiness last 68, `readinessUsual` 78.5, rested 2 → exactly `["Slept 6 h 20 min; usual 7 h", "Rested rating 2 of 5 this morning", "Readiness 68; usual 78", "Sleep efficiency 82%; usual 88%", "Took 32 min to fall asleep; usual 22 min", "HRV 35 ms; usual 42 ms"]` (6, `WORST_ORDER`). Readiness last 69, usual 78.5 → no readiness line (half-even 78: 69 > 68; `Math.round` 79 would flag it). Rested 3 → no rested line. Sleep 390 → off, 391 → not. Last fall asleep null → no fall-asleep line. All medians null, `readinessUsual` null, rested null → `{lines: [], compared: 0, known: false}`; same with rested 1 → `{lines: ["Rested rating 1 of 5 this morning"], compared: 1, known: false}`; all medians null, `readinessUsual` 78.5, readiness last 78 → `{lines: [], compared: 1, known: true}`.
- **G8** (parity) read `worker/sleepworker/recap.py`; parse each `OFF` entry (`"key": lambda last, usual: last <op> usual ± N` or `last <= F * usual`), each `pair("key", lab.get("metric"), <usual>` (`usual("metric")` → a baseline median of that metric; `_readiness_usual(` → the window usual), `WORST_ORDER`, `RESTED_OFF_AT` and `WINDOW_DAYS, MIN_NIGHTS`. `OFF_RULES` equals the parsed rules for all 6 `OFF` keys (sleep ≤ −30, readiness ≤ −10, efficiency ≤ −5, fall_asleep ≥ +10, hrv ≤ 0.85×, resting_hr ≥ +3), with the same last metric and usual source each; `WORST_ORDER` equals the parsed list (7, same order); `RESTED_OFF_AT` = 2; `READINESS_WINDOW_DAYS` = 28 and `READINESS_MIN_NIGHTS` = 7.
- **G9** `sleepDebt`/`debtLines`, today 2026-12-15, need 8, nights 12-09..12-15 sleep 420, 480, 500, null, 450, 390, 470, plus a 12-08 row of 100 → exactly `["Last 7 nights: 3 h 10 min short of your 8 h need (6 of 7 nights recorded).", "20 min extra over 1 night. That helps, but making up short nights takes several nights."]` (190 min short, 20 extra; null as 0 would give 670; netted would give 2 h 50 min; the 12-08 row is ignored). Null → 600: `["Last 7 nights: 3 h 10 min short of your 8 h need.", "2 h 20 min extra over 2 nights. That helps, but making up short nights takes several nights."]` (netted: 50 min). All 480, need 8 → exactly `["Last 7 nights: you met your 8 h need each night recorded."]` (1 line: extra 0). All 480, need 7.5 → `["Last 7 nights: you met your 7 h 30 min need each night recorded.", "3 h 30 min extra over 7 nights. That helps, but making up short nights takes several nights."]`. All 479.6, need 8 → exactly `["Last 7 nights: 2 min short of your 8 h need."]` (2.8 floored; rounding would say 3). All 480.1, need 8 → exactly `["Last 7 nights: you met your 8 h need each night recorded."]` (extra 0.7 floors to 0: no line 2). No rows → `["Last 7 nights: no sleep recorded yet."]`. G9's first rows, need null → `["Sleep debt shows once your first plan is made."]` (1 line).
- **G10** `todayView`, fixture plan (night 2026-12-15), G4's workouts, G5's first two naps. today `"2026-12-14"` → deep-equals `[{heading: "Workouts", lines: <G4's 4 lines>}, {heading: "Naps", lines: <G5's first 2>}]` (2 sections, 4 + 2 lines). Same with `[]`, `[]` → `[{heading: "Workouts", lines: [{text: "No workouts recorded today.", warn: false}]}, {heading: "Naps", lines: [{text: "No naps recorded today.", warn: false}]}]`. today `"2026-12-15"` with the same workouts and naps → `[{heading: null, lines: [{text: "Last night's plan runs until its 00:30 bedtime. Today's workouts and naps show here after that.", warn: false}]}]` (1 line: nothing judged). Plan null → `[{heading: null, lines: [{text: "No plan for tonight yet, so there is no bedtime to compare.", warn: false}]}]`.
- **G11** `lastNightView`, today 2026-12-15, need 8, logs `[]` unless named. Labels = G6's first case plus G7's first; rows = G9's → `schedule` deep-equals G6's 2 rows; `sections` deep-equals `[{heading: "Far from your usual", lines: <G7's first 4, warn false>}, {heading: "Sleep debt", lines: <G9's first 2, warn false>}]`. Same, logs = one `rested_rating` 2 at 2026-12-15T12:00Z, tz America/Toronto → Far lines are G7's first 4 with `"Rested rating 2 of 5 this morning"` at index 1 (5). The first case's labels plus `oura_readiness_score` 60, rows = 8 usable nights 12-07..12-14 with readiness 70..77 and no sleep → Far lines are G7's first 4 with `"Readiness 60; usual 74"` at index 1 (5; median 73.5, half-even 74), Sleep debt `[{text: "Last 7 nights: no sleep recorded yet.", warn: false}]`. Same labels as the first case with each last equal to its median → Far lines `[{text: "Nothing far from your usual last night.", warn: false}]`. All medians null → `[{text: "Not enough nights yet to know your usual.", warn: false}]`. Medians as the first case, every last null → Far lines `[{text: "Last night's numbers are not in yet.", warn: false}]` (not "Nothing far"). First-case labels, rows null, logs null → `sections` deep-equals `[{heading: "Far from your usual", lines: <G7's first 4>}]` (1 section: no Sleep debt). Labels with each last equal to its median, rows G9's, logs null → `sections` is the Sleep debt section only (1; no "Nothing far" while logs are not loaded), `schedule` G6's 2 rows. Detail null, rows `[]` → `{schedule: null, sections: [{heading: "Sleep debt", lines: [{text: "Last 7 nights: no sleep recorded yet.", warn: false}]}]}`. Detail with `labels: null`, rows null → `{schedule: null, sections: []}`. Rows G9's, need null → Sleep debt lines `[{text: "Sleep debt shows once your first plan is made.", warn: false}]`.
- **G12** `readinessUsual` and `restedToday`, today 2026-12-15. `readinessUsual`: usable nights 12-08..12-14 readiness 70..76 → 73; usable 12-07..12-14, 70..77 → 73.5; 6 usable 12-09..12-14 at 70 plus 11-17 (today − 28) at 90 → 70; the same with 11-16 (today − 29) instead → null; the same with 12-15 (today) instead → null; 7 nights, one with `usable_for_baseline: false` → null; 7 usable, one readiness null → null. `restedToday`: `rested_rating` 4 at 2026-12-15T12:00Z and 2 at 13:00Z, both America/Toronto, plus a `caffeine` log value 1 at 14:00Z → 2; a rating 1 at 2026-12-15T03:00Z America/Toronto (12-14 22:00 local) alone → null; a rating 3 at 2026-12-15T03:00Z tz `"-02:00"` (12-15 01:00 local) → 3; a `rested_rating` with value null alone → null; `[]` → null.

- **G13** (`api.test.ts`, fake `fetch` as the file's other tests) token `"tok"`, `now` 2026-12-15T17:00Z, Toronto. `restedLogs`: exactly 1 call, its URL equal to G1's `logs`, header `Authorization` = `"Bearer tok"`; the reply `{items: [{id, user_id, source, source_id, kind: "rested_rating", occurred_at, tz, value: 2, note: "private", created_at, updated_at}]}` gives exactly `[{kind: "rested_rating", occurred_at, tz, value: 2}]` (4 keys), and `JSON.stringify(result)` does not contain `"private"`. `recentNights`: 1 call to G1's `nights` URL with the same header; a reply item with all 10 `Night` columns gives exactly `{day, labels, flags}` (3 keys).

Stubs for the gates: `focus.ts` exports that return `[]`, `{lines: [], compared: 0, known: false}`, `""`, `null`, `{schedule: null, sections: []}`, `OFF_RULES = []`, `WORST_ORDER = []`, `RESTED_OFF_AT = 0`, `READINESS_WINDOW_DAYS = 0`, `READINESS_MIN_NIGHTS = 0`; `recentNights`, `restedLogs` absent until built; `recharts` still installed. Every gate has a case its stub fails on a value (G12's first case, 73, fails the `null` stub; G3's `dependencies` key count is 3 until the uninstall; G13's call count is 0 while `restedLogs` and `recentNights` are absent).

## Assumptions

- A1 Workout lines use the current plan's own cutoff and bed. With an LLM cutoff under 4 h before bed, "No effect on tonight expected" rests on the plan, not on F021.
- A2 A nap's 7 h counts from its end (F053 says "less than 7 hours before night sleep" without saying start or end; end is the stricter reading). F053 is low evidence; the 7 h was the authors' grouping.
- A3 A nap shows once the worker rebuilds night D (hourly, `schedule.EVERY`).
- A4 A night flagged not usable for baseline still counts toward debt and extra if it has total sleep.
- A5 Card titles and sentence wording are the planner's; the user can change them in review.
- A6 Today's workouts only (the existing local-day read); yesterday's late workout is already in last night.
- A7 After midnight and before last night's bedtime, the Today card judges nothing and says so (Design 1); reading yesterday's workouts for that short window is not worth a second read.
- A8 `limit=100` is enough: 100 manual logs in a 3-day window is far above real use. (Logs may be dated in the future, and the list is newest first, so a flood of them could push the rating out.)
- A9 A rating logged later in the day still counts as "this morning", as in `recap._rested`.

## Answers

- **Q1** (moderate workout past the cutoff): "Only hard ones warn." As written (Design 3).
- **Q2** (sleep debt): shortfalls only, over the rolling 7 nights; a long night does not subtract. Also show extra sleep on its own line, not netted (Design 7, G9, G11).
- **Q3** (readiness and the rested rating in "Far from your usual"): "Add them." Both come from mounted routes, no gateway change (Design 2, 6; G7, G8, G11, G12).
- **Q4** (remove `recharts`): "Yes, remove it." Approved dependency removal (Design 8, G3).

## Out of scope → BACKLOG

- The page refresh (`oura.PageTypes`) still fetches `daily_activity` and `heartrate`, which the page no longer shows: drop them to save Oura calls (gateway change).
- The worker ignores `users.default_sleep_need_minutes` set in setup; the plan's need (and so the debt) uses 8 h or the rested-night need.
- A rules knob for the 7-h nap cutoff and a code nap item (BACKLOG already has the item).
- A `kind` filter on the manual-logs list, so the page reads ratings only (gateway change).

## Order of work

1. Gates G1–G13 with stubs; rewrite or drop the old tests named in Design 8; see each fail on a value. Commit alone.
2. `api.ts`, `reads.ts`; `focus.ts`; `now.ts` exports `after6pm`.
3. `Dashboard.tsx`; delete the dead code in Design 8; CSS; `npm uninstall recharts` in `web/` (lock changes with it), then `make web-setup`.
4. Docs: README (lines on what the page shows and what a refresh re-reads), `docs/project.md` Stack (web packages: `react` and `react-dom` only, no `recharts` or `react-is`) and Style (`focus.ts`; `OFF_RULES`, `WORST_ORDER`, `RESTED_OFF_AT` and the readiness window mirror `recap.py` under G8), BACKLOG.
5. `make test-full`, `vet`, `lint`, `build`.

## Review

1. **medium** — Design 1 ("Current plan" is `tonight.data.plan`) with Design 3/4. `pickCurrent` returns the night-T plan after midnight until its bedtime, so `bed` is earlier today. The workouts read is today's local day and naps are night D's, so both sit after that bed, and the evening workouts the plan's bedtime really concerns (yesterday's) are not read. The card then compares today's workouts with last night's bedtime. Fix: show `workoutLines`/`napLines` only when the plan's `night` is after `today` (a plan for tonight); otherwise show the "No plan for tonight yet" line. Add a gate for that case.
2. **medium** — Design 4, G5. `napLines` has no branch for a nap ending at or after `bed` (the gap is negative; 7 h compare gives a warn and a negative duration). Workouts have an `end ≥ bed` branch; naps do not. Fix: add a branch (`"Nap {start}–{end}, after your {bed} bedtime."`, warn true) and a G5 case with a nap ending after 05:30Z.
3. **medium** — Done-when / Gates. "The cards hold exactly what Design 1 lists" and the empty-state strings ("No plan for tonight yet…", "Not enough nights yet…", "Nothing far from your usual…", the "Last 7 nights" row) have no gate; the screen is untested and G3 only proves removals. Fix: build the card lines in `focus.ts` (for example `todayLines(...)` and `lastNightLines(...)`, returning the headings and empty-state strings) and gate their exact output, including no plan, no nights, and null night detail.
4. **low** — Design 3, easy/moderate line. "Only hard workouts need to end by {cutoff}" is a claim no finding makes: F021 is "at any strain", and F020 says later and harder is worse. The line states as fact what Q1 leaves open. Fix: reword without "only", e.g. `"{Desc} ended {end}, {gap} before bed. Past your {cutoff} cutoff; easier effort matters less than hard."`, and change G4 to match.
5. **low** — Design 5, G6. The rounding of `diff` "to a minute" is unspecified at ±0.5 (`Math.round(-0.5)` is `-0`, and half cases differ from Python). Fix: state the rule (`Math.round` of the absolute value, sign kept) and add a ±0.5 case to G6.
6. **low** — Design 8 / Order step 1. The old `readUrls` assertion (`api.test.ts` lines 158-160) and `reads.test.ts` `repeat` array (`"steps"`, `"hr"`) are rewritten by G1/G2, but Design 8 names only the activity and `kcal` tests. Fix: list them in Design 8 so the gates commit is complete.

## Decisions

1. Applied another way: `todayView` judges workouts and naps only when `plan.night === today + 1`. In the after-midnight window (`plan.night === today`) it shows a true line, not "No plan for tonight yet": "Last night's plan runs until its {bed} bedtime. Today's workouts and naps show here after that." Gated in G10; assumption A7.
2. Applied: `napLines` has an `end ≥ bed` branch, `"Nap {start}–{end}, after your {bed} bedtime."` warn true; G5 adds a nap ending exactly at bed and one ending after it.
3. Applied: `todayView` and `lastNightView` in `focus.ts` return the sections, headings and empty-state lines (Design 1); G10 and G11 gate their exact output, with no plan, no nights, a failed nights read, null detail and null labels.
4. Applied: the easy/moderate line is now "That is past your {cutoff} cutoff, but a lighter workout matters less than a hard one." (F020's own advice); G4 changed to match.
5. Applied: `diff` uses `Math.round(Math.abs(d))` with the sign of `d`; G6 adds 0.5, −0.5 and −0.4.
6. Applied: Design 8 now names the `api.test.ts` URL test (rewritten as G1) and the 3 G12 tests in `reads.test.ts` (rewritten as G2).

## Review 2

1. **medium** — Design 6 `known`, Design 1, G7/G11. `known` = "some usual is not null". A night row that exists with every last value null (ring not synced yet, row built) but with medians present gives `lines: []`, `known: true`, so the card says "Nothing far from your usual last night." No pair was compared; that turns missing values into "all fine" (invariant: a missing value stays null). `recap.pair` never calls such a pair off, but the page must not call it normal either. Fix: `known` = at least one pair with both last and usual non-null (rested counts when present); otherwise show the "not enough" line (or no section). Add a G7/G11 case: medians present, all lasts null, rested null → not `"Nothing far…"`.
2. **medium** — Done-when, Design 2, Gates. Invariant "manual-log notes are read but never shown" has no gate, and G1 only proves `recentNights` and `restedLogs` are functions. Nothing checks their URL, the Bearer header, the `items` unwrap, or that the `note` field is dropped. A stub that returns `[]` would pass. Fix: add a gate with a fake `fetch` (as `api.test.ts` does): `restedLogs` calls the G1 `logs` URL with `Authorization: Bearer`, and for a reply holding a `note: "private"` its result objects have exactly the keys `kind, occurred_at, tz, value`; `recentNights` likewise returns `{day, labels, flags}` only.
3. **low** — Design 1 (`lastNightView`), Design 2. When the `nights` read fails (`rows` null) or the `logs` read fails or is loading, `rows ?? []` and `logs ?? []` silently remove readiness and the rested rating from "Far from your usual", yet the card can still say "Nothing far from your usual last night." Fix: say in Design 1 that the claim line is shown only when both reads are loaded (else no "Nothing far" line; the screen's error already shows), and add a G11 case with `logs` null and `rows` null.
4. **low** — Design 6 lines, G7. The text of a "last" value is unspecified for fractions. `labels` are rounded to 1 decimal (`nights.py` `round1`), so `450.5` min or `82.4` % occur. `recap._hm` floors (`int(minutes)`), `recap._n` shows 1 decimal; `format.ts` `duration` rounds (`Math.round`), so "Slept 6 h 20 min" would read 6 h 21 min for 380.6. G7 uses only whole numbers. Fix: state that sleep minutes are floored as `_hm` does (do not reuse `duration` for them) and other values print as `_n`; add a G7 case with 380.6 → `"Slept 6 h 20 min; …"` and efficiency 82.4 → `"Sleep efficiency 82.4%; …"`. State the same choice for debt minutes (G9 sums are whole).
5. **low** — A8. "Nothing is logged after now" is false: `ManualLogInput` accepts any `occurred_at`, and the read range runs to D+2. Future-dated logs sort first and could crowd the 100 limit. Rare, but the stated reason is wrong. Fix: reword A8 to "100 logs in a 3-day window is far above real use" and keep the limit.

## Decisions 2

1. Applied: `offLines` returns `compared` (pairs with both values, plus rested when present). "Nothing far" needs `compared > 0`. Medians present with every last null now shows a new line, "Last night's numbers are not in yet.", not "Not enough nights yet" (that would be false: the usual is known). Gated in G7 (`compared` 0, `known` true) and G11.
2. Applied: new G13 in `api.test.ts` with a fake `fetch`. It checks the URL, the Bearer header, one call each, and the exact keys out (`kind, occurred_at, tz, value`; `day, labels, flags`). `note: "private"` must not appear. Design 2 says both calls map to those keys.
3. Applied: an empty-state line in "Far from your usual" shows only when `rows` and `logs` are both loaded. Otherwise only off lines show, or the section is left out. G11 adds rows and logs null (4 off lines, no debt), and logs null with nothing off (no Far section).
4. Applied: sleep minutes are floored as `_hm`; other lasts print as `_n`. Debt and extra: need minutes = `Math.round(need × 60)`, each sum rounded to 1 decimal, then floored. A sum that floors to 0 counts as 0. G7 adds 380.6 and 82.4; G9 adds 479.6 (2 min short) and 480.1 (no extra line).
5. Applied: A8 reworded. The limit stays 100.
