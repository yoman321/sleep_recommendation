# demo-account

_Status: draft 2026-12-20. Risk: high._ Asked by the user, 2026-12-20: "build a demo account for me, there should already be data for me myself as the demo person right?" Asked where the data should come from, they chose "A copy of my real data", after being told this puts their health data in a second place Claude signs in to. Decided by the user, 2026-12-20: the password, "You set it in .env" (Design 4); a second run, "Update in place" (Design 3). Replaces the parked fake-data draft (0796802).

## Goal

1. **Claude cannot check the page after sign-in.** It may sign in only to a test account. None exists, and the real account must stay the person's own.
2. **A demo with made-up data shows nothing real.** The person wants their own nights and plans, kept current by the real system.
3. **The real database must not change.** A copy reads `sleep_planner`; a bug must not be able to write to it.
4. **Secrets must not travel.** API tokens, logins, mail codes and OAuth tokens stay in `sleep_planner` only.

**Done when** after the README steps (`make demo`, `make demo-run`, `make demo-web`), Claude signs in on `http://localhost:5174` with `DEMO_EMAIL` and the password the user typed in chat, and sees what the real page showed at copy time: the greeting with the person's name; the Tonight card with "In bed by HH:MM" for tonight (not "Your first plan is on its way"); "Today, before bed"; "How you slept" with the same 7 numbers (asleep, deep, REM, efficiency, lowest heart rate, sleep score, readiness). No paid call, no new dependency, no write to `sleep_planner` (G2, G4).

## Design

### 1. Where: own database, own gateway and page

`DEMO_DATABASE_URL` (`.env.example`, default `.../sleep_planner_demo`), made once by hand (`createdb`; README). Make targets:

- `make demo`: fails if `DEMO_DATABASE_URL` is empty or equals `DATABASE_URL`. Then `gateway migrate` on the demo URL; `gateway demo copy --email "$(DEMO_EMAIL)" [--from-user $(FROM)]` with `DEMO_SOURCE_URL="$(DATABASE_URL)" DATABASE_URL="$(DEMO_DATABASE_URL)"`; then `sleepworker once` on the demo URL with `PLANNER=none PLAN_AT_LOCAL=00:00`. Lines that hold a URL start with `@`, so make never echoes a database password.
- `make demo-run`: the gateway with `HTTP_ADDR=127.0.0.1:8081 CORS_ORIGINS=http://localhost:5174` and blank `WEB_APP_URL TOKEN_ENC_KEY OURA_CLIENT_ID OURA_CLIENT_SECRET GCAL_CLIENT_ID GCAL_CLIENT_SECRET SMTP_HOST`, `MIGRATE_ON_START=false`. `run()` then starts no scheduler and sends no mail; the page's Oura refresh gets 503 and `oneRefresh` gives `false`. Login needs no SMTP (`authLogin`).
- `make demo-web`: `VITE_API_URL=http://127.0.0.1:8081 node_modules/.bin/vite --port 5174 --strictPort` (both flags in `web/node_modules/vite/dist/node/cli.js`).

Settings go inline in the recipe, as `test-full` does: a shell `VAR=` before `make` loses to `.env` (`docs/gotchas.md`).

### 2. Source: read only, enforced twice

- **`db.OpenReadOnly(ctx, url)`** (new, `db.go`): `Open`'s config plus `cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"`, so every statement on it runs read only. `Open` and it share one config helper.
- **`demo.beginSource`**: `pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})` (`tx.go`, v5.13.0): `BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY`. One snapshot for every table, while the real gateway and worker keep writing. Never committed: rolled back at the end.
- Reads only use `COPY (SELECT ...) TO STDOUT` through `tx.Conn().PgConn().CopyTo` (`pgconn.go`), allowed in a read-only transaction.
- Source user: `--from-user <id>`; empty → the source must hold exactly 1 user, else error `source has N users; pass FROM=<id> (make admin ARGS='user list')`. Unknown id → error. The id goes into SQL only as `uuid.Parse(...).String()`.

### 3. Copy: two pools, one target transaction, update in place

`demo.Copy(ctx, target *pgxpool.Pool, source *pgxpool.Pool, opt Options{FromUser, Email, Password}) (userID string, err error)`, new package `internal/demo`. Before any write it refuses when: `DatabaseOK(current_database())` is false on the target (name must end in `_demo`, longer than `_demo`; `sleep_planner` and `sleep_planner_test` fail); both databases have the same name; their `schema_migrations` version lists differ (error names both newest versions: "run make migrate"); `store.DemoLoginInput{Email, Password}.Normalize()` fails (`validEmail`, `validPassword`: empty or under 10 characters refused).

All target writes run in one `pgx.BeginFunc` on the target, under `pg_advisory_xact_lock` on a fixed key (two runs at once wait). Any error rolls all back. `store.NewTx(pool, tx) *Store` (new, one line over `newStore`) lets it use `Logins` and `APITokens` in that transaction.

Per table: source rows stream through an `io.Pipe` (`CopyTo` in a goroutine, `CopyFrom` on `tx.Conn().PgConn()`, text format: exact for jsonb, arrays, bytea, nulls and UTC timestamptz) into `CREATE TEMP TABLE demo_<t> (LIKE <t>) ON COMMIT DROP`, then one `INSERT ... SELECT` into the real table. Explicit column lists in a Go table; G3 checks them against the schema. Ids and `created_at` are kept (the newest `recommendations` row is the plan, by `created_at`). The user id is kept: another database, so nothing clashes.

| Table | Rule |
|---|---|
| `users` | upsert on `id`; `settings` = source `|| {"demo": true}` (Q1). Refuse if a target row with that id lacks `settings.demo` true. |
| `sleep_sessions`, `workouts`, `busy_blocks`, `daily_scores`, `manual_logs` | upsert on `(user_id, source, source_id)`, demo row id kept |
| `time_series` | upsert on its key |
| `workout_links` | rows whose linked workout is the user's; ids mapped to demo ids through the workouts' natural key; upsert on `linked_workout_id` |
| `nights` | upsert on `(user_id, day)`; `main_sleep_id` mapped to the demo id the same way |
| `recommendations` | insert if the id is missing (`ON CONFLICT (id) DO NOTHING`), never updated |
| `raw_payloads`, `sync_runs`, `label_runs`, `plan_runs` | identity ids: insert, in source id order, rows no demo row matches on every column but `id` (`raw_payloads`: but `id` and `body`; `content_hash` stands for it). Never UPDATE. |
| `connections`, `oauth_states`, `api_tokens`, `user_logins`, `auth_emails`, `plan_batch_requests` | never copied |

Every upsert has `WHERE (cols) IS DISTINCT FROM (EXCLUDED.cols)`, as the worker's nights write: an unchanged row is not touched, so `updated_at` stays. The natural-key mapping is needed because a real row deleted and fetched again gets a new id: an upsert on `id` would break the unique key and stop every later run (G6). Rows gone from the real data stay (the user's choice).

Then: `Logins.SetEmail` (`ErrEmailTaken`: the email belongs to another user → refuse) and `Logins.SetPassword` with `auth.HashPassword`: each run sets the current `DEMO_PASSWORD`. Then the active marker: an `api_tokens` row named `demo-seed` with the hash of an `auth.NewAPIToken()` whose token is thrown away; made if missing, else `last_used_at = now()`. The worker plans only users with a token used in 14 days (`runner.ACTIVE_SQL`).

No `connections`: the page shows "connected" only with `has_tokens` (`Settings.tsx`), so a token-less copy would look the same; and with none, `runner._morning_ready` is true.

### 4. Tonight's plan: copied as is, no time shift

The real system keeps the data current; each `make demo` copies it again. A copied tonight plan (night = today + 1 in the person's zone) is the current plan. The worker pass makes none over it: `PLANNER=none` gives `replans` true, but the replan hash (busy blocks, last night) is the source's, so `due_night` returns none (Q1 changes this). With no copied plan for tonight (before the real one exists), the pass makes a rule plan: `PLAN_AT_LOCAL=00:00` makes it due at any hour. A later run copies the real plan; its later `created_at` makes it current; the demo plan stays, never overwritten.

### 5. Password and CLI

The user puts `DEMO_PASSWORD` in `.env` (`.env.example`: an empty line and a comment only; `DEMO_EMAIL=demo@example.com`, a reserved domain). Claude cannot read `.env`; the user types the password in chat (README). The password is read only from the environment, never a flag (`ps` shows flags), never printed or logged.

`main.go` sends `demo` to a new `runDemo`: `loadConfig` (target = `DATABASE_URL`), `DEMO_SOURCE_URL` required, `db.Open` and `db.OpenReadOnly`, slog discarded as `runCLI` does, then `cli.RunDemo(ctx, target, source, args, os.Getenv("DEMO_PASSWORD"), stdout)`: `demo copy` with `--from-user`, `--email`; prints only the user id and a newline. `DEMO_SOURCE_URL` and `DEMO_PASSWORD` join `configEnv` in `main_test.go`. Usage strings name `demo copy`.

Docs: README (createdb, `.env` lines, the three targets, "type the password in chat"); `docs/project.md` Commands and Databases (`sleep_planner_demo`; `make demo` reads `sleep_planner`, approved 2026-12-20); `docs/architecture.md` Gateway (the copy).

## Invariants this keeps

- UTC and null: both sessions UTC; text COPY is exact for `timestamptz` and `\N`.
- Upserts on `(user_id, source, source_id)` and nights on `(user_id, day)`; a second run changes nothing (G5).
- Plans never overwritten (insert only); no model call (`PLANNER=none`).
- `raw_payloads` append-only: insert only. `busy_blocks` has only start, end, `tz`.
- OAuth tokens, API tokens, logins, mail codes, batch `custom_id`s never copied.
- Passwords PBKDF2 (`auth.HashPassword`), email lowercase; neither printed nor logged.
- 14-day active rule: the marker is stamped each run.
- `127.0.0.1` only, demo gateway too; its CORS origin is local (`loadCORSOrigins`). Token in `sessionStorage` only, `/v1/auth/` routes, user cascade: unchanged.

## Gates

Scratch databases per test, made from `TEST_DATABASE_URL` like `schedScratchDB`: source `sleep_planner_test_<hex>_src`, target `sleep_planner_test_<hex>_demo`, both migrated, dropped at the end. Never `sleep_planner`. Fixture F in the source: user S (settings `{"onboarding_step":"done","ai_advice":true}`) with sleep_sessions 3, workouts 2, workout_links 1, busy_blocks 2, daily_scores 4, manual_logs 2, time_series 5, raw_payloads 4 (one document in 2 versions; one with null `external_id`), nights 3 (with `main_sleep_id`), recommendations 2 (same night), sync_runs 1, label_runs 1, plan_runs 2; and connections 1 (both `*_enc` set), oauth_states 1, api_tokens 1, user_logins 1, auth_emails 1, plan_batch_requests 1. Control user C: 1 sleep session, 1 raw payload. Password `demo-pass-<random>`.

- **G1** `internal/demo/guard_test.go`, unit: `DatabaseOK` true for `sleep_planner_demo`, `sleep_planner_test_ab12_demo`; false for `sleep_planner`, `sleep_planner_test`, `sleep_planner_demo_old`, `demo`, `_demo`, `""`.
- **G2** `internal/demo/copy_test.go`, database: on `db.OpenReadOnly`, `INSERT INTO users DEFAULT VALUES` fails with SQLSTATE `25006`; inside `beginSource` the same; source `users` count 2 before and after.
- **G3** same file, database: the 21 base tables in `public` = 14 copied + 6 never copied + `schema_migrations`; for each copied table, its column list equals `information_schema.columns`.
- **G4** same file: after one `Copy` (S): target counts for S equal F's for the 14 tables (1, 3, 2, 1, 2, 4, 2, 5, 4, 3, 2, 1, 1, 2); connections 0, oauth_states 0, auth_emails 0, plan_batch_requests 0; api_tokens 1 (`demo-seed`, hash ≠ source's); user_logins 1 (demo email, `password_iter` 600000); rows for C 0; `settings.demo` true, other keys equal; recommendations' `created_at` and nights' `main_sleep_id` equal the source's. Source: md5 of every row of all 21 tables equal before and after.
- **G5** same file: run 2 → every count equal; md5 of all rows of the 14 tables equal to run 1; `raw_payloads` max id equal. Then in the source add 1 sleep session, 1 raw version, 1 recommendation (later `created_at`), change 1 daily score, delete 1 busy block; run 3 → sleep_sessions 4, raw_payloads 5, recommendations 3, busy_blocks 2, the score is the new one, the 4 old raw rows and 2 old recommendations unchanged (md5).
- **G6** same file: in the source, delete a sleep session a night points to and make it again (same `source_id`, new id; night points to it); run → no error, demo sleep_sessions 3, that night's `main_sleep_id` = the demo row's id.
- **G7** same file, refusals; each returns an error and leaves target md5 of all tables equal: target not ending `_demo`; target migrated only to 0009 (`migrationsUpTo`-style copy); no `--from-user` with 2 source users; unknown `--from-user`; password `""` and 9 characters; demo email on a target user without `settings.demo`; a target user with S's id without `settings.demo`.
- **G8** `internal/api/demo_login_test.go`, database: after `Copy`, a server on the target (`NewServerWithConfig`, empty Config): `POST /v1/auth/login` demo email + password → 200 with a token; wrong password → 401; S's own source email → 401. Copy again with a new password → old 401, new 200.
- **G9** `internal/cli/demo_test.go`, database: `RunDemo` `demo copy --from-user S --email E` → stdout exactly S + `\n`; stdout and any error text never hold the password. Password empty → error, stdout empty, target users 0.

## Assumptions

- A1 One source user, or `FROM=<id>`.
- A2 `display_name` kept: the page greets by it.
- A3 Settings shows Oura and Google not connected on the demo page.
- A4 Changes made on the demo page stay unless the next copy writes the same key.
- A5 `DEMO_PASSWORD` reaches every make child, as all `.env` values do; only `demo copy` reads it.
- A6 The Postgres role can `CREATE DATABASE` (the scheduler gates already need it).

## Out of scope (BACKLOG)

A demo worker loop; deleting the demo user (`dropdb` by hand); shifting dates; demo Oura or Google; more than one demo user.

## Open questions

- **Q1 (money: a no-paid-call guard).** The brief set `settings.ai_advice` false on the demo user. The code says that hides the copied plan's advice on the page (`adviceShown`, `settings.ts`). It also changes the replan hash (`read_day_inputs`), so the worker pass replaces tonight's real plan with a rule plan. Recommended: copy `ai_advice` as is. No call can happen: every demo target hard-sets `PLANNER=none`, and no other command points at the demo database. Other choice: force false, and accept a demo page without advice.
