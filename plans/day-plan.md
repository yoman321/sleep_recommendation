# Plan: advice all day (calendar in, a day plan, "right now" on the page)

_Status: frozen 2026-12-15 (the user took every recommendation in Q1–Q11; A1 checked against Google's docs, changes re-graded). Branch `day-plan`, on `web-app` (PR #21, on `email-auth`, PR #19). Asked by the user, 2026-12-15: "at every time of the day where a user would check the app, it would give recommenations in some way to them because it knows them using their calendar data, and their health data, in order to optimize their sleep e.g. if the user checks the app at 8am after waking, the recommendation would go something like "you should get your coffee by 9Am) and then at 1pm it would recommend to get lunch, and by maybe 4pm, it will tell them that No coffee anymore". Then, to "start the plan for the all-day advice, with calendar connection as its first part?": "Yes, start the plan"._

Too big for one pull request. Three phases, one PR each, stacked: `day-plan` (phase 1), `day-plan-2`, `day-plan-3`. Every `## Questions for the user` item is answered (see there).

## Goal

1. **No calendar.** `busy_blocks` is empty, so a plan cannot see tomorrow's 08:30 call or today's free lunch hour.
2. **One plan, made at 15:00.** A person who opens the app at 08:00 sees nothing for today. The plan never changes when the day changes.
3. **The page shows a timeline, not advice.** It does not say what to do right now, or why.

**Done when** each phase's gates pass, `make test-full`, `vet`, `lint`, `build` pass, and the phase 4 real run (below) shows a day plan built from the user's real calendar and ring.

## Design

### 1. Calendar in (phase 1, gateway)

- **Provider: Google Calendar** (Q1), **free/busy only** (Q2): `POST {GCAL_API_URL}/freeBusy` with `timeMin`, `timeMax`, `items: [{"id": "primary"}]`. Its answer holds busy intervals, never titles, attendees or locations. So `raw_payloads` stays clean by design, not by stripping.
- **Guard anyway.** `gcal.checkBody(body)` accepts only the keys `kind`, `timeMin`, `timeMax`, `groups` (only as an empty object: Google lists it in every reply, A1), `calendars` → `primary` → `busy` → `start`, `end`. Any other key, a non-empty `groups`, or a `calendars.primary.errors` entry, fails the sync: nothing goes to `raw_payloads` or `busy_blocks`.
- **OAuth** like Oura, reusing `auth.Client` (PKCE S256, `Exchange`, `Refresh`), sealed tokens in `connections` (`provider` `gcal`, already allowed by 0001's CHECK), `oauth_states` (`gcal` allowed). New field `auth.Client.ExtraParams url.Values`, added to `AuthCodeURL`: Google needs `access_type=offline` and `prompt=consent` to send a refresh token. Settings `GCAL_CLIENT_ID`, `GCAL_CLIENT_SECRET`, `GCAL_REDIRECT_URL`, `GCAL_AUTH_URL`, `GCAL_TOKEN_URL` (full URL, default `https://oauth2.googleapis.com/token`: Google's token endpoint is on another host than its auth page and its API, so it cannot be built from a base as Oura's is in `api/oura.go`), `GCAL_API_URL`, read by `loadConfig` like `OURA_*`; all in `.env.example` and README. Unset → the gcal routes answer 503 `not_configured`, the gcal scheduler is off.
- **Routes** (`internal/api/gcal.go`, mirrors `oura.go`): `GET /v1/users/{userID}/connections/gcal/authorize` (`s.handle`), `GET /v1/oauth/gcal/callback` (public, like Oura's: Q3), `POST /v1/users/{userID}/connections/gcal/sync`. The callback returns through the same `WEB_APP_URL` 303 as Oura, with `?gcal=<code>`. The README tells the person to register `http://localhost:8080/v1/oauth/gcal/callback` with Google: Google allows plain http only for `localhost` on a web client, and does not document `127.0.0.1` there (A1). The state lives in `oauth_states`, not a cookie, so the host name does not matter to the gateway.
- **Sync** (`internal/providers/gcal`): `Client.Sync(ctx, userID, now)`. Window: local midnight of yesterday to local midnight of the day after tomorrow, in `users.timezone`, sent as UTC. Token handling mirrors `oura.Client.token` under `Tokens.Locked(..., "gcal", ...)`: refresh 5 min before expiry; `invalid_grant` → status `error`, 409 `gcal_reconnect_needed`. In one transaction: `RawPayloads.Append` (resource `freebusy`, no external id); parse each `start`/`end` as RFC 3339 with any offset (Google does not say Z or offset: A1) and upsert it as `BusyBlockInput{Source: "gcal", SourceID: "<start>/<end>", TZ: users.timezone}`, both in UTC as `2006-01-02T15:04:05Z`; intervals are stored as given, not assumed clipped to the window (A1); then delete this user's `gcal` blocks that overlap the window and are not in the answer (Q4). Free/busy intervals carry no id, so start/end is the natural key; a moved meeting is a new row and the old one goes. Blocks wholly before the window are kept (Q4); pruning them is out of scope.
- **Scheduler** `gcal.Scheduler`, started like Oura's: one pass a minute, a person is due when their newest gcal `sync_runs` row started 15 min ago or more (Q7). Migration `0008_gcal_sync`: `sync_runs.kind` CHECK adds `window`, and `SyncRun.normalize()` in `internal/store/sync_runs.go` adds `window` to its `oneOf("kind", ...)` (else `SyncRuns.Add` refuses the row). A run writes one `sync_runs` row through `SyncRuns.Add` (`window`, `ok` or `failed`).

### 2. A day plan (phase 2, worker)

The plan for night N is still one `recommendations` row, made on `evening_of` = N − 1. It now also covers that day, and it is made in the morning.

- **Rules file `worker/rules/rules-2.toml`**, `rules_version` `rules-2`: every rules-1 knob unchanged, plus (all `user_choice`, Q5): `coffee_by_minutes_after_wake` 75, `coffee_before_busy_minutes` 30, `lunch_earliest_minutes_after_midnight` 690 (11:30), `lunch_latest_minutes_after_midnight` 810 (13:30), `lunch_minutes` 30, `calendar_morning_start_minutes_after_midnight` 240 (04:00), `calendar_morning_end_minutes_after_midnight` 720 (12:00), `calendar_max_wake_earlier_minutes` 120. `RULES_FILE` default → `rules-2.toml`. Loaded and checked by `rules.py` as now.
- **New facts** (`facts.py`, from rows the runner reads; null stays null): `first_commitment_minutes_after_6pm` (start of the first busy block on night N starting in the morning range, in minutes after 18:00 on `evening_of`); `target_wake_minutes_after_6pm` = usual wake, or `first_commitment − users.prep_minutes` when that is earlier, at most `calendar_max_wake_earlier_minutes` earlier; never later than usual (F117: steady wake times). `wake_today_minutes_after_6pm` (the `wake_minutes_after_6pm` label of the `nights` row for day `evening_of`, counted as that label is; null → the usual wake is used and cited). `last_night_total_sleep_minutes`.
- **Rule plan**: step 1 uses `target_wake` (was usual wake; `sleep-plan.md` S7 said "until a calendar exists"). A calendar-moved wake adds a `your_nights` reason citing `first_commitment_minutes_after_6pm` (no new reason source, so `shape` and `SCHEMA` keep their shapes). `checks._times_within_rules` measures the `llm_max_wake_shift_minutes` band from `target_wake` in place of usual wake, and when the calendar moved it (target < usual) also requires `wake <= target_wake`, so no plan wakes you after the meeting's get-ready time (Q6). `checks.check_reason` adds the clocks of `first_commitment_minutes_after_6pm` and `target_wake_minutes_after_6pm` (when not null) to its allowed clocks, built as the usual wake's is, so "Your 08:30 meeting" is not judged `failed`. Prompt `prompt-5`: the new facts appear in tonight's facts (Q9); no other calendar data.
- **Day items** (`day_plan.py`, pure): `make_day(plan, facts, rules, busy, tz)` → `plan["day"]` = `{"date": evening_of, "items": [...]}`. Each item: `key`, `at_local`, `at_utc`, `why` (a list of `{source: "research", finding_id, text}`, `{source: "your_nights", fact, value}` or `{source: "calendar", start_utc, end_utc}`). Items, in order (Q5):
  - `wake_daylight` at wake today; why: the wake fact, F116 (morning light).
  - `coffee_by` = the earliest of wake today + 75 min, first busy start after wake − 30 min, the caffeine cutoff; never before wake today. Why: `last_night_total_sleep_minutes` (if not null), the block (if it set the time).
  - `lunch_by` = the latest 5-minute start T in [11:30, 13:30] with [T, T + 30 min) free of busy blocks; why: the block starting at T + 30 min, if any. None free → 13:30 with no calendar why.
  The four evening times stay the top-level keys they are; the page joins them to these three.
- **Day checks** (`day_checks.py`, pure): each `at_local` is a real local time with its `at_utc` twin; items in time order, from wake today to before bedtime; `coffee_by` ≤ caffeine cutoff; research `finding_id`s exist; facts equal their values; calendar entries equal a block read. Any fail → `day` is `null`, `engine.day_checks` names it, the night plan is still stored.
- **Who makes what** (Q11): Claude (when `PLANNER=claude`) still proposes the four evening times and tips; code makes the day items from the final plan, so they pass the same checks whoever made the evening.
- **When** (`plan_schedule.due_night`, Q7): night N = local today + 1 as now. First plan from `PLAN_AT_LOCAL`, default **05:00** (was 15:00). Migration `0009_plan_inputs`: `plan_runs.inputs_hash text` (nullable). `inputs_hash` = SHA-256 of canonical JSON of: the busy blocks overlapping [`calendar_morning_start` on `evening_of`, `calendar_morning_end` on N) (from the rules knobs, not hard-coded) as start/end pairs; last night's `nights` row (`day`, `labels`, `flags`); `users.prep_minutes`; `users.timezone`. The runner computes it and passes `due_night` this person's runs for N as `(outcome, started_at, inputs_hash)` plus the current hash; `due_night` stays pure. Due again (a re-plan) when all hold: the newest `ok`/`skipped` row's hash is not null and differs from now's (a null hash, from before 0009, counts as the same, so deploy never re-plans: A6); the newest attempt started ≥ 30 min ago; fewer than 6 `ok` plus `skipped` rows for N; now is before the newest plan's `bedtime_target_utc`. Failed runs wait 1 h, as now. A re-plan inserts a new row; old rows are never touched.
- **Log**: the `plan attempt` line gains `replan` (bool). No time, date or id, as now.

### 3. The page: right now, why, your day (phase 3, web)

- `web/src/lib/now.ts`, no React:
  - `pickCurrent(items, tz, now)`: T = local today. The newest row for night T if `now` < its `bedtime_target_utc` (after midnight, before last night's bed); else the newest row for night T + 1; else null.
  - `dayStrip(plan, now)`: `day.items` plus caffeine, workout, wind-down, bed, sorted by UTC; each `{key, hhmm, passed, next}`; exactly one `next` until bed passes.
  - `nowCard(plan, now)`: next item within 180 min → its "before" text; else the latest passed item's "after" text if it has one; else the next item's "before"; bed passed → its "after". Texts are fixed in `now.ts` (e.g. `coffee_by` "Have your coffee by 09:00"; `caffeine_cutoff` after "No more coffee today. Decaf only."; `bedtime_target` within 60 min "Lights out in 15 min").
  - `whyLines(plan, key, tz)`: calendar → "Busy 08:30–09:00" (start and end only; Q10); facts → plain lines through `format.ts` ("Slept 7 h 15 min"); research → its text. Wind-down and bed also get the wake reasons ("Alarm 07:45").
- `Dashboard.tsx`: a `NowCard` (message, "Why now", the strip) above the existing cards; `TonightCard` stays below. `readUrls` tonight read becomes `recommendations?from=<D>&to=<D+2>&limit=50`. `Settings.tsx`: a Google Calendar card (connect, status), `api.gcalAuthorize()`, `?gcal=` banner.
- `web/tests/fixtures/plan.json` gains `day`; W5 compares against `make_plan` keys plus `day` (moved to the new spec, not relaxed).

## Invariants this keeps

- `busy_blocks` hold start, end, `tz` only; no title, attendee, location or description anywhere, `raw_payloads` included.
- Core rows unique on `(user_id, source, source_id)`, upserted; a sync run twice changes nothing.
- `connections` unique on `(user_id, provider)`. OAuth tokens only AES-GCM sealed, never returned or logged; the API shows `has_tokens`.
- `raw_payloads` append-only. A re-plan inserts a new `recommendations` row; the newest is current; none is updated.
- Timestamps UTC; `tz` is the person's zone. A missing value stays null (no wake fact → the usual wake, cited as such).
- Request logs hold method, pattern, status, duration. Deleting a user deletes their busy blocks, gcal connection, runs and plans.
- Model and plan text show only as plain text; the token stays in `sessionStorage`. Gateway on 127.0.0.1 only.
- **Changes, if the user approves (Q3):** the list of routes with no token gains `GET /v1/oauth/gcal/callback`.

## Gates

Fixed example (Toronto): `evening_of` 2026-12-15, night 2026-12-16; usual wake 08:40 (880), fall asleep 10 min, need 8.0, `prep_minutes` 45; last night's wake 07:45; blocks 2026-12-15 09:30–10:00 and 14:00–16:00, 2026-12-16 08:30–09:00 local.

| # | Phase, where | Asserts |
| --- | --- | --- |
| C1 | 1, Go unit | GCAL unset → 3 routes 503 `not_configured`. Set: authorize URL has `access_type=offline`, `prompt=consent`, `code_challenge_method=S256`, scope = exactly the free/busy scope; one `oauth_states` row `gcal`. |
| C2 | 1, db | Fake token server at `GCAL_TOKEN_URL` (not under `GCAL_AUTH_URL`): good callback → `gcal` `active`, `has_tokens` true, sealed bytes do not hold the plain token; `GET .../connections` body holds neither token string, only `has_tokens`; `WEB_APP_URL` set → 303 `http://localhost:5173/?gcal=connected`; bad state → `invalid_state`; `error=` → `oauth_denied`. Authorize and sync with no token → 401; with another user's token → 404 `not_found`, 0 `oauth_states` rows and 0 calls to the fake. |
| C3 | 1, db | Fake freeBusy, 3 intervals (one past midnight, one written with a `-05:00` offset, stored with the same `Z` `source_id` as its UTC twin would be), plus `"groups":{}`, now 2026-12-15T17:00Z → request `timeMin` `2026-12-14T05:00:00Z`, `timeMax` `2026-12-17T05:00:00Z`, items `[{"id":"primary"}]`; 3 rows, exact UTC ends, `tz` `America/Toronto`, `source_id` `<start>/<end>`. Run again → 3 rows, `updated_at` unchanged, 1 raw row. |
| C4 | 1, db | Next answer drops one interval → 2 gcal rows; a gcal block outside the window and a `manual` block in it are unchanged. |
| C5 | 1, db | Answer with `"summary":"Team standup"` in a busy item, then one with `calendars.primary.errors`, then one with a non-empty `groups` → each sync fails; raw and busy counts unchanged; `Team standup` in no `raw_payloads.body` and no busy row. |
| C6 | 1, db | Token expiring in 1 min → 1 refresh call (to `GCAL_TOKEN_URL`), new sealed token; refresh `invalid_grant` → status `error`, 409 `gcal_reconnect_needed`. |
| C7 | 1, db | Scheduler at t and t + 14 min → 1 run; t + 15 → 2; each a `sync_runs` row `gcal`/`window`, written through `SyncRuns.Add` (no raw SQL). 0008 up, down, up. Delete the user → 0 rows of theirs in `connections`, `busy_blocks`, `oauth_states`, `sync_runs`, `raw_payloads`. |
| C8 | 1, db | Logs over C2–C7: no token, code, state, user id, `YYYY-MM-DDTHH:MM` string or `Team standup`. |
| D1 | 2, pytest | `rules-2.toml` loads against the fixture and the real research; every rules-1 knob has the same value. |
| D2 | 2, pytest | Facts and rule plan: first commitment 870 (08:30), target wake 825 → wake `2026-12-16T07:45`, bed `2026-12-15T23:35`, wind-down 22:35, caffeine 14:35, workout 19:35; reason cites `first_commitment_minutes_after_6pm` 870. Block at 10:00 → wake 08:40. At 05:00 → 06:40 (capped 120). At 13:00, or all-day from 00:00 → 08:40. Passes all 9 checks. |
| D3 | 2, pytest | Target wake 07:45 (moved by the 08:30 block): an LLM wake of 07:45 or 07:00 passes `times_within_rules`; 08:40 (after target, though 0 min from usual) and 06:40 (65 min early) fail it. No block (target = usual 08:40): 09:40 passes, 09:41 fails, as now. `check_reason` on a `your_nights` reason citing `first_commitment_minutes_after_6pm`: text "Your 08:30 meeting sets your 07:45 alarm" → `passed`; "Your 09:30 meeting" → `failed`. |
| D4 | 2, pytest | Day items: `wake_daylight` 07:45, `coffee_by` 09:00, `lunch_by` 13:30, each with its `at_utc`. No blocks → 09:00, 13:30. Block 12:00–14:00 → lunch 11:30. Block 11:00–14:30 → 13:30, no calendar why. Last night missing → wake from usual 08:40, `last_night_total_sleep_minutes` not in why (not 0). |
| D5 | 2, pytest | `coffee_by` after the caffeine cutoff (forced) → `day` null, `engine.day_checks` names it, plan stored. |
| D6 | 2, db | 04:59 → no row; 05:00 → 1 row with `day`; 05:40 same inputs → none; a block added, 05:40 → 2nd row; 05:50 another → none (30 min); last night's row added at 06:20 → 3rd; 6 `ok` rows → no 7th; 6 rows mixing `ok` and `skipped` (`not_enough_nights`) → no 7th; after bedtime → none; first row's `plan`, `updated_at` unchanged. Newest `ok` row with a null hash, blocks present → no new row. `prep_minutes` changed, 30 min on → a new row. Two workers → one row per change. 0009 up, down, up; cascade deletes. |
| D7 | 2, pytest | Prompt `prompt-5` holds the 4 new facts and no `source_id`, no block other than the first commitment. Logs: `replan` present, no `HH:MM`. |
| N1 | 3, node | `pickCurrent`: 00:30 on 12-16 with bed 00:45 → night 12-16; 23:20 on 12-15 → night 12-16; nothing for T + 1 → null. |
| N2 | 3, node | `nowCard` on the fixture: 08:00 "Have your coffee by 09:00"; 13:00 "Eat lunch by 13:30"; 16:00 "No more coffee today. Decaf only."; 20:00 "Start winding down at 22:35"; 23:20 "Lights out in 15 min". |
| N3 | 3, node | `dayStrip` 7 items in order; 13:00 → 2 passed, `next` `lunch_by`, 1 `next`. `whyLines` → "Busy 09:30–10:00", "Slept 7 h 15 min"; an extra `title` key in the fixture never appears. |
| N4 | 3, node | `readUrls` tonight URL as above; `gcalAuthorize` call; `?gcal=connected` parsed. |

## Order of work

Each phase: gates commit, build, verify, review, PR.

1. **Calendar in** (`day-plan`): C1–C8. README (Google setup, routes, `GCAL_*` with `GCAL_TOKEN_URL`), `.env.example`, `docs/project.md` (Stack, the invariant line if Q3 is yes), `scripts/smoke.sh`.
2. **Day plan** (`day-plan-2`): D1–D7. README (when plans are made), `.env.example` (`PLAN_AT_LOCAL`, `RULES_FILE`).
3. **The page** (`day-plan-3`): N1–N4, W5 moved; browser look at 1280 and 390 px at the five moments, test database only.
4. **Real run (needs a human):** connect Google, read `busy_blocks` and the day plan against the real calendar.

## Assumptions

- A1. Checked 2026-12-15 against Google's docs (freebusy/query, oauth2/web-server, oauth2/scopes, oauth2, oauth2/native-app). Confirmed: `POST https://www.googleapis.com/calendar/v3/freeBusy` with `timeMin`, `timeMax`, `items[].id`; reply keys `kind`, `timeMin`, `timeMax`, `groups`, `calendars` → id → `busy[]` (`start`, `end`), `errors[]` (`domain`, `reason`); scope `https://www.googleapis.com/auth/calendar.freebusy` exists ("View your availability in your calendars"); auth URL `https://accounts.google.com/o/oauth2/v2/auth`, token URL `https://oauth2.googleapis.com/token`; `access_type=offline` and `prompt=consent` give a refresh token; the token reply's `scope` is space-separated full URLs; a dead refresh token answers `invalid_grant`. Not stated, so the code does not rely on them: whether `groups` comes back when not asked for (accepted only as `{}`), the time format (any RFC 3339 offset is parsed), clipping to the window (intervals stored as given). Changed: the redirect is `http://localhost:8080/...`, not `127.0.0.1` (only `localhost` is documented for web clients).
- A9. Google documents PKCE only for desktop clients; for web clients with a secret it is not stated. `auth.Client` always sends `code_challenge` S256 and `code_verifier`. The phase 4 real run checks Google accepts it; if it refuses, that is a plan defect: fix, re-grade.
- A2. Only the `primary` calendar. A work calendar in another Google account is connected as that account.
- A3. An app in Google's "Testing" mode (external users) gets refresh tokens that end after 7 days (confirmed in Google's oauth2 page). Until it is published, the person reconnects weekly; `gcal_reconnect_needed` says so.
- A4. Busy blocks get `tz` = `users.timezone` at sync time; free/busy gives no zone.
- A5. All-day busy events start at 00:00, outside the 04:00–12:00 morning range, so they never move the wake.
- A6. Old `plan_runs` rows have a null hash. A null hash counts as "inputs unchanged", so deploy makes no re-plan and no paid call (agrees with A8). The next night's first plan stores a hash.
- A7. `gcal.Client.token` copies `oura.Client.token`; sharing one is out of scope.
- A8. Today's open plan for night N stays as is when phase 2 ships; the new rules apply from the next plan.

## Out of scope (to `BACKLOG.md`)

Microsoft calendar; calendars other than primary; titles of any kind; day items from Claude; nap and dinner items (F053, F059); notifications; writing the plan into the calendar; onboarding step for the calendar; one shared OAuth token helper for Oura and Google; pruning old Google busy blocks that end before the sync window (Q4).

## Review

1. **High** — Design 2 "Rule plan" / Q6 / gate D3. The wake check stays a two-sided band round the target wake, so an LLM wake of 08:40 passes when the first commitment is 08:30 (D3 even asserts 08:40 passes). A plan that wakes you after the meeting starts is accepted. Fix: when the target wake was moved by a commitment, `_times_within_rules` also requires `wake <= target_wake`; change D3 so 08:40 fails and 07:45 and 07:00 pass.
2. **Medium** — Design 2, `checks.check_reason`. It only allows clock strings from the five time keys plus the usual wake. The new `your_nights` reason cites the first commitment ("08:30") and the plan swaps usual wake for `target_wake`, so a correct reason text is judged `failed`. Fix: add the first-commitment clock (and target wake) to the allowed clocks; add a gate that "08:30" passes and "09:30" fails.
3. **Medium** — Assumptions A6 vs A8. A6 says the first pass after deploy re-plans once (null hash); A8 says today's open plan stays as is. They contradict, and with `PLANNER=claude` A6 is an unasked paid call per user (Q8 does not cover it). Fix: treat a null stored hash as "same", or say A8 is wrong and add it to Q8; add a D6 line for it.
4. **Medium** — Design 1, Sync. `store/sync_runs.go` L31 has `oneOf("kind", "import", "daily", "hourly")`. The plan adds `window` only to the migration CHECK, so the store would reject the row with a 400-style ValidationError. Fix: name `sync_runs.go` `Normalize()` in the design; C7 must run through the store, not raw SQL.
5. **Medium** — Design 1, Settings. "Token URL from the auth base" is wrong for Google: the auth page is on `accounts.google.com`, the token endpoint is on `oauth2.googleapis.com`. `auth.Client.TokenURL` is a full URL and no setting feeds it. Fix: add `GCAL_TOKEN_URL` (default Google's) to `loadConfig`, `.env.example`, README, and point the C2/C6 fake server at it; list it under A1's checks.
6. **Medium** — Gates, missing for stated invariants. No gate for: authorize and sync with no token (401) and with another user's id (owner check) on `s.handle`; the API body of the gcal connection never holding a token (only `has_tokens`); deleting a user removes their gcal connection, `busy_blocks`, `oauth_states` and gcal `sync_runs` (only 0009's cascade is gated, in D6). Fix: add these to C2 and C7 with exact status codes and row counts of 0.
7. **Low** — Design 2, When. The 6-row cap counts only `ok` rows. A person with `skipped` plans (`not_enough_nights`) can re-plan every 30 min with no limit. Fix: count `ok` and `skipped`; gate it in D6.
8. **Low** — Design 2, `inputs_hash`. It omits `users.prep_minutes` and `users.timezone`, which move the target wake, so changing them never re-plans. It also hard-codes 04:00 and 12:00 where the rules knobs `calendar_morning_*` exist, and says nothing of how the pure `due_night` gets the hash (its `runs` tuple is `(outcome, started_at)`). Fix: hash `prep_minutes` and `tz` too, take the window from the knobs, and say that the runner passes `(outcome, started_at, inputs_hash)` and the current hash into `due_night`.
9. **Low** — Design 1, Sync. gcal blocks wholly before the window are never deleted, so `busy_blocks` grows forever for a person who stays connected. Fix: one line, either delete gcal blocks that ended more than 7 days ago in the same transaction, or send it to `BACKLOG.md` under Out of scope.

## Decisions

1. **Applied, pending Q6.** Checked `checks._times_within_rules` (L236–241): an `abs()` band round usual wake, so 08:40 passes. Design 2 now adds `wake <= target_wake` when the calendar moved it; D3 asserts 07:45 and 07:00 pass, 08:40 and 06:40 fail. Q6 now says so.
2. **Applied.** Checked `checks.check_reason` (L185–191): clocks are the 5 time keys plus usual wake only. Design 2 adds the first-commitment and target-wake clocks; D3 gates "08:30" passes, "09:30" fails.
3. **Applied.** Took the "null hash counts as same" fix: it keeps A8 and removes the unasked paid call, so no Q8 change is needed. A6 rewritten; D6 gains a null-hash line.
4. **Applied.** Checked `store/sync_runs.go` L31. Design 1 names `SyncRun.normalize()` (unexported, not `Normalize()`) and `SyncRuns.Add`; C7 writes through the store.
5. **Applied.** Checked `api/oura.go` L142–143: Oura builds its token URL from `APIURL`, which Google cannot use. Added `GCAL_TOKEN_URL` (default `https://oauth2.googleapis.com/token`) to Design 1, A1, C2, C6 and the docs step.
6. **Applied.** Checked `api/auth.go` `requireOwner`: no token → 401, another user → 404 `not_found`. C2 gains those codes and the no-token-in-body check; C7 gains the user-delete row counts of 0.
7. **Applied.** Cap now counts `ok` plus `skipped`; D6 gates it.
8. **Applied.** Checked `plan_schedule.due_night`: `runs` is `(outcome, started_at)`. Hash adds `prep_minutes` and `timezone`, takes its window from the `calendar_morning_*` knobs; the runner passes `(outcome, started_at, inputs_hash)` and the current hash. D6 gains a `prep_minutes` line.
9. **Applied, pending Q4.** Deleting old rows is data loss, a Stop-and-ask item. Took the backlog option: old blocks are kept, pruning is in Out of scope. Q4 now asks about it.

## Questions for the user

- **Q1. Which calendar first?** (a) Google only, (b) Microsoft only, (c) both. **Recommend (a).** One app to register, and its free/busy call gives no titles. You register a free Google Cloud OAuth app and put its id and secret in `.env`. Microsoft comes next.
- **Q2. What do we read?** (a) Free/busy only: start and end, nothing else. (b) Full events, with titles thrown away before storing. **Recommend (a).** Titles never reach us, so they can never leak. The cost: the app says "Busy 08:30", never "standup".
- **Q3. A new login link and new stored tokens.** Google's callback must be a route with no token (like Oura's), and Google's tokens are stored sealed like Oura's. This changes the invariant list of open routes. **Recommend yes**, same shape as Oura, still on 127.0.0.1 only.
- **Q4. Delete old busy times?** (a) A cancelled meeting should stop counting. Each sync would delete Google blocks in its 3-day window that Google no longer lists. **Recommend yes**, Google rows in that window only. (b) Busy times that ended before that window are never read again. Keep them, or delete those over 7 days old? **Recommend keep** for now, and put the clean-up in the backlog. They are small, and deleting is easy to add later but not to undo.
- **Q5. Which day items, with which numbers?** Wake + daylight (F116), coffee by (wake + 75 min, or 30 min before the first meeting), lunch by (latest free 30 min between 11:30 and 13:30), then today's four evening items. Wake moves earlier for a morning meeting (meeting − your get-ready time, at most 2 h earlier, never later). Coffee and lunch numbers have no research behind them: they are your choices. One edge: a very early meeting (say 05:00) hits the 2-hour cap, so the wake (06:40) is after the meeting starts; the plan then still wakes you at 06:40 and the page shows the meeting as busy. **Recommend these.** They match your mockup.
- **Q6. Check Claude's wake against the calendar wake, not the usual one?** Today a wake more than 60 min from usual fails. With a morning meeting, Claude's wake must also be no later than the calendar wake. So it can never wake you after you need to get ready. **Recommend yes**, else every early-meeting plan falls back to rules, or wakes you too late.
- **Q7. When are plans made?** First at 05:00 (not 15:00). Again when the calendar, last night's data, your get-ready time or your zone changes: 30 min apart at least, at most 6 a night, not after bedtime. Calendar read every 15 min. **Recommend these.**
- **Q8. Cost.** With `PLANNER=claude`, each re-plan is a call, about 1.1 cents. (a) Claude every time: at most 6 a night, about 7 cents a day. (b) Claude for the first plan only, rules after. **Recommend (a)** with the cap of 6. The update itself makes no extra call.
- **Q9. What goes to Claude from the calendar?** (a) Two numbers: first meeting time tomorrow and the wake it sets. (b) Nothing. **Recommend (a)**: no titles, no other times.
- **Q10. Meeting names in "Why now"?** Showing them breaks the `busy_blocks` invariant. **Recommend no**: "Busy 09:30–10:00".
- **Q11. Who makes the day items?** (a) Code rules only. (b) Claude too. **Recommend (a)** for now: cheaper, and every time is checked the same way.

**Answered 2026-12-15:** "Take all picks". Every recommendation above stands: Q1 (a) Google only; Q2 (a) free/busy only; Q3 yes; Q4 (a) yes, (b) keep; Q5 these items and numbers; Q6 yes; Q7 these times; Q8 (a) with the cap of 6; Q9 (a); Q10 no; Q11 (a).
