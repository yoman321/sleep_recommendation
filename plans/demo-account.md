# demo-account

_Status: draft 2026-12-20. Risk: high._ Asked by the user, 2026-12-20: "build a demo account for me, there should already be data for me myself as the demo person right?" Asked where the data should come from, they chose "A copy of my real data", after being told this puts their health data in a second place Claude signs in to. Decided by the user, 2026-12-20: the password, "You set it in .env" (Design 4); a second run, "Update in place" (Design 3); 2026-12-21, `ai_advice` copied as is, "Keep as is" (Q1). Replaces the parked fake-data draft (0796802).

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

- **Q1 (money: a no-paid-call guard). Decided by the user, 2026-12-21: "Keep as is".** `settings.ai_advice` is copied unchanged (plus `demo: true`). No model call can happen: every demo target hard-sets `PLANNER=none`, and no other command points at the demo database. Forcing it false would hide the copied advice and make the worker replace tonight's real plan with a rule plan.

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

### Cross-check

9. **Medium** — The run-table copy is a cost center, seen by the other lenses. invariants #2 (identity ids need `OVERRIDING SYSTEM VALUE` and `setval`), invariants #3 and gates #5 (NULL-safe dedupe, equal-row collapse) and gates #6 (`workout_links` re-fetch case) each add rules or gates only because `raw_payloads`, `sync_runs`, `label_runs`, `plan_runs` and the id mapping are copied. SAME AS invariants #2 and #3 in effect: they back my #1 and #3. Smallest fix: drop `raw_payloads` (#1). For the three run tables, copy only if the worker pass needs them (#2). With delete-and-reinsert (#3), the identity sequence, dedupe and mapping findings go away. If the plan keeps its design, those findings must be fixed as written.

DISPUTE gates #1: G10 (a worker test) is the right proof of Design 4's claim, but if the plan adopts #2 and drops the run tables, G10's scope must be re-stated; do not add it on top of the full 14-table copy without trimming. Not wrong, only sized to the final table set.

DISPUTE gates #3: a `cmd/gateway` test for `runDemo` goes beyond need. `runDemo` is a thin wire. Cheaper: drop `OpenReadOnly` (#5) so the only read-only guard is `beginSource`, which G2 and G9 already reach through `RunDemo`.

DISPUTE invariants #9: adding invariants to `docs/project.md` is fine, but keep it to one line ("the demo target name ends in `_demo`; the source is read only"). A longer list is doc scope beyond the task.
