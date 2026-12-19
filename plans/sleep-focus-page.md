# sleep-focus-page

_Status: draft 2026-12-19._ Asked by the user, 2026-12-19: "I feel like there are a lot of info that aren't needed on this webpage, like the only things that should be on the webpage after the login and the setup are details that can affect sleep, not some generic data such as steps, do research if needed". The main session checked `data/research/findings.csv` and proposed a cut/keep/change/add list; the user answered "Yes, plan it" to exactly that list (below).

## Goal

1. **Data with no link to sleep.** `TodayCard` (`web/src/ui/Dashboard.tsx`) shows steps, calories, activity score, a 7-day steps chart and a daytime heart-rate chart. No finding links them to sleep; they push sleep facts down.
2. **Workouts say nothing about tonight.** Only timing matters: ending 4 h or more before sleep has no measured effect (F021); late and hard does (F014, F020).
3. **Sleep facts the app has are not shown.** Bed and wake vs usual (F038, F117), sleep debt (F040, F073–F079), what was far from usual (`recap.OFF`), naps near bed (F053).

**Done when** the page reads no steps, calories, activity score or heart-rate series; the cards hold exactly what Design 1 lists; every new number comes from an existing route; a missing value shows `DASH` or no line, never 0. Things the app cannot see (light, screens, room heat, alcohol unless logged) stay plan items and advice, not stats. No worker, gateway, model or migration change.

## Design

### 1. The page after the change

| Card | Shows | From |
|---|---|---|
| Right now (`NowCard`) | unchanged | plan |
| Tonight (`TonightCard`) | unchanged, warnings included | plan |
| Today, before bed (replaces `TodayCard`) | "Workouts": `workoutLines`; "Naps": `napLines`. No plan for tonight → one line "No plan for tonight yet, so there is no bedtime to compare." | workouts read, night detail `naps`, current plan |
| How you slept (`LastNightCard`) | the 7 stats as today; then "Bed and wake": `scheduleRows`; "Far from your usual": `offLines`; "Last 7 nights": `debtLine` | night detail, new nights read, plan |

"Current plan" is `tonight.data.plan` (`pickCurrent`), never `latest`: an old night's bedtime says nothing about today. `debtLine` uses the need of the row `TonightCard` shows (`plan ?? latest`), so the two cards agree.

All new logic is plain functions in **`web/src/lib/focus.ts`** (new, no React), tested under `node --test`. The screen only renders their strings. Clocks use `plan.timezone`, as `plan.ts` does. Lines are plain text; a line with `warn: true` uses the `.warnings li` look.

### 2. Reads — `web/src/lib/api.ts`, `reads.ts`

- `readUrls` drops `steps` and `heartRate`, adds `nights: ${u}/nights?from=D−6&to=D+1&limit=7` (the mounted nights list: rows carry `labels`). D = today in the person's zone, so nights D−6..D; night D is last night (a night's date is its wake date).
- `Api` drops `stepsWeek` and `heartRate`; adds `recentNights(me, now): Promise<NightRow[]>`. `NightDetail.night` gains `labels: Record<string, unknown> | null`.
- `reads.ts`: `Read` = `tonight | workouts | last | nights`; after a kept refresh `workouts`, `last`, `nights` read again.
- No gateway change: night detail already returns `night.labels` (`store.Reads.NightDetail`), and `/nights` is mounted.

### 3. Workouts (Goal 2) — `workoutLines(workouts, plan) -> {text, warn}[]`

Sorted by `start_at`. `cutoff = plan.workout_cutoff_utc`, `bed = plan.bedtime_target_utc`. The 4-h rule's source is the plan's own cutoff: a rule plan sets it at bed − `workout_cutoff_hours_before_bedtime` (4.0, F021, `rules-2.toml`); an LLM plan may set it later (≥ 1 h, F014, `checks.py`). Comparing to the plan keeps the line in step with "Finish hard workouts HH:MM" on the timeline, and puts no 4 in a second place. **Hard** = Oura `intensity` exactly `"hard"` (Oura gives `easy`, `moderate`, `hard`; `db/migrations/0001_init.up.sql`). `Desc` = `Intensity sport` (`Hard cycling`), or `Sport` when intensity is null; `_` → space.

- `end ≤ cutoff`: `"{Desc} ended {end}, by your {cutoff} cutoff. No effect on tonight expected."` warn false.
- `cutoff < end < bed`, hard: `"{Desc} ended {end}, {gap} before bed. That is past your {cutoff} cutoff, so sleep may come later."` warn true.
- same, easy or moderate: `"{Desc} ended {end}, {gap} before bed. Only hard workouts need to end by {cutoff}."` warn false (Q1).
- same, intensity null: `"{Desc} ended {end}, {gap} before bed. Hard workouts should end by {cutoff}; the ring did not say how hard this was."` warn false.
- `end ≥ bed`: `"{Desc} ended {end}, after your {bed} bedtime."` warn = hard.

`gap` = `duration(bed − end)`. No kcal, heart rate or length.

### 4. Naps (Goal 3d) — `napLines(naps, plan) -> {text, warn}[]`

Naps are night detail D's `naps`: the worker's own split of day D's sessions (`nights._core`), so the page does not re-decide what a nap is. `NAP_CUTOFF_HOURS = 7` (F053, `nap_cutoff_h`; the only copy: no rules knob has it), measured from nap end to `bed`.

- `bed − end ≥ 7 h`: `"Nap {start}–{end}, {gap} before bed. Early enough: no effect on tonight expected."` warn false.
- `< 7 h`: `"Nap {start}–{end}, {gap} before bed. A nap this close to bed can make it harder to fall asleep."` warn true.

### 5. Bed and wake (Goal 3a) — `scheduleRows(labels) -> {label, last, usual, diff}[]`

Two rows, `In bed` and `Woke`, all from the night's `labels` (one source, same zones as the medians): `last` = `main_sleep_start_local_time` / `main_sleep_end_local_time`; `usual` = `after6pm(baseline_28_days.{bedtime|wake}_minutes_after_6pm.median)` (`after6pm` exported from `now.ts`, floors like `recap._clock`); `diff` from `difference_from_baseline.*` rounded to a minute: `"50 min later"`, `"20 min earlier"`, `"same as usual"` at 0, `""` when null. Missing → `DASH`. No "far" flag: the worker has no threshold for bed or wake and this plan makes none.

### 6. Far from usual (Goal 3c) — `offLines(labels) -> {lines, known}`

**Reuses the worker's definition, mirrored, with a parity gate.** The plan does not carry it: the recap is built only when AI is on, and `engine.advice_worst` holds keys only, on model plans only. A new plan key would go stale: with a model planner a night gets no re-plan after its model answer (`runner._due`), so it could disagree with the night detail beside it. So the page judges the same `labels` the stats come from. `OFF_RULES` in `focus.ts` copies `recap.OFF` for five keys, in `recap.WORST_ORDER`: sleep (`total_sleep_minutes`, ≤ usual − 30), efficiency (`sleep_efficiency_percent`, ≤ usual − 5), fall_asleep (`minutes_to_fall_asleep`, ≥ usual + 10), hrv (`average_hrv_ms`, ≤ 0.85 × usual), resting_hr (`lowest_heart_rate_bpm`, ≥ usual + 3). Usual = `baseline_28_days.<metric>.median`. As `recap.pair`: last rounded to 1 decimal, usual rounded **half to even** (Python `round`; `Math.round(22.5)` is 23, Python gives 22), so `roundHalfEven` in `focus.ts`. Missing last or usual → no line. Readiness and rested are left out (Q3).

Lines (usual shown as the rounded number the rule used): `"Slept 6 h 20 min; usual 7 h"`, `"Sleep efficiency 82%; usual 88%"`, `"Took 32 min to fall asleep; usual 22 min"`, `"HRV 35 ms; usual 42 ms"`, `"Lowest heart rate 61 bpm; usual 55 bpm"`. `known` = some usual is not null. Card: `!known` → "Not enough nights yet to know your usual."; no lines → "Nothing far from your usual last night."

### 7. Sleep debt (Goal 3b) — `sleepDebt(rows, today, needHours)`, `debtLine(...)`

Window: nights `today−6 .. today` (7). A night counts when its row exists and `labels.total_sleep_minutes` is not null. Debt = Σ max(0, need × 60 − sleep) over counted nights. A long night does not pay debt back (F078, F079: recovery takes days; Q2); the window rolling forward does. Lines:
- `"Last 7 nights: {debt} short of your {need} need."`, plus ` ({n} of 7 nights recorded)` before the period when n < 7.
- debt 0: `"Last 7 nights: you met your {need} need each night recorded."`
- n = 0: `"Last 7 nights: no sleep recorded yet."`; need null (no plan at all): `"Sleep debt shows once your first plan is made."`

### 8. Removed (nothing else uses them)

`web/src/lib/activity.ts` (whole file: `activitySummary`, `stepsWeek`, `hrPoints`, `Document`, `SeriesPoint`); `stepsWeek`, `heartRate`, `ReadUrls.steps/heartRate` in `api.ts`; `kcal` in `format.ts`; `Steps`, `Flame` in `Icons.tsx`; CSS `.chart-block`, `.chart`, `.wo-*`; the `recharts` import in `Dashboard.tsx`. `recharts` stays in `web/package.json` until the user answers Q4. Tests of removed code go in the gates commit: the 3 activity tests in `plan_activity.test.ts`, the 2 `kcal` asserts in `time_format.test.ts`.

## Invariants this keeps

- A missing value stays null: `DASH` or no line, never 0; a night with null sleep is not counted as 0 sleep (G9).
- `busy_blocks` start and end only: no new block read; `whyLines` and the warning lines are untouched.
- Plan or model text shows only as plain text; new lines are code-made strings.
- Token only in `sessionStorage`; every call through `createApi` with Bearer; no URL off this machine (`make lint`).
- Times UTC from the API, shown in the plan's zone.
- `settings.ai_advice` and the model path are untouched.

## Gates

All unit, `node --test`, new file `web/tests/focus.test.ts` unless named. Fixture plan: `web/tests/fixtures/plan.json` (America/Toronto, bed 00:30 = 05:30Z, workout cutoff 20:30 = 01:30Z).

- **G1** (`api.test.ts`, cut proof) `readUrls(BASE, UID, "America/Toronto", 2026-12-15T17:00Z)` deep-equals exactly `{tonight, latest, workouts, lastNight, nights, connections}`, `nights` = `U + "/nights?from=2026-12-09&to=2026-12-16&limit=7"`; no value contains `daily_activity`, `time-series` or `heart_rate`. `createApi(...)`: `"stepsWeek" in api` and `"heartRate" in api` false; `recentNights` is a function.
- **G2** (`reads.test.ts`) `readDeps` for `workouts`, `last`, `nights` has length 3 ending in fresh; `tonight` length 2; reads changed by fresh 3→4 are exactly `["workouts","last","nights"]` (3).
- **G3** (cut proof) `web/src/lib/activity.ts` does not exist; across `web/src/**` the counts of `stepsWeek`, `heartRate`, `hrPoints`, `activitySummary`, `from "recharts"`, `Steps, last 7 days`, `Heart rate today`, `activity score`, `kcal(` are each 0 (`kcal(`, not `kcal`: `Workout.energy_kcal` stays in the API type).
- **G4** `workoutLines`, input newest first: hard running 19:50Z–20:40Z; hard cycling 01:20Z–02:10Z; easy walking 02:00Z–02:40Z; strength_training (intensity null) 02:15Z–03:00Z (Dec 14–15). Output, in this order, exactly: `"Hard running ended 15:40, by your 20:30 cutoff. No effect on tonight expected."` (false); `"Hard cycling ended 21:10, 3 h 20 min before bed. That is past your 20:30 cutoff, so sleep may come later."` (true); `"Easy walking ended 21:40, 2 h 50 min before bed. Only hard workouts need to end by 20:30."` (false); `"Strength training ended 22:00, 2 h 30 min before bed. Hard workouts should end by 20:30; the ring did not say how hard this was."` (false). Boundaries: hard ending 01:30Z → `"Hard running ended 20:30, by your 20:30 cutoff. No effect on tonight expected."` false; ending 01:31Z → `"…3 h 59 min before bed. That is past…"` true; ending 05:40Z → `"Hard running ended 00:40, after your 00:30 bedtime."` true. Plan null → `[]`.
- **G5** `napLines`: 18:00Z–18:40Z → `"Nap 13:00–13:40, 10 h 50 min before bed. Early enough: no effect on tonight expected."` false; 23:00Z–23:40Z → `"Nap 18:00–18:40, 5 h 50 min before bed. A nap this close to bed can make it harder to fall asleep."` true; 22:00Z–22:30Z → `"Nap 17:00–17:30, 7 h before bed. Early enough…"` false; 22:00Z–22:31Z → `"Nap 17:00–17:31, 6 h 59 min before bed. A nap this close…"` true; `[]` → `[]`.
- **G6** `scheduleRows`: start `"00:40"`, end `"07:55"`, medians 350 and 810, diffs 50 and 25 → `[{In bed, 00:40, 23:50, "50 min later"}, {Woke, 07:55, 07:30, "25 min later"}]`; diff −20 → `"20 min earlier"`; 0.4 → `"same as usual"`; all null → both rows `DASH`, `DASH`, `""`.
- **G7** `offLines`: last 380/82/32/35/57 vs medians 420/88/22.5/42/55 → exactly `["Slept 6 h 20 min; usual 7 h", "Sleep efficiency 82%; usual 88%", "Took 32 min to fall asleep; usual 22 min", "HRV 35 ms; usual 42 ms"]` (4; resting HR 57 < 58 is not off; fall asleep is off only with half-even rounding). Sleep 390 → off, 391 → not. Last fall asleep null → no fall-asleep line. All medians null → `{lines: [], known: false}`.
- **G8** (parity) read `worker/sleepworker/recap.py`; parse each `OFF` entry (`"key": lambda last, usual: last <op> usual ± N` or `last <= F * usual`), each `pair("key", lab.get("metric"), usual("metric")` and `WORST_ORDER`. `OFF_RULES` equals the parsed rules for every Python key but `readiness` (5: sleep ≤ −30, efficiency ≤ −5, fall_asleep ≥ +10, hrv ≤ 0.85×, resting_hr ≥ +3), with the same metrics, in `WORST_ORDER` minus `rested`, `readiness`.
- **G9** `sleepDebt`/`debtLine`, today 2026-12-15, need 8, nights 12-09..12-15 sleep 420, 480, 500, null, 450, 390, 470, plus a 12-08 row of 100 → `"Last 7 nights: 3 h 10 min short of your 8 h need (6 of 7 nights recorded)."` (190 min; null as 0 would give 670; the 12-08 row is ignored). Null → 600: `"Last 7 nights: 3 h 10 min short of your 8 h need."`. All 480, need 7.5 → `"Last 7 nights: you met your 7 h 30 min need each night recorded."`. No rows → `"Last 7 nights: no sleep recorded yet."`. Need null → `"Sleep debt shows once your first plan is made."`.

Stubs for the gates: `focus.ts` exports that return `[]`, `{lines: [], known: false}`, `""`, and `OFF_RULES = []`; `recentNights` absent until built.

## Assumptions

- A1 Workout lines use the current plan's own cutoff and bed. With an LLM cutoff under 4 h before bed, "No effect on tonight expected" rests on the plan, not on F021.
- A2 A nap's 7 h counts from its end (F053 says "less than 7 hours before night sleep" without saying start or end; end is the stricter reading). F053 is low evidence; the 7 h was the authors' grouping.
- A3 A nap shows once the worker rebuilds night D (hourly, `schedule.EVERY`).
- A4 A night flagged not usable for baseline still counts toward debt if it has total sleep.
- A5 Card titles and sentence wording are the planner's; the user can change them in review.
- A6 Today's workouts only (the existing local-day read); yesterday's late workout is already in last night.

## Open questions

- **Q1** A moderate workout past the cutoff: warn or not? F020 says harder and later is worse; the plan's own label says "Finish hard workouts". Recommend: warn on `hard` only (as written).
- **Q2** Does a long night pay back debt? F040 says catch-up may help; F078/F079 say recovery takes days. Recommend: no; shortfalls only, over a rolling 7 nights.
- **Q3** Readiness and the rested rating in "Far from your usual"? Readiness's usual needs 28 nights read and a second copy of `recap._readiness_usual`; the rating is not ring data. Recommend: leave out; readiness still shows as a stat.
- **Q4** (Stop and ask: dependency) `recharts` is unused after this. Remove it from `web/package.json` and the lock file? Recommend: yes. Until approved it stays.

## Out of scope → BACKLOG

- The page refresh (`oura.PageTypes`) still fetches `daily_activity` and `heartrate`, which the page no longer shows: drop them to save Oura calls (gateway change).
- The worker ignores `users.default_sleep_need_minutes` set in setup; the plan's need (and so the debt) uses 8 h or the rested-night need.
- A rules knob for the 7-h nap cutoff and a code nap item (BACKLOG already has the item).

## Order of work

1. Gates G1–G9 with stubs; move or drop the old tests named in Design 8; see each fail on a value. Commit alone.
2. `api.ts`, `reads.ts`; `focus.ts`; `now.ts` exports `after6pm`.
3. `Dashboard.tsx`; delete the dead code in Design 8; CSS.
4. Docs: README (lines on what the page shows and what a refresh re-reads), `docs/project.md` Style (`focus.ts`, `OFF_RULES` mirrors `recap.OFF` under G8), BACKLOG.
5. `make test-full`, `vet`, `lint`, `build`.
