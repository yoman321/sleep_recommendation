# demo-account

_Status: frozen 2026-12-21. Risk: high._ Asked by the user, 2026-12-20: "build a demo account for me, there should already be data for me myself as the demo person right?"

Changed by the user, 2026-12-21:

- "I meant just a demmo account, so that I can login to show people how this is working, and it's ok to be with my own account"
- "basically, I just need something like a button that shows a demo account, so that people can just login and see data and feel how the app would feel like, freel free to use my data for this demo"
- "the demo account should have the same features as what the main app has, but just with fixed data"
- "all of the features, just base them from my data now, fix it forever, and reuse them"
- Features picked: Oura connect + refresh, Google Calendar connect, Email sign-up / reset, "Plans update on changes"
- AI advice: "Show copied advice only"

The user's answers to the questions, 2026-12-21:

- Q1: "Yes, delete after 24h". Q2: "Yes, add the line".
- On a second server: "why does it need it's own server, just run it on the same servser, and the demo is just the same as the app, but with dummy data, it's like it's own dummy account".
- On keys: "they don't actually make calls, they don't need keys, if we need to simulate api calls, just add delay instead".
- "Fresh copy each click (Recommended)".
- `personal_info`: "remove the email, the rest is ok".
- On email: "at the sign in page, there should just be a button that says try demo or something along those lines, this will be a real api call to create a demo session that will be deleted later". So there is no email part.
- To the shape below (one gateway, page and database; dummy users made from the snapshot; never sent to a model; deleted after 24 h; only dummy users deletable): "Yes, build this (Recommended)".

## Goal

1. **No way to show the app.** Showing it needs a login with data, and the real account is the person's own.
2. **Features call outside.** Oura and Google connect and refresh need real accounts and keys. A demo user must try them with no outside call.
3. **Fixed data goes stale.** Old dates leave no "last night" and no plan for tonight.
4. **Real data must stay safe.** The person's own rows are never touched, and nothing but a demo user is ever deleted. The snapshot is health data next to a PUBLIC repo.

**Done when** the user has run `make demo-snapshot` once. The build session never runs it on `sleep_planner`; it checks everything on fixtures.

Then on `http://localhost:5173`, "Try the demo" on the sign-in page opens the dashboard at once, with:

- the greeting with the snapshot's name;
- Tonight, "In bed by HH:MM" at the snapshot plan's local bedtime, with its copied advice;
- "How you slept" with the snapshot's newest night's 7 numbers;
- Settings shows Oura and Google connected.

Connect and Refresh answer after about 1.5 s. A busy-block change brings a rule re-plan (A5). The person's own account and rows are unchanged (G11). No outside call (G14) and no model call (G16).

## Design

### 1. Snapshot, once (PR A)

`make demo-snapshot [FROM=<id>] [FORCE=1]` runs `gateway demo snapshot [--from-user ID] [--force]` on `DATABASE_URL`. `main.go` sends `demo` to `runDemo` (slog discarded, as `runCLI` does).

- The code is `demo.WriteSnapshot(ctx, src *pgxpool.Pool, userID, path string, force bool) (lines int, err error)`. The path is a parameter, so tests write under `t.TempDir()`. `--out` is a CLI flag, not a setting; its default is `demo.DefaultPath` (`../demo/snapshot.jsonl`, from `gateway/`), in Go, not in the Makefile (G7).
- `/demo/` (anchored) goes in `.gitignore`. The folder is 0700 and the file 0600 (`os.OpenFile(..., O_WRONLY|O_CREATE|O_EXCL, 0o600)`), so an existing file is refused. `--force` writes `<path>.tmp` (0600), then `os.Rename`.
- It prints only `wrote N lines`, never a value.

**Read only, twice.** `db.OpenReadOnly(ctx, url)` (new, in `db.go`) is `Open`'s config plus `RuntimeParams["default_transaction_read_only"] = "on"`. On top of that, `demo.beginSource` runs `BeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})` (pgx v5.13.0 `tx.go`): one snapshot of every table, always rolled back. Reads are plain `SELECT`s.

**User.** `--from-user`. Empty: the database must hold exactly 1 user, else the error `database has N users; pass FROM=<id>`. From PR B on, demo users are not counted, and a demo user is refused as the source.

**Format.** JSON lines, one object per line. Each `kind` has a fixed key set (an allowlist):

- `meta` `{kind, version, made_at, timezone, newest_night}`. `newest_night` is the latest `day` of `sleep` documents.
- `profile` `{kind, display_name, timezone, prep_minutes, default_sleep_need_minutes, ai_advice}`. `ai_advice` is there only if set.
- `oura_doc` `{kind, type, doc}`: the newest version of each Oura document (`provider_documents`) of the types the page and worker read, `demo.OuraTypes`: `sleep`, `daily_sleep`, `daily_readiness`, `daily_activity` (the worker's `oura_activity_score_day_before`), `workout`, `personal_info`. No `tag`, `enhanced_tag`, `session` or other type: some hold free text. `personal_info` loses its `email` key; the rest stays, per the user. A raw row of these types with no `id` fails the snapshot, naming the type (`provider_documents` would drop it silently).
- `sample` `{kind, metric, ts, value, attrs}`: `ring_battery` rows only. The worker's night flags read them. Heart-rate samples are left out: the worker takes heart rate from the `sleep` documents, and the page shows no series.
- `busy` `{kind, start, end}`: `busy_blocks` with source `gcal`.
- `night` `{kind, day, label_version, labels, flags, main_sleep_source_id}`: so "How you slept" is full at once, not a minute later when the worker rebuilds them (A6). `labels` loses `refs`: those are the source user's row ids; the rebuild writes the demo user's own.
- `plan` `{kind, night, engine_version, plan, confidence, explanation, explanation_source}`: the newest `recommendations` row for night `newest_night + 1` only. If there is none, there is no `plan` line and demo users get the worker's rule plan.

Never in the snapshot: `connections`, `api_tokens`, `user_logins`, `auth_emails`, `oauth_states`, `plan_batch_requests`, `manual_logs`, run tables, other users.

### 2. Time shift

Each demo user has its own shift N = (the day its `created_at` falls on in the snapshot zone) − `newest_night`, in whole days. It is fixed for the user's life. `demo.Shift(v any, zone *time.Location, n int)` is pure:

- a string that parses exactly as a date gets +N days;
- a string that parses as RFC 3339 gets N days of wall clock in the zone (`time.Date(y, m, d+N, ...)`), written back in its own form: the offset form takes the zone's offset on the new date, and `Z` stays UTC;
- other strings and numbers are not changed.

**Days, not weeks.** Last night must be the snapshot's newest night, or "How you slept" is empty and the plan reads old nights; a week shift would leave 0 to 6 days of gap. The cost: weekdays move, so a Monday meeting may fall on a Saturday. Sleep and calendar move together, so the plan's inputs keep their shape.

### 3. Demo users: `users.is_demo`

Migration `0011_demo_users` runs `ALTER TABLE users ADD COLUMN is_demo boolean NOT NULL DEFAULT false`; its `.down.sql` drops the column. On Postgres 16 a constant default adds no table rewrite, and no row changes, so this is not a Stop-and-ask item.

- The column is in no `XInput`. `PUT /v1/users` decodes `UserInput`, so a body with `is_demo` gets 400 (unknown field).
- `User` gains `IsDemo bool` (`db:"is_demo" json:"is_demo"`) in `userCols`, so `GET /v1/me` shows it to the page.
- Only `Users.CreateDemo(ctx, in UserInput)` (new) writes `true`.
- A `settings` key was rejected: the person can write `settings` through the API.

### 4. `GET /v1/demo` and `POST /v1/demo/start`

The gateway's `loadDemo(path, log) *demo.Snapshot` (in `main.go`) reads `DEMO_SNAPSHOT` (default `demo.DefaultPath`, by `envOr`; joins `configEnv`) with `demo.Load(path) (*demo.Snapshot, error)` into `api.Config.Demo`. A missing file means the demo is off (`Load` gives nil, nil). A bad line, key, kind or `version` also means off, with one warning line that names the line number and nothing else. The real app runs either way.

- `GET /v1/demo` (public) answers `{"available": bool}`.
- `POST /v1/demo/start` (public, no body) answers 503 `not_configured` when the demo is off. Otherwise, in one transaction (`store.InTx`) under `pg_advisory_xact_lock` on a fixed key:
  1. delete expired demo users (Design 7);
  2. count live demo users; 20 or more → 429 `demo_full`;
  3. `Users.CreateDemo` from `profile` (`onboarding_step` "done");
  4. with this user's N: each `oura_doc` through `oura.WriteDocument` (new, exported, the body of today's `writeDoc`: `RawPayloads.Append`, then the typed writer); `sample` lines through `TimeSeries.Upsert` with `source` `oura`; `busy` lines through `BusyBlocks.Create` with `gcal.BusyBlock(start, end)` (new, exported from `checkPrimary`'s id form) and `TZ` = the profile zone, as `gcal.go` line 166 does; `night` lines through `Nights.Create`; the `plan` through `Recommendations.Create`. `Resource.Create` does not call `Normalize()`, so start calls it on every `UserInput`, `BusyBlockInput`, `NightInput` and `RecommendationInput` first. `main_sleep_id` is this user's `sleep_sessions` id for `main_sleep_source_id`; null stays null; a non-null id with no such session fails the start, and the one transaction rolls back (500);
  5. connections `oura` and `gcal` with `status` active and no tokens;
  6. `newToken`.

  The answer is `tokenAnswer {token, user_id, expires_at}`, where `expires_at` = `created_at` + 24 h. `expires_at` is advice for the page, not a token expiry: the token row keeps its 90 days, and goes with the user (Design 7). About 2,000 rows (A9).
- The two routes register with `s.mux.HandleFunc`, as `/healthz` does (`handle`, `handleSelf` and `handleAuth` refuse them), and join the no-token list in the `server.go` doc comment.

### 5. Connect and Refresh for demo users

`s.demoUser(r, userID) (bool, error)` reads `Users.Get(...).IsDemo`. These handlers branch on it first, before the `ouraConfigured` and `gcalConfigured` checks, so the branch works on a server with no Oura or Google settings:

Each waits `demoDelay` (1.5 s) and answers a fixed body. It writes nothing: the rows and the active connections are there from start, and a re-write would move `updated_at` on every typed row (`ON CONFLICT DO UPDATE`, no guard).

- `ouraAuthorize` and `gcalAuthorize`: `{"authorize_url": "/?oura=connected"}` (or `?gcal=connected`). The page's `location.assign` then shows its own "connected" banner. No outside URL is used.
- `ouraRefresh`: `{"refreshed": false}`. `ouraSync`: an empty `ouraSyncResponse`. `gcalSync`: `{"busy_blocks": 0}`.

Schedulers skip demo users with no code change: `SyncRuns.Due` lists only connections with `access_token_enc IS NOT NULL` (`sync_runs.go` line 176). G15 checks this.

**Web.**

- `src/lib/demo.ts`: `demoAvailable(api)` (false on any error) and `isConnected(conn, me)`, true when `active` and (`has_tokens` or `me.is_demo`). `OuraCard` and `GcalCard` in `Settings.tsx` call only `isConnected`.
- `api.ts`: `demo()` and `demoStart()`. `demoStart` keeps the token exactly as `login` does (`sessionStorage`).
- `Login` in `Auth.tsx` shows "Try the demo" only when `available` is true.

### 6. Worker: never a model; copied plan adopted (D7)

In `runner.read_day_inputs`, `ai_on` also needs `NOT users.is_demo`. A demo user then always plans with `planner.PersonOff()` (line 388): never sent and never batched (`_batchable` checks `ai_on`), whatever `PLANNER` is. `DayInputs` gains `demo: bool`.

Adoption: in `_plan_person`, when a demo user's night has no `ok` or `skipped` run and already has a `recommendations` row (the copied plan), write one `plan_runs` `ok` row with `inp.inputs_hash` and `inp.replan_hash` and make no plan. So:

- the copied plan stays current;
- a later change to busy blocks or last night changes the hash, and brings a rule re-plan (the user picked "Plans update on changes");
- real users are unchanged.

### 7. Clean-up

`Users.DeleteExpiredDemo(ctx) (int64, error)` runs `DELETE FROM users WHERE is_demo AND created_at < now() - interval '24 hours'`, and the cascade removes every row the demo user owns. It runs at each start (Design 4: the cap counts only live users) and hourly in a gateway goroutine started in `run()` next to the schedulers (rows go even when nobody clicks). So a demo user goes at the first clean-up after 24 h: at most 25 h while the gateway runs. Nothing else is ever deleted by time.

### 8. Docs

- `README`: a Demo section covering `make demo-snapshot` (the user runs it once), the button, and that demo users go after 24 h. It and PR B's body say: run `make migrate` before restarting the worker (the worker reads `users.is_demo`).
- `docs/project.md`: Commands (`demo-snapshot`); Databases (`demo-snapshot` reads `sleep_planner` once, read only, user-approved 2026-12-21); Invariants: the new line, and the Bearer-token line names the two demo routes (Invariants below).
- `docs/architecture.md`: a demo line in Gateway, Worker and Web app.
- Also `.env.example` (`DEMO_SNAPSHOT`), `.gitignore`, `BACKLOG.md`.

### 9. PRs and order of work

- **PR A `demo-snapshot`** (Design 1, and `Shift` from 2): `db.go`, `internal/demo`, `main.go`, `main_test.go`, Makefile, `.gitignore`. Gates G1–G7 and G18.
- **PR B `demo-users`** (Design 3–8): migration, `store`, `api` (`server.go`, `oura.go`, `gcal.go`, a new `demo.go`), `oura.WriteDocument` and `gcal.BusyBlock` (used by start only), `runner.py`, web `lib/demo.ts`, `api.ts`, `Auth.tsx`, `Settings.tsx`, docs. Gates G8–G17 and G19. Needs A.

Two PRs: A reads the real database, so it ships small and alone. Each PR commits its gates first, with stubs of the final signatures, so each gate fails on an assertion and not on a compile error. The stubs: `WriteSnapshot` errors, `OpenReadOnly` returns `Open`'s pool, `Shift` returns its input, `DefaultPath` and `OuraTypes` empty, `Load` returns nil, nil, `loadDemo` returns nil, `Config.Demo` exists, `CreateDemo` errors, `DeleteExpiredDemo` returns 0, routes not mounted, `demoAvailable` false, `demoStart` throws, `isConnected` = today's rule, and the test helper `newDemoServer(t, pool, cfg)` (`NewServerWithConfig`). PR B's gate commit also holds migration 0011 and `User.IsDemo`: the column is schema, not behavior (nothing writes true until `CreateDemo`), so the gates fail on assertions, not on SQLSTATE 42703. G8 and `TestConfigEnvCleared` are then guards, not first-red gates. Before PR A, the main session runs `git worktree list` and greps `plans/*.md` for these paths, and logs any overlap in `handoff.md`.

## Invariants this keeps

- The person's own rows are never written by demo code: the snapshot reads through a read-only pool and a read-only transaction (G2, G3). Demo writes touch only users made by `CreateDemo` (G11).
- OAuth tokens: demo connections hold none, and `has_tokens` stays false (true to the row). The page says "connected" because of `is_demo`. Real tokens, logins, codes and `custom_id`s are never in the snapshot (G3).
- `busy_blocks`: start, end and `tz` only. Snapshot `busy` lines hold start and end only; `tz` is the profile zone (G10).
- `raw_payloads` append-only, upserts on `(user_id, source, source_id)`, nights unique on `(user_id, day)`, UTC: every input runs `Normalize()` before the real writers (G10). Missing stays null: a null `main_sleep_id` stays null, and a dangling one fails the start (G10).
- Connect, Refresh and Sync for demo users write nothing (G14).
- Plans are never overwritten: the copied plan is inserted once, and adoption adds only a `plan_runs` row.
- One model answer a night: demo users get none (G16).
- 14-day active rule: each demo user's token is real, held by the visitor.
- A user's delete removes all their rows: clean-up uses that cascade.
- Request logs, `/v1/auth/` routes, `sessionStorage`, `127.0.0.1` only: unchanged.
- **New line in `docs/project.md` Invariants** (the user's "Yes, add the line"): "Demo users (`users.is_demo`, set only by `POST /v1/demo/start`, in no input) come from the snapshot file with no password: `GET /v1/demo` and `POST /v1/demo/start` need no token. A demo user is deleted at the first clean-up after 24 h (at most 25 h while the gateway runs), and no other user is ever deleted by time. A demo user is never sent to a model (`plans/demo-account.md`)."
- **The Bearer-token Invariants line** gains the same exemption: `GET /v1/demo` and `POST /v1/demo/start` (`plans/demo-account.md`) join its list of routes with no token, after the five `POST /v1/auth/` routes. The rest of the line stays word for word; else it would be false the day the routes ship (G11).

## Gates

Never `sleep_planner`. Each refusal is paired with a case that works, so a stub that refuses everything still fails. Database by gate:

- scratch databases made from `TEST_DATABASE_URL`: F (G2–G6), G12, G13. The helper is `schedScratchDB` in `internal/api`; `internal/demo`, `internal/store` and `cmd/gateway` each get a copy named `scratchDB` in a `_test.go` file (the repo's idiom: one copy per package);
- the test database, each test with its own users, deleted at the end: G8–G11, G14, G15, G16, G18.

**Fixture F** (a scratch source database):

- User S: zone `America/Toronto`, name "Sam", prep 45, need 450, settings `{"onboarding_step":"done","ai_advice":true,"x":1}`.
- Oura raw documents, 36 in 37 rows:
  - `sleep` 8 (days 2026-12-12..19, with `heart_rate.items`; one in 2 versions);
  - `daily_sleep` 8, `daily_readiness` 8, `daily_activity` 8, `workout` 2;
  - `personal_info` 1, with an `id`, `email` `s-real@example.com`, `age` 41, `weight` 70;
  - `tag` 1, with `comment` "secret-tag-note".
- `time_series`: `heart_rate` 10 (value 61), `ring_battery` 4.
- `busy_blocks`: `gcal` 3, `manual` 1.
- `nights` 8 (2026-12-12..19; 2026-12-12 has `main_sleep_id` null, the rest set; `labels` hold `refs`).
- `recommendations`: 2 for night 2026-12-20; the newest has 2 advice items.
- Secrets: `connections` oura and gcal (`*_enc` set), `api_tokens` 1, `user_logins` 1 (`s-real@example.com`), `auth_emails` 1, `oauth_states` 1, `plan_batch_requests` 1, `manual_logs` 1 (note "secret-note").
- Control user C: 1 sleep document, 1 gcal busy block.

**F2** is F with both recommendations' night set to 2026-12-19. **F3** is F with the `personal_info` raw row's `id` and `external_id` removed.

PR A:

- **G1** `internal/demo/shift_test.go`, unit, zone Toronto:
  - N = 8: `"2026-12-19"` → `"2026-12-27"`; `"2026-12-18T23:10:00-05:00"` → `"2026-12-26T23:10:00-05:00"`; `"2026-12-20T04:10:00Z"` → `"2026-12-28T04:10:00Z"`.
  - N = 7: `"2026-10-30T23:00:00-04:00"` → `"2026-11-06T23:00:00-05:00"`.
  - `"abc"`, `"2026-13-40"`, a UUID and numbers are unchanged.
- **G2** `internal/demo/source_test.go`, database: `INSERT INTO users DEFAULT VALUES` through `db.OpenReadOnly`, and through `beginSource`, each fail with SQLSTATE `25006`. A `SELECT count(*) FROM users` through each gives 2. Source `users` is 2 before and after.
- **G3** `internal/demo/snapshot_test.go`, database. `WriteSnapshot(S)` into `t.TempDir()` gives 53 lines:
  - `meta` 1 (`newest_night` 2026-12-19); `profile` 1 (`ai_advice` true, no `x`); `oura_doc` 35 (no `tag`; the 2-version document's newer body); `sample` 4 (all `ring_battery`, 0 with `"metric":"heart_rate"`); `busy` 3; `night` 8 (2026-12-12's `main_sleep_source_id` null; no `labels.refs`); `plan` 1 (night 2026-12-20, 2 advice).
  - Every line's key set equals its kind's allowlist.
  - `personal_info` has no `email` key and keeps `age` 41.
  - The file holds none of: `s-real@example.com`, C's id, the hex of any `*_enc` or `token_hash`, the oauth state, the `custom_id`, `secret-note`, `secret-tag-note`.
  - The file is 0600 and its folder 0700.
  - Every source table's row md5 is the same before and after, and the source shows 0 `idle in transaction` sessions afterwards.
  - With no user id and 2 users: an error and no file. With S: it works.
- **G4** same file: F2 gives 52 lines, 0 of them `plan`. F3 gives an error naming `personal_info`, and no file.
- **G5** same file: a second write without force errors and leaves the bytes unchanged; with force: 53 lines, mode 0600.
- **G6** `cmd/gateway/demo_test.go`, database:
  - `demo snapshot --from-user S --out <tmp>/s.jsonl` on F prints exactly `wrote 53 lines\n` to stdout.
  - Without `--from-user`: an error naming 2 users, empty stdout.
  - `DATABASE_URL` unset: an error.
- **G7** `internal/demo/ignore_test.go`: from the repo root, `git check-ignore -q` exits 0 for `demo/x` and for `demo.DefaultPath` as seen from `gateway/` (`demo/snapshot.jsonl`), and exits 1 for `README.md`, `gateway/internal/demo/shift.go` and `web/src/lib/demo.ts`.
- **G18** `worker/tests/test_demo_users.py`, database: the night rebuild keeps the copied nights. User A has 8 days of `day_fixtures` rows (sessions, `daily_scores` sleep, readiness and activity, workouts, `sleep` documents with `heart_rate.items`, `ring_battery`); `run_due` builds A's nights. User B gets A's typed rows of only the types in `demo.OuraTypes` (the test reads the quoted names from `gateway/internal/demo/types.go`), A's `ring_battery`, and A's `nights` without `refs`. One `run_due` pass on B: `nights` 8, and each night's `flags` and `labels` minus `refs` equal A's. Pair: B without the `activity` scores gives a different `oura_activity_score_day_before` on the newest night.

PR B. Demo users are made on the test database, except in G12; the expected N comes from each row's `created_at` (Toronto day − 2026-12-19). The snapshot is a file written by the test.

- **G8** `internal/db/migrate_0011_test.go`, database (a guard, Design 9): up adds `is_demo boolean NOT NULL DEFAULT false`, and an existing user reads false; down removes it.
- **G9** `internal/api/demo_test.go`, database: `PUT /v1/users/{id}` with `"is_demo": true` gives 400 naming `is_demo`, and `GET` still says false. A user from `POST /v1/demo/start` reads true.
- **G10** same file, `POST /v1/demo/start` gives 200 with `expires_at` = `created_at` + 24 h, and the token's `GET /v1/me` is:
  - `is_demo` true, "Sam", Toronto, prep 45, need 450, settings exactly `{"ai_advice":true,"onboarding_step":"done"}`.
  - Rows: `raw_payloads` (oura) 35, `sleep_sessions` 8, `daily_scores` 24, `workouts` 2, `time_series` 4, `busy_blocks` 3, `nights` 8, `recommendations` 1, `connections` 2 (active, `has_tokens` false), `api_tokens` 1, `user_logins` 0.
  - Values, each "+ N" in days of wall clock in Toronto: the newest `sleep_sessions` row is on day 2026-12-19+N, `start_at` the fixture's + N, with the fixture's `total_sleep_seconds`, `deep_seconds`, `rem_seconds`, `efficiency`, `lowest_heart_rate`. The newest `daily_scores` of kind `sleep` and `readiness` are on 2026-12-19+N with the fixture's `score`. Both `workouts` start at the fixture's + N. All 4 `time_series` rows have `source` `oura` and `ts` the fixture's + N. All 3 `busy_blocks` have `tz` `America/Toronto`, `source` `gcal`, start and end the fixture's + N. The newest `nights` row has `main_sleep_id` = the newest session's id; the 2026-12-12+N row's is null. The recommendation is for night 2026-12-20+N, with 2 advice items and `bedtime_target_utc` the fixture's + N.
  - A snapshot whose one `night` has `main_sleep_source_id` "nope": start gives 500, and the `users` count is the same before and after.
- **G11** same file:
  - A second click makes a second user; the first user's rows and a real user R's rows (row md5) are unchanged.
  - With `Config.Demo` nil: `GET /v1/demo` is `{"available":false}` and start is 503 `not_configured`. With a snapshot: `{"available":true}` and 200.
  - Both demo calls go with no `Authorization` header. Pair: the same client on `GET /v1/me` gets 401.
- **G12** same file, on `schedScratchDB`: one user from start and 19 from `Users.CreateDemo` make 20 live, and start gives 429 `demo_full`. With the first one's `created_at` set 25 h back by `UPDATE`, start gives 200; that user's `raw_payloads`, `sleep_sessions`, `api_tokens` and `connections` are 0, and the 19 others' rows are unchanged. With one of them deleted (19 live), 2 parallel starts give exactly one 200 and one 429, and 20 live users.
- **G13** `internal/store/demo_users_test.go`, on `scratchDB`: a demo user at −25 h (by `UPDATE`), a demo user at −1 h and a real user at −25 h. `DeleteExpiredDemo` returns 1 and only the first is gone. The hourly goroutine is gated only through this.
- **G14** `internal/api/demo_connect_test.go`, database. `http.DefaultTransport` is wrapped: requests to the test server's host pass through; every other host is counted and failed. For a demo user:
  - Oura authorize: 200 `{"authorize_url":"/?oura=connected"}` in 1.4 to 3 s. Google: `/?gcal=connected`.
  - Oura refresh: 200 `{"refreshed":false}`. Oura sync: 200 with no types. gcal sync: 200 `{"busy_blocks":0}`.
  - After all of them: every table's row count of the user is unchanged (`raw_payloads` 35, `busy_blocks` 3, ...), and the newest `updated_at` of `sleep_sessions`, `daily_scores`, `workouts`, `busy_blocks`, `connections`, and the newest `nights.computed_at`, are unchanged. 0 counted calls.
  - Run 1 uses a zero `Config`. Pair: the same routes for a real user give 503 `not_configured`.
  - Run 2 sets Oura and Google settings with every URL at the closed port `http://127.0.0.1:1`, and a token key. The demo user gets the same answers and 0 counted calls. Pair: a real user with sealed Oura tokens on refresh makes at least 1 counted call and gets no 200.
- **G15** `internal/store/demo_users_test.go`: `SyncRuns.Due` for `oura` and `gcal` lists 0 demo users, and lists 1 for a real user with sealed tokens.
- **G16** `worker/tests/test_demo_users.py`, database. Users come from `day_fixtures` and a copy of the `person` helper of `test_worker_scale.py` (enough usable nights for a plan, an active token, one busy block). The planner is a fake whose `kind` is `claude` and which counts calls. Passes run with `batch=True`, as `run` there does.
  - Demo user with no plan: 1 rule plan (`advice` `[]`), 0 `plan_batch_requests` rows, the fake called 0 times.
  - Demo user with a copied recommendation for tonight (`engine.kind` "llm", `bedtime_target_utc` 3 h after `now`) and no runs: `recommendations` stays 1, with 1 `ok` `plan_runs` row whose `replan_hash` = `read_day_inputs(...).replan_hash`.
  - Then a busy block in the morning window and `now` + 31 min: `recommendations` 2, the newest has `engine.kind` "rules", and the fake was called 0 times.
  - Pair: a real user with the same setup gets 1 `plan_batch_requests` row on the first pass.
- **G17** `web/tests/demo.test.ts`, unit:
  - `demoStart` POSTs to `<base>/v1/demo/start` with no `Authorization` header and no body, and storage gets exactly the 2 keys `login` writes.
  - `demoAvailable` reads `available`, and is false on a 503 and on a network error.
  - `isConnected`: active with `has_tokens` false is true when `is_demo` and false when not; active with `has_tokens` true is true.
  - The screens (`Auth.tsx`, `Settings.tsx`) only call these; they are checked by hand.
- **G19** `internal/demo/load_test.go`, unit: `Load` of a missing path gives nil and no error; a bad line 3 gives an error naming line 3 and not holding its text; an extra key, an unknown `kind`, or `version` 2 gives an error; a file of `meta`, `profile` and 2 `night` lines loads with 2 nights. `cmd/gateway/demo_test.go`: `loadDemo` on a bad file gives nil and exactly one warning line, naming the line and no value.
- `TestConfigEnvCleared` (existing) is a guard: it goes red only if `DEMO_SNAPSHOT` is left out of `configEnv`.

## Assumptions

- A1 One gateway (`127.0.0.1:8080`), one page (5173), one database (`sleep_planner`), as the user said. No CORS change.
- A2 The snapshot comes from one source user, or from `FROM=<id>`.
- A3 The demo shows the person's name, zone, nights and plan ("it's ok to be with my own account").
- A4 Visitors are people at this machine (`127.0.0.1` only). The cap of 20 live demo users (429 `demo_full`) is the plan's own decision, not the user's words: the start route needs no token and writes about 2,000 rows a click, so a bound is cheap.
- A5 A re-plan comes when the busy blocks or last night change (the replan hash), at least 30 min after the last plan (`REPLAN_AFTER`). Demo data does not change by itself, and the page has no busy-block editor, so a re-plan needs a change made through the API (G16 does it).
- A6 The worker picks up a demo user within its 1-min tick and builds its nights again from the copied rows (all of the source's history). The rebuild equals the copied nights except `labels.refs`, which it adds (G18). Across a daylight-saving change between snapshot and click, `timezone_offset` may differ by an hour; the page shows neither.
- A7 A demo user's data is fixed at its creation. During its 24 h, a new night does not arrive.
- A8 `ADD COLUMN ... DEFAULT false` rewrites no table on Postgres 16: not a Stop-and-ask item.
- A9 One click writes about 2,000 rows in about a second: fine for a local app.
- A10 The Postgres role can `CREATE DATABASE` (the snapshot gates use a scratch source).

## Out of scope (BACKLOG)

Refreshing the snapshot by itself; email sign-up in the demo (the user: a button only); a busy-block editor; model plans for demo users; hosting beyond this machine.

## Open questions

None. Q1 ("Yes, delete after 24h") and Q2 ("Yes, add the line") were answered by the user on 2026-12-21. The Bearer-token line edit names only the two routes Q2's line exempts. The other choices the user settled on 2026-12-21 are on the status line.

## Review round 1

Three graders (invariants, gates, scope), each cross-checked the other two. Findings copied as written; duplicates are marked SAME AS and kept once in the lens that raised them first; disputes stay next to the finding.

### invariants

1. **High.** Design 1 (`make demo-run`, `make demo-web`) and Design 3 guard. Only `make demo` refuses when `DEMO_DATABASE_URL` is empty or equals `DATABASE_URL`. The `demo-run` recipe lists no `DATABASE_URL="$(DEMO_DATABASE_URL)"`, and runs no `DatabaseOK` check. The Makefile does `-include .env` and `export`, so a recipe that forgets the inline URL starts the demo gateway on the real `sleep_planner`. That gateway would accept the real person's login and write `last_used_at` and plans there. It breaks Goal 3. Fix: `demo-run` sets `DATABASE_URL="$(DEMO_DATABASE_URL)"` inline, repeats the empty/equal check, and the gateway refuses to start in demo mode unless `current_database()` ends in `_demo`. Add a gate for it (a Make dry run or a `cmd/gateway` test).

2. **High.** Design 3, the `raw_payloads`, `sync_runs`, `label_runs` and `plan_runs` row. All four ids are `bigint GENERATED ALWAYS AS IDENTITY` (0001, 0003, 0004, 0005). A plain `INSERT` that carries `id` fails without `OVERRIDING SYSTEM VALUE`. Once the ids are kept (G5 asserts "raw_payloads max id equal"), the target sequence still starts at 1. The next row the target makes itself then hits a duplicate key. This covers the worker's `plan_runs` and `label_runs` in the same `make demo`, and an append from a gateway fetch. That stops every later run and breaks "running twice changes nothing". The plan says nothing on either point. Fix: say `OVERRIDING SYSTEM VALUE`, and `setval(pg_get_serial_sequence(t,'id'), max(id))` for each table inside the transaction. Add a gate: after `Copy`, an `INSERT` into each of the four without an id succeeds and gets an id above the copied max.

3. **Medium.** Design 3, `raw_payloads` dedupe ("no demo row matches on every column but `id` and `body`"). `external_id` and `trace_id` are nullable (the fixture has a null `external_id`). A plain `=` match never matches null, so every run inserts that row again. It breaks the append-only count and G5. The same holds for `sync_runs`, `label_runs` and `plan_runs` if they have nullable columns. Two source rows equal in every column but `id` would also collapse to one, so G4's count of 4 can fail. Fix: say the match is `IS NOT DISTINCT FROM`, and add a fixture row with a null `trace_id` and a gate that run 2 adds 0 rows. SAME AS gates #5.

4. **Medium.** Design 3, `nights` / `workout_links` id mapping. The plan does not say what happens when `main_sleep_id` is set but the session is absent from the copy, or null in the source. A silent `LEFT JOIN` fills null for a value that exists, which is a guess and not a missing value. Fix: null stays null; a non-null id with no match is an error that rolls the copy back. Add that case to G6 or G7.

5. **Medium.** Design 3, the `demo-seed` token vs the 14-day invariant. The invariant counts `api_tokens.last_used_at` as proof a person is active. The plan stamps it by hand for a token nobody holds, so the worker plans a person who never signed in. That is a deliberate bypass of an Invariants rule. It is not a change to the rule, but it must be said, not implied. Fix: add the exception to `docs/project.md` Invariants ("a `demo-seed` token is stamped by `make demo`") and list it in the PR. Also add a gate that no bearer can use the seed token (G4 checks only that the hash differs from the source's).

6. **Medium.** Stop and ask (Security). The plan adds a password login on a copy of real health data, mints an API token row, and starts a second API port with its own CORS origin. The user chose the password source and the copy, but the plan records no user approval of the `demo-seed` token, the second gateway or the CORS origin. `AGENTS.md` lists login, auth and tokens as ask-first. Fix: add a "Decided by the user" line for each, or put them in Open questions before the plan freezes. SAME AS scope #6.

7. **Low.** Q1 was open; the user decided it on 2026-12-21 ("Keep as is"). Move Q1 out of Open questions into the decided line, and rewrite Design 4's "Q1 changes this" sentence. What stays: money safety rests on `PLANNER=none` being set inline on every demo target while `.env` is exported to every make child (`ANTHROPIC_API_KEY` included). Add a gate that the `make demo` worker line sets `PLANNER=none` (`make -n demo`).

8. **Low.** Design 2, the pipe copy. If the target transaction fails mid-table, the `CopyTo` goroutine stays blocked on the pipe and holds the source snapshot connection. Fix: `pr.CloseWithError(err)` on any target error, and `defer` the source rollback after the goroutine ends.

9. **Low.** Invariants section. The new rules (the target name ends in `_demo`; the source is read only; secrets tables are never copied; the `demo-seed` marker) are not added to `docs/project.md` "Invariants". The Docs paragraph names only Commands and Databases. Fix: add them there. Adding is not stop-and-ask, but the PR must say it.

10. **High.** Added after cross-check, from gates #1. Invariant "plans are never overwritten; the newest row is the current plan" and the 14-day rule are only argued in Design 4 (`due_night`, replan hash, `demo-seed`), with no gate. If the worker pass in `make demo` makes a rule plan over a copied tonight plan, the real plan is silently replaced as "current" by `created_at`. Fix: take gates #1's G10 (a worker test on the copied fixture: user selected as active; with a copied tonight plan the night's `recommendations` count is unchanged and the newest id is the copied one; with none, exactly 1 rule plan).

DISPUTE scope #3: deleting and re-inserting the demo user's rows each run breaks "`raw_payloads` is append-only ... rows go only when their user is deleted" and "plans are never overwritten" (`recommendations` rows would be deleted and recreated). The upsert-in-place design is what keeps those invariants. The mapping is needed because of `UNIQUE (user_id, source, source_id)` with new ids on a re-fetch.

DISPUTE scope #5: Goal 3 says "a bug must not be able to write" to `sleep_planner`. A read-only transaction guards only code that goes through `beginSource`; the pool-level `default_transaction_read_only` guards any other use of the source pool. `db.Open` already shares nothing risky here (`AfterConnect` only registers a type). Keep both.

Note on scope #1 (drop `raw_payloads`): not disputed. It removes findings 2 and 3 for that table and the append-only risk, but the user chose a copy of the real data; the scope lens decides. If it stays, 2 and 3 apply.

### gates

1. **High.** Gates, Done-when and Design 4. No gate covers the worker half of the done-when ("In bed by HH:MM" for tonight, no "first plan is on its way"). Design 4 claims that, with `PLANNER=none` and `PLAN_AT_LOCAL=00:00`, a copied tonight plan is not replaced (the `due_night` and replan-hash reasoning), and that the `demo-seed` token makes the user active for `runner.ACTIVE_SQL`. G1 to G9 stop at `Copy` and the login. If either claim is wrong, the demo page is empty or its plan is silently replaced, and every gate stays green. Fix: add G10 in `worker/tests/`. Copy fixture F plus the marker into a scratch database, run one pass with `PLANNER=none PLAN_AT_LOCAL=00:00`, and assert that (a) the user is selected as active; (b) with a copied tonight plan, the `recommendations` count for that night is unchanged and the newest row's id is the copied one; (c) with none, exactly 1 rule plan appears. Without that gate, Q1's "no replan" statement is unproven.

2. **Medium.** Design 1 and the Makefile. The safety rules that keep `sleep_planner` unwritten are only in Make recipes, and no gate covers them: `make demo` fails when `DEMO_DATABASE_URL` is empty or equals `DATABASE_URL`; the demo gateway blanks `TOKEN_ENC_KEY`, the Oura, Google and SMTP settings, and sets `MIGRATE_ON_START=false`; the worker runs with `PLANNER=none`. G7 tests only the Go `DatabaseOK` guard. The `gateway migrate` and `sleepworker once` steps run before or after `Copy` and are not behind that guard. Fix: a gate (shell or a `make -n` check) that `make demo DEMO_DATABASE_URL=` and `make demo DEMO_DATABASE_URL=$DATABASE_URL` exit non-zero before any command that touches a database. `make -n demo-run` should show `PLANNER=none`-style blanks, and `make -n demo` should show `PLANNER=none`. Or move the equal-URL check into `runDemo` and gate that.

3. **Medium.** Design 5 and G9. `runDemo` in `main.go` has no gate. G9 calls `cli.RunDemo` with pools it builds itself, so it cannot catch the source being opened with `db.Open` instead of `OpenReadOnly`, the two URLs being swapped, a missing `DEMO_SOURCE_URL` not erroring, or `DEMO_PASSWORD` being read from the wrong place. Only `TestConfigEnvCleared` is mentioned, and that checks the list, not the behavior. Fix: a `cmd/gateway` test that runs `runDemo` with `DEMO_SOURCE_URL` unset (error, no DB touched), and one with the source on a scratch database (source `users` md5 unchanged, and an `INSERT` through the source pool fails with 25006). Or state in the plan that `runDemo` is a thin wire and add a test that calls it end to end.

4. **Medium.** Gates intro. "Fails for missing behavior, not a missing import" (`AGENTS.md`). Every gate (G1 to G9) fails today only because `internal/demo`, `db.OpenReadOnly`, `store.NewTx`, `store.DemoLoginInput` and `cli.RunDemo` do not exist, so each one is a compile failure. The plan does not say how to get a red run that proves behavior. Fix: say that the first commit holds the gates plus empty stubs with the final signatures (`DatabaseOK` returns false, `Copy` returns an error, `OpenReadOnly` returns `Open`'s pool), so each gate fails on an assertion.

5. **Medium.** G4 and G5, the fixture. `plan_runs` (2), `sync_runs` and `label_runs` insert only rows that no demo row matches "on every column but `id`". If the two `plan_runs` in F are the same in every other column, the rule makes one row and G4 (count 2) fails; if they differ, no gate checks that identical source rows are kept as separate rows. A NULL column (the null `external_id` in `raw_payloads`, null `finished_at` and the like) needs `IS NOT DISTINCT FROM`; plain `=` would copy the row again on every run. G5's run 2 would catch the null case only if F holds a null in those tables. Fix: state in F that the two `plan_runs` differ in at least one column; that each of `sync_runs`, `label_runs` and `plan_runs` has one row with a NULL in a nullable column; and add a case in G5 for two source rows equal in every column but `id`. Decide whether they copy as 1 or 2 and assert it.

6. **Medium.** G5, `workout_links`. `workout_links` has no unique key but `linked_workout_id`, and is mapped through the workouts' natural key. Run 3 changes none of it, and G6 covers only `sleep_sessions` and `nights`. The same re-fetch (delete a workout, make it again with a new id) is the case that breaks `workout_links` and the `workouts` unique key, and the plan says it stops "every later run". F has 1 link and 2 workouts. Fix: extend G6 to delete and re-create the linked workout (same `source_id`, new id), re-link it, run, and assert no error, `workouts` 2, `workout_links` 1, with `linked_workout_id` and `canonical_workout_id` equal to the demo workout ids.

7. **Low.** G4, "`recommendations`' `created_at` equal". The gate does not assert the property that matters: that the page's current plan (newest `created_at` for tonight's night) is the source's. Fix: assert the newest recommendation id for the night on the target equals the newest on the source (and, in run 3, the new one).

8. **Low.** G8. After the second `Copy` with a new password, "old 401" does not show that the target holds one `user_logins` row and one `demo-seed` token (no second token per run). Fix: assert `api_tokens` count 1 for the user after run 2 and `last_used_at` is not older than the first run's.

SAME AS invariants #1 for the `demo-run` part of #2 (no gate for the Makefile guards). SAME AS invariants #3 for #5 (null match). Q1 is decided (2026-12-21, "Keep as is"): the `PLANNER=none` check in #2 and the worker gate in #1 stay, and G4 "other keys equal" is now correct as written.

9. **Low.** G2 versus Design 2. G2 shows read-only for a raw `INSERT`, but does not test the `COPY ... TO STDOUT` path inside `beginSource` (the only path the code uses), nor that the transaction is rolled back (never committed). Fix: in G2, run `CopyTo` for one table inside `beginSource` and assert it returns the source's row count; check the source `pg_stat_activity` has no open transaction after `Copy` returns.

10. **High.** G4 and G5, identity tables (from invariants #2). `raw_payloads`, `sync_runs`, `label_runs` and `plan_runs` ids are `GENERATED ALWAYS AS IDENTITY`. The plan keeps source ids in G5 ("raw_payloads max id equal") and no gate inserts a row after `Copy`. A missing `OVERRIDING SYSTEM VALUE` or an un-advanced sequence passes G1 to G9 if the insert path happens to work, and then breaks the worker's next `plan_runs` or `label_runs` write in `make demo`. Fix: after run 1, a gate inserts one row into each of the four tables without an id and asserts it succeeds with an id above the copied max. Also run `sleepworker once` (see #1) after `Copy` and assert no error.

11. **Low.** G6 (from invariants #4). No gate covers a night whose `main_sleep_id` is null in the source (must stay null) or points to a session absent from the copy (must fail and roll back, per invariants #4). Fix: add both cases to G6/G7: a null `main_sleep_id` night copies as null; a dangling id returns an error and the target md5 is unchanged.

DISPUTE scope #3: the delete-and-reinsert design deletes `recommendations` and `raw_payloads` rows in the target. Plans are never overwritten and `raw_payloads` rows go only with their user (`docs/project.md` Invariants), and G5's "4 old raw rows and 2 old recommendations unchanged (md5)" gate would have to go. The plan keeps insert-only for these on purpose.

Note on scope #5: if `OpenReadOnly` is dropped, G2's first half goes; the `beginSource` half and the findings above (#9) are what is left to gate. No dispute.

### scope

1. **High** — Design 3 table list, `raw_payloads` row; G4/G5. `raw_payloads` is copied but nothing the page or the worker pass reads uses it (the worker's `runner.py` never selects it; only the Oura fetch writes it). It is the largest table, and it forces the "no UPDATE, match on every column but `id` and `body`, `content_hash`" rule, the two-version and null-`external_id` fixtures, and the G5 `raw_payloads` assertions. Fix: drop `raw_payloads` from the copy and from the fixtures. Then the copied set is 13 tables, and the "never copied" list gains one.

2. **Medium** — Design 3, `sync_runs`, `label_runs`, `time_series`, `workouts`, `workout_links`, `manual_logs`: the Done-when page shows greeting, Tonight, "Today, before bed" and 7 sleep numbers. Name which screen reads each of these tables. Any table that no screen reads and that the worker pass does not need is scope beyond the task. Keep `label_runs`, `sync_runs` and `plan_runs` only if they are what stop the worker pass from re-labelling or re-planning (`runner.py` lines 42-74, 344, 646); say so in the plan. Otherwise drop them. Smallest copy: `users`, `sleep_sessions`, `daily_scores`, `busy_blocks`, `nights`, `recommendations`, plus the run tables the worker needs.

3. **Medium** — Design 3, the natural-key id mapping (`workout_links`, `nights.main_sleep_id`), the `LIKE` temp-table pipe, the advisory lock and G6. These are heavy for a one-person local demo. The user chose "update in place", not this machinery. A smaller design that still updates in place: on each run delete the demo user's copied rows and reinsert them in the same transaction. Ids are then source ids, no mapping is needed, and G5 and G6 shrink. Weigh this against "Rows gone from the real data stay (the user's choice)" and say which one wins.

4. **Medium** — G3. It pins "21 base tables = 14 + 6 + `schema_migrations`" and checks column lists against `information_schema`. Any later migration then breaks a gate unrelated to the demo, so a demo gate taxes every future schema change. Fix: assert only that each copied table's list equals the schema, and that each never-copied secret table is absent from the list. Drop the total of 21.

5. **Medium** — Design 3 / `store.NewTx`, `db.OpenReadOnly`, new `internal/demo` package, CLI `runDemo`, `--from-user`, and the `FROM=` make variable. The read-only guard is enforced twice (a session setting and a read-only transaction), with its own gate (G2). One is enough. Keep the read-only transaction in `beginSource`, which is already a guard, and drop `OpenReadOnly` plus its shared config helper in `db.go`. That removes a change to a core package.

6. **Medium** — Stop and ask, "Security". The plan adds a login with a known email, a second listening gateway on `:8081`, a second CORS origin, and a password that the user types in chat. It is local only and the user decided on the password. But the plan itself says "Risk: high" and records only 2 user decisions: the password source and update in place. It does not record that the user approved the second gateway and CORS origin. Fix: add them to the "Decided by the user" line, or list them under Open questions so the user decides before build. The same applies to the `docs/project.md` line "`make demo` reads `sleep_planner`, approved 2026-12-20": the user approved a copy, not a standing target that reads `sleep_planner` on each run. Word it as what the user said, or ask. SAME AS invariants #6 (also covers the `demo-seed` token).

7. **Low** — Q1 is a "Stop and ask: product direction" item, and "Done when" assumes advice shows. UPDATE: the user decided Q1 on 2026-12-21, "Keep as is". Fix now: move Q1 out of Open questions into "Decided by the user", and keep the "forced PLANNER=none" line as the guard. Nothing else is needed.

8. **Low** — README, `docs/project.md` and `docs/architecture.md` all get edits, and `.env.example`, `Makefile`, `main.go`, `main_test.go`, `db.go` and the store package are all touched. The plan does not say whether another running task owns any of them. Add one line saying none does, or stop and ask (`AGENTS.md`, Sessions).

**Cross-check**

9. **Medium** — The run-table copy is a cost center, seen by the other lenses. invariants #2 (identity ids need `OVERRIDING SYSTEM VALUE` and `setval`), invariants #3 and gates #5 (NULL-safe dedupe, equal-row collapse) and gates #6 (`workout_links` re-fetch case) each add rules or gates only because `raw_payloads`, `sync_runs`, `label_runs`, `plan_runs` and the id mapping are copied. SAME AS invariants #2 and #3 in effect: they back my #1 and #3. Smallest fix: drop `raw_payloads` (#1). For the three run tables, copy only if the worker pass needs them (#2). With delete-and-reinsert (#3), the identity sequence, dedupe and mapping findings go away. If the plan keeps its design, those findings must be fixed as written.

DISPUTE gates #1: G10 (a worker test) is the right proof of Design 4's claim, but if the plan adopts #2 and drops the run tables, G10's scope must be re-stated; do not add it on top of the full 14-table copy without trimming. Not wrong, only sized to the final table set.

DISPUTE gates #3: a `cmd/gateway` test for `runDemo` goes beyond need. `runDemo` is a thin wire. Cheaper: drop `OpenReadOnly` (#5) so the only read-only guard is `beginSource`, which G2 and G9 already reach through `RunDemo`.

DISPUTE invariants #9: adding invariants to `docs/project.md` is fine, but keep it to one line ("the demo target name ends in `_demo`; the source is read only"). A longer list is doc scope beyond the task.

## Decisions round 1

Context: on 2026-12-21 the user changed direction (status line), so the copy into the demo database is gone. In its place: a snapshot file made once, a demo-mode gateway with fake Oura, Google and mail, and a button.

### invariants

1. **Applied another way.** The demo gateway refuses to start unless `current_database()` ends in `_demo` (Design 3, G7). `demo-run` and `demo-worker` repeat the empty/equal check and set the URL inline (G14).
2. **Obsolete.** No table copy. Demo rows come through the real writers with their own identity ids, so no ids are kept and no `setval` is needed.
3. **Obsolete.** No copy dedupe. Raw rows come only through `RawPayloads.Append`, which already matches a null `external_id` with `IS NULL`. G9 asserts a second fetch adds 0 rows.
4. **Obsolete.** The demo worker builds `nights`; there is no id mapping.
5. **Applied another way.** No token without a holder. Each demo user's token is real and is handed out on the click (Invariants, "14-day active rule").
6. **Applied.** The user's 2026-12-21 words are on the status line: a password-less demo button, their own data, all features. The second gateway, port and CORS origin are A1, as the user did not object. The exceptions to the Invariants rules are Q2.
7. **Applied.** Choice 5 ("Show copied advice only") is recorded. Money safety no longer rests only on `PLANNER=none`: the worker refuses a model planner on a `_demo` database (G12), and G14 checks `PLANNER=none` in `make -n demo-worker`.
8. **Obsolete.** There is no pipe or goroutine copy. The snapshot is one read-only transaction writing a file.
9. **Applied.** Design 8 names the `docs/project.md` Invariants edit (one line, Q2).
10. **Applied another way.** G10 drives `Spare` with a simulated worker plan and asserts the snapshot plan is the newest row for tonight. A gate on the worker's own first plan would pass before this work (existing behavior), so the Done-when checks it by hand.
11. DISPUTE on scope #3: **Obsolete.** No copy, so neither delete-and-reinsert nor upsert is in play.
12. DISPUTE on scope #5: **Applied.** Both read-only guards are kept (Design 1, G2).

### gates

1. **Applied another way.** Same as invariants #10 (G10).
2. **Applied.** G14 (`make -n` checks) plus the start guard G7. The Make checks print `DEMO_DATABASE_URL`, so G14 tells them apart from "no such target".
3. **Applied.** G6 runs `runDemo snapshot` end to end: unset `DEMO_SOURCE_URL` errors; set, stdout is the line count only. G2 covers the read-only pool.
4. **Applied.** Design 9: each PR's gates commit with stubs of the final signatures, so they fail on assertions.
5. **Obsolete.** No run tables are copied.
6. **Obsolete.** No `workout_links` mapping.
7. **Applied.** G10 asserts the newest recommendation for tonight is the snapshot plan.
8. **Applied another way.** No re-copy. G10 asserts 1 `api_tokens` row per demo user.
9. **Applied another way.** No COPY path; the snapshot uses plain `SELECT`s in `beginSource`. G2 asserts the write refusal, and G3 asserts 0 `idle in transaction` source sessions afterwards.
10. **Obsolete.** Same as invariants #2.
11. **Obsolete.** Same as invariants #4.
12. DISPUTE on scope #3: **Obsolete.**
13. Note on scope #5: **Rejected** dropping `OpenReadOnly` (invariants #12).

### scope

1. **Applied another way.** `raw_payloads` rows are not snapshotted. The snapshot holds only the newest version of each Oura document, which is what the fake serves.
2. **Applied.** The snapshot is 6 line kinds, each for a fake or the page (Design 1). `nights`, run tables and `manual_logs` are left out.
3. **Obsolete.** No copy.
4. **Applied.** The table-total gate is gone. G3 checks the allowlisted content and the absent secrets.
5. **Rejected.** Goal 4 says no bug may write `sleep_planner`. The pool setting guards any use of that pool, and the transaction guards the snapshot; together they cost about 5 lines.
6. **Applied.** Same as invariants #6.
7. **Applied.** Same as invariants #7.
8. **Applied.** Design 9: no other running task is known to own these files; the main session checks before each PR.
9. **Obsolete.** The copy machinery is gone.
10. DISPUTE on gates #1: **Applied.** G10 is sized to the new design.
11. DISPUTE on gates #3: **Applied another way.** `runDemo` now only wires the snapshot command, and G6 tests it end to end.
12. DISPUTE on invariants #9: **Applied.** One line (Q2).

## Review round 2

Three fresh graders (invariants, gates, scope) on the plan of d8ab4b6, each cross-checked the other two. Findings copied as written.

### invariants

Round 1 check: invariants #1 landed only for the gateway (see 2); #6 did not land (see 1); #5, #7, #9 landed; #2, #3, #4, #8 are gone with the copy.

1. **Medium.** Open questions / `## Decisions round 1` invariants #6, Assumption A1. Stop and ask lists Security: auth, tokens, keys, CORS. The plan adds an unauthenticated route that mints an API token (`POST /v1/demo/start`), a second CORS origin (`http://localhost:5174`), and a new key in `.env` (`DEMO_TOKEN_ENC_KEY`). Decision 6 says "A1, as the user did not object". Silence is not approval. Q2 asks only about the Invariants wording, not these three. Fix: add them to Q2 (rename it "Security and Invariants"), and do not freeze the plan until the user answers.

2. **Medium.** Design 3 Make rules, `demo-worker` and `gateway migrate`. The only check that the demo URL is not the real database is text equality (`DEMO_DATABASE_URL` equals `DATABASE_URL`). The `_demo` name check is in the serve path only. `gateway migrate` (in `demo-run`) and the worker (`demo-worker`) run before or without it. The worker guard (Design 3) only refuses a model planner on a `_demo` database. It does not refuse a non-`_demo` one. A URL with another spelling of `sleep_planner` (`127.0.0.1` for `localhost`, an added `?sslmode=disable`) passes the Make check. Then the worker runs on the real data with `PLAN_AT_LOCAL=00:00` and writes nights and plans there. G14 and G7 do not cover this. Fix: `demo-run` and `demo-worker` check that the URL's database name ends `_demo` before any command (a shell `case` on the path), and the worker refuses `demo-worker` mode on any other name (`DEMO_WORKER=1` set inline, exit 2). Add both to G12 and G14.

3. **Medium.** Goal 4 and Design 1. The snapshot is health data "next to a PUBLIC repo". Only `/demo/` in `.gitignore` guards it, and no gate checks that. G3 checks content and mode, not that git ignores the path. Fix: a gate (in G6 or G14) that `git check-ignore demo/snapshot.jsonl` exits 0, and that `make demo-snapshot` writes only under `demo/`.

4. **Medium.** Design 6 and Design 1 `plan` line. "The snapshot `plan`, shifted so its night is tonight" holds only if the snapshot plan's night is `newest_night` + 1 day. The snapshot takes the newest recommendation night and the newest sleep day separately. They can differ (Oura late, or a plan for an older night). Then the shifted plan lands on a night that is not tonight, or is newest for a night the page does not show. The plan has no error path for it. Fix: `Snapshot` errors with a plain message unless `plan.night == newest_night + 1`; `Spare` marks ready only when the shifted night equals the worker's night for that user. Add the mismatch case to G3 and G10.

5. **Low.** Design 1 and `cmd/gateway/main_test.go`. Only `DEMO_SOURCE_URL` is said to join `configEnv`. Demo mode also reads `DEMO_SNAPSHOT` in `cmd/gateway` (and G7/G14 set it). `TestConfigEnvCleared` fails on any setting read there and missing from the list; `make` exports `.env`, so a stray value would also start demo mode in tests. Fix: name every setting the gateway reads (`DEMO_SNAPSHOT`, and any other) in `configEnv`.

6. **Low.** Design 3, the key. "The real key never meets the demo database" is not enforced: nothing refuses `DEMO_TOKEN_ENC_KEY` equal to `TOKEN_ENC_KEY`. Also a recipe line is echoed unless it starts with `@`, and the plan puts `@` only on lines with a URL; the key line, and `make -n` in G14, would print the key value. Fix: `demo-run` fails if the two keys are equal or `DEMO_TOKEN_ENC_KEY` is empty; every recipe line holding either key or a URL starts with `@`; G14 asserts on the output but never prints it on success.

SAME AS scope #1 and #2 (for 1; Q2's "Yes, add the line" on 2026-12-21 covers the Invariants wording only, so the token route, CORS origin and `DEMO_TOKEN_ENC_KEY` still need a Security answer). SAME AS gates #3 (for 6, the key). SAME AS gates #12 and scope #8 (for 5).

7. **Low.** Done when / Docs. The Done-when needs `make demo-snapshot` on `sleep_planner`, which `docs/project.md` says to ask about before reading. The user said "feel free to use my data", but the build session must not run it. Fix: say that the user runs `demo-snapshot` once, and the build session checks the Done-when on the scratch fixture only; list this in the PR.

8. **Medium.** Added after cross-check (gates #10, scope #4). Design 1 `oura_doc` "every non-sample type" includes `personal_info`, which holds the person's email, age, weight, height and sex. The file sits beside a public repo (Goal 4) and the fake serves it to every visitor. G3 checks only the login email. The email also breaks the plan's own stance that Oura's email scope is never asked (`ouraRequestedScopes`). Fix: drop `personal_info` from the snapshot (the fake answers an empty single doc), or strip `email`; put an email, age and weight in F's `personal_info` and assert they are absent from the file.

9. **Medium.** Added after cross-check (gates #1). G3, G4 and G6 write the fixed path `demo/snapshot.jsonl`; with `--force` a test run overwrites the person's real snapshot, and without it the test fails. This is a data-loss risk to a file the plan treats as precious. Fix: the output path is an argument (and a setting in `configEnv`); tests write under `t.TempDir()`.

DISPUTE scope #6: dropping the `make -n` gates leaves the guards of finding 2 and 6 (real database, real key) with no gate, since `demo-run` and `demo-worker` are Make recipes and `DatabaseOK` never sees them. Keep G14 (fixed as gates #2 says, so the guard fails under `make -n`).

### gates

Round-1 gates findings checked. Landed: #4 (stubs, Design 9), #7 and #8 (G10), #9 (G3 idle sessions). Not fully landed: #2 (G14, see 2 and 3 below) and #3 (G6, see 1 below).

1. **High.** G6, G3, G4 and Design 1. `make demo-snapshot` always writes `demo/snapshot.jsonl` at the repo root (`O_EXCL`, refuses an existing file). G6 runs `runDemo snapshot` end to end with no way to change the path. On the person's machine it either fails because their real snapshot exists, or with `--force` it overwrites their real snapshot with fixture F. Also F has two users (S and C), so G6 with no `--from-user` fails on "source has 2 users" before it can print `wrote 47 lines`. Fix: give the command an output path the test can set (a `--out` flag or a `DEMO_SNAPSHOT_OUT` setting, added to `configEnv`), have `Snapshot(ctx, src, userID, path, force)` take the path, make G3, G4 and G6 write under `t.TempDir()`, and say G6 passes `--from-user <S>`.

2. **Medium.** G14. `make -n` prints recipe lines and does not run them, so exit is 0. The plan's guard ("`demo-run` fails if `DEMO_DATABASE_URL` is empty or equals `DATABASE_URL`") is a recipe line in the style of `test-full` (`@[ -n ... ] || { ...; exit 1; }`). G14's "`make -n demo-run DEMO_DATABASE_URL=` fails, and its output names `DEMO_DATABASE_URL`" cannot pass with that form; with it, the gate fails for the wrong reason or is bent to green. Fix: say the guard is evaluated when the Makefile is read (`$(if $(filter ...),$(error DEMO_DATABASE_URL ...))` or `ifeq`), so `make -n` fails; or drop `-n` for the guard cases and run a guard-only target for real.

3. **Medium.** G14 and Design 3. "The real key never meets the demo database" has no gate except an empty `TOKEN_ENC_KEY` (G7). `.env` is exported to every make child. If the `demo-run` recipe forgets the inline `TOKEN_ENC_KEY="$(DEMO_TOKEN_ENC_KEY)"`, the gateway starts with the real key, and G7 and G14 stay green. Same for `HTTP_ADDR` being real (G14 checks that) but not `OURA_*`, `GCAL_*`, `SMTP_*`. Fix: add to G14: with `TOKEN_ENC_KEY=REAL` in the environment and `DEMO_TOKEN_ENC_KEY=DEMO`, the `demo-run` output contains `TOKEN_ENC_KEY="DEMO"` and not `REAL`; and `demo-run` sets `MIGRATE_ON_START=false`.

4. **Medium.** G7 and the stubs (Design 9). The stubs make `DatabaseOK` false and refuse everything. G7 lists only refusal cases, so a stub that always refuses passes the four refusals before any work exists. `demoConfig` is also not a named function in the plan, and `run()` is one function that listens, so "refuses before listening" cannot be called from a test. Fix: add the positive case (name ends `_demo`, `127.0.0.1:0`, snapshot loads, key set: starts and answers `GET /healthz`); name the function the test calls (`startDemo(ctx, cfg) (*http.Server, error)`) and put it in the stubs.

5. **Medium.** G11. The second half ("on a server with `Config.Demo` nil, the start route, the outbox route and both allow pages give 404") already passes today: the catch-all `/` answers 404 for any unknown route, and the outbox route is PR C. Only the 503/200 half fails before the work. Fix: pair each 404 with the same request on a demo server not 404 (start 503 or 200; each allow page 303 with `code=demo` and the query's `state`; a `target` or `redirect_uri` in the query is ignored, so no open redirect: assert `Location` begins with `http://127.0.0.1:8081/v1/oauth/`). Move the outbox 404 pair to G16 (PR C).

6. **Medium.** G12. `assert neither anthropic nor sleepworker.claude_planner is in sys.modules` is order dependent. `test_llm_claude.py`, `test_llm_runner.py`, `test_advice_runner.py` and `test_worker_scale.py` import them, and pytest runs all in one process, so the assertion fails when they run first (and passes vacuously if G12 runs alone). Also the plan does not say how a `_demo` scratch database gets its schema: the worker never migrates, and `conftest.py` has only `db_url` and `admin` on the already-migrated test database. Fix: run `python -m sleepworker once` in a subprocess with `DATABASE_URL`, `PLANNER=claude` and no `ANTHROPIC_API_KEY`, and assert exit 2, stderr line, empty stdout, and `label_runs` 0 (an `import anthropic` check can be a `-X importtime` or a `sys.modules` dump printed by a tiny wrapper); and add a `demo_db` fixture that makes `sleep_planner_test_<hex>_demo`, applies `db/migrations/*.up.sql` in order with psycopg, and drops it.

7. **Medium.** Fixture F, G9, G10. F gives no dates for the 3 `gcal` busy blocks. The real gcal client asks only `Window` = local midnight yesterday to local midnight the day after tomorrow (`gcal.go` lines 78-82), so the fake returns only blocks overlapping that 3-day span. G9 ("busy_blocks 3") and G10 ("busy_blocks 3") pass only if all three source blocks, shifted by N = 8, fall in 2026-12-26 00:00 to 2026-12-29 00:00 Toronto, i.e. in the source on 2026-12-18..20. G8's "freeBusy over all → 3" uses a wide window and hides this. Fix: state the three block times in F (in that span, none touching a window edge), and add to G9 that a block outside the span is not returned (add a 4th gcal block 2 days earlier: snapshot `busy` 4, G9 stores 3).

8. **Medium.** G8, G9 and Design 4. The fake's three answer kinds (dated, sample, single) leave out list types with no range: `ring_configuration` (`QueryNone`, not `Single`). The first import runs every `DataTypes` entry with `KeepPartial` false, so one type the fake answers badly (404, 401, or bad JSON) fails the whole import and nothing is kept. The fixture holds none of `ring_configuration`, `daily_activity`, `daily_spo2` and the other raw types, so the fake needs an empty-list answer, and no gate says so. G9 would catch it only as `sync_runs` outcome not `ok`. Also G9 says `raw_payloads` 27 after "Google connect and sync"; the gcal sync appends a `gcal`/`freebusy` raw row, so the count must be filtered to `provider = 'oura'`. Fix: add to G8 that every `oura.DataTypes` path answers 200, the `{"data":[],"next_token":null}` shape for a type with no docs; in G9 count `raw_payloads` by provider.

9. **Medium.** Done-when, G9. The page's promises (7 numbers; "In bed by HH:MM") are checked by hand only (round 1, gates #1, decided). But G9 asserts row counts only (`sleep_sessions` 8, `daily_scores` 16), so a fake that serves docs with wrong shifted days, dropped `deep_sleep_duration` or `efficiency`, or unshifted `bedtime_start` offsets stays green. Fix: in G9 assert the newest `sleep_sessions` row (day 2026-12-27) equals the shifted fixture on `start_at`, `total_sleep_seconds`, `deep_seconds`, `rem_seconds`, `efficiency`, `lowest_heart_rate`, and that the newest `daily_scores` of kinds `sleep` and `readiness` have day 2026-12-27 and the fixture scores. Optional: one `sleepworker once` run (`PLANNER=none`) on that scratch database, then assert a `nights` row for 2026-12-27 whose seven numbers are non-null.

10. **Medium.** G3 and Design 1. The allowlist ("fixed fields per `kind`") has no gate on keys. `oura_doc` copies each Oura document whole, and the real `personal_info` document holds the login email, age, weight, height and sex. F's `personal_info` is a bare fixture, and G3's absence list covers only `s-real@example.com` as the login row, so it is not shown whether the email in `personal_info` reaches a file that sits beside a public repo. Fix: put `s-real@example.com`, an `age` and a `weight` in F's `personal_info` doc, and either assert they are absent from the file (and have the fake's `personal_info` answer drop them) or state in the plan that the snapshot keeps them and say why. Also assert each line's key set equals the allowlist for its kind (`busy`: exactly `start`, `end`).

11. **Low.** G10 clean-up. `users.created_at` is the database clock (`DEFAULT now()`), not the injected one, so "a user made 25 h before" cannot come from the clock at +25 h; the test must backdate `created_at` by `UPDATE`. The plan also does not say how clean-up picks users (every user in the `_demo` database, sign-up visitors too, or only spares). Fix: say which, and that the test sets `created_at` by hand for the 25 h and 1 h users.

SAME AS invariants #6 for the key part of #3 (the `@` echo and key-equal check are theirs, the G14 assertion is mine). SAME AS scope #4 for #10 (`personal_info`). SAME AS invariants #5 and scope #8 for #12.

12. **Low.** Design 1 and Design 3, `TestConfigEnvCleared`. Only `DEMO_SOURCE_URL` joins `configEnv`. `run()` also reads `DEMO_SNAPSHOT` with `os.Getenv`, so `TestConfigEnvCleared` fails until it is added, and a `DEMO_SNAPSHOT` left in a person's shell would turn `go test ./cmd/gateway` into a demo start. Fix: add `DEMO_SNAPSHOT` (and the output-path setting of finding 1) to `configEnv`.

Added after cross-check.

13. **Medium.** G12, G14 (from invariants #2). The gates cover the `_demo` name only in the serve path (G7) and the worker's model-planner refusal (G12). No gate covers `gateway migrate` or `sleepworker run` with `PLANNER=none` on a URL that is the real database spelled differently (`127.0.0.1` for `localhost`, `?sslmode=`). Such a worker writes nights and plans to `sleep_planner`. Fix: whatever refusal the plan adds (name check in the recipe before `migrate`, worker refusing a non-`_demo` name in demo mode) needs gates: G14 with `DEMO_DATABASE_URL=postgres://h/sleep_planner?sslmode=disable` fails before any `migrate` line; G12 with a non-`_demo` scratch name and the demo flag returns 2 and writes 0 rows.

14. **Medium.** G3 (from invariants #4). The plan says the shifted snapshot plan is tonight's, but `plan.night` and `newest_night` are read separately. F has them one day apart (12-20 and 12-19), the only case G3 and G10 try. Fix: add F2 where the newest recommendation night is not `newest_night` + 1 and assert `Snapshot` errors with no file (or whatever the plan decides), and in G10 that `Spare` is not ready when the shifted night differs from the worker's night.

15. **Low.** G3 or G14 (from invariants #3). Nothing gates that git ignores the snapshot, which is health data beside a public repo. Fix: assert `git check-ignore demo/snapshot.jsonl` exits 0 (a Go test from the repo root).

DISPUTE scope #6: dropping the `make -n` gate (G14) leaves the Makefile guards (empty or equal URL, `PLANNER=none`, inline key, port) with no gate at all; they sit only in recipes, where a typo opens `sleep_planner` or a billed run. Round-1 gates #2 asked for it. Keep G14, with the parse-time guard of #2 above; the test can run `make` through `exec.Command` from the repo root as `main_test.go` already runs the test binary.

Decisions 2026-12-21: Q1 "delete after 24h" makes G10's clean-up half a required gate (see 11); Q2 "add the line" needs one more gate: a docs check is not needed, but G11 must assert exceptions (a) and (c) 404 when `Config.Demo` is nil, paired as in 5.

### scope

1. **Medium.** Round-1 scope #6 and invariants #6 are marked Applied, but they did not land. Location: Assumptions A1, Design 3 (`CORS_ORIGINS`), Design 5 (`POST /v1/demo/start`), Open questions. A1 says the user "did not object" to the second gateway on 8081, the CORS origin `localhost:5174` and the button. Silence is not an ask. `AGENTS.md` "Stop and ask" lists auth, CORS and anything that mints a token. Q2 covers only the Invariants edit. The user asked for a button, not for a route that hands out a token with no password. Why it breaks: the plan decides a Security item on its own. Fix: add a Q3 (Security) naming the password-less token route, the allow pages with no token, the second port and the CORS origin. Freeze only after the user answers.

2. **Medium.** Design 3, `DEMO_TOKEN_ENC_KEY`, a new `.env` line with its "own key". Keys and encryption are a Stop-and-ask item. The plan makes the choice (a second key, filled into `TOKEN_ENC_KEY` by `make demo-run`) with no user decision. Fix: put it in Q3. If the user says no, fix a constant key in the demo code for the fake tokens, which removes the `.env` line and the README step.

3. **Medium.** Design 5, `demo.Spare`, the 10 s loop, the hourly clean-up, `demo_not_ready` and A5 (about 3 min before the first click works). This is the largest part of PR B and the only part that deletes data. The user asked for "a button that shows a demo account". The plan itself marks "fresh user per click" as only "Recommended" (D3) and it is not on the status line. It decides a product direction the visitor will notice (a 3 min wait, 503 "getting ready", a user pool that is cleaned up), and it brings Q1 (data loss) with it. Fix: either log D3 as a user decision in Q3, or take the smaller option. The smaller option is one demo user made at start-up, which re-copies to tonight each day. The plan rejects it because of leaks between visitors, so the user should choose.

4. **Medium.** Design 1, `oura_doc` "every non-sample type", and G3/F. This includes `personal_info`, which in Oura holds `email`, age, weight, height and sex. Nothing in G3 checks it. The snapshot sits next to a PUBLIC repo (Goal 4) and the fake serves it to every visitor. G3 checks `s-real@example.com` only from `user_logins`. The page shows no `personal_info` field (Done-when lists the name, plan and 7 numbers). Fix: do not snapshot `personal_info` (the fake then answers an empty single doc). If the user wants it kept, strip `email` and add it to the G3 forbidden list.

5. **Low.** A9, Design 1 `sample`: 180+ days of heart-rate samples, "tens of MB". The Done-when and G9 need only the newest night's numbers; the heart-rate samples are never shown on the page (`docs/project.md`: no heart-rate series). The fake's `heartrate` endpoint only needs enough rows to exist. Fix: keep samples for the newest 14 days of the shifted range, and say so in Design 1 and A9. This cuts the file and the leak surface.

6. **Low.** G14 `cmd/gateway/make_demo_test.go` runs `make -n` from a Go test. It adds a make dependency to `go test` and ties a gate to Makefile text. Fix: keep the guard in Go (`demo.DatabaseOK`, URL-equal check in `runDemo`, already in G1/G7) and drop the `make -n` assertions that repeat it. Keep only the one for `PLANNER=none` if a shell check is wanted, in a script and not in a Go test.

7. **Low.** Design 9 and round-1 scope #8 (Applied). The plan says "no other running task is known to own these files" while it edits `main.go`, `server.go`, `db.go`, `Makefile`, `Auth.tsx` and `api.ts` across three PRs. This is "known", not checked. Fix: the main session runs `git worktree list` and greps `plans/*.md` for these paths before PR A, and logs the result under `## Decisions`.

SAME AS invariants #1 on #1 (and the key in #2: SAME AS invariants #1). SAME AS gates #10 on #4. SAME AS invariants #5 and gates #12 on #8 (the last sentence).

Update after user decisions 2026-12-21: Q1 ("delete after 24h") and Q2 ("add the line") are decided. #3 still stands for the Spare design itself (D3), but its data-loss part is settled. #1 still stands for the token route, the CORS origin and the key: Q2 covered only the Invariants wording.

8. **Low.** Design 8: `docs/architecture.md` "a demo line each in Gateway, Worker and Web app" plus a README section plus `docs/project.md` Commands, Databases and Invariants. This is the right set. But `.env.example` gets `DEMO_DATABASE_URL` and `DEMO_TOKEN_ENC_KEY`, and `configEnv` gets `DEMO_SOURCE_URL`. Say whether `DEMO_SNAPSHOT` and `DEMO_*` must also join `configEnv` (`TestConfigEnvCleared`), since `make` exports `.env`. Fix: one line in Design 3 that `DEMO_SNAPSHOT` joins `configEnv`. SAME AS invariants #5 and gates #12.

9. **Low.** From gates #1: a `--out` flag or `DEMO_SNAPSHOT_OUT` setting is added only so tests can write elsewhere. Keep it small: an unexported parameter of `Snapshot(ctx, src, userID, path, force)` is enough, with `runDemo` passing the fixed path. Do not add a new user-facing setting or `configEnv` entry for it.

10. **Low.** From invariants #2: the extra `DEMO_WORKER=1` mode and shell `case` parsing of the URL is more than needed. Fix: the worker already reads `current_database()` (Design 3); make it refuse to run with `PLANNER=none` too only if the name lacks `_demo` AND `demo-worker` set one inline flag. One flag, no second check in Make.

DISPUTE gates #8 (part): requiring every `oura.DataTypes` path to answer is right, but adding fixture data for types the page never shows is not. Fix with an empty-list answer only; no new fixture docs.
DISPUTE invariants #4 (part): erroring in `Snapshot` unless `plan.night == newest_night + 1` is a new product rule. Smaller: `Spare` marks ready only when the shifted plan night equals the worker's night; no snapshot-time error.

## Decisions round 2

Context: on 2026-12-21 the user cut the design again (status line): one gateway, page and database; dummy users made from the snapshot per click; no keys; no fake HTTP; no email part. Many findings hit parts that are now gone.

### invariants

1. **Applied another way.** The user answered the security items on 2026-12-21: no second server and no CORS change ("just run it on the same servser"), no keys ("they don't need keys"), and the password-less route ("a real api call to create a demo session", "Yes, build this"). They are on the status line.
2. **Obsolete.** There is no demo database, demo worker or Make URL guard. Demo code writes only users made by `CreateDemo`; G11 checks a real user's rows are unchanged.
3. **Applied.** G7: `git check-ignore` on `demo/snapshot.jsonl`, paired with `README.md` not ignored.
4. **Applied another way.** The snapshot keeps only a plan for `newest_night + 1`; otherwise there is no `plan` line and demo users get rule plans (G4). This is the smaller fix: no error and no new product rule.
5. **Applied.** `DEMO_SNAPSHOT` joins `configEnv` (Design 4). `DEMO_SOURCE_URL` is gone: the snapshot reads `DATABASE_URL`.
6. **Obsolete.** No key, per the user.
7. **Applied.** The Done-when says the user runs `make demo-snapshot` once; the build session checks on fixtures only.
8. **Applied.** `personal_info` loses `email` and keeps the rest (the user: "remove the email, the rest is ok"). G3 asserts it.
9. **Applied.** The path is a parameter of `WriteSnapshot`, and the CLI has `--out`; tests write under `t.TempDir()`.
10. DISPUTE on scope #6: **Obsolete.** There are no Make guards left to gate.

### gates

1. **Applied.** Path parameter and `--out`; G6 passes `--from-user S` and pairs the missing-user error.
2. **Obsolete.** No `make -n` gate.
3. **Obsolete.** No key.
4. **Applied another way.** Demo mode start is gone. The pairing rule now applies to every refusal (G2, G7, G9, G11, G12, G14, G15, G16).
5. **Applied another way.** The routes always exist. G11 pairs available/503 against available/200 by whether a snapshot is loaded; the allow pages and the outbox are gone.
6. **Applied another way.** G16 runs in-process on the migrated test database with its own fixture, and counts calls on a fake planner object. That does not depend on test order, and needs no `sys.modules` check and no `_demo` database.
7. **Obsolete.** No gcal fetch window: busy blocks are written from the snapshot directly.
8. **Obsolete.** No fake API: documents go straight to the writers.
9. **Applied.** G10 asserts the newest session's values, the night's `main_sleep_id`, and the plan's night, advice and bedtime.
10. **Applied.** G3 checks key sets per kind, that `email` is absent, and that `age` is kept.
11. **Applied.** G12 and G13 backdate `created_at` by `UPDATE`. Clean-up picks only `is_demo` users; G13 keeps a 25 h old real user.
12. **Applied.** Same as invariants #5.
13. **Obsolete.** No second database URL.
14. **Applied.** F2 in G4.
15. **Applied.** G7.
16. DISPUTE on scope #6: **Obsolete.**
17. Note on the user's decisions (clean-up required, 404 pairs): **Applied.** G12 and G13 gate the clean-up, and G11 the pairs.

### scope

1. **Applied.** Same as invariants #1.
2. **Obsolete.** No key.
3. **Applied another way.** The user chose a fresh copy per click. With no fake fetch there is no spare: the route fills the user in one transaction, so the page is full at once.
4. **Applied.** Same as invariants #8.
5. **Applied another way.** Heart-rate samples are dropped entirely, since nothing reads them. `ring_battery` is kept whole, because the worker's night flags read it.
6. **Obsolete.** No `make -n` gate.
7. **Applied.** Design 9: the main session greps `git worktree list` and `plans/*.md` before PR A and logs any overlap.
8. **Applied.** Same as invariants #5.
9. **Applied.** The path is a function parameter; `--out` is a CLI flag, not a setting.
10. **Obsolete.** No demo worker mode.
11. DISPUTE on gates #8: **Obsolete.**
12. DISPUTE on invariants #4: **Applied another way.** No snapshot-time error, and no spare; G4 covers the mismatch.

## Review round 3

Three fresh graders (invariants, gates, scope) on the plan of 87df409, each cross-checked the other two. The last round (feature skill step 4). Findings copied as written.

### invariants

Round-2 findings marked Applied under `## Decisions round 2` (invariants #1, #3, #4, #5, #7, #8, #9; scope #1, #4, #7, #8, #9; gates #1, #9, #10, #14, #15) were checked against the rewritten plan. All landed: user words on the status line, G7 `git check-ignore`, the `newest_night + 1` rule for the `plan` line, `DEMO_SNAPSHOT` in `configEnv`, "the user runs `make demo-snapshot`", `email` stripped from `personal_info`, and the `WriteSnapshot` path parameter.

Cross-check (gates and scope files read): SAME AS gates #6 (a) on #1 and gates #6 (b) on #4; SAME AS scope #1 and gates #12 on #2 (the fix is the same: no re-write). No dispute.

1. **Medium.** Design 4 step 4 (busy, night, plan, sample lines) and the Invariants line "every row goes through the real writers and normalizers". `Resource.Create` (`store/store.go` 221-229) only calls `in.Args()`; it never calls `Normalize()`. The real gcal writer sets `b.TZ = user.Timezone` and calls `b.Normalize()` before `BusyBlocks.Create` (`providers/gcal/gcal.go` 166-170). The snapshot `busy` line holds start and end only, and the plan never says where `tz` comes from. A direct `Create` writes an empty `tz`, which breaks "busy_blocks hold start, end and `tz`" and "all input checks live in `Normalize()`". The `sample` line has no `source`, and `Sample.normalize` requires `oura`. Fix: say that start sets `TZ` to the profile zone and runs `Normalize()` on every `BusyBlockInput`, `NightInput`, `RecommendationInput` and `UserInput` before the write, and that `Source` is `oura`. G10 asserts `busy_blocks.tz` = `America/Toronto`.

2. **Medium.** Design 5, "re-write that provider's snapshot rows (the same upserts, which change nothing)". It is false for the typed rows. `newResource` builds `ON CONFLICT ... DO UPDATE SET` with no `IS DISTINCT FROM` guard (`store.go` 189). The `*_updated_at` trigger then moves `updated_at` on `sleep_sessions`, `daily_scores`, `workouts` and `busy_blocks`, and `nights` also moves `computed_at`. `gcal.go` 161-163 skips stored rows for this reason. Each Connect, Refresh or Sync click would rewrite about 2,000 rows, and G14's "row md5 unchanged" fails if it covers any of them. Fix: for demo users, Connect, Refresh and Sync only wait `demoDelay` and set the connection active (the rows are already there). If a re-write stays, write a typed row only when `RawPayloads.Append` returned true, and say which rows G14's md5 covers.

3. **Medium.** Design 1, `oura_doc` "every non-sample type". `oura.DataTypes` (`providers/oura/types.go` 62-78) includes `tag` and `enhanced_tag`, which carry free text (`comment`, `custom_name`), plus `session` and `rest_mode_period`. The allowlist limits keys per `kind`, not inside `doc`. The user's carve-out ("remove the email, the rest is ok") was about `personal_info`. These documents go into a file beside a PUBLIC repo (Goal 4), and `GET .../provider-documents` serves them to every visitor. The page and the worker read only the sleep and score types. Fix: keep only the types the page and worker read (`sleep`, `daily_sleep`, `daily_readiness`, `workout`, `personal_info`), or strip `comment` and `custom_name`. Add a `tag` with a comment to fixture F, and assert in G3 that the text is absent from the file.

4. **Low.** Design 4 step 4, `night` line and `main_sleep_source_id`. The plan does not say what happens when it is null, or when no session of this user has that `source_id`. "A missing value stays null. Never fill it with a guess." Fix: null stays null; a non-null id with no matching session fails the start (the transaction rolls back) and does not become null. Add both cases to G10.

5. **Low.** Design 6 and PR B. The worker's `read_day_inputs` selects `users.is_demo`, and `plan_due` calls `_due` outside any `try` (`runner.py` 302, 313-332). Only `_plan_person` catches errors. A worker restarted before the gateway applies migration 0011 hits "column does not exist" and aborts the whole pass for every real user. Fix: README and PR text say to run `make migrate` before restarting the worker. Or have the worker read the column with a guard until the migration exists.

6. **Low.** Design 4 (last bullet) and the new Invariants line. The existing Invariants line "every API route but `GET /healthz`, the callbacks and the five auth routes needs a Bearer token" stays in `docs/project.md`, so it becomes false once the two demo routes exist. The plan adds a second line and does not say how the routes register. `s.handle`, `handleAuth` and `handleSelf` all refuse them, so it must be plain `s.mux.HandleFunc`, as for `/healthz`. Q2 ("Yes, add the line") approved a new line, not an edit of the old one. Fix: say that the old line is edited to name `GET /v1/demo` and `POST /v1/demo/start` (the same approved exemption), and that the routes use `s.mux.HandleFunc`. G11 or G9 asserts that a request with no token reaches the handler.

8. **Low.** Added after cross-check (gates #8, gates #11 a). Two facts the invariants "plans are never overwritten" and "the copied plan stays current" lean on are unproven. (a) `provider_documents` keeps only rows with `external_id IS NOT NULL` (0002 line 37), so a `personal_info` document with no `id` is silently missing from the snapshot. Fix: the reader says what a missing `id` does (error, not skip), and F gives `personal_info` an `id`. (b) The worker builds `nights` for a demo user on its first pass (`run_due` runs before `plan_due`, `__main__.py` 64-68), and the replan hash is read after that build. If the rebuilt labels differ from the copied `nights`, the page changes a minute after the click. Fix: one worker test that builds a demo-shaped user and asserts the rebuilt newest night equals the copied one, or A6 states that they may differ.

7. **Low.** Design 7 and the new Invariants line "A demo user is deleted 24 h after it is made". Clean-up runs only at a start and hourly while the gateway runs, so a user can live up to 25 h, or much longer while the gateway is stopped. The token's real life stays 90 days (`tokenLife`, `APITokens.Lookup` judges only `created_at`). The worker keeps building and planning such a user, because `ACTIVE_SQL` looks only at `last_used_at`. `expires_at` in the answer is also not enforced. Fix: word the invariant "deleted at the first clean-up after 24 h (at most 25 h while the gateway runs)", and say that `expires_at` is advice for the page and not a token expiry.

### gates

Round 2 gates findings checked. Landed: #1 (path parameter, `--out`, G6 passes `--from-user` and has its pair), #4 (pairs on G2, G5, G9, G11, G12, G14, G15, G16), #5 (G11), #6 (G16 in-process), #10 (G3 key sets, `email` absent, `age` kept), #11 (G12/G13 backdate by `UPDATE`), #15 (G7). Not landed, or landed wrong: #9 (see 7) and #14 (see 1). Obsolete ones (#2, #3, #7, #8, #13) have nothing left to check.

1. **High.** F2 and G4. F has 2 recommendations for night 2026-12-20. F2 moves only the newest to 2026-12-19. The older row stays on 2026-12-20, so the snapshot still takes "the newest row for night `newest_night + 1`" (that older row) and writes a `plan` line. G4 expects 44 lines with 0 `plan`, so it cannot pass with a correct implementation, and a stub-bending one would be needed to make it green. Fix: F2 sets both rows' night to 2026-12-19 (or deletes the older one), and G4 says so.

2. **Medium.** G12 and G13, and the "scratch databases ... or on that test database" sentence. `DeleteExpiredDemo` runs at every `POST /v1/demo/start` and deletes every expired demo user in the database. The cap counts every demo user in the database. `go test ./...` runs `internal/api` and `internal/store` in parallel on one `TEST_DATABASE_URL`. G12 holds 20 live users, so a G9/G10/G11 start in that moment gets 429. G12's backdated user can be deleted by another package's start, and G13 expects `DeleteExpiredDemo` to return exactly 1 while a G12 user sits at -25 h. Both gates are flaky, and the plan never says which database each gate uses. The helper `schedScratchDB` is in `internal/api` tests only, so `internal/store`, `internal/demo` and `cmd/gateway` have no scratch helper. Fix: G12 and G13 run on scratch databases (say so by gate); name where the scratch helper lives (one copy in a shared `_test` helper or a copy per package); G9, G10, G11 may use the test database.

3. **Medium.** G14. `http.DefaultTransport` swapped for one "that counts calls and fails them" also fails the test's own requests: `api_test.go` line 66 sends them with `http.DefaultClient`, which uses `DefaultTransport`. Providers do use it (`oura/client.go:97`, `gcal.go:64` and `auth/oauth.go:30` set no Transport), so the swap is the right counter, but the test must let the httptest server's host through and count only other hosts, or call with its own client. Also with a zero `Config` the Oura and Google clients are never built, so "0 calls" is true for any code that returns early. Fix: say how the transport tells the test's calls from outside ones; add a second run with Oura and Google settings pointing at a closed local port, where the demo path still makes 0 calls and the pair (real user) tries and fails.

4. **Medium.** G16. (a) The batch path is a paid call (`_batchable`, `_submit`, Message Batch) and G16 runs `plan_due` with no `setup.batch`. Design 6 claims a demo user is never batched; a bug in `ai_on` use there passes G16. Fix: run the demo-user case with `batch=True` (as `test_worker_scale.py` `run(..., batch=True)` does) and assert 0 `plan_batch_requests` rows and 0 fake calls; pair with a real user that does get a batch row. (b) "Its own fixture: a user with 8 nights" is not enough for a plan: `no_plan_reason` skips when `usable_nights_last_28_days` < `min_usable_nights` or the usual-wake and fall-asleep medians are null, and a skip writes a `skipped` run and no plan, so "makes 1 rule plan" fails for the wrong reason. Fix: say G16 reuses `day_fixtures` and the `person` helper of `test_worker_scale.py`. (c) The re-plan step needs the copied plan's `bedtime_target_utc` later than `now` + 31 min (`_bedtime` stops re-plans after bedtime), and the copied plan must differ from a rule plan (its `engine.kind`, or compare ids), or "newest is a rule plan" proves nothing. State both in the fixture.

5. **Medium.** Design 4 loader, with no gate. "A missing file means the demo is off. A bad file also means off, with one warning line that names the line number and nothing else." G11 only toggles `Config.Demo` nil or set. Nothing runs the loader on a missing file, a bad line, an unknown key or kind (the allowlist), or a bad `version`. Fix: a test in `internal/demo` (`Load`): missing path gives nil and no error; a file with a bad line 3 gives an error naming `3` and not holding the line's text; a line with an extra key is refused; F's snapshot loads and has 8 nights. A `cmd/gateway` test (child process, as `runGateway`) that start with a bad `DEMO_SNAPSHOT` still serves `GET /healthz` and logs one warning line with no value.

6. **Medium.** Design 4 step 4 and G10: error paths and `busy_blocks` fields the plan leaves open. (a) `BusyBlockInput.Normalize` calls `validTZ`, but a `busy` line has only `start` and `end`. The real client fills `tz` from the user's zone (`gcal.go:166`). The plan does not say it, and G10 counts 3 blocks but never checks `tz` or `source_id`. Fix: G10 asserts all 3 have `tz` = `America/Toronto`, `source` `gcal`, and start/end = the fixture's + N days of wall clock. (b) Every night in F has `main_sleep_id` set. A night with null stays null (Invariants: a missing value stays null) and a `main_sleep_source_id` with no `sleep` row is a case the plan does not decide. Fix: F gets one more case (or F3): a night with null `main_sleep_id`, asserted null in the snapshot and in the demo user; and say what happens for a dangling id, with a gate that start answers 5xx and `users` is the same count before and after (the one transaction rolls back).

7. **Medium.** G10 versus round 2 gates #9 (decided "Applied"). #9 asked for the newest `daily_scores` of kind `sleep` and `readiness` to be on the shifted day with the fixture's scores. G10 asserts only `daily_scores` 16 and the newest `sleep_sessions` row and `nights` row. A Shift that drops a score, writes the wrong `day` for `daily_*`, or leaves `time_series.ts` and `busy_blocks` unshifted stays green. Fix: add to G10 the newest `daily_scores` rows of both kinds (day 2026-12-19+N, the fixture's `score`), the `time_series` timestamps (+N days of wall clock) and the `workouts` start.

8. **Medium.** Design 6, A6 and the Done-when ("How you slept", "In bed by"). The worker picks a demo user within a minute and "builds its nights again", but no gate runs the night build on a demo user's rows. If the rebuild writes different labels or flags than the copied `nights` (the heart-rate samples are left out of the snapshot), the page changes a minute after the click, and every gate stays green. Fix: a worker test that builds a demo-shaped user (sleep sessions and ring battery, copied `nights` rows), runs one night pass, and asserts the `nights` count 8 and the newest row's labels and flags equal the copied ones; or say in A6 that they may differ and what the page shows then.

9. **Medium.** G7. It passes with the pattern `demo/` (unanchored), which would also ignore the Go package `gateway/internal/demo/` and `web/src/.../demo` files, so the build's own files would never commit. G7 only checks the two ignored paths and README. Fix: add `git check-ignore -q gateway/internal/demo/shift.go` and `web/src/lib/demo.ts` exit 1.

10. **Low.** Gates that cannot be first-red, or whose reason is the schema. G8, G9 (the `is_demo` 400 half, which passes today by the unknown-field rule), G10, G13, G15 and G16 fail before PR B partly or wholly on "column `is_demo` does not exist" (SQLSTATE 42703), because the stubs list no migration; `AGENTS.md` wants a failure for missing behavior, not an unbuilt fixture. `TestConfigEnvCleared` also passes before the work and goes red only if the build forgets the list. `demoAvailable`, `demoStart`, `Config.Demo` and a test constructor for a server with a snapshot are not in the stubs list. Fix: say in Design 9 that 42703 counts as the missing behavior for these gates (schema is the feature), or add the 0011 files to the stubs and keep G8 as the only gate for the column; add the missing names to the stubs; say `TestConfigEnvCleared` is a guard, not a first-red gate.

11. **Low.** Fixture F, arithmetic. (a) `personal_info` has no `id` in F. `provider_documents` keeps only rows with `external_id IS NOT NULL`, and `writeDoc` takes `external_id` from `id`, so without an `id` the snapshot has 26 `oura_doc` lines, not 27. Fix: give it an `id` in F. (b) G3 forbids "a `heart_rate` metric" in the file. The string `heart_rate` is in every `sleep` doc (`heart_rate.items`, `lowest_heart_rate`), so a substring check can never pass. Fix: assert 0 `sample` lines with `"metric":"heart_rate"`. (c) "27 in 28 rows" and the other counts (45, 44, `daily_scores` 16, `workouts` 2, `time_series` 4) otherwise check out against `writeDoc`, `OuraDailyScore` and `provider_documents`.

12. **Low.** G14 "the user's row md5 is unchanged". Authorize and sync "set the connection active" and re-write, and the `connections` row has an `updated_at` trigger. The gate does not say which rows. It also does not check the sync bodies or that the re-write added nothing. Fix: name the tables (every table of the user except `connections`), assert `raw_payloads` 27, `busy_blocks` 3 after each call, and the sync answers' zero counts.

13. **Low.** G12 and G13 and the cascade. The plan's invariant is "clean-up uses that cascade", but G13's demo users are bare (no rows) and G12 only says "that user is gone". Fix: G12 asserts the expired user's `raw_payloads`, `sleep_sessions`, `api_tokens` and `connections` are 0 and the live users' rows are untouched.

14. **Low.** The cap under concurrency. Design 4 takes `pg_advisory_xact_lock` so that 19 live users plus two parallel starts gives one 200 and one 429. G12 starts one at a time, so a build without the lock passes. The hourly clean-up goroutine is also not gated. Fix: G12 fires 2 starts at 19 live users in parallel and asserts exactly one 200, one 429, 20 live users; and say the goroutine is gated only through `DeleteExpiredDemo` (G13), or take its interval as a parameter and test it.

15. **Low.** `make demo-snapshot`. `FROM`, `FORCE` and the relative path `../demo/snapshot.jsonl` (the recipe runs in `gateway/`) have no gate, and a wrong relative path writes health data outside the ignored `/demo/`. Fix: one `make -n demo-snapshot FROM=x FORCE=1` check for `--out ../demo/snapshot.jsonl --from-user x --force`, or move the default path into Go and gate it with G7's path.

SAME AS invariants #1 for my #6(a) (the `tz`; theirs adds that `Resource.Create` skips `Normalize()`, so G10 should also assert the `sample` rows' `source` is `oura`). SAME AS invariants #4 for my #6(b). SAME AS invariants #2 and scope #1 for my #12: the re-write is not a no-op for typed rows (the `updated_at` trigger moves), so G14's md5 cannot pass as written; if scope #1 is applied (wait only), G14 drops the md5 and asserts row counts and `updated_at` unchanged instead.

16. **Low.** Web. G17 tests `demoStart`, `demoAvailable` and `isConnected` only. "Try the demo shows only when available" (`Auth.tsx`) and the `OuraCard`/`GcalCard` use of `isConnected` have no test. Fix: put the show rule in `lib/demo.ts` (one function, tested) and have the cards call only `isConnected`; or accept the screens as hand-checked and say so.

Added after cross-check.

17. **Medium.** G3 and F (from invariants #3). `oura_doc` copies every non-sample type whole, so `tag`, `enhanced_tag`, `session` and `rest_mode_period` free text would reach the file, and F holds none, so G3's key-set and absence checks cannot catch it. Fix: F gets a `tag` document with a `comment` ("secret-tag-note"); G3 asserts the text is absent and `oura_doc` stays 27 (or the plan keeps those types and says why, then G3 asserts the text is present and the plan states the user accepted it).

18. **Low.** G9 and G11 (from invariants #6). The two demo routes need no token, yet neither gate says its request carries no `Authorization` header. Fix: G11's `GET /v1/demo` and `POST /v1/demo/start` calls use a client with an empty token, and the pair is the same call on a token route giving 401.

### scope

Round-2 scope findings marked Applied were checked in the rewritten plan. #1, #3, #4, #5, #7, #8 and #9 landed. Heart-rate samples are dropped, `ring_battery` is kept (the worker reads it, `runner.py` line 171), and `personal_info` loses `email`. #2, #6 and #10 are gone with the old design.

1. **Medium.** Design 5, Connect and Refresh. The user said "just add delay instead". The plan also re-writes that provider's snapshot rows through the writers on every Connect, Refresh and Sync, and "sets the connection active" (it already is, from Design 4 step 5). This needs `oura.WriteDocument` and `gcal.BusyBlock` for a second use, and gate G14 must then prove the re-write changes nothing (md5). Smallest fix: the demo branch waits `demoDelay` and answers the fixed body. No re-write and no connection change. `WriteDocument` and `BusyBlock` are then used only by start, and G14 loses the "md5 unchanged" part.

2. **Medium.** Design 6 and Goal bullet "Done when", the text "the user's choice 5". The user's choice 5 is only "Show copied advice only". "A later change to busy blocks or last night brings a rule re-plan" is the plan's own product rule, and it needs the whole adoption path in `_plan_person` (a `plan_runs` row written by hand, `DayInputs.demo`). Visitors cannot change busy blocks (A5: no editor), so the re-plan branch is reachable only through the API. Fix: either state this as an assumption in Assumptions, not as the user's choice, or cut it down to one rule: when the demo user's night has a copied `recommendations` row and no run, write the `ok` `plan_runs` row and never re-plan. That drops the third G16 bullet.

3. **Low.** Design 4 step 2 and G12: the cap of 20 live demo users (429 `demo_full`) is not in the user's words. The plan justifies it as a bound on a runaway page (A4). It adds an error code, a web error path and a gate. Fix: drop it, or list it under Assumptions as a decision the plan made. The hourly clean-up already limits the row count.

4. **Low.** Design 7, the hourly goroutine in `run()`, and the `DeleteExpiredDemo` call at each start. Both do the same delete. The user said "deleted later". Smallest fix: keep one. The start-time call alone leaves rows when nobody clicks, and the goroutine alone lets the cap in #3 fill up. If #3 is dropped, keep only the goroutine. If #3 stays, the start-time call is what the cap needs.

5. **Low.** Design 1, the `night` line kind and `main_sleep_source_id` mapping in Design 4 step 4. The worker rebuilds nights within a minute (A6), and the `plan` line is only for the page's tonight plan. The `night` lines exist so the page is full "at once". That is a user-visible reason and it holds, but the plan should say so in one line, because it adds a source-id to session-id mapping and a `Nights.Create` path. If the user accepts a one-minute wait for "How you slept", drop `night` lines and the mapping. Decision for the user, not a defect.

7. **Medium.** Added after cross-check (invariants #3). Design 1, `oura_doc` "every non-sample type". The page and the worker read only `sleep`, `daily_sleep`, `daily_readiness`, `workout` and `personal_info`. The other types (`tag`, `enhanced_tag`, `session`, `rest_mode_period` and the rest) are extra data in a file beside a public repo, with free text in some. Fix: snapshot only the types the page and worker read.

SAME AS invariants #2 for my #1 (the re-write is not a no-op: `ON CONFLICT DO UPDATE` moves `updated_at`, so removing the re-write fixes the gate too).
SAME AS gates #2 for my #3 (the cap makes G12 and G13 flaky across parallel packages; dropping the cap removes that). If the cap stays, take gates #2's fix.
DISPUTE gates #14: a parallel-start gate for the advisory lock is only needed if the cap (my #3) stays. Drop the cap and the lock and the gate together.
DISPUTE gates #15: a `make -n` check on `FROM`, `FORCE` and the path is Makefile-text testing beyond need. G7 already shows the ignored path; put the default path in Go if a gate is wanted.
DISPUTE invariants #5: a README and PR note about `make migrate` before the worker restarts is enough. A guarded column read in the worker is more than needed.
DISPUTE gates #8: a worker test that the night rebuild equals copied `nights` is beyond the task. State the possible difference in A6 instead.

6. **Low.** Design 9, PR split. PR B holds the migration, store, three API files, the exported `oura.WriteDocument`, `gcal.BusyBlock`, the worker, three web files and docs. It is one reviewable feature, but `oura.WriteDocument` and `gcal.BusyBlock` (exports from provider packages) are only needed if finding 1 is not applied. After finding 1 they stay private or are replaced by direct store calls (`RawPayloads.Append` and the typed writer), so there is less API surface.

## Decisions round 3

Invariants:

- #1 Applied. Checked: `Resource.Create` calls only `Args()`; `gcal.go` 166-167 sets `TZ` and calls `Normalize()`. Design 4 step 4 now sets `TZ` to the profile zone, `source` `oura` on samples, and calls `Normalize()` on every input. G10 asserts `tz`, `source` and the shifted times.
- #2 Applied (same as scope #1). Demo Connect, Refresh and Sync wait and answer a fixed body; they write nothing. G14 asserts counts and `updated_at` unchanged.
- #3 Applied. Checked `oura.DataTypes` (`types.go` 62-80): `tag`, `enhanced_tag`, `session` exist. The snapshot keeps only `demo.OuraTypes`; F gets a `tag` with "secret-tag-note"; G3 asserts it is absent. `daily_activity` is also kept, because the worker's night build reads it (see invariants #8).
- #4 Applied. Null `main_sleep_id` stays null; a dangling id fails the start and the transaction rolls back. G10 covers both; F's 2026-12-12 night has a null id.
- #5 Applied another way (scope's dispute). README and PR B's body say to run `make migrate` before restarting the worker. No guarded read in the worker.
- #6 Applied. The Bearer-token Invariants line names the two demo routes: the same exemption the user approved in Q2. The routes use `s.mux.HandleFunc`. G11 calls them with no `Authorization` header, paired with a 401 on `GET /v1/me`.
- #8 (a) Applied. A kept-type raw row with no `id` fails the snapshot, naming the type. F's `personal_info` has an `id`; F3 removes it and G4 expects the error. (b) Applied. Checked `read_inputs` (`runner.py` 151-171): it reads `daily_scores` of kind `activity`, which the snapshot lacked. Now `daily_activity` is kept and `labels.refs` (source row ids) is dropped. G18 is a worker test: a rebuild from the `demo.OuraTypes` rows equals the copied nights, except `refs`. A6 names the one leftover, `timezone_offset` across a daylight-saving change, which the page does not show.
- #7 Applied. The invariant now reads "deleted at the first clean-up after 24 h (at most 25 h while the gateway runs)". Design 4 says `expires_at` is advice for the page, not a token expiry.

Gates:

- #1 Applied. F2 moves both recommendations to 2026-12-19. G4 expects 52 lines, 0 `plan`.
- #2 Applied. The Gates intro now names the database for each gate. G12 uses `schedScratchDB`. G13 uses a per-package copy `scratchDB` in `internal/store`; `internal/demo` and `cmd/gateway` get the same copy.
- #3 Applied. The wrapped `DefaultTransport` passes the test server's host and counts every other host. Run 2 points every Oura and Google URL at the closed port `127.0.0.1:1`. The real-user pair there makes at least 1 counted call.
- #4 Applied. G16 runs with `batch=True` and asserts 0 `plan_batch_requests` for demo users; a real user gets 1. It uses `day_fixtures` and a copy of `person`. The copied plan is `engine.kind` "llm" with bedtime 3 h after `now`; the re-plan is "rules".
- #5 Applied another way. `runGateway` runs a child process until it exits, so it cannot serve `/healthz`. Loading is `loadDemo(path, log)` in `main.go`. G19 tests `demo.Load` (missing, bad line 3, extra key, unknown kind, version 2, a good file) and `loadDemo` (nil, one warning line, no value).
- #6 Applied (same as invariants #1 and #4). G10 asserts `busy_blocks` `tz`, `source` and times. A dangling id gives 500 with the `users` count unchanged.
- #7 Applied. G10 adds the newest `daily_scores` of kind `sleep` and `readiness`, the `workouts` starts and the `time_series` `ts`, all shifted by N.
- #8 Applied (see invariants #8 b): G18, in PR A.
- #9 Applied. `.gitignore` uses the anchored `/demo/`. G7 asserts `gateway/internal/demo/shift.go` and `web/src/lib/demo.ts` exit 1.
- #10 Applied. PR B's gate commit holds migration 0011 and `User.IsDemo`. The column is schema, and nothing writes true before `CreateDemo`, so the gates fail on assertions, not on 42703. G8 and `TestConfigEnvCleared` are named as guards. Added to the stubs: `DefaultPath`, `OuraTypes`, `Load`, `loadDemo`, `Config.Demo`, `demoAvailable`, `demoStart` and `newDemoServer`.
- #11 Applied. (a) F's `personal_info` has an `id`. (b) G3 asserts 0 `sample` lines with `"metric":"heart_rate"`, not a substring. The counts are now 53 lines and 35 `oura_doc`, with `daily_activity` added and `tag` left out.
- #12 Applied (same as scope #1). G14 no longer asserts md5. It asserts each table's row count, the newest `updated_at`, `nights.computed_at`, and the fixed bodies.
- #13 Applied. G12 asserts that the expired user's `raw_payloads`, `sleep_sessions`, `api_tokens` and `connections` are 0, and that the others' rows are unchanged.
- #14 Applied. G12 fires 2 parallel starts at 19 live users: exactly one 200, one 429, then 20 live. The hourly goroutine is gated only through G13.
- #15 Rejected (scope's dispute). Testing the Makefile text goes beyond need. The default `--out` is `demo.DefaultPath`, in Go, and G7 checks that path is ignored.
- #16 Applied. The cards call only `isConnected`. `demoAvailable` is false on any error (G17). The screens are hand-checked, as stated in G17.
- #17 Applied (same as invariants #3). The `tag` doc with "secret-tag-note" is in F. G3 asserts the text is absent and `oura_doc` is 35.
- #18 Applied (same as invariants #6). G11 sends no `Authorization` header, paired with a 401.

Scope:

- #1 Applied. The demo branch waits and answers a fixed body. No re-write, no connection change.
- #2 Rejected the cut-down; applied the wording. The re-plan rule is the user's pick, feature 4 "Plans update on changes" (now on the status line). Design 6 cites that, not choice 5. Adoption stays.
- #3 Rejected. The start route is public and writes about 2,000 rows a click, so a bound is cheap. A4 now states the cap as the plan's own decision.
- #4 Rejected. The start-time call keeps the cap counting only live users. The goroutine cleans up when nobody clicks. Design 7 says why each one exists.
- #5 Applied. The `night` lines stay. Design 1 says in one line why: "How you slept" is full at once, not a minute later.
- #6 Applied. `oura.WriteDocument` and `gcal.BusyBlock` are now used by start only. They stay exported because the typed writers and the gcal id form live in those packages, and a copy would drift.
- #7 Applied (same as invariants #3).

## PR B gate notes (2026-12-23)

Found while writing PR B's gates. None changes a behavior the plan asks for.

- **G14 pair, fixed.** The plan's pair says a real user's Oura *refresh* in run 2 "gets no 200". It cannot: a page run that fails answers 200 `{"refreshed":false}` today (`TestOuraRefreshFailedType`, plans/oura-fewer-calls.md). The gate calls refresh and then sync for that user, and asserts at least 1 counted outside call and no 200 on the sync (a failed sync answers 5xx). The demo half of G14 is as written.
- **G13 and G15 scratch helper.** They use PR A's shared `demotest.ScratchDB` (a test-only package), not a per-package copy: PR A made the helper shared on purpose. G15 also runs on a scratch database, so other packages' users never mix into `SyncRuns.Due`.
- **G16 fake.** The counting fake is `ClaudePlanner` on `batch_fakes.FakeBatchClient` (its `kind` is `claude`; `calls` counts direct calls, `created` counts batches), as `test_worker_scale.py` uses.
- **G19 pair.** `loadDemo` also gets a good file: a snapshot and no log line, so a stub that returns nil fails.
- First red, before the build (commit "gates"): G9-G12 and G14 fail on `POST /v1/demo/start` 404; G13 on `DeleteExpiredDemo = 0, want 1`; G15 on `CreateDemo: not built`; G16 on no rule plan (the demo user was batched) and no `ok` adoption row; G17 on `demoStart: not built` and `demoAvailable` false; G19 on `Load` nil for a good file and no warning line. G8 and `TestConfigEnvCleared` pass: they are guards (Design 9).

## Change 1 (2026-12-24): no Settings tab for demo users

_Status: frozen 2026-12-24 (rounds 4 and 5 decided), a plan change after the freeze. Risk: high (the plan's)._ It supersedes the Goal and Design 5 wherever they put Connect or "Connected." on a demo user's Settings page. Asked by the user, 2026-12-24, after a preview of PR B: "disable also the settings tab if you're in demo". Relayed by the top session, which saw that a demo user's Settings shows "Change password", "Password: Not set: use Forgot password on the sign-in page" and Oura/Google "Connect again", none of which a demo user can use.

### Design

Web only. The gateway, the worker and every route stay as they are.

`SCREENS` stays the same 9 (no new screen), so `onboarding_screens.test.ts`'s `SCREENS.length === 9` stays true and is not edited.

- **How the page knows.** `GET /v1/me` already answers `is_demo` (Design 3), and `App.tsx` already holds that `User` as `me`. No new call, no API change.
- **`src/lib/screens.ts`.** `chooseScreen` takes `me: { settings: unknown; is_demo?: boolean } | null`. The new branch sits after the onboarding check, so a demo user who has not finished onboarding still gets `"onboarding"`. A demo user whose hash is `#/settings` gets `"dashboard"`, so a typed or old `#/settings` link shows Today. The hash is left as is (no `history` rewrite); the bar marks Today as current, because `aria-current` follows `screen`, not the hash.
- **`topLinks`, final values.** New `export type TopLink = "today" | "settings" | "leave_demo"` and `topLinks(me: { is_demo?: boolean }): TopLink[]`, the top bar's links in order:
  - `is_demo === true`: `["today", "leave_demo"]`;
  - anything else (false or missing): `["today", "settings"]`, so a gateway before PR B still shows Settings.

  `"leave_demo"` stays in this list, not added by `App.tsx` on its own, so who sees the button is gated in `lib`.
- **`src/lib/demo.ts`.** New `leaveDemo(api: Pick<Api, "logout">, signedOut: () => void): Promise<void>`. It awaits `api.logout()` (`POST /v1/me/logout`, which revokes exactly the calling token; `api.ts` clears the token in `finally`), then calls `signedOut()` once. If `logout` rejects, `signedOut()` still runs once and `leaveDemo` resolves (defensive: the real `logout` never rejects). "Once" is from `leaveDemo`: with no stored token or a 401, `api.ts`'s `call` also runs `onLoggedOut` (the same `signedOut`), as Settings' logout does today; that is harmless. No comment change in `demo.ts` beyond adding `leaveDemo`.
- **`src/ui/App.tsx`.** The top bar draws `topLinks(me)`. `"today"` and `"settings"` are today's two links. `"leave_demo"` is a button "Leave demo"; its click is `leaveDemo(api, () => signedOut())`. The demo user's rows stay until clean-up (Design 7).
- **`Settings.tsx` unchanged.** A normal user's Settings is the same. `isConnected`'s demo branch is no longer reached by any screen. It stays: G17 is a frozen gate, and a gate is never relaxed or deleted (AGENTS.md, Tests first). The build adds one BACKLOG.md line under "Found while working": remove that branch and its G17 case if Settings stays hidden for demo users.
- **Callbacks.** The Oura and Google banner (`App.tsx` `showBanner`) needs `?oura=` or `?gcal=` from a callback. A demo user can no longer reach Connect, so no callback starts and no banner comes.
- **What the demo loses on the page.** The Goal line "Settings shows Oura and Google connected" and the demo's Connect buttons (they live only in Settings) are gone from the page. The routes still answer as Design 5 says, and Refresh on Today still waits about 1.5 s. This follows from the user's words; the pull request says it plainly.
- **Why "Leave demo".** Today the only way out is "Log out of this tab" on Settings. Without Settings a demo user could leave only by closing the tab. (A11.)
- **Docs, same pull request.**
  - `docs/architecture.md`, Web app, the Demo line: replace the `Settings.tsx` "Connected." sentence with: a demo user's top bar is `topLinks` (Today and "Leave demo", no Settings); `#/settings` shows Today; "Leave demo" is `leaveDemo`; `isConnected`'s demo branch is kept, but no screen reaches it.
  - `README.md`, Demo: "Oura and Google show as connected; their Connect and Refresh buttons wait about 1.5 s and call nothing outside" becomes: the demo has no Settings tab; Refresh waits about 1.5 s and calls nothing outside; "Leave demo" in the top bar signs out.

### Invariants this keeps

- The token stays only in `sessionStorage`: "Leave demo" is `leaveDemo`, which calls `api.logout()`, and that clears it whatever the gateway answers (proved by `api.test.ts`'s logout test). G20 checks the call.
- `POST /v1/me/logout` revokes exactly the calling token: no route changes, and G20 checks that `leaveDemo` calls `logout` once, before `signedOut`.
- No route, input or column changes, so the demo routes' no-token rule and `is_demo` "in no input" are unchanged.

### Gates

- **G20** `web/tests/demo.test.ts`, unit. The gate commit first adds stubs, so the file loads and each red is an assertion, not a missing import: `chooseScreen`'s wider `me` type, `TopLink`, `topLinks` returning `["today", "settings"]` (today's bar), and a `leaveDemo` that calls nothing. The test imports `TopLink` with `import type`, as line 6 does for `Connection`.
  - `chooseScreen` with a token, `settings.onboarding_step` "done" and hash `#/settings`: `"dashboard"` when `is_demo` is true (red); `"settings"` when `is_demo` is false or missing (guards). Hash `""` and `is_demo` true: `"dashboard"` (guard). `is_demo` true, `settings: {}` and hash `#/settings`: `"onboarding"` (guard: the demo branch stays after the onboarding check).
  - `topLinks({ is_demo: true })` deep-equals `["today", "leave_demo"]` (red); `topLinks({ is_demo: false })` and `topLinks({})` deep-equal `["today", "settings"]` (guards).
  - `leaveDemo` with a fake that records calls: `logout` once, then `signedOut` once, in that order (red). With a `logout` that rejects: `leaveDemo` resolves and `signedOut` runs once (red; defensive, the real `logout` never rejects).
  - First red: those 4 red cases fail on their assertions. The guard cases, G17 and `onboarding_screens.test.ts` (with `SCREENS.length === 9`) pass.
  - By hand, written in the pull request body: open the demo; no Settings link; `#/settings` shows Today; click "Leave demo"; the sign-in page shows and `sessionStorage` holds no token; a normal user still sees Settings. With `topLinks` and `leaveDemo` gated, this covers only that `App.tsx` draws them.

### Assumptions

- A11 A demo user needs a way out without Settings: "Leave demo" in the top bar, using the same logout call. The top session's assumption, not the user's words. The pull request names it as an addition the user did not ask for; dropping it is one entry in `topLinks` and its test.
- A12 "Disable" is read as "not shown": no Settings link at all, not a greyed-out one. A greyed link would still need the `#/settings` redirect.

## Review round 4 (Change 1)

Three lenses, cross-checked. Findings copied as written; SAME AS and DISPUTE marks kept next to their findings.

### invariants

1. **low** — Change 1, "Design" and "Invariants this keeps". The plan does not name the docs it changes. `docs/project.md` (Stack) says a change to the web app's screens updates `docs/architecture.md` in the same pull request, and `README.md` describes the demo. The demo user loses a screen and gains a "Leave demo" button, so both docs are out of date after the change. Fix: add a line to Design: "Update the web screens part of `docs/architecture.md` (and README's Demo section if it mentions Settings) in the same pull request."

SAME AS scope #2 (finding 1 above).

2. **low** — Change 1, "Design" (`chooseScreen`). A demo user's `#/settings` hash shows Today, but the hash stays `#/settings`. `App.tsx` line 108 and 111 set `aria-current` from `screen`, so the bar is right. The plan should still state that the hash is left as is, and that the Oura and Google callback banners (`App.tsx` line 74, `showBanner`) are not a concern: a demo user never starts a callback, because Connect calls nothing outside. Fix: one sentence in Design saying so. No code change.

3. **medium** — Change 1, "Invariants this keeps" and G20 last bullet. The plan claims "Leave demo" keeps two invariants: the token stays only in `sessionStorage`, and logout revokes exactly the calling token. Both rest on the button calling `api.logout()` then `signedOut()`, and the plan leaves that to a hand check. A button that only calls `signedOut()` would leave the token live on the gateway and break the claim unseen. Fix: move the two steps into a plain function in `web/src/lib/demo.ts` (for example `leaveDemo(api, signedOut)`) and gate it with a fake. SAME AS gates #2.

DISPUTE: none. The gates #1, #3, #4 and scope #1, #3, #4 are outside this lens.

No invariant is broken. Checked against the code:
- The token stays in `sessionStorage` only. `api.logout()` (`api.ts` lines 272-280) calls `clear()` in `finally` whatever the gateway answers.
- `POST /v1/me/logout` revokes the calling token only, and the plan changes no route.
- `is_demo` is optional in `User` (`api.ts` line 40), so "missing means a normal user" holds.
- The demo start sets `onboarding_step: "done"` (`gateway/internal/api/demo.go` line 119), so a demo user reaches the `settings` or `dashboard` branch, not onboarding.
- Logic goes in `src/lib/screens.ts` and the screen stays thin, as the Style web part asks.

### gates

1. **medium** G20, first-red run. `topLinks` does not exist yet. A named import of a missing export from `screens.ts` is a SyntaxError in Node ESM, so all of `web/tests/demo.test.ts` fails, the existing G17 tests included. That is a missing-import red, which AGENTS.md "Tests first" forbids. Fix: have the plan say the gate commit first adds a `topLinks` stub (returns `[]`), or that the G20 tests go in their own file or import `* as screens`. Then each failure is an assertion on the missing behavior.

2. **medium** (SAME AS scope #4, in part: scope asks only for a recorded hand check; this finding asks for a real test) G20, the "Leave demo" behavior has no gate. The plan says the top bar button is "checked by hand" and points to `api.test.ts`. That test covers `api.logout()`, not the button. Nothing fails if the button is missing, calls only `signedOut()` and skips `api.logout()`, or shows for a normal user. The rule that logout revokes the calling token is in the Invariants list, and the button can break it unseen. Fix: move the two steps into a plain function in `web/src/lib/demo.ts`, for example `leaveDemo(api, signedOut)`. Test it with a fake: `logout` is called once, then `signedOut` once, in that order, and `signedOut` still runs when `logout` rejects. `docs/project.md` already asks for logic in `lib/` and thin screens.

3. **low** G20, which cases already pass. As written, these assertions pass before the work: `settings` for `is_demo` false, `settings` for `is_demo` missing, and `topLinks` for a normal user (once a stub exists). The plan should say they are guards, as Design 9 does for G8. Only the `is_demo` true cases and `topLinks({ is_demo: true })` can fail first. Fix: name the red cases and the guard cases in the plan's first-red note.

4. **low** G20, an uncovered path. A demo user who has not finished onboarding must still get `"onboarding"`, and `#/settings` for a demo user must not skip that step. The plan names `onboarding_step` "done" only. Fix: add one case, `is_demo` true with `settings: {}` and hash `#/settings` gives `"onboarding"`. It passes today, so label it a guard. It stops the new demo branch from being placed before the onboarding check.

6. **low** (made visible by scope #1) If the plan takes scope #1's fix (`topLinks` returns `["today"]` for a demo user, and the button lives in `App.tsx`), the G20 `topLinks` assertion must change to `["today"]`, and finding 2's `leaveDemo` function is then the only place the button's behavior can be gated. Fix: whichever way scope #1 is decided, the plan states the final `topLinks` values once and G20 matches them. No dispute with scope #1 or #2; invariants #1 and #2 are docs and prose and raise no gate issue.

5. **low** G20, the numbers. The existing test in `web/tests/onboarding_screens.test.ts` asserts `SCREENS.length === 9`. Change 1 adds no screen, so this stays true. The plan should say that, so nobody changes `SCREENS` and edits that gate to match.

### scope

1. **medium** — Change 1, Design, `App.tsx` bullet and "Why Leave demo" (A11). The user asked only to disable the Settings tab for demo users. The plan adds a new top-bar control, "Leave demo", and a new `"leave_demo"` link kind. It also takes the logout step out of Settings and puts it in the top bar. A11 is logged as the top session's assumption, but a visible new button is a small product choice, and it grows `topLinks` from "hide one link" to "swap one link for an action". Smallest fix: either ask the user in the one message that is already going out, or keep A11 and say in the pull request that the button is an addition the user did not ask for and can drop. The only fallback is closing the tab, which clears `sessionStorage`. If the button stays, `topLinks` should return only `["today"]` for a demo user and `App.tsx` should add the button itself. That keeps UI actions out of the `lib` link list.

2. **medium** — Change 1, Design, "`Settings.tsx` unchanged". The plan does not list the doc updates its change makes false. AGENTS.md (Sessions, "Before ending") and `docs/project.md` require docs to move in the same pull request. `docs/architecture.md` line 29 says the Oura and Google cards in `Settings.tsx` say "Connected." by `isConnected` for `me.is_demo`. A demo user can no longer reach those cards, so the line is wrong. The README Demo section may describe Settings the same way, and `docs/architecture.md` (Web app) needs one line for the new top bar and hash redirect. Smallest fix: add a "Docs" bullet to Change 1 that names the architecture.md Demo line, the README Demo section and the Web app screens line. Say whether `isConnected`'s demo branch is described as unused or reachable.

3. **low** — Change 1, Design, "`isConnected`'s demo branch is now unused by the page, but it is kept". This leaves dead code and a gate (G17) that tests a path no screen reaches. The reason given (removing it would change G17) is weak: it is scope in the other direction. Smallest fix: keep it, since the edit is small and G17 stays valid. But log it in BACKLOG.md under "Found while working" as a dead branch to remove later, so it does not stay unmarked.

2a. SAME AS invariants #1 (the docs list). Mine also names the `isConnected` line in architecture.md line 29.

4a. SAME AS gates #2 (the Leave demo button has no gate). Gates' fix, a `leaveDemo(api, signedOut)` function in `lib/demo.ts`, is a small addition of about 5 lines. It is in scope only if finding 1 keeps the button. If the button is dropped, gates #2 falls away. Use it in place of my hand-check fix.

5. **low** — Cross-check, Design `chooseScreen`. DISPUTE gates #4 in part: the onboarding-first case is a guard on the order of two lines and costs one test line, so it is in scope. It must not turn into a new screen or a change to `SCREENS` (gates #5 is right). Invariants #2 (banner and hash sentence) adds only a sentence and no code, so it is fine, but it is not needed. The Oura and Google banner (`App.tsx` line 74) shows only on the dashboard, which a demo user can reach.

4. **low** — Change 1, Gates, G20 last bullet. The App.tsx behavior (a demo user gets no Settings link, and "Leave demo" calls `api.logout()` then `signedOut()`) is "checked by hand" with no recorded check. This is not scope, but the unchecked half is the half that grows. Smallest fix: state the hand check in the pull request body (open the demo, confirm no Settings link, click "Leave demo", confirm the sign-in screen and an empty `sessionStorage`).

## Decisions round 4

- invariants #1 Applied. Change 1 has a Docs bullet: the `docs/architecture.md` Demo line (line 29, the `isConnected` sentence) and README's Demo paragraph (line 148, "Oura and Google show as connected"). Checked: architecture.md has no separate screens or top-bar line, so the Demo line is the one; README line 91 is about everyone's Settings and stays true.
- scope #2, scope 2a: SAME AS invariants #1, decided there. The Docs bullet says the `isConnected` demo branch is kept but unreached.
- invariants #2 Applied. One Design bullet each: the hash stays `#/settings` and `aria-current` follows `screen` (checked, `App.tsx` lines 108 and 111); no banner, since a demo user can no longer reach Connect.
- invariants #3 Applied. New `leaveDemo(api, signedOut)` in `src/lib/demo.ts`, gated in G20 with a fake: once each, `logout` first, and `signedOut` still runs when `logout` rejects.
- gates #2, scope 4a: SAME AS invariants #3, decided there.
- gates #1 Applied. Checked: `topLinks` and `leaveDemo` do not exist, and a missing named export fails the whole ESM file at link time, G17 included. The gate commit adds stubs first.
- gates #3 Applied. G20 names its red and guard cases. The stub `topLinks` returns today's bar, so the normal-user cases are guards; the hash `""` demo case is a guard too (checked: `chooseScreen` gives `"dashboard"` for it today).
- gates #4 Applied. Guard added: `is_demo` true, `settings: {}`, `#/settings` gives `"onboarding"`.
- gates #6 Applied. Design states the final `topLinks` values once and G20 matches: `["today", "leave_demo"]` for a demo user, `["today", "settings"]` otherwise (see scope #1).
- gates #5 Applied. Design says `SCREENS` stays 9 and `onboarding_screens.test.ts` is not edited (checked, line 54).
- scope #1 Applied in part. Not Stop and ask: a small, reversible assumption, logged as A11 as the top session asked; it restores the one way out that hiding Settings removes, and the pull request names it as an addition the user can drop. Rejected moving the button out of `topLinks`: `App.tsx` would then hold its own untested `is_demo` check; in the list, G20 gates who sees it.
- scope #3 Applied another way. The branch stays, and the reason is now the rule: G17 is a frozen gate, never relaxed or deleted. The build adds the BACKLOG line.
- scope #5 Applied. The onboarding guard is one test line (gates #4); no screen and no `SCREENS` change. Invariants #2's sentence is kept: it is one line. Correction: the banner sits in the shell above both Today and Settings (`App.tsx` lines 116-125), not on the dashboard only; for a demo user that means Today only.
- scope #4 Applied. G20's last bullet lists the hand check for the pull request body. It now covers only that `App.tsx` draws `topLinks` and wires `leaveDemo`.
- Stop and ask: none.

## Review round 5 (Change 1)

Three fresh lenses, on Change 1 only, cross-checked. Every round 4 finding marked applied was found in Change 1. 0 high, 0 medium.

### invariants

Round 4 invariants #1, #2, #3 checked: all three landed in Change 1 (Docs bullet with the architecture.md Demo line and README Demo paragraph; hash and banner bullets; `leaveDemo` in `src/lib/demo.ts` with G20 cases). Gates #5 (`SCREENS` stays 9) and the onboarding-first guard also landed. No invariant is broken by Change 1.

SAME AS gates #3 (finding 1). SAME AS gates #2 (finding 2).

Cross-check, other lenses: gates #1 (`import type` for `TopLink`) is a gate matter, no invariant touched, no dispute; `demo.test.ts` line 6 already uses `import type`, so it holds. Scope #1 and #2 are prose and comment matters, no invariant touched, no dispute.

1. **low** — Change 1, Design (`leaveDemo`) and G20. The plan says `signedOut()` runs "once". With the real `api`, `logout` calls `call(..., {token: true})`, and `call` runs `o.onLoggedOut()` (`web/src/lib/api.ts` lines 220-223 and 242-245) when the token is missing or the gateway answers 401. `App.tsx` wires `onLoggedOut` to `signedOut`. So in those two cases the page's `signedOut` runs twice: once from `api`, once from `leaveDemo`. G20 uses a fake `api`, so it cannot see this. It breaks no invariant (`signedOut` only clears state and sets the hash, and Settings' Logout does the same today), but "once" is then true of `leaveDemo`, not of the page. Fix: in Design, say "once from `leaveDemo`; a 401 may also run it through `onLoggedOut`, as Settings' logout does today, and that is harmless". No code change.

2. **low** — Change 1, G20 rejecting-`logout` case. The real `api.logout` never rejects (`api.ts` lines 272-280 swallow the error and clear the token in `finally`). The case is defensive, which is fine, but the plan words it as if rejection happens. Fix: label the case "defensive: the real `logout` never rejects", so nobody later reads it as the token-clearing proof. The proof that the token is cleared is the existing `api.test.ts` logout test; name it in the Invariants bullet.

### gates

Round 4 findings marked applied were checked in Change 1: gates #1 (stubs first), #2 (`leaveDemo` gated), #3 (red and guard cases named), #4 (onboarding guard), #5 (`SCREENS` stays 9), #6 (final `topLinks` values stated once, G20 matches). All landed. The 4 red cases do fail on assertions against the stubs described.

Cross-check: no dispute with invariants or scope.

1. **low** G20, stub commit. The plan says the stub adds `TopLink` and `topLinks`, but not how the test imports the type. Node strips types and does not erase a plain `import { TopLink }`: it fails at link time, and the whole file, G17 included, goes red on a missing import. That is the red round 4 gates #1 wanted gone. Fix: add to G20 that `TopLink` is imported with `import type`, as `demo.test.ts` line 6 already does for `Connection`.

2. **low** G20, `leaveDemo` "logout rejects" case. The real `api.logout` (`api.ts` lines 272-280) catches every error, so it never rejects. The case gates a path the real API cannot take. It is still a fair guard for a future change. Fix: one sentence in G20 saying the case is defensive. Do not drop it. SAME AS invariants #2.

3. **low** G20, `signedOut` "once". `api.logout()` with no stored token calls `o.onLoggedOut()` inside `call` (`api.ts` lines 220-223). That is the same `signedOut` that `leaveDemo` then calls, so a real run can fire it twice. The fake-based gate cannot see this. It is harmless (a state reset), so no gate is needed. Fix: do not claim "once" end to end in the pull request. The claim holds only for `leaveDemo` itself. SAME AS invariants #1.

### scope

Round 4 decisions checked against Change 1. All landed: Docs bullet (architecture.md line 29 and README line 148), hash and banner bullets, `leaveDemo` in `lib/demo.ts` with G20 cases, stubs first, red and guard cases named, onboarding guard, `SCREENS` stays 9, BACKLOG line for the `isConnected` branch, hand check for the PR body. Confirmed in code: `screens.ts` and `demo.ts` have none of the new exports yet (as a draft should), `isConnected` is used only by `Settings.tsx` lines 132 and 177.

1. **low** - Change 1, Design, "What the demo loses on the page". The plan's earlier text (Goal, Design 5, and G17's reason for `isConnected`) still says a demo user's Settings shows Oura and Google as connected. Change 1 does not say those earlier lines are superseded, and the Docs bullet covers only architecture.md and README. A builder who follows Design 5 could re-add Settings pieces. Smallest fix: one line in Change 1 saying it supersedes Goal and Design 5 wherever they put Connect or "Connected." on a demo user's Settings page.

2. **low** - Change 1, Docs bullet. The architecture.md text replaces the "Connected." sentence but the plan does not say to keep the `isConnected` comment in `web/src/lib/demo.ts` (lines 17-19, "its Connect and Sync call nothing outside") true. That comment now describes a path no screen reaches. Smallest fix: the plan's BACKLOG line already marks it dead; add "no code comment change" to say it stays as is, so the build does not touch `demo.ts` beyond `leaveDemo`.

Cross-check (read invariants and gates files). No new finding. No DISPUTE: invariants #1-#2 and gates #1-#3 are wording or test-label fixes, each one line, in scope. The rejecting-logout case stays (defensive, not dropped), which keeps the scope small.

SAME AS invariants #1 and gates #3 (the "once" claim holds for `leaveDemo`, not the page): no scope impact. Not mine: no finding to mark.

No scope finding on A11 ("Leave demo"). Round 4 decided it as a small reversible assumption, named in the PR as droppable, and G20 gates it. It is the one part bigger than the user's words; it needs no new route, column or dependency.

## Decisions round 5

Checked against `web/src/lib/api.ts` lines 213-280 and `web/tests/demo.test.ts` line 6.

- invariants #1 (SAME AS gates #3) **Applied.** True: with no stored token or a 401, `call` runs `onLoggedOut` (the page's `signedOut`), then `leaveDemo` runs it again. Harmless (a state reset), the same as Settings' logout today. Design now says "once from `leaveDemo`"; the PR claims no more than that.
- invariants #2 (SAME AS gates #2) **Applied.** True: the real `logout` catches every error. G20 labels the rejecting case defensive; the Invariants bullet names `api.test.ts`'s logout test as the proof that the token is cleared.
- gates #1 **Applied.** G20 imports `TopLink` with `import type`, as line 6 does for `Connection`.
- scope #1 **Applied.** Change 1 says it supersedes the Goal and Design 5 wherever they put Connect or "Connected." on a demo user's Settings page.
- scope #2 **Applied.** No comment change in `demo.ts` beyond adding `leaveDemo`; the BACKLOG line covers the dead branch and its comment.

No high or medium in round 5: the grading loop stops. Change 1 is frozen.

## Change 1 gate notes (2026-12-24)

- First red (gates commit, with stubs): 3 G17 tests pass; 4 G20 tests fail, each on its red assertion: `chooseScreen` demo `#/settings` gives `'settings'`, want `'dashboard'` (line 91); `topLinks({is_demo:true})` gives `['today','settings']` (line 99); `leaveDemo` call list `[]`, want `['logout','signedOut']`; rejecting `logout` gives `signedOut` 0 times, want 1. The guards sit before each red assertion in their test, so they ran and passed. `onboarding_screens.test.ts` 5 of 5 pass. `tsc` 0.
