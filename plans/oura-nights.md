# Plan: Oura nights (clean, shape, baseline, read)

_Status: **frozen 2026-12-14 by the user** ("freeze the plan now and start building, I overwrite the command"). Written 2026-12-14 by a Plan session, from the user's answers below. Reworked the same day, before any review or gate: the user then said the goal is recommendations made by an LLM (`plans/sleep-plan.md`, which builds on this plan), that pandas does the shaping, and that what the worker makes must be readable by an LLM. Then graded ("Review", findings 1 to 23); the user chose "apply each smallest fix, then freeze", so the body below carries those fixes (marked "(Review n)")._

## Goal

The Oura data is stored (`sleep_sessions`, `workouts`, `daily_scores`, `time_series`, `raw_payloads`), but nothing turns it into something a planner or an LLM can use. This plan adds:

- A **Python worker** (new) that builds **one row per night** in `nights`, **flags bad data** without deleting it, and adds **rolling baselines** (how a night compares to the person's own last 28 days). Every name and value is **readable by an LLM**: plain words, the unit in the name.
- Three **read routes** in the Go gateway, so a frontend or the LLM side can read nights, samples and raw documents.

This is part 1 of 2. Part 2, `plans/sleep-plan.md`, turns nights into rows in `recommendations`.

**Done when** the worker, left running against the user's real data, makes one full build and then one recent build an hour, each logged in `label_runs`; every night from the first Oura sleep day to the last has one `nights` row; the read routes return them; and every gate below passes.

## Decisions (the user, 2026-12-14)

| # | Question | Answer |
| --- | --- | --- |
| D1 | What should "filtering and transformation" do? | **All four:** build nights, flag bad data, rolling baselines, read API. |
| D2 | Where does the code run? | The user: "gathering the data and the endpoints will always be handled with go, but the moment we need to manipulate the data in some way for the llm, it's done in python". So: **nights, flags and baselines in a new Python worker. Read routes in Go.** Go never computes a label. |
| D3 | When does it run? | **On its own schedule.** A loop in the worker, not called by the sync. |
| D4 | What happens to bad data? | **Flag it, keep the raw.** Source tables are never changed. A night's values skip junk, and `flags` says what was skipped and why. |
| D5 | Which Python dependencies? (approval per `AGENTS.md`) | **`psycopg`, `pytest` and `pandas`** (pandas brings `numpy`), with pip: a plain venv and a pinned `requirements.txt`. No uv. Nothing else. pandas approved by the user later the same day ("we will use python and pandas to transform and filter the data"; then picked "pandas" when asked which packages). |
| D6 | Which date does a night carry? | **The wake date**: Oura's own `day` for the sleep. A sleep from 23:00 Dec 12 to 07:00 Dec 13 is night `2026-12-13`. Joins straight to `daily_scores.day`. |
| D7 | How often? | **Every hour, the last 14 nights.** A person with no build yet, or a new label version, gets their whole history. |
| D8 | Which read routes? | **Night detail, time series, raw documents.** The user also ticked "existing list is enough"; this plan reads that as "keep the existing `nights` list as it is" (A1). |
| D9 | What must the output look like? | **LLM-readable** (the user, relayed by the parent session: "the data mainly has to be llm readable"). Plain field names, the unit in the name, clock times as local `HH:MM`, no unexplained codes. Every field is defined in one sentence in `docs/label-spec.md`. |
| D10 | The plan will give a training cutoff (part 2) | So a night carries **workout labels** for the day before it. |

## What exists today (read before building)

- `nights` (migration 0001): `id`, `user_id`, `day`, `main_sleep_id` (→ `sleep_sessions`, `ON DELETE SET NULL`), `label_version`, `labels` jsonb, `flags` jsonb, `computed_at`, unique `(user_id, day)`, `updated_at` trigger. Empty in the real database. CRUD is mounted (`mount(s.mux, "nights", ...)`); `computed_at = now()` on every CRUD write.
- `sleep_sessions` holds Oura's `day`, `sleep_type` (`long_sleep`, `sleep`, `late_nap`, `rest`), times in UTC, `tz` as `±HH:MM`, and nullable durations, efficiency, HRV, heart rate. A `type=deleted` document deletes its row.
- `workouts` holds `sport`, `start_at`, `end_at`, `tz`, `intensity` (Oura: `easy`, `moderate`, `hard`), `energy_kcal`.
- `daily_scores`: kinds `sleep`, `readiness`, `activity` from Oura, by `day`, `score` nullable.
- `time_series`: `heart_rate` (attrs `{"context": awake|rest|workout|live|...}`) and `ring_battery` (attrs `{"charging", "in_charger"}`), PK `(user_id, source, metric, ts)`.
- `provider_documents` (view): newest version of each raw document. The `sleep` document has `heart_rate.items` (5-minute bpm, with nulls), which no typed table holds.
- A sync writes a whole run in one transaction (`plans/oura-scheduled-sync.md` D5). So a reader sees all of a run or none of it.
- Advisory lock classes in use: `rawLockClass` 7402216, `syncLockClass` 7402217.
- The list routes answer `{"items": [...]}`, newest first, `?from=&to=` half-open, `?limit=` 1..1000 (`parseFilter`, `parseTimeParam` in `internal/api/respond.go`).
- There is no Python in the repo. The Mac has `python3` 3.14 and `pip3` (Homebrew).
- The architecture doc ("Labelling pipeline (Python)") describes the same night: anchored on Oura's main sleep, Oura's `day`, naps kept apart, missing stays missing, a label version that rebuilds history. This plan follows it, minus the calendar, Whoop and manual-log labels (no data yet).

### What the real data shows (read only, 2026-12-14)

25 sleep sessions from 2026-11-25 to 2026-12-13, one user, zone `America/Toronto`. 19 workouts, all Oura, 17 of them walks.

- **5 fragments**: `sleep` sessions of 90, 90, 480, 570 and 630 s total sleep, efficiency 6 to 40, 3 of them with no heart rate. 2026-11-30 and 2026-12-08 have only a fragment.
- **No sleep at all** on 2026-12-11.
- **Naps** (`late_nap`, or `sleep` over 15 minutes) next to a `long_sleep` on 11-26, 11-28, 12-02, 12-06.
- Main-sleep heart-rate coverage (non-null 5-minute items) is 0.84 to 0.95.
- No battery sample says `in_charger` during any sleep. `low_battery_alert` is false in all 25.
- No `time_series` heart-rate sample has context `sleep`; sleep heart rate exists only inside the `sleep` document.

## Scope

In:

- A `worker/` folder: Python package `sleepworker`, `requirements.txt`, tests, a venv made by `make`.
- Migration `0004_label_runs`: table `label_runs`.
- Night rules v1: main sleep, naps, fragments, workouts of the day before, labels, flags, baselines. Pure functions over pandas DataFrames.
- The worker loop: who is due, one transaction per person, a lock, a log row, a log line.
- Go read routes: night detail, time series, provider documents.
- `Makefile`, `README.md`, `.gitignore`, `docs/label-spec.md` (new), `BACKLOG.md`.

Out (to `BACKLOG.md` by the build session):

- **Recommendations.** `plans/sleep-plan.md`.
- **Daytime heart-rate gaps.** v1 flags only what touches the main sleep.
- **A `jobs` table.** `label_runs` plus a timer is enough for one worker.
- **The worker in `deploy/compose.yaml`.** Agents may not touch it. Runs by hand for now (A11).
- **Whoop, calendar and manual-log labels** (strain, busy hours, caffeine, rested rating). No data yet.
- **Workout reconciling** (`workout_links`). Oura is the only workout source.
- **Removing the `nights` CRUD write routes** (A9).
- **Parquet export.**

## Design

### Migration `0004_label_runs`

```sql
-- 0004_label_runs: one row per worker build of a person's nights (plans/oura-nights.md).
-- Written once and never updated, like sync_runs.
CREATE TABLE label_runs (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind            text        NOT NULL CHECK (kind IN ('full', 'recent')),
    label_version   text        NOT NULL,
    from_day        date        NOT NULL,
    to_day          date        NOT NULL CHECK (from_day <= to_day),
    outcome         text        NOT NULL CHECK (outcome IN ('ok', 'failed')),
    nights_written  integer     NOT NULL DEFAULT 0 CHECK (nights_written >= 0),
    started_at      timestamptz NOT NULL,
    finished_at     timestamptz NOT NULL
);
CREATE INDEX label_runs_user_idx ON label_runs (user_id, started_at DESC);
```

`.down.sql` drops the table. No change to `nights`: labels and flags are JSONB on purpose (handoff, "Decisions made so far").

`nights_written` counts rows inserted, changed or deleted by the build. A build over unchanged data writes 0.

### The worker skeleton (`worker/`)

```
worker/
  requirements.txt      psycopg[binary], pytest, pandas, each ==X.Y.Z (A12)
  sleepworker/
    __init__.py         package doc
    __main__.py         python -m sleepworker run | once
    config.py           reads DATABASE_URL
    db.py               connect(url): psycopg connection, session TimeZone = UTC
    zones.py            today(tz, now): same rule as Go's oura.Today
    nights.py           pure: night rules v1 over DataFrames (no I/O, no clock)
    baselines.py        pure: rolling medians
    schedule.py         pure: next_run(state, now)
    runner.py           run_due(conn, now), build_person(...): the I/O
    jsonlog.py          one-line JSON log formatter (stdlib logging)
  tests/
    conftest.py         test DB connection; skips DB tests when TEST_DATABASE_URL is unset
    test_*.py
```

Rules for the Python side (none exist yet in `AGENTS.md`; this plan sets them for this feature):

- Only the standard library, `psycopg`, `pandas` (with `numpy`) and `pytest` (D5).
- pandas does the shaping: `runner` reads rows into DataFrames, the pure modules take and return DataFrames or plain values. Only `runner` and `db` touch the database. Frames are built from cursor rows, `pd.DataFrame(rows, columns=[...])`, never `pandas.read_sql` (it needs SQLAlchemy, not approved; Review 20).
- A value that is missing stays missing: `NaN`/`NaT`/`None` in a frame becomes JSON `null`, never 0. No `fillna` with a number.
- Every module has a docstring. Comments say why.
- Tests use plain `assert`. DB tests make their own user and delete it, as the Go tests do.
- `db.connect` sets `TimeZone` to `UTC`, so `timestamptz` reads back as UTC, as `internal/db/db.go` does for Go.
- The worker never runs migrations. The Go gateway owns them (`gateway migrate`). Shared folder `db/migrations/`.
- Python ≥ 3.12. Times are timezone-aware, in UTC, until turned into a local `HH:MM` for a label.

`Makefile`:

| Target | Does |
| --- | --- |
| `setup` | also makes `worker/.venv` (`python3 -m venv`) and `pip install --only-binary=:all: -r worker/requirements.txt` (no build from source; Review 19) |
| `worker-setup` | only the venv part |
| `worker-run` | `python -m sleepworker run` with the venv, `DATABASE_URL` from `.env` |
| `worker-once` | one pass, then exit (for checks by hand) |
| `test-unit` | also runs `pytest` with `TEST_DATABASE_URL` empty (DB tests skip) |
| `test-full` | also applies migrations to the test database with `cd gateway && DATABASE_URL="$(TEST_DATABASE_URL)" go run ./cmd/gateway migrate` (never the `.env` `DATABASE_URL`, which is the real data; Review 7), then runs `pytest` with `TEST_DATABASE_URL` set and `DATABASE_URL` set to the same test URL |
| `vet` | also `python -m compileall -q worker/sleepworker worker/tests` (not the venv; Review 18) |
| `lint`, `build` | unchanged: Go only. No Python formatter without a new dependency. |

`.gitignore` gains `worker/.venv/`, `__pycache__/`, `.pytest_cache/`.

### Night rules v1 (`nights.py`, pure)

`LABEL_VERSION = "v1"`. Inputs for one person, all `source = 'oura'`: `sleep_sessions` (with `id`), `workouts`, `daily_scores`, the `heart_rate.items` of each sleep document (from `provider_documents`, matched by `external_id = source_id`), and `ring_battery` samples.

**Span.** `first_day` = earliest `sleep_sessions.day`, `last_day` = latest, fragments included. A night row exists for every day in `[first_day, last_day]`, also a day with no session (it gets `no_main_sleep`). No row outside the span.

**Sorting one day's sessions:**

1. **Rest**: `sleep_type = 'rest'`, whatever its length. Counted, not used, never a fragment (Review 12).
2. **Fragment**: among the rest, `total_sleep_seconds` is null or under 900 (15 minutes). Never the main sleep, never a nap.
3. **Main sleep**: among the rest, the `long_sleep` with the most `total_sleep_seconds`. Tie: earliest `start_at`, then lowest `source_id`. No `long_sleep` left: no main sleep.
4. **Nap**: every other session left (`sleep`, `late_nap`, a second `long_sleep`).

**Clock times.** "Local" is the main sleep's own `tz`. A clock time is `HH:MM` (seconds dropped). A position in the night is **minutes after 6 pm** local on the evening before the night's date: for night `2026-12-07`, a start at `2026-12-06T23:59:00-05:00` is 359.0; an end at `2026-12-07T08:30:30-05:00` is 870.5. No wrap at midnight, so medians work. Durations come from UTC timestamps, never clock times (DST nights).

**Rounding.** Minutes, hours, and every other number label (`average_hrv_ms`, heart rates, efficiency, scores, medians): 1 decimal. Fractions: 3 decimals. Half away from zero, done through `Decimal(str(x)).quantize(..., ROUND_HALF_UP)` (Python's `round` and pandas' `.round` are half-even). Medians and differences are taken on unrounded values, then rounded. Thresholds (the 0.75 coverage) compare unrounded values (Review 11, 14).

**Labels** (`labels`, every key always present; `null` when the source is null or absent, never 0 or a guess):

| Key | From |
| --- | --- |
| `main_sleep_start_local_time`, `main_sleep_end_local_time` | main sleep start and end, `HH:MM` |
| `bedtime_minutes_after_6pm`, `wake_minutes_after_6pm`, `sleep_midpoint_minutes_after_6pm` | main sleep start, end, their mean |
| `timezone_offset` | main sleep `tz` (`±HH:MM`) |
| `time_in_bed_minutes` | main sleep `end_at − start_at` |
| `total_sleep_minutes`, `deep_sleep_minutes`, `rem_sleep_minutes`, `light_sleep_minutes`, `awake_in_bed_minutes`, `minutes_to_fall_asleep` | main sleep seconds columns ÷ 60 (`latency_seconds` for the last) |
| `sleep_efficiency_percent`, `average_hrv_ms`, `lowest_heart_rate_bpm`, `average_heart_rate_bpm` | main sleep columns |
| `nap_count` | number of naps |
| `nap_sleep_minutes` | sum of naps' total sleep; `null` when `nap_count` is 0 |
| `oura_sleep_score`, `oura_readiness_score` | `daily_scores` kind `sleep`, `readiness`, same `day`. A row whose `score` is null gives `null`, is listed in `missing_scores`, and its id still goes in `refs` (Review 14) |
| `oura_activity_score_day_before` | `daily_scores` kind `activity`, `day − 1` |
| `workouts_day_before_count`, `workout_minutes_day_before` | workouts that **end** in the 24 hours before the main sleep's start: `start − 24 h < end ≤ start` (Review 14) |
| `last_workout_sport`, `last_workout_intensity`, `last_workout_end_local_time` | the latest-ending of those (local = the workout's own `tz`) |
| `hours_from_last_workout_end_to_bedtime` | main sleep start − that workout's end |
| `baseline_28_days`, `difference_from_baseline` | objects, see "Baselines". Always all 8 metric keys, also on a night with no main sleep (its baseline is still computed; its differences are `null`) (Review 14) |
| `refs` | `{"nap_sleep_ids": [...], "fragment_sleep_ids": [...], "oura_sleep_score_id", "oura_readiness_score_id", "oura_activity_score_day_before_id"}`: row ids of what this night used, so Go can read them without re-deriving (D2). Lists in `start_at` order. Missing score: `null`. Never shown to the LLM (part 2). |

The main sleep's id goes in `nights.main_sleep_id`, not in `refs`. With no main sleep, every main-sleep label and every workout label is `null` (the 24-hour window has no anchor). With a main sleep and no workout, `workouts_day_before_count` is 0, `workout_minutes_day_before` is 0, the `last_workout_*` labels and `hours_from_last_workout_end_to_bedtime` are `null`. `nap_count` is always a number.

**Flags** (`flags`, every key always present):

| Key | Meaning |
| --- | --- |
| `no_main_sleep` | `true` when step 3 found none |
| `fragment_count`, `rest_session_count` | counts |
| `heart_rate_coverage_fraction` | non-null items ÷ all items in the main sleep document's `heart_rate.items`. `null` when there is no main sleep, no document, or no items. |
| `ring_in_charger_during_sleep` | `true` if any `ring_battery` sample in `[start_at, end_at]` of the main sleep has `in_charger` true; `false` if some sample there has `in_charger` false and none true; `null` when no sample falls in it, or every one has `in_charger` null (Review 14) |
| `timezone_changed_since_previous_night` | main sleep `tz` differs from the previous night's; `null` when this night or the previous night has no main sleep, or the previous night has no row |
| `missing_scores` | which of `oura_sleep_score`, `oura_readiness_score`, `oura_activity_score_day_before` were absent, in that order |
| `unusable_reasons` | list, in this order, of: `no_main_sleep`; `ring_in_charger` (the flag above is true); `no_heart_rate_data` (coverage `null` with a main sleep); `low_heart_rate_coverage` (coverage under 0.75) |
| `usable_for_baseline` | `unusable_reasons` is empty |

`docs/label-spec.md` (written in phase 2) lists every label and flag key with one plain sentence: what it is, its unit, where it comes from. Part 2 sends these sentences to the LLM as the column legend. A gate checks the doc and the code list the same keys.

Its format is fixed (Review 6): three Markdown tables, each `| key | sentence |`, under the headings `## Labels`, `## Flags` and `## Flat columns`. **Flat columns** are what `nights.flatten_night(day, labels, flags) -> dict` returns, one CSV column each, for part 2's prompt: `day`; every label and flag key except `refs`, `baseline_28_days` and `difference_from_baseline`; and for each of the 8 baseline metrics `baseline_28_days.<metric>.median`, `baseline_28_days.<metric>.nights_used` and `difference_from_baseline.<metric>`. A list value (`missing_scores`, `unusable_reasons`) becomes its items joined with `;` (empty list: empty string). `null` stays empty/None.

### Baselines (`baselines.py`, pure)

For night `D` and each metric in `total_sleep_minutes`, `bedtime_minutes_after_6pm`, `wake_minutes_after_6pm`, `sleep_midpoint_minutes_after_6pm`, `minutes_to_fall_asleep`, `sleep_efficiency_percent`, `average_hrv_ms`, `lowest_heart_rate_bpm`:

- **Window**: nights with `usable_for_baseline = true` and `day` in `[D − 28, D − 1]`. Night `D` itself is never in its own baseline. A night whose metric is `null` is left out for that metric only.
- `labels.baseline_28_days[metric] = {"median": m, "nights_used": k}`. `m` is the median of the `k` values (even `k`: mean of the two middle). `m` is `null` when `k < 7`.
- `labels.difference_from_baseline[metric]` = night `D`'s value − `m`; `null` when either is `null`.

The window counts calendar days, not nights, so a gap in wearing the ring shrinks `nights_used`.

### The build (`runner.py`)

**Windows** (`today` = today in `users.timezone`, same rule as Go's `oura.Today`: an IANA name, or `±HH:MM`, anything else UTC):

- `full`: `[min(first_day, earliest existing nights.day), max(today, last_day)]`, so stale rows before the span are deleted (Review 5).
- `recent`: `[today − 13, max(today, last_day)]` (14 dates or more). `last_day` can be after `today` (a session after 18:00 gets the next Oura day; Review 15).

Within the window, the build makes the rows the span says, and **deletes** the person's `nights` rows in the window that fall outside the span (a deleted last sleep). Rows before the window are not touched.

To compute baselines and "previous night" for the window's first night, the build reads inputs from `window_from − 29` days (workouts from one more day). The bounds come from one pure function, `nights.input_range(window_from, window_to) -> dict` (table → `(from_day, to_day)` on Oura `day` for sessions and scores, and a UTC instant range for workouts, sleep documents and battery samples), used by `runner` and by gate W6 (Review 2). A recent build of night `D` must give the same row as a full build (invariant 8).

**One person, one transaction:**

1. Take the **session-level** `pg_advisory_lock(7402218, hashtext(user_id::text))` (`labelLockClass`, after the sync's 7402217) **before** the transaction starts. Release it with `pg_advisory_unlock` after commit or rollback, in a `finally` (Review 1).
2. Start the transaction at `REPEATABLE READ`, set through psycopg's connection settings (`conn.isolation_level`), not a `BEGIN` string (psycopg opens its own transaction). The snapshot is taken after the lock is held, so it sees any earlier worker's commit.
3. Read this person's `label_runs` state again and call `next_run` again. Not due any more, or a different run → roll back, no row (a second worker did it).
4. Read inputs into DataFrames, compute rows (pure), write: insert or update on `(user_id, day)` only when `main_sleep_id`, `label_version`, `labels` or `flags` differ (`IS DISTINCT FROM`), so an unchanged night keeps its `updated_at` and `computed_at`. Delete out-of-span rows in the window.
5. Insert the `label_runs` row (`ok`, `nights_written`), commit. Data and log land together. `started_at` is the injected `now`; `finished_at` is `now` plus the measured duration (Review 16).
6. Any error: roll back, then insert a `failed` row on its own (`nights_written` 0).

The worker never takes the sync lock. It writes only `nights` and `label_runs` (part 2 adds its own tables).

### Who is due (`schedule.py`, pure)

`next_run(state, now) -> Run | None`. `state` holds: `tz`, `first_day`, `last_day`, `earliest_night_day` (oldest existing `nights.day`, or null), `last_started` (newest `label_runs` row, any outcome), `has_ok_current` (an `ok` row with `label_version = LABEL_VERSION` exists), `last_full_ok_started` and `last_full_ok_from_day` (newest `ok` `full` row of this version), `last_import_started` (newest kept `sync_runs` `import`, outcome `ok` or `partial`).

1. **Due** if `last_started` is null, or `now − last_started ≥ 1 h`. A `failed` build waits for the next hour.
2. **Kind**: `full` if not `has_ok_current`; or `last_import_started` is after `last_full_ok_started` (a reconnect imported again); or `first_day` differs from `last_full_ok_from_day` (the earliest sleep was deleted, or an older one arrived) (Review 5). Else `recent`.
3. **Range**: as "Windows" above.

`run_due(conn, now)`: list every user with at least one Oura `sleep_sessions` row, oldest `last_started` first (never-built first, then `user_id`). For each, `next_run`; build the due ones one at a time.

`python -m sleepworker run`: one pass at once, then one a minute, until SIGINT or SIGTERM. A build cut by shutdown rolls back and writes no row. `once`: one pass, then exit.

**Logs**: JSON, one line per build: `time` (the formatter's own, RFC 3339 UTC), `level`, `msg`, `kind`, `outcome`, `duration_ms`, `nights_written`. No user id, no date, no label value in any other field. An error line holds the error class and SQLSTATE only (Review 8).

### Go read routes

Hand-written read queries, like `SyncState`: they are not CRUD, so `AGENTS.md`'s "never hand-write CRUD" does not apply. Errors through `writeError` / `writeStoreError`. Request logs unchanged (pattern, status, duration).

**R1. `GET /v1/users/{userID}/nights/{day}/detail`**

- `day`: `YYYY-MM-DD`, else 400 `invalid`, field `day`.
- No night row for that user and day: 404, the same body the CRUD `GET` gives for a missing row.
- 200:

```json
{
  "night": { "...": "the Night, as GET /nights/{id} returns it" },
  "main_sleep": { "...": "SleepSession" },
  "naps": [ "SleepSession", "..." ],
  "fragments": [ "SleepSession", "..." ],
  "scores": { "oura_sleep_score": "DailyScore|null", "oura_readiness_score": "DailyScore|null", "oura_activity_score_day_before": "DailyScore|null" }
}
```

- Rows come **only** by the ids the night stores (`main_sleep_id`, `labels.refs`), and only that user's. An id whose row is gone is left out (lists) or `null`. A missing `refs`, or an entry that is not a UUID (a night written by hand, A9), is treated the same way (Review 17). Go derives nothing (D2). `naps` and `fragments` keep the `refs` order; empty is `[]`.

**R2. `GET /v1/users/{userID}/time-series?metric=&from=&to=&source=&context=`**

- `metric`: required, `heart_rate` or `ring_battery` (field `metric`).
- `from`, `to`: required, date or RFC 3339 (`parseTimeParam`), half-open `[from, to)`. `to` must be after `from`, and `to − from` at most 7 days (field `to`).
- `source`: optional, `oura` or `whoop`. Absent: both.
- `context`: optional, `heart_rate` only (field `context` if given with `ring_battery`): rows whose `attrs->>'context'` equals it. Any non-empty string is accepted (Oura may add contexts).
- 200: `{"items": [{"source", "metric", "ts", "value", "attrs"}]}`, **oldest first** (a series reads forward), no limit (the 7-day cap bounds it: about 8,300 heart-rate rows on the real ring's busiest week; Review 23).

**R3. `GET /v1/users/{userID}/provider-documents?type=&from=&to=&limit=`**

- `type`: required, one of the 17 Oura document types (`oura.DataTypes` minus `heartrate` and `ring_battery_level`), field `type`.
- `from`, `to`, `limit`: as `parseFilter`, on the document's `day`. With `from` or `to` set, documents with a null `day` (`personal_info`, `ring_configuration`) are left out.
- Reads the `provider_documents` view (newest version only), `provider = 'oura'`.
- 200: `{"items": [{"resource_type", "external_id", "day", "body", "fetched_at"}]}`, newest `day` first (nulls last), then `external_id`.

## Invariants

1. The worker's night build writes only `nights` and `label_runs`. It never writes `sleep_sessions`, `workouts`, `daily_scores`, `time_series`, `raw_payloads`, `connections`, `users` or `sync_runs`.
2. Go never computes a label or sorts sessions. R1 reads rows only by the ids the night stores.
3. After a full build, a person has exactly one night row per day in `[first_day, last_day]`, and none outside.
4. A fragment (total sleep null or under 900 s) is never the main sleep and never a nap. It is counted and its id listed.
5. The main sleep is the longest non-fragment `long_sleep` of that Oura day (ties: earliest start, then `source_id`). None → `main_sleep_id` null and `no_main_sleep` true.
6. `labels` and `flags` have exactly the v1 keys, each defined in `docs/label-spec.md`. A missing source value is `null`, never 0 or a guess.
7. Night `D`'s baseline uses only usable nights in `[D − 28, D − 1]`. The median is `null` below 7 values.
8. A recent build and a full build give the same `main_sleep_id`, `labels` and `flags` for every night in the recent window.
9. A build over unchanged inputs changes no night row: `updated_at` stays, `nights_written` is 0.
10. A build is all or nothing. A failed build leaves `nights` exactly as before and adds one `failed` row.
11. The worker starts at most one build per person per hour; a person never built starts at once; a new `LABEL_VERSION` gives a `full` build.
12. Two workers never build one person at the same time; one due slot gives one `label_runs` row.
13. Worker log lines hold no user id, date or label value.
14. Deleting a user deletes their `nights` and `label_runs`.
15. The read routes return only that user's rows, in UTC. R2 refuses a range over 7 days. R3 returns only the newest version of a document.
16. Every existing route keeps its shape, codes and defaults. The `nights` CRUD stays.

## Gates (for the "Write the gates" session)

Python gates are `pytest` tests in `worker/tests/`; DB ones use `TEST_DATABASE_URL` and skip without it (`make test-full` refuses to run without it). Go gates use `testing`, as today. The clock is injected everywhere.

Fixed example: zone `America/Toronto`, `now = 2026-12-14T15:00:00Z`, so `today = 2026-12-14` and the recent window is `2026-12-01..2026-12-14`. Every DB gate time is an offset from this fixed `now`, passed in as the injected clock (Review 16).

**Gate APIs** (Review 22): the plan names `next_run`, `run_due`, `db.connect`, `zones.today`, `nights.input_range` and `nights.flatten_night`. The gates session fixes the names and input columns of the other pure entry points (`nights.py`, `baselines.py`) and records them in `handoff.md` as "Gate APIs to keep"; the build follows them.

**Migration round trips** (found while freezing): `MigrateDown` undoes the newest migration, so a round-trip gate for migration `NNNN` runs on a scratch database against a temporary copy of `db/migrations/` that holds only versions up to `NNNN`. Go G21 (`TestMigration0003RoundTrip`) is moved to this form when `0004` lands; what it asserts does not change.

### Worker, pure (no database)

| # | Gate | Asserts | Inv. |
| --- | --- | --- | --- |
| W1 | Sorting sessions | (a) `long_sleep` 26040 s + `late_nap` 6300 s on one day → main is the `long_sleep`, `nap_count` 1. (b) only a `sleep` of 570 s → main `null`, `no_main_sleep` true, `fragment_count` 1, `nap_count` 0. (c) a 90 s `sleep` + a `long_sleep` → `fragment_count` 1, `refs.fragment_sleep_ids` = [the 90 s id]. (d) two `long_sleep`s of 20000 and 25000 s → the 25000 s one is main, the other a nap. (e) two of 25000 s → the earlier start is main. (f) a `total_sleep_seconds` null `long_sleep` → fragment. (g) a `rest` session of 600 s → `rest_session_count` 1, `fragment_count` 0, not a nap (Review 12). (h) an `oura_sleep_score` row with `score` null → label `null`, listed in `missing_scores`, its id in `refs` (Review 14). | 4, 5 |
| W2 | Label values | Night `2026-12-07`, main start `2026-12-06T23:59:00-05:00`, end `2026-12-07T08:30:30-05:00`, total 26070 s: `main_sleep_start_local_time` `23:59`, `main_sleep_end_local_time` `08:30`, `bedtime_minutes_after_6pm` 359.0, `wake_minutes_after_6pm` 870.5, `sleep_midpoint_minutes_after_6pm` 614.8, `time_in_bed_minutes` 511.5, `total_sleep_minutes` 434.5, `timezone_offset` `-05:00`. `average_hrv_ms` null in the input → `null`. Scores: sleep 80 and readiness 77 on `2026-12-07`, activity 66 on `2026-12-06`, activity 99 on `2026-12-07` → 80, 77, 66. No readiness row → `oura_readiness_score` null, `missing_scores` = [`oura_readiness_score`]. Total 26055 s → `total_sleep_minutes` 434.3 (half away from zero; half-even gives 434.2) (Review 11). A night with no main sleep: `baseline_28_days` and `difference_from_baseline` still hold all 8 metric keys, every difference `null` (Review 14). | 6 |
| W3 | Workout labels | Same night. Workouts: walking, easy, `2026-12-06T19:02-05:00` to `19:37-05:00`; one ending `2026-12-05T23:00-05:00` (more than 24 h before); one starting `2026-12-07T07:00-05:00` (after bedtime). → `workouts_day_before_count` 1, `workout_minutes_day_before` 35.0, `last_workout_sport` `walking`, `last_workout_intensity` `easy`, `last_workout_end_local_time` `19:37`, `hours_from_last_workout_end_to_bedtime` 4.4. No workouts → 0, 0.0, and four `null`s. No main sleep → all six `null`. A workout ending exactly 24 h before the start → not counted; one ending exactly at the start → counted (Review 14). | 6 |
| W4 | Flags | `heart_rate.items` of 99 with 8 nulls → coverage 0.919, usable. 100 items with 25 nulls → 0.75, usable; 26 nulls → 0.74, `unusable_reasons` = [`low_heart_rate_coverage`]. No document → `null`, [`no_heart_rate_data`]. A battery sample with `in_charger` true inside the main sleep → `ring_in_charger_during_sleep` true, `ring_in_charger` in reasons; samples all false → false; none in the window → `null`; samples there all with `in_charger` null → `null` (Review 14). Previous night `-05:00`, this one `+01:00` → `timezone_changed_since_previous_night` true; previous night no main sleep → `null`; this night no main sleep → `null`. | 6 |
| W5 | Baselines | Night D = `2026-12-14`, its `total_sleep_minutes` 400. Usable nights on 8 days in `[2026-11-16, 2026-12-13]` with 300, 310, ..., 370, the 300 value on `2026-11-16` (D − 28, so it counts; Review 13); an unusable night inside with 900; a usable night on `2026-11-15` (D − 29) with 999. → `baseline_28_days.total_sleep_minutes` = `{"median": 335.0, "nights_used": 8}`, `difference_from_baseline.total_sleep_minutes` = 65.0. Drop to 6 usable → median `null`, `nights_used` 6, difference `null`. Odd count 7 (300 to 360, the 370 night removed) → 330.0. | 7 |
| W6 | Recent equals full | 60 days of generated sessions, workouts, scores and battery (gaps, fragments, naps, a zone change). Build full over all, recent over the last 14, the recent build's frames cut with `nights.input_range` first (Review 2): for each of the 14 days, `main_sleep_id`, `labels` and `flags` are equal. | 8 |
| W7 | Span | Sessions on `2026-12-01`, `2026-12-03`, and only a fragment on `2026-12-04`; window `2026-12-01..2026-12-14` → rows for 12-01 to 12-04 (4 rows); 12-02 `no_main_sleep`; 12-04 `no_main_sleep`, `fragment_count` 1; no row 12-05 to 12-14. | 3 |
| W8 | Keys and spec | The key set of `labels` and of `flags` equals the v1 lists exactly, on a night with every source and on a night with none. In `docs/label-spec.md`, the `## Labels` table holds exactly the label keys, `## Flags` exactly the flag keys, `## Flat columns` exactly the keys `flatten_night` returns, each once with a non-empty sentence (Review 6). `flatten_night` turns `["a", "b"]` into `a;b`. No value is `NaN` in the JSON (all `null`). | 6 |
| W9 | `next_run` | Never built → due, `full`, `[first_day, 2026-12-14]`. Last started 59 min ago → `None`; 60 min → due. `has_ok_current` → `recent`, `[2026-12-01, 2026-12-14]`. Only old-version `ok` rows → `full`. Last `failed` 5 min ago → `None`. `today` at `now = 2026-12-14T03:00:00Z`: `America/Toronto` → 2026-12-13; `UTC` → 2026-12-14; `-05:00` → 2026-12-13; `Not/AZone` → 2026-12-14. Review 5: `has_ok_current` but a kept import started after the last `ok` full → `full`; `first_day` ≠ the last full's `from_day` → `full`; `earliest_night_day` before `first_day` → the full window starts there. Review 15: `last_day` = 2026-12-15 (after `today`) → `to_day` 2026-12-15, for `full` and `recent`. | 11 |

### Worker, database

| # | Gate | Asserts | Inv. |
| --- | --- | --- | --- |
| W10 | Connect is UTC | `db.connect` on the test DB: `SHOW TimeZone` is `UTC`; `SELECT '2026-12-14 10:00-05'::timestamptz` reads back as `15:00` with `tzinfo` UTC. | — |
| W11 | Full build | Seed one user (sessions on 12 days incl. a fragment-only day and an empty day, workouts, scores, sleep raw documents, battery). `run_due` at the fixed `now`: one `label_runs` row `full`, `ok`, `v1`, `nights_written` = span days; one night per span day; the W2-shaped night's numbers match. Row counts and `max(updated_at)` of `sleep_sessions`, `workouts`, `daily_scores`, `time_series`, `connections`, `users` unchanged; `raw_payloads` `count(*)` and `max(id)` unchanged; `sync_runs` count unchanged (Review 10). | 1, 3 |
| W12 | Unchanged changes nothing | After W11, `run_due` at +61 min: one `recent` row, `ok`, `nights_written` 0; every night's `updated_at` and `computed_at` unchanged. At +62 min: no new row. | 9, 11 |
| W13 | A change flows in | After W12, delete the session on the last span day, and change `total_sleep_seconds` of the main sleep of the new last span day (so no later night's baseline holds it; Review 3). At `now` + 2 h 05 min: one `recent` row, `ok`, `nights_written` 2; that night's `total_sleep_minutes` is the new value and its `updated_at` moved; the old last day's row is gone (out of span); every other row's `updated_at` unchanged. | 3, 8 |
| W14 | Failure undoes | After W13, change the main sleep `total_sleep_seconds` of one day in the window (so any correct build must write that row), and add a `BEFORE INSERT OR UPDATE` trigger on `nights` that raises only for the test user and that day (Review 4). At `now` + 3 h 10 min: one `failed` row, `nights_written` 0; `nights` rows and their `updated_at` exactly as before. +5 min more: no new row. Drop the trigger; +61 min more: `ok`. | 10, 11 |
| W15 | Two workers | A third connection holds the label lock for the user while two threads start `run_due` on their own connections, then lets it go after both are waiting, so they always overlap (Review 1): exactly one new `label_runs` row; night rows as after one build. | 12 |
| W16 | Isolation | Users A (sessions) and B (no sessions). `run_due`: rows only for A; B has 0 `label_runs` and 0 `nights`. | 1 |
| W17 | Logs | Capture the log across W11 to W14, parse each line as JSON, drop the `time` key (Review 8): no string value holds the user id or a date (`YYYY-MM-DD`); no value other than `duration_ms` equals a fixture value (434.5, 81.25, 76.75: W11 seeds those scores). Each build one line with `kind` and `outcome`. | 13 |
| W18 | Cascade | Delete a user with `nights` and `label_runs`: 0 of each left. | 14 |

### Go

| # | Gate | Asserts | Inv. |
| --- | --- | --- | --- |
| G1 | Migration round trip | `0004` up, down, up on a scratch DB, migrations copied up to `0004` (see "Migration round trips"): succeeds; after down, `label_runs` does not exist. G21 moved to the same form, still passing. | — |
| G2 | Night detail | Seed sessions (main, 2 naps, 1 fragment), 3 scores, and a night through the CRUD POST with `main_sleep_id` and `labels.refs`. 200; `main_sleep.id`, `naps` ids in `refs` order, `fragments`, the three scores match. Delete one nap: it is left out. Remove `refs.oura_sleep_score_id` → `scores.oura_sleep_score` null. No night → 404 with message `no such record` (the catch-all says `no such route`; Review 9). `day=2026-13-01` → 400, field `day`. User B asking for A's day → 404 `no such record`. A hand-written night with `refs.nap_sleep_ids` = [`"x"`] → 200, `naps` [] (Review 17). | 2, 15 |
| G3 | Time series | Seed heart-rate samples at `from`, `from + 1 s`, `to − 1 s`, `to`, contexts `rest` and `awake`. `metric` missing → 400 field `metric`; `metric=steps` → 400. `from` missing → 400. Exactly 7 days → 200; 7 days + 1 s → 400 field `to`; `to = from` → 400. Items: the 3 inside, oldest first, exact `value` and `ts` in UTC. `context=rest` → only rest rows. `context` with `ring_battery` → 400 field `context`. User B's samples never returned. | 15 |
| G4 | Provider documents | Append two versions of one `daily_spo2` doc and one other doc: only the newer version comes back. `type` missing → 400; `type=heartrate` → 400. `from`/`to` on `day`, half-open. `limit=1` → 1 item. Newest `day` first. `type=personal_info` with no range → its item, `day` null; with a range → none. User B's documents never returned. | 15 |

Regression: every existing Go gate passes unchanged (invariant 16).

## Phases (build one at a time, stop at each boundary)

1. **Worker skeleton and storage.** `worker/` folder, `requirements.txt` (pinned), venv, `db.connect`, the `Makefile` targets, `.gitignore`, migration `0004_label_runs`. README: the worker, its setup and commands. Gates W10, W18, G1.
2. **Night rules (pure).** `nights.py`, `baselines.py`, `schedule.py`, `zones.py`. Write `docs/label-spec.md`. Gates W1 to W9.
3. **The worker runs.** `runner.py`, `__main__.py`, `jsonlog.py`: `run_due`, the transaction, the lock, the re-check, `label_runs`, the loop and signals. README: what runs, `label_runs` SQL. Gates W11 to W17.
4. **Go read routes.** R1, R2, R3. README API table. `BACKLOG.md`: remove "API routes to read Oura data beyond the typed tables"; add the "Out" items. Gates G2 to G4. Needs only phase 1 (the `refs` format is fixed by this plan). Built after phase 3, one phase at a time (Review 21).
5. **Real run (needs a human).** `make worker-run` against the real database for 2 hours. In `psql`: one `full` row, `ok`; then about one `recent` row an hour with `nights_written` mostly 0. One night per day from 2026-11-25 to the latest sleep day. `no_main_sleep` on 2026-11-30, 2026-12-08 and 2026-12-11; 5 fragments in all. `GET .../nights/2026-12-07/detail` shows 1 main sleep and 1 fragment. No WARN or ERROR lines.

## Assumptions (stated, building goes on)

- **A1.** D8 answer read as: build all three routes, keep the existing `nights` list unchanged.
- **A2.** A fragment is under 15 minutes of total sleep (900 s). The real data's 5 fragments are 90 to 630 s; the shortest real nap is 3720 s.
- **A3.** A main sleep must be an Oura `long_sleep` (Oura's own "at least 3 hours" rule, as the architecture doc says). A day with only `sleep` sessions has no main sleep; they count as naps.
- **A4.** Usable needs heart-rate coverage of at least 0.75. Real main sleeps are 0.84 to 0.95.
- **A5.** Baselines: 28 days back, median, at least 7 usable nights, the 8 metrics listed. Median, not mean, because flagged-but-kept nights can be extreme.
- **A6.** Night positions count from 6 pm local the evening before, in the main sleep's own `tz` (Oura's 18:00 day rule).
- **A7.** `oura_activity_score_day_before` is the activity score of `day − 1`: the day that led into the night.
- **A8.** `today` for the worker is `users.timezone`, as for the sync.
- **A9.** The `nights` CRUD write routes stay. A night written by hand inside a build window is overwritten at the next build.
- **A10.** A sleep deleted by a sync leaves its night stale (`main_sleep_id` set null by the foreign key) until the next hourly build.
- **A11.** The worker is not in `deploy/compose.yaml` (agents may not edit it). It runs by hand with `make worker-run`, like `make run`.
- **A12.** Python ≥ 3.12. The build picks the newest `psycopg[binary]`, `pandas` and `pytest` that `pip` offers for the local Python, pins each with `==` (with `numpy` and every other package pip installs, so the venv is repeatable), and writes the versions in `handoff.md`, transitive packages listed apart so the user sees them (Review 19). Install uses `--only-binary=:all:`. `psycopg[binary]` also installs `psycopg-binary` (the bundled libpq); that is part of the approved `psycopg`. If there is no binary wheel for the local Python, the build stops and asks: no build from source.
- **A13.** No `jobs` table; `label_runs` plus the hourly rule is the queue.
- **A14.** `AGENTS.md` is not edited (agents may not). Its "Stack" and "Commands" still say the worker is not started. The user decides whether to add the worker there.
- **A15.** "The day before" for workouts is the 24 hours before the main sleep's start, so a workout after midnight but before bed belongs to the night it precedes (architecture doc edge case).
- **A16.** The worker reads only `source = 'oura'` rows. A second source needs a new label version.

## Review

_Grade session, 2026-12-14. I did not write this plan. The user arbitrates these findings. Some things I checked and found no problem with: the W2, W3, W4, W5 and W9 numbers (each recomputed by hand), the phase 5 real-data expectations (read-only query on `sleep_planner`), the 17 R3 types, and route clashes. R1's `nights/{day}/detail` has one more segment than the CRUD `nights/{id}`, and every existing pattern is a literal resource name, so ServeMux does not clash or panic._

1. **Blocker. "One person, one transaction" steps 1 to 3; W15.** The re-check cannot see a second worker's commit. Under `REPEATABLE READ`, the snapshot is taken at the start of the first statement after `BEGIN`. Here that statement is `SELECT pg_advisory_xact_lock(...)`, so the snapshot is taken *before* the lock wait ends. Worker B waits for the lock. Worker A commits its nights and its `label_runs` row and lets the lock go. B gets the lock, but its step-3 read still uses the old snapshot. It sees no new row, finds the person still due, and builds again: two `label_runs` rows for one slot. That breaks invariant 12. W15 runs two threads with no barrier, so it fails only when the threads really overlap. It may pass by luck. A second issue: psycopg 3 does not autocommit by default and opens its own transaction on the first statement. A literal `BEGIN ISOLATION LEVEL REPEATABLE READ` would then only get a "transaction already in progress" warning, and the level would not apply. **Fix:** take a session-level `pg_advisory_lock(7402218, hashtext(user_id::text))` *before* the transaction starts. Release it with `pg_advisory_unlock` after commit or rollback, in a `finally`. Set the level through psycopg's connection or transaction settings, not with a `BEGIN` string. In W15, a third connection holds the label lock while both workers start, then lets it go, so the two always overlap.

2. **Major. W6 / invariant 8.** W6 is pure. It gives the full build and the recent build the same 60 days of frames, so "recent equals full" is close to true by construction. The real risk is the runner's read range: "from `window_from − 29` days (workouts from one more day)", in a zone the plan does not name, for sessions, workouts, sleep documents and battery samples. That code is in `runner.py`, and no gate covers it. An off-by-one there breaks invariant 8, and every gate still passes. **Fix:** make the read range a pure function (for example `input_range(window_from, window_to) -> per-table bounds`). Have the runner use it, and have W6 cut the frames with it before the recent build. Or add a DB gate: after a recent build, compare its rows with a full build of the same seed in a second user.

3. **Major. W13.** "Every other row's `updated_at` unchanged" contradicts the baselines. A night's new `total_sleep_minutes` changes `baseline_28_days.total_sleep_minutes` and `difference_from_baseline` for every later night whose window holds it with `nights_used ≥ 7`. W11 seeds about 10 nights with a main sleep, so later nights can reach 7. Whether the gate holds depends on which session the gate session picks. The gate also never asserts `nights_written`. **Fix:** name the changed session as the main sleep of the last day that keeps one after the deletion, so no later night's baseline can hold it. Or replace "every other row unchanged" with the exact set of rows that must change. Assert `nights_written` = 2 (one changed, one deleted). Give "+2 h" against the fixed `now`, not against W12.

4. **Major. W14.** The raising trigger may never fire. Step 4 writes only when values differ. If the build checks that in Python and sends no statement for an unchanged night, no row reaches the trigger and the build ends `ok`. If it uses `INSERT … ON CONFLICT … WHERE … IS DISTINCT FROM`, a `BEFORE INSERT` trigger fires for every proposed row. So the gate's result depends on how the build is written. **Fix:** in W14, first change that day's input (for example its main sleep's `total_sleep_seconds`), so any correct build must write the row. Make the trigger `BEFORE INSERT OR UPDATE`, scoped to the test user and day, as Go G10 does. Give W14's run time against the fixed `now` (at least +1 h after the run before it).

5. **Major. "Who is due" / invariant 3 / "Done when".** A `full` build runs only once per label version. After that, only the last 14 dates are rebuilt. Two real cases then break invariant 3, and no build ever repairs them. (a) A reconnect makes the sync run a fresh 180-day `import` (`0003`: `imported_at` is cleared on every connect). That import can add sessions older than `first_day`, or older than 14 days. Their nights never get rows, or keep stale labels. (b) Oura deletes the earliest session (`type=deleted`). `first_day` moves later, but the old row before it is outside every later window, so it is never deleted. **Fix:** `next_run` returns `full` also when a kept `sync_runs` `import` started after the newest `ok` full `label_runs` row, or when `min(sleep_sessions.day)` differs from that row's `from_day`. The full window starts at `min(first_day, earliest existing nights.day)`, so stale rows before the span are deleted. Add a W9 case for each.

6. **Major. `docs/label-spec.md` (W8) vs part 2 (`plans/sleep-plan.md` prompt step 3, P8).** Part 2 parses this file for the LLM legend, and P8 asserts "every column name is a key in `docs/label-spec.md`". But part 2 flattens `labels` and `flags` into CSV columns. `baseline_28_days` and `difference_from_baseline` are nested objects (`{metric: {"median", "nights_used"}}`), so their flat columns (for example `baseline_28_days.total_sleep_minutes.median`) are not top-level keys. W8 says the doc "names no other key", so they cannot be added. `missing_scores` and `unusable_reasons` are lists, and nothing says how a list becomes one CSV cell. The doc's format is not fixed either, so both builds must guess how to parse it. **Fix:** this plan fixes the doc's format: a Markdown table `| key | sentence |`, one section for labels and one for flags. It also fixes the flat name rule for nested keys (for example `baseline_28_days.<metric>.median`) and lists those names in the doc. W8 then checks the flat names. Lists become `;`-joined text.

7. **Major. `Makefile`, `test-full` row.** "Applies migrations to `TEST_DATABASE_URL` through `gateway migrate`". But `gateway migrate` reads `DATABASE_URL`, and the Makefile exports `.env`, where `DATABASE_URL` is the user's real `sleep_planner`. A plain `cd gateway && go run ./cmd/gateway migrate` in the recipe would migrate the real database on every `make test-full`. **Fix:** spell out the recipe line, `cd gateway && DATABASE_URL="$(TEST_DATABASE_URL)" go run ./cmd/gateway migrate`, and pytest's environment the same way.

8. **Major. W17 / invariant 13.** (a) A JSON log line normally has a `time` field (Go's slog lines do). `"2026-…"` matches "no date string (`YYYY-MM-DD`)", so a normal formatter fails the gate. The design does not say whether lines carry a timestamp. (b) "No fixture value (434.5, 80, 77)" as a substring check is flaky: `duration_ms` 80 or 177 matches. **Fix:** state that `jsonlog` lines carry a time, and have W17 drop that one key before checking for dates. Or state that lines have no time. Check values against parsed JSON values, as Go G19 does with `schedLogValues`, or pick fixture numbers that cannot appear by chance (for example scores 81.25 and 76.75).

9. **Minor. G2.** "No night → 404" and "User B asking for A's day → 404" pass before R1 exists: the catch-all `/` already answers 404 `not_found`. **Fix:** assert the body too. The CRUD missing-row body is `"message": "no such record"`. The catch-all says `"no such route"`.

10. **Minor. W11.** `raw_payloads` has no `updated_at` (0001), so "`max(updated_at)` … `raw_payloads`" cannot run. Invariant 1 also lists `connections`, `users` and `sync_runs`, and no gate checks them. **Fix:** for `raw_payloads` use `count(*)` and `max(id)`. Add `connections`, `users` (`updated_at`) and `sync_runs` (count) to the list.

11. **Minor. "Rounding" / W2.** "Half away from zero" has no gate that tells it apart from half-even. `614.75 → 614.8` is the same under both rules. Python's `round` and pandas' `.round` are half-even, so the likely build passes W2 and breaks the rule. The plan also does not say whether the 0.75 coverage threshold compares the rounded or the unrounded fraction. **Fix:** add a W2 case with `total_sleep_seconds` 26055, so `total_sleep_minutes` is 434.25 and must round to `434.3` (half-even gives 434.2). State that rounding goes through `Decimal(str(x))`, and that thresholds compare unrounded values.

12. **Minor. W1 (g) / "Sorting".** The fragment step runs before the rest step. A `rest` session with null or short `total_sleep_seconds` (likely for a rest period) becomes a fragment. It is counted in `fragment_count` and listed, not in `rest_session_count`. W1 (g) gives the `rest` session no duration, so the expected count depends on the gate session's choice. **Fix:** say which order is meant. If `rest` should win, move step 2 before step 1. Give W1 (g) a duration.

13. **Minor. W5.** "A usable night on `2026-11-16` (D − 28) counts" does not say whether that night is one of the 8 or a ninth. A ninth makes the median 330.0 and `nights_used` 9. **Fix:** "the 300 value sits on `2026-11-16`". Also give the 7 values for the odd-count case.

14. **Minor. Labels and flags edge cases not stated (invariant 6).** These are left to guesswork:
    - whether the 24-hour workout window is open or closed at each end;
    - `missing_scores` and the `refs` id when a `daily_scores` row exists but `score` is null;
    - `ring_in_charger_during_sleep` when samples exist but every `in_charger` is null (the text gives `false`, which is a guess);
    - `timezone_changed_since_previous_night` when *this* night has no main sleep;
    - whether `baseline_28_days` and `difference_from_baseline` always hold all 8 metric keys, including on a night with no main sleep;
    - the rounding of `average_hrv_ms`, `average_heart_rate_bpm` and the scores (double columns).

    **Fix:** add one line each, and a W1 to W4 case for each.

15. **Minor. Who is due / windows.** `last_day` can be after `today`. A session that starts after 18:00 gets the next Oura day, and `users.timezone` can differ from the ring's offset. The window `[…, today]` then leaves that day's row out, which breaks invariant 3. For a new person whose only day is after `today`, `full` gives `from_day > to_day`, so the `label_runs` CHECK fails every hour. **Fix:** set `to_day = max(today, last_day)` for both kinds.

16. **Minor. W12 to W14 clock.** The plan does not say that `label_runs.started_at` comes from the injected clock. If it uses the wall clock, "+61 min" cannot make the person due. **Fix:** state that `started_at` and `finished_at` come from the injected `now`, and give every W12 to W14 time as an offset from the fixed `now`.

17. **Minor. R1.** A night written by hand through CRUD (A9) can hold `refs` entries that are not UUIDs, or no `refs` at all. Casting them in SQL gives a 400 "value rejected by the database" or a 500. The plan does not say which. **Fix:** treat a missing `refs`, or a non-UUID entry, like an id whose row is gone: left out, or `null`. Add one G2 case.

18. **Minor. `Makefile` `vet` row.** `python -m compileall -q worker` also walks `worker/.venv`: all of pandas, numpy and pip. That is slow, it writes caches into the venv, and any odd file there fails `make vet`. **Fix:** `python -m compileall -q worker/sleepworker worker/tests`.

19. **Minor. D5 / A12, packages.** (a) Nothing enforces "no build from source". `pip install -r` quietly builds an sdist when no wheel fits. (b) Pinning "every package pip installs" adds transitive packages the user did not name. pandas pulls in at least `python-dateutil` and `tzdata`, pytest pulls in at least `pluggy`, `iniconfig` and `packaging`, and psycopg pulls in `typing-extensions`. **Fix:** use `pip install --only-binary=:all: -r worker/requirements.txt`. List the pinned transitive packages in `handoff.md` for the user to see.

20. **Minor. Python rules, "pandas does the shaping".** `pandas.read_sql` given a psycopg connection raises a `UserWarning` ("pandas only supports SQLAlchemy connectable …", in `pandas/io/sql.py`), and SQLAlchemy is not approved. **Fix:** state that `runner` builds frames from cursor rows (`pd.DataFrame(rows, columns=[...])`).

21. **Minor. Phase 4.** "May be built beside phases 2 and 3" contradicts `AGENTS.md`: "Build one phase at a time. Stop at the boundary." **Fix:** drop the sentence, or have the user approve the exception in writing.

22. **Minor. Gates for pure modules.** No function in `nights.py` or `baselines.py` is named, and neither is its DataFrame input columns. Only `next_run`, `run_due`, `db.connect` and `today` have names. The gates session will invent these APIs and the build must follow them. **Fix:** name the entry points and their input columns. Or say that the gates fix them, as earlier plans did ("Gate APIs to keep").

23. **Minor. R2, "about 15,000 heart-rate rows on the real ring's busiest week".** The real database's busiest week has 8,267. This does not break the design. **Fix:** correct the number.

### Arbitration (the user, 2026-12-14)

The user: "freeze the plan now and start building, I overwrite the command". Every finding above is accepted with its smallest fix, applied in the body and marked "(Review n)". Plus one found while freezing: migration round-trip gates use a copy of the migrations folder up to their own version, because `MigrateDown` undoes the newest migration (G21 moves to that form).
