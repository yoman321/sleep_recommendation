# demo-account

_Status: draft 2026-12-19._ Asked by the user, 2026-12-19: "can you run my accouint as a tester account so I don't have to login?" Told no (their account is a live login to real health data; the page keeps its token in `sessionStorage` only, by rule), and offered a seeded demo account on its own database. The user: "Yes, plan it".

## Goal

1. **No account to look at.** Seeing the page filled needs a real ring, a real calendar and a day of waiting. The real account must not be used for tests (real health data).
2. **Claude cannot check the page.** It may sign in only to a test account with a test password from the project's own config. None exists.
3. **Fake data would rot.** Fixed dates go stale. The data must sit around today, and tonight's plan must exist whatever the hour the seed runs.

**Done when** `make demo` on an empty `sleep_planner_demo` makes one demo user, then `make demo-run` and `make demo-web`, sign-in with `DEMO_EMAIL` / `DEMO_PASSWORD` on `http://localhost:5174`, show: Right now with a day strip; Tonight with 2 calendar lines (`late_busy`, `early_start`); Your day so far with 7 step bars, heart rate and a workout (after 07:40 local); How you slept with 7 stats, none `DASH`. No paid call, no new dependency, no row of the real database touched.

## Design

### 1. Where: its own database (recommended; Q1)

| | Own DB `sleep_planner_demo` | Demo user in `sleep_planner` |
|---|---|---|
| Real rows near fake ones | never | yes |
| Real worker (maybe `PLANNER=claude`) plans it | no | yes, unless `ai_advice` false |
| Delete-and-remake risk | demo DB only | next to real data |
| To view | second gateway :8081, second page :5174 | sign out, sign in again |

`DEMO_DATABASE_URL` (new, `.env.example`, default `.../sleep_planner_demo`). The database is made once by hand (`createdb`; README). Make targets:

- `make demo`: fails if `DEMO_DATABASE_URL` is unset or equals `DATABASE_URL`. Then, each with `DATABASE_URL="$(DEMO_DATABASE_URL)"`: `gateway migrate`; `gateway demo seed --email "$(DEMO_EMAIL)"` (`DEMO_PASSWORD` from the env); `sleepworker once` with `PLANNER=none PLAN_AT_LOCAL=00:00`.
- `make demo-run`: the gateway on `HTTP_ADDR=127.0.0.1:8081`, `CORS_ORIGINS=http://localhost:5174`, and blank `WEB_APP_URL`, `TOKEN_ENC_KEY`, `OURA_CLIENT_ID`, `OURA_CLIENT_SECRET`, `GCAL_CLIENT_ID`, `GCAL_CLIENT_SECRET`, `SMTP_HOST`. So no scheduler starts, nothing leaves the machine, and the page's Oura refresh gets 503 → `false`.
- `make demo-web`: `vite --port 5174 --strictPort` (checked in `web/node_modules/vite/dist/node/cli.js`) with `VITE_API_URL=http://127.0.0.1:8081`.

Shell `VAR=` before a command beats the Makefile's exported `.env`, as `test-full` does.

### 2. How: fake Oura documents through the real writers, then the real worker

The worker builds a usable night only from an Oura `sleep` session **plus** its `sleep` document's `heart_rate.items` (`nights._core`: no items → `no_heart_rate_data`). A plan needs 7 usable nights in 28 days. Writing `nights` or `recommendations` by hand would drift from the code. So the seed writes what an Oura sync writes, and the worker makes nights and the plan.

- **`oura.ImportDocument(ctx, st, userID, typeName string, doc json.RawMessage) error`** (new, `providers/oura/sync.go`): `LookupType`, then `writeDoc`. `writeDoc` loses its unused `*Client` receiver (one call site). Error on an unknown or sample type, or a rejected document. Raw row and typed row, as a sync writes them.
- **`internal/demo`** (new package). `Seed(ctx, st, Options{Email, Password, Now}) (userID string, err error)`. Zone fixed `America/Toronto`. D = today there at `Now`. Every value comes from FNV-32a (`hash/fnv`) of the date string, so a date always gets the same numbers.
  - User: `display_name` "Demo", prep 60, need 480, `settings` `{"onboarding_step":"done","ai_advice":false,"demo":true}`.
  - Login: `store.DemoLoginInput{Email, Password}.Normalize()` (new, `email_auth.go`: `validEmail`, `validPassword`), `auth.HashPassword`, `Logins.Create`.
  - Active marker: `APITokens.Create(name "demo-seed")` with 32 random bytes as the hash. No token exists for it. The worker skips users with no token used in 14 days.
  - Nights D−27..D (28): a `sleep` doc (`type` `long_sleep`, id `demo-sleep-<day>`, bed 22:45–23:15 on the evening before, wake 07:10–07:50, latency 8–16 min, awake 25–45 min, 20 % deep, 25 % REM, rest light, HRV 38–52, lowest HR 50–56, `heart_rate` `{interval 300, items}`: one bpm per 5 min in bed, no nulls), a `daily_sleep` and a `daily_readiness` doc (score 70–88).
  - `daily_activity` D−28..D (29): steps, active and total calories, score.
  - Workouts: `running` 18:00–18:45 on D−3, D−6 … D−27 (9); `running` 07:00–07:40 on D only when it ended before `Now`.
  - Heart rate today: `heartrate` docs through `normalize.OuraSample` and `TimeSeries.Upsert`, `source` `awake`, every 5 min from local 00:00 while `ts <= Now`.
  - Busy blocks (`source` `manual`, `source_id` `demo-<start>/<end>` UTC): D 09:30–10:30, D 14:00–15:00, D 21:30–23:30, D+1 06:00–07:00. Lunch 11:30–13:30 stays free. With wake 07:10–07:50, the 06:00 block wants a 05:00 wake; the 120-min limit holds it at 05:10–05:50, under 60 min before 06:00, so `early_start` is set. Bed then falls about 21:00–21:40, so the 21:30–23:30 block gives `busy_past_bedtime`.
  - All writes in one `st.InTx`: a failure leaves the database as it was.
- **Tonight's plan at any hour**: the worker plans only night today+1, from `PLAN_AT_LOCAL` on (`plan_schedule.due_night`). `make demo` passes `PLAN_AT_LOCAL=00:00`, so it is due at every hour.

### 3. Sign-in: a test password from config (recommended; Q2)

`.env.example` gets `DEMO_EMAIL=demo@example.com` (a reserved domain, never a real inbox) and `DEMO_PASSWORD=demo-only-password` (fake data, localhost only, never the user's own). The seed never prints or logs the password or a token. It prints one line: the user id, like `user create`. The page still signs in through `POST /v1/auth/login`, and the token still lives only in `sessionStorage`. Printing a token instead would not help: the page cannot take one.

### 4. Running twice (Q3)

Recommended: delete and remake. In the transaction, `Logins.ByEmail(email)`. None → make the user. Found → `Users.Get`; `settings.demo` must be JSON `true`, else error `that email belongs to a user who is not a demo user`, nothing changed. Then `Users.Delete` (cascade, `raw_payloads` included), then make the user again. Only that one user is ever deleted.

Belt and braces in `cli`: `demo seed` runs only when `current_database()` passes `demo.DatabaseOK(name)`: ends in `_demo`, or starts with `sleep_planner_test` (the tests' own; the gates need it). `sleep_planner` is refused.

If Q3 is no: no delete. Rows upsert on their keys, `SetPassword` resets the password, the marker is made only when missing. The same counts on the same day; older dates stay.

### 5. CLI and main

`cli.Run` gets `case "demo seed"`: flags `--email` (default `demo@example.com`), `--now` (RFC 3339; default now; for the gates). Password from `os.Getenv("DEMO_PASSWORD")`. `main.go` sends `demo` to `runCLI`, like `user` and `token`. The usage strings name it.

## Invariants this keeps

- UTC and `tz`: docs carry offsets; `normalize` stores UTC and the offset.
- `(user_id, source, source_id)` upserts: all through `Resource.Create`.
- `raw_payloads` append-only: only `RawPayloads.Append`; rows go only with their user.
- `busy_blocks`: start, end, `tz` only.
- Passwords PBKDF2 600000 (`auth.HashPassword`); emails lowercase. Neither printed nor logged. No token printed.
- A missing value stays null: absent fields are left out, never 0.
- `ai_advice` false and `PLANNER=none`: never sent to a model, no paid call.
- Plans never overwritten: only the worker inserts them.
- Deleting a user deletes every row it owns: the remake uses it.
- `127.0.0.1` only: the demo gateway too.
- Page token only in `sessionStorage`: unchanged.

## Gates

Fixed `Now` = `2026-12-19T17:00:00Z` (12:00 EST; D = 2026-12-19). Email `demo-<random>@example.com` per test. Each test deletes what it made.

- **G1** `internal/demo/seed_test.go`, database: after `Seed`, the user's counts: `sleep_sessions` 28, `daily_scores` 85, `workouts` 10, `raw_payloads` 123, `time_series` 145, `busy_blocks` 4, `api_tokens` 1, `user_logins` 1, `connections` 0, `manual_logs` 0, `nights` 0, `recommendations` 0. `settings` has `demo` true, `ai_advice` false, `onboarding_step` "done".
- **G2** same file: `Seed` twice with the same `Now` → the same 12 counts, and exactly 1 `user_logins` row with that email.
- **G3** same file: a control user with 1 sleep session, 1 busy block and 1 raw payload. Before and after 2 `Seed` runs: its counts and every `updated_at` equal.
- **G4** same file: a user with that email but no `settings.demo` → `Seed` errors; its row count and `users` count unchanged; 0 rows for any new user.
- **G5** same file, unit: `DatabaseOK`: `sleep_planner_demo` true, `sleep_planner_test` true, `sleep_planner_test_x` true, `sleep_planner` false, `postgres` false, `demo` false.
- **G6** `internal/api` (black box, `newTestServer`): after `Seed`, `POST /v1/auth/login` with the demo email and password → 200 with a token; with a wrong password → 401.
- **G7** `internal/cli`, database: `demo seed --now ...` → stdout is exactly a 36-char UUID and `\n`, stderr empty, neither holds the password. `DEMO_PASSWORD` empty → error, 0 users with that email.
- **G8** `worker/tests/test_demo_seed.py`, database: runs `go run ./cmd/gateway demo seed --now ...` (cwd `gateway/`), then `runner.run_due` and `runner.plan_due` (`NoModel`, `plan_at` 00:00) at the same `Now`. Then: 28 nights, 28 with `usable_for_baseline` true; 1 recommendation, night 2026-12-20; `late_busy` = `{busy_past_bedtime, 2026-12-20T02:30:00Z, 2026-12-20T04:30:00Z}`; `early_start.start_utc` 2026-12-20T11:00:00Z, `prep_minutes` 60, and wake < 60 min before it; `day.items` keys `[wake_daylight, coffee_by, lunch_by]`; `advice` `[]`; `engine.model_call` null.

## Assumptions

- A1 Zone `America/Toronto`, the user's own.
- A2 Before 07:40 local there is no workout today: "No workouts today" shows. Last night's sleep is always written, even if it "ends" after `Now`.
- A3 Settings shows Oura and Google as not set up on the demo gateway.
- A4 A demo plan shows `low` confidence: no rested ratings.
- A5 The demo gateway and page run beside the real ones.
- A6 The plan is made once, by `make demo`. Run it again for a new day.
- A7 The test database's name starts with `sleep_planner_test` (the user's does; `.claude/skills/feature/SKILL.md` step 7). On `.env.example`'s default (`sleep_planner`), G7 and G8 fail on the guard, by design.
- A8 G8 calls `go run`: `make test-full` already needs Go on the PATH.

## Out of scope (BACKLOG)

A demo worker loop; demo caffeine logs and ratings; other zones; "stay signed in".

## Order of work

Gates G1–G8 with stubs (`Seed`, `DatabaseOK`, `ImportDocument`, `DemoLoginInput`), committed alone and seen failing → `ImportDocument` → `internal/demo` → `cli` and `main.go` → Makefile and `.env.example` → README, `docs/project.md` (commands), handoff → `make demo` by hand, then look at the page.

## Open questions

- **Q1 (product direction; CORS):** Its own database `sleep_planner_demo`, viewed on a second gateway (127.0.0.1:8081) and page (localhost:5174, the demo gateway's only `CORS_ORIGINS`)? Recommended. The other way puts fake rows next to real data, where the real worker acts on them.
- **Q2 (security):** A fixed demo password committed in `.env.example`, so you and Claude can sign in? Recommended: fake data, localhost only. Or you set your own in `.env`.
- **Q3 (data loss):** May `make demo` delete and remake the demo user? Only the one whose email is `DEMO_EMAIL` and whose `settings.demo` is true, in a `_demo` or test database. Recommended. If no: upsert only (§4).
