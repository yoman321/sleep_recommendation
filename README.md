# Sleep planner

Tells busy people when to wind down, stop training and cut caffeine tonight, based on tomorrow's calendar, today's training load and their own sleep history. Data comes from Oura, Whoop and a work calendar; the plan goes back into the person's calendar.

The full design is in the project's architecture doc ("Sleep planner: system architecture"). Two services share one Postgres database: a **Go gateway** that talks to the outside world, and a **Python worker** that labels nights, decides plans and explains them.

**What exists today:** the Postgres schema, the Go gateway's basic CRUD API over every core table, connecting an Oura account through OAuth (tokens stored sealed), and an Oura sync of all 19 Oura data types, by hand, by itself once each morning before the plan, and in a short run when the page opens (see "Oura sync runs by itself" below). Sleep, workouts and the three daily scores also land in typed tables; every Oura document lands in `raw_payloads`; heart rate and ring battery land in `time_series`. The by-hand sync has run against a real ring; the scheduler only against a fake Oura so far. The Python worker builds one `nights` row per night (see "The worker builds nights" below). It also makes one rule plan for tonight per person (see "The worker makes tonight's plan"). A web app in `web/` (see "The web app" below) signs people in, walks a new person through setup, and shows what to do right now and why, tonight's plan, today's workouts and naps against tonight's bedtime, and how last night went. Settings connects Oura and Google Calendar. Not yet: webhooks and a real LLM. See [handoff.md](handoff.md) for what comes next.

## Layout

```
AGENTS.md                 rules for coding agents (CLAUDE.md imports it)
LICENSE                   MIT license
.github/workflows/ci.yml  the check every pull request must pass: tests, vet, lint, build
BACKLOG.md                work not yet started
handoff.md                where the work stands, next step
plans/                    one spec per feature (made by plan sessions)
docs/gotchas.md           known issues, symptom → fix
data/research/            published sleep findings as CSV, for the recommendation engine
db/migrations/            SQL migrations shared by the gateway and the worker (the gateway runs them)
gateway/                  Go service
  cmd/gateway/            entry point: serve, or `migrate` / `migrate down`
  internal/api/           HTTP routes, JSON errors, request logging
  internal/store/         table specs, models, input validation, generic CRUD
  internal/auth/          token sealing (AES-256-GCM), OAuth state, PKCE and code exchange
  internal/providers/oura/ Oura client (paging, retries, refresh), the table of 19 data types, the sync, the scheduler (a morning run once last night is in, an 18:00 run, and a short run on page open)
  internal/normalize/     pure maps from provider documents to store inputs
  internal/db/            Postgres pool (UTC everywhere) and the migration runner
  Dockerfile
deploy/compose.yaml       Postgres + gateway for local use
deploy/ec2/               the public stack on one EC2 machine: compose, Caddy, the AWS script, backups, and the guides
deploy/homeserver/        the older homeserver stack, replaced by deploy/ec2/
scripts/smoke.sh          curl walkthrough of every endpoint
web/                      the web app (plans/web-app.md): Vite, React, TypeScript
  src/lib/                API client, time and plan logic (tested under node --test)
  src/ui/                 the screens: sign-in, setup, dashboard, settings
  scripts/lint.ts         the web part of make lint
mobile/                   the phone app (plans/mobile-app.md): Expo, React Native, TypeScript; imports web/src/lib
  src/lib/                phone-only logic (tested under node --test)
  src/ui/                 the screens: sign-in, setup, dashboard, settings, privacy
  scripts/lint.ts         the phone part of make lint
worker/                   Python worker (plans/oura-nights.md): sleepworker package, tests, requirements.txt
```

## Run it locally

You need Go 1.25+ and either Docker or a local Postgres 16.

```bash
cp .env.example .env
```

**With Docker (Postgres in a container, gateway on your machine):**

```bash
make db-up
```

```bash
make migrate
```

```bash
make run
```

**Everything in Docker:** `make up` builds the gateway image and starts both containers; the gateway applies migrations on start. `make down` stops them, keeping data.

**With a Homebrew Postgres instead:** create a database (`createdb sleep_planner`), set `DATABASE_URL` in `.env` to point at it (for example `postgres://localhost:5432/sleep_planner?sslmode=disable`), and `TEST_DATABASE_URL` at a second one (`createdb sleep_planner_test`) so tests never share a database with real Oura data, then `make migrate` and `make run`.

**The Python worker** needs Python 3.12 or newer. `make setup` (or `make worker-setup`) makes `worker/.venv` and installs `worker/requirements.txt` from wheels only (`--only-binary=:all:`): psycopg, pandas and pytest, each pinned. The worker never runs migrations; the gateway does.

Then check it:

```bash
curl -s localhost:8080/healthz
```

```bash
make smoke
```

**`TOKEN_ENC_KEY`** is the key that seals OAuth tokens before they are stored. Make one with `openssl rand -base64 32` and put it in `.env`. It must be base64 of exactly 32 bytes, or the gateway stops at start with an error naming the var. Leave it empty if you don't need provider connections yet: the gateway still starts.

**Oura.** Register an app at `https://developer.ouraring.com/applications` with redirect URI `http://localhost:8080/v1/oauth/oura/callback`. Put `OURA_CLIENT_ID` and `OURA_CLIENT_SECRET` in `.env`, next to `TOKEN_ENC_KEY`. `OURA_REDIRECT_URL`, `OURA_AUTH_URL` and `OURA_API_URL` have working defaults (see `.env.example`). `OURA_USE_SANDBOX=true` makes the Oura client read Oura's sample data (`/v2/sandbox/usercollection/...`) instead of the person's own; the default is `false`. If the id, the secret or the key is missing, the gateway still starts, and the Oura routes answer 503 `not_configured`.

**Google Calendar** (busy times only). In Google Cloud: make a project, turn on the Google Calendar API, set up the OAuth consent screen (user type External, add yourself as a test user, add the scope `https://www.googleapis.com/auth/calendar.freebusy`), then make an OAuth client of type "Web application" with redirect URI `http://localhost:8080/v1/oauth/gcal/callback` (Google allows plain http only for `localhost`, so use that, not `127.0.0.1`). Put `GCAL_CLIENT_ID` and `GCAL_CLIENT_SECRET` in `.env`. The others have working defaults (see `.env.example`): `GCAL_REDIRECT_URL`; `GCAL_AUTH_URL`, `GCAL_TOKEN_URL` and `GCAL_API_URL`, each a full URL because Google puts its allow page, token endpoint and API on three hosts; `GCAL_SCHEDULER=off` stops the 15-minute sync loop. Missing id, secret or `TOKEN_ENC_KEY`: the gcal routes answer 503 `not_configured`. While the consent screen is in "Testing", Google ends the connection every 7 days; connect again when the app asks.

**The web app** needs Node 25 or newer (it runs the `.ts` tests and lint as they are). `make web-setup` installs `web/package-lock.json` (`make setup` calls it). Then, with the gateway running:

1. In `.env`, set `CORS_ORIGINS=http://localhost:5173` and `WEB_APP_URL=http://localhost:5173`, and restart the gateway.
2. `make web-dev` serves the page on `http://localhost:5173`. `VITE_API_URL` picks the gateway (default `http://127.0.0.1:8080`); it must be on `localhost`, `127.0.0.1` or `[::1]`.

The top card, "Right now", shows one thing to do, the reasons behind it under "Why now", and the day in order: wake, coffee, lunch, last caffeine, workouts, wind-down, bed (`plans/day-plan.md` phase 3). After midnight it keeps last night's plan until that plan's bedtime.

The page shows only what can change sleep (`plans/sleep-focus-page.md`): no steps, calories, activity score or heart-rate chart. "Today, before bed" judges today's workouts and naps against tonight's plan: a hard workout that ended past the workout cutoff, and a nap that ended less than 7 hours before bed, get a warning; the rest get a calm line. Before last night's bedtime it judges nothing yet. "How you slept" keeps the 7 sleep stats and adds bed and wake against usual, what was far from usual (the worker's own recap rules, including readiness and this morning's rested rating), and sleep debt over the last 7 nights: shortfalls added up, with extra sleep on its own line, never subtracted. It reads the nights list (29 nights) and the manual logs (rested ratings only; notes are dropped and never shown).

Settings has a Google Calendar card; after Google's allow page the gateway sends the browser back with `?gcal=<word>` and the page shows a banner.

The page keeps its token in the tab's `sessionStorage` only: closing the tab signs out. `make build` also builds `web/dist`. The dev server does not reload by itself inside a Claude session (`docs/gotchas.md`).

**The page and the API on one address** (`plans/public-web.md`). The gateway can serve the built page itself: run `make build`, set `WEB_DIR=../web/dist` in `.env`, start the gateway, and open its own address. The page then calls the address it came from, so it needs no `CORS_ORIGINS` and ignores `VITE_API_URL`. The build is read once at start: restart the gateway after a new one. A folder with no page in it stops the gateway with an error naming `WEB_DIR`. For a server, build the image with the page in it:

```bash
docker build -f gateway/Dockerfile --target with-web -t sleep-planner-web .
```

It listens on port 8080 inside the container: publish that on `127.0.0.1` only, behind the HTTPS edge, and give it `PUBLIC_URL`. Without `--target`, the image is the API alone, as before.

`make setup` makes `.env` from `.env.example` if it's missing, downloads Go modules, installs the web app's packages and makes the worker venv. `make test-unit` runs the unit tests only (Go, the worker's pytest, and the web app's `node --test`). `make test-full` also runs the database tests (it applies migrations to `TEST_DATABASE_URL` first, never to `DATABASE_URL`), and fails if `TEST_DATABASE_URL` is not set rather than skipping them. `make test-one RUN=TestCRUD PKG=./internal/api` runs one test. `make vet` typechecks (Go, the worker, and `tsc` over `web/`), `make lint` checks gofmt formatting and the web app's banned calls and outside URLs. The database tests create their own user and delete it afterwards, but keep them on their own database once real data is in the dev one. A `TEST_DATABASE_URL` set in the shell does not beat `.env`; pass it as `make test-full TEST_DATABASE_URL=...`. Run tests through `make`: a bare `go test` doesn't load `.env`. `make help` lists every target.

## Users and tokens

A person can make their own account with an email and a password (see "Sign in with email" below). Users and API tokens can also be made on this machine with the gateway's own commands, against `DATABASE_URL`:

```bash
make admin ARGS='user create --name Me --timezone America/Toronto'
```

```bash
make admin ARGS='token create --user <user id> --name laptop'
```

`user create` prints the new user's id. `token create` prints the token once; only its SHA-256 hash is stored, so it cannot be shown again. Keep it in a password manager or your shell, for example `export TOKEN=slp_...`. A token stops working **90 days** after it is made; make a new one the same way. `make admin ARGS='token list --user <id>'` shows each token's id, name, made, expires and revoked times, never the token. `make admin ARGS='token revoke --id <token id>'` stops one now. `make admin ARGS='user list'` lists users. A failed command prints one `gateway: <reason>` line and exits 1.

**Sign in with email** (`plans/email-auth.md`). Put `SMTP_HOST`, `SMTP_PORT` (587), `SMTP_USERNAME`, `SMTP_PASSWORD` and `SMTP_FROM` in `.env` (with Gmail: `smtp.gmail.com` and an app password, never your real one). The gateway needs STARTTLS and a valid certificate, or it sends nothing; port 465 is refused at start. With no `SMTP_HOST` the gateway still starts, and sign-up and forgot-password answer 503 `not_configured`.

1. `POST /v1/auth/signup` with `{"email", "display_name", "timezone"}` mails a 6-digit code. No account is made yet. With `SIGNUP=invite` (the public server) it also needs `"invite_code"`: see "Invite codes" below.
2. `POST /v1/auth/verify` with `{"email", "code", "password"}` makes the user and answers `{"token", "user_id", "expires_at"}`. The password is 10 to 128 characters.
3. Later, `POST /v1/auth/login` with `{"email", "password"}` answers a new token the same way.
4. Forgot the password: `POST /v1/auth/forgot` with `{"email"}` mails a code; `POST /v1/auth/reset` with `{"email", "code", "password"}` sets a new one, and every older token of that user stops working.

A code works for 15 minutes and dies after 5 wrong tries; only the newest one counts. One email gets at most one mail a minute and five an hour, and the server sends at most 100 an hour in all. Five wrong passwords lock the login for 15 minutes. These routes never say whether an email has an account: an address that is taken gets a short notice instead of a code.

Signed in, a person can see their own login email (`GET /v1/me/login`), sign out (`POST /v1/me/logout`, which ends only that token) and change their password (`POST /v1/me/password`, which ends every token they have and answers a new one). Five wrong current passwords lock the login for 15 minutes, as at sign-in.

**Invite codes** (`plans/public-api.md`). With `SIGNUP=invite`, sign-up needs a code: `make admin ARGS='invite create'` prints one line, the id, the code (`XXXX-XXXX-XXXX-XXXX`) and its expiry. Each code makes one account and works for 7 days; only its SHA-256 hash is stored, so it is shown once. `invite list` shows id, made, expires and used, never the code; `invite revoke --id <id>` stops an open code now. A missing, wrong, used or expired code gets one 403 `invalid_invite` for everyone, and no mail. The person types the code on the sign-up form (web or phone), under "Invite code"; dashes, spaces and case do not matter, and `O`, `I`, `L` read as `0`, `1`, `1`. `SIGNUP` unset or `open`: anyone may sign up, as before.

A user made with `make admin` gets a login email with `make admin ARGS='user set-email --user <user id> --email you@example.com'` (it prints nothing and sends no mail), then sets a password with forgot and reset.

To connect Oura, get the link with your token, then open its `authorize_url` in a browser:

```bash
curl -s -H "Authorization: Bearer $TOKEN" localhost:8080/v1/users/$USER_ID/connections/oura/authorize
```

The gateway listens on `127.0.0.1:8080` by default (`HTTP_ADDR`), so only this machine can reach it. The only way in from outside is the HTTPS edge of the EC2 stack (see "Run it on EC2"), which forwards to `127.0.0.1:18471`. On homeserver, 8080 is the shared LLM: set `HTTP_ADDR=127.0.0.1:18470` in `.env` there for `make run`.

**A web page on this machine.** A browser refuses calls from a page on another port unless the gateway allows that page's origin. Set `CORS_ORIGINS` to the page's exact origin, for example `CORS_ORIGINS=http://localhost:5173` (a comma list for more). Only `http` or `https` on `localhost`, `127.0.0.1` or `[::1]` is taken, with no path; anything else stops the gateway at start with an error naming `CORS_ORIGINS`. Unset: no CORS headers. The page sends its token as `Authorization: Bearer`, and `GET /v1/me` tells it which user that token belongs to.

**Back to the page after Oura or Google.** Set `WEB_APP_URL` (for example `http://localhost:5173`) and the callback sends the browser back to `<WEB_APP_URL>/?oura=<word>` with a 303, where the word is `connected` or the error code. It must be a local origin and also in `CORS_ORIGINS`, or `PUBLIC_URL` itself when `WEB_DIR` is set; anything else stops the gateway at start naming the var. Unset: `PUBLIC_URL` when `WEB_DIR` is set too, else the callback answers JSON, as below.

## Run it on EC2 (public)

The web page and the API run on one AWS machine, at `https://<name>.duckdns.org`; the phone app calls the same address (`plans/ec2-stack.md`). The stack is `deploy/ec2/compose.yaml`: the gateway with the page, the worker and Postgres, with only the gateway published, on `127.0.0.1:18471`. Caddy on the machine ends TLS and forwards to it. About $20 a month. You run three guides yourself; agents create nothing in AWS:

1. `deploy/ec2/SETUP.md`: from an AWS account to a working page. Costs, the AWS pieces (`deploy/ec2/aws-create.sh`), Docker, the settings file, first start, the checks from outside, updates, and turning it all off.
2. `deploy/ec2/DATA-MOVE.md`: the real data from the Mac into the machine's database, with row counts on both sides. `SETUP.md` step 7 says when.
3. `deploy/ec2/BACKUP.md`: the nightly backup to disk and S3, how to check it, and how to restore.

`deploy/homeserver/` is the older stack for homeserver. EC2 replaces it (2026-12-26); do not run it for real data.

What a public gateway adds: `PUBLIC_URL` (HSTS on every answer, and the Oura and Google return addresses on the public host), per-IP limits on the five `/v1/auth/` routes (10, then one more every 30 s) and on `POST /v1/demo/start` (3, then one every 20 min), answered with 429 `rate_limited` and `Retry-After`; the caller's address comes from `X-Forwarded-For` only when the peer is in `TRUSTED_PROXIES`. Every answer carries `X-Content-Type-Options: nosniff`, `Cache-Control: no-store`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY` and `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'` (the web page's own files, when `WEB_DIR` is set, carry a CSP that lets them run). A body declared over 1 MiB gets 413 `too_large`; headers over 32 KiB get 431. `SIGNUP=invite` there.

## Demo

A demo shows the app with one person's real data, fixed once (`plans/demo-account.md`). First, write the snapshot, once:

```bash
make demo-snapshot
```

It reads `DATABASE_URL` read only, in one read-only transaction that is always rolled back, and writes `demo/snapshot.jsonl` (the file 0600; the folder 0700 when the command makes it). `/demo/` is in `.gitignore`: the file is health data and is never committed. With more than one user in the database, name one: `make demo-snapshot FROM=<user id>` (`make admin ARGS='user list'`). The snapshot is fixed: a second run refuses to replace the file unless you add `FORCE=1`.

It keeps the profile (name, zone, get-ready and sleep-need minutes, the AI choice), the newest version of each `sleep`, `daily_sleep`, `daily_readiness`, `daily_activity`, `workout` and `personal_info` Oura document (`personal_info` without its email), ring-battery samples, Google Calendar busy times (start and end only), the built nights, and the plan for the night after the newest sleep. Never tokens, logins, sign-in emails, OAuth tokens, manual notes or other users. It prints only `wrote N lines`.

Then restart the gateway: it reads the snapshot at start (`DEMO_SNAPSHOT`, default `demo/snapshot.jsonl`). The sign-in page shows **Try the demo**. Each click makes a fresh demo user (`users.is_demo`) filled from the snapshot, with its dates moved so last night is the snapshot's newest night, and signs the visitor in. No password, no email. The demo has no Settings tab; **Leave demo** in the top bar signs out. The refresh on opening Today waits about 1.5 s and calls nothing outside. A demo user is never sent to a model: it shows the snapshot's copied advice, and rule plans after that. Demo users are deleted at the first clean-up after 24 hours (the gateway cleans up hourly and at each click). At most 20 live at once: the 21st click gets "busy". With no snapshot file, or a bad one, the button does not show and the rest of the app runs as before.

**Upgrading:** this needs migration 0011 (`users.is_demo`). Run `make migrate` before restarting the worker, which reads that column.

## API

All routes are JSON. IDs are UUIDs. Every time is RFC 3339 on the way in (any offset) and UTC on the way out.

Every route except `GET /healthz`, the Oura and Google Calendar callbacks, the five `POST /v1/auth/` routes and the two demo routes needs `Authorization: Bearer <token>` (see "Users and tokens"). A token reaches only its own user's `/v1/users/{userID}/...` routes. No token, or a bad, revoked or expired one: 401 `unauthorized`. Another user's id: 404, the same answer as an id that does not exist. A token in the query string is never read.

| Route | What it does |
| --- | --- |
| `GET /healthz` | 200 when the database is reachable |
| `GET /`, `GET /assets/{file}` | Public. The built web page and its script and style files, only with `WEB_DIR` set. Else, and for any other name: 404 `not_found`. |
| `POST /v1/auth/signup` | Public. `{"email", "display_name"?, "timezone"?, "invite_code"?}`. Mails a sign-up code, or a notice if the email has an account. Always 202 `{"status":"accepted"}`. With `SIGNUP=invite`, a missing, wrong, used or expired `invite_code`: 403 `invalid_invite`, no mail (checked first). No mail set up: 503 `not_configured`. |
| `POST /v1/auth/verify` | Public. `{"email", "code", "password"}`. Makes the user and its login: 200 `{"token", "user_id", "expires_at"}`. Any bad code: 400 `invalid_code`. |
| `POST /v1/auth/login` | Public. `{"email", "password"}`: 200 with a new token, as verify. Anything wrong, or locked: 401 `invalid_login`. |
| `POST /v1/auth/forgot` | Public. `{"email"}`. Mails a reset code, or a notice if no account uses the email. Always 202 `{"status":"accepted"}`. |
| `POST /v1/auth/reset` | Public. `{"email", "code", "password"}`. Sets the password, clears a lock, revokes the user's other tokens: 200 with a new token. Any bad code: 400 `invalid_code`. |
| `GET /v1/demo` | Public. `{"available": bool}`: whether a demo snapshot is loaded. |
| `POST /v1/demo/start` | Public, no body. Makes a fresh demo user from the snapshot: 200 `{"token", "user_id", "expires_at"}` (`expires_at` is when clean-up may delete it, 24 h on). No snapshot: 503 `not_configured`. 20 live demo users: 429 `demo_full`. Over 3 starts from one address (one more every 20 min): 429 `rate_limited` with `Retry-After`. |
| `GET /v1/me` | The token's own user (same body as `GET /v1/users/{userID}`), for a page that holds only a token. |
| `GET /v1/me/login` | The token's own login: 200 `{"email", "has_password"}`. No login: `{"email": null, "has_password": false}`. |
| `POST /v1/me/logout` | Revokes the token that made the call, and no other. 204, no body. |
| `POST /v1/me/password` | `{"current_password", "new_password"}`. Sets the new password, revokes every token of the user, the caller's too: 200 `{"token", "user_id", "expires_at"}`. Wrong current password: 400 `wrong_password` (5 in a row lock it for 15 minutes). No password yet: 400 `no_password`. Too many at once: 429 `rate_limited`. |
| `GET`, `PUT`, `DELETE /v1/users/{userID}` | Read, replace, delete. Delete removes all of the user's data, their tokens included. |
| `POST /v1/users/{userID}/{resource}` | Create, or update the existing row with the same natural key (201 when new, 200 when updated) |
| `GET /v1/users/{userID}/{resource}` | List, newest first. `?from=&to=` (date or RFC 3339, half-open `[from, to)`) and `?limit=` (default 100, max 1000) |
| `GET`, `PUT`, `DELETE /v1/users/{userID}/{resource}/{id}` | Read, replace, delete one row |
| `GET /v1/users/{userID}/connections/oura/authorize` | Saves a one-time state (10 minutes) and returns `{"authorize_url": "..."}` (200), the link to Oura's allow screen. Needs the token like every user route, so a page fetches it, then sends the person to the link. Another user's id: 404. |
| `GET /v1/oauth/oura/callback?code=&state=` | Public (no token). Where Oura sends the person back. Stores the `oura` connection as `active`, with its tokens sealed, and returns it, with `missing_scopes` (the scopes the person refused, `[]` when none). Bad, used or expired state: 400 `invalid_state`. Person said no: 400 `oauth_denied`. Oura refused the code: 502 `oauth_exchange_failed`. With `WEB_APP_URL` set, or `WEB_DIR` and `PUBLIC_URL` (then it is `PUBLIC_URL`), every answer is instead a 303 to `<WEB_APP_URL>/?oura=<connected or the error code>`, no body. |
| `POST /v1/users/{userID}/connections/oura/refresh` | The page's short run (`plans/oura-fewer-calls.md`): the last 3 days of `sleep`, `workout`, `daily_sleep`, `daily_readiness`, `daily_activity` and `heartrate`. It runs only after the import, and only when no Oura run of any kind started in the last 30 minutes; it never waits for a run in progress. All or nothing: any failed type undoes it. Reads no body or query. Answers 200 `{"refreshed": true}` only when a run was kept, else `{"refreshed": false}`. Not connected or access lost: 409. Oura not set up: 503. Runs even with `OURA_SCHEDULER=off`. |
| `POST /v1/users/{userID}/connections/oura/sync?from=&to=&types=` | Fetches Oura data now. `from`, `to`: `YYYY-MM-DD`; default `to` is today in the user's timezone, `from` 180 days before. `types`: comma list of Oura type names (`personal_info`, `ring_configuration`, `sleep`, `workout`, `daily_sleep`, `daily_readiness`, `daily_activity`, `daily_spo2`, `daily_stress`, `daily_resilience`, `daily_cardiovascular_age`, `vO2_max`, `session`, `tag`, `enhanced_tag`, `rest_mode_period`, `sleep_time`, `heartrate`, `ring_battery_level`); default all 19. Returns `{"types": {"<type>": {"status", "fetched", "inserted", "updated", "deleted", "raw_appended", "rejected"}}}`, `status` being `ok`, `skipped_scope` or `failed`. Heart rate and ring battery are asked for in windows of at most 7 days; their `inserted` and `updated` count `time_series` rows, and `raw_appended` stays 0. 200, or 502 if any type `failed`. Adds a `notice` (`code`, `message`, `action_url`, `missing_scopes`) while some Oura data is not shared. Not connected or access lost: 409. |
| `GET /v1/users/{userID}/connections/gcal/authorize` | As Oura's: saves a one-time state and returns `{"authorize_url": "..."}`, the link to Google's allow screen (free/busy scope only, with `access_type=offline` and `prompt=consent` so Google sends a refresh token). |
| `GET /v1/oauth/gcal/callback?code=&state=` | Public (no token). Where Google sends the person back. Stores the `gcal` connection as `active`, tokens sealed. `missing_scopes` holds the free/busy scope if Google's reply lists scopes without it. Errors and the 303 back to the page as Oura's, with `?gcal=<word>`. |
| `POST /v1/users/{userID}/connections/gcal/sync` | Reads the busy times now, from local midnight yesterday to local midnight the day after tomorrow: 200 `{"busy_blocks": n}`. Each interval is a `busy-blocks` row, `source` `gcal`, `source_id` `<start>/<end>` in UTC; Google rows in that window that Google no longer lists are deleted; older rows are kept. Only start and end are read: a reply with any other field is refused whole, 502 `gcal_failed`, and nothing is stored. Not connected: 409 `gcal_not_connected`. Access lost: 409 `gcal_reconnect_needed`. |
| `GET /v1/users/{userID}/nights/{day}/detail` | One night (`day` = wake date, `YYYY-MM-DD`) with the rows it was built from: `{"night", "main_sleep", "naps", "fragments", "scores": {"oura_sleep_score", "oura_readiness_score", "oura_activity_score_day_before"}}`. Rows come only by the ids the night stores; a missing row is left out or `null`. No night: 404. |
| `GET /v1/users/{userID}/time-series?metric=&from=&to=&source=&context=` | Samples, oldest first. `metric`: `heart_rate` or `ring_battery`. `from`, `to`: required, date or RFC 3339, half-open, at most 7 days apart. `source`: `oura` or `whoop`. `context` (heart rate only): e.g. `rest`. |
| `GET /v1/users/{userID}/provider-documents?type=&from=&to=&limit=` | Raw Oura documents, newest version of each, newest `day` first. `type`: one of the 17 document types (all sync types but `heartrate` and `ring_battery_level`). `from`/`to` filter on `day` and leave out documents with no day. |

| Resource | Natural key (upsert) | Filtered on |
| --- | --- | --- |
| `connections` | provider; `status` by hand is `pending`, `error` or `revoked` (only connecting sets `active`); shows `missing_scopes` and `has_tokens`, never tokens | created_at |
| `sleep-sessions` | source, source_id | start_at |
| `workouts` | source, source_id | start_at |
| `busy-blocks` | source, source_id | start_at |
| `daily-scores` | source, source_id | day |
| `manual-logs` | source, source_id (made by the server if omitted) | occurred_at |
| `nights` | day | day |
| `recommendations` | none: every POST adds a plan run; the newest for a night is current | night |

Example:

```bash
curl -s -X POST localhost:8080/v1/users/$USER_ID/workouts -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{
  "source": "whoop", "source_id": "abc123", "sport": "running",
  "start_at": "2026-12-12T18:30:00-05:00", "end_at": "2026-12-12T19:15:00-05:00",
  "tz": "America/Toronto", "strain": 10.8 }'
```

### Google Calendar sync runs by itself

While the gateway runs, a loop inside it reads every connected Google Calendar's busy times every **15 minutes** (the same window and rules as the sync route). Each run is one `sync_runs` row, `provider` `gcal`, `kind` `window`, `outcome` `ok` or `failed`, and one log line with `outcome` and `duration_ms`. It starts only when Google Calendar is set up; **`GCAL_SCHEDULER=off`** turns it off.

### Read the Oura data with SQL

There are no read routes for it yet. Use `psql`:

```sql
-- Latest version of every Oura document (all 17 document types), with the day it belongs to.
SELECT resource_type, external_id, day, body
FROM provider_documents
WHERE user_id = '<user id>' AND provider = 'oura' AND resource_type = 'daily_spo2'
ORDER BY day;

-- How many documents of each type.
SELECT resource_type, count(*) FROM provider_documents
WHERE user_id = '<user id>' GROUP BY 1 ORDER BY 1;

-- Heart rate (metric heart_rate, attrs {"context": ...}) and ring battery (ring_battery, attrs {"charging", "in_charger"}).
SELECT ts, value, attrs FROM time_series
WHERE user_id = '<user id>' AND source = 'oura' AND metric = 'heart_rate'
  AND ts >= '2026-11-01' AND ts < '2026-11-02'
ORDER BY ts;
```

`provider_documents` is a view over `raw_payloads`: one row per document, its newest version. `day` comes from the document's `day`, or `start_day` (`enhanced_tag`, `rest_mode_period`); it is null for `personal_info` and `ring_configuration`. `raw_payloads` itself keeps every version. `time_series` has one row per `(source, metric, ts)`, in UTC. Sleep, workouts and daily scores are also in `sleep_sessions`, `workouts` and `daily_scores`, and readable through the API.

### Oura sync runs by itself

While the gateway runs, a loop inside it syncs every connected Oura account. Nothing else needs to run. It looks once a minute for who is due, and runs them one at a time (`plans/oura-fewer-calls.md`, `plans/oura-fetch-times.md`). Every time below is in the person's own zone:

- A person's **first** run after they connect is an **import**: the last 180 days.
- After that, **one run each morning** fetches the **last 14 days** of all 19 types, once last night is in. From **`PLAN_AT_LOCAL`** (default 05:00), a short **check** asks Oura for sleep only, every 30 minutes, until last night's main sleep is stored; then the 14-day run starts. At 12:00 it starts anyway (or at `PLAN_AT_LOCAL`, if that is later). If runs were missed (the laptop slept), the run comes at the next start and reaches back to the last run that was kept.
- **At 18:00** a short run fetches the last 3 days of the 6 types the page shows (naps, workouts, heart rate), all or nothing. A page run kept after 18:00 counts as it. If it fails, it is tried once more 30 minutes later; after midnight it is not due.
- Sleep is asked with `end_date` one day after the range's last day: Oura gives a sleep only to a request that ends after the sleep's day, and last night's day is today. If Oura refuses that (400 or 422), sleep is asked once more with the last day, as before.
- **Any failure undoes the whole run** (an Oura error, a dropped network, a database error, lost access, the 10-minute run limit): nothing it wrote stays, and the same range is tried again 30 minutes later (10 minutes later for that morning's 14-day run; an hour later from the 4th try). The 3rd failed try in a row keeps the types that worked and drops only the failed ones. The by-hand sync route follows the same undo rule, without the 3rd-try rule.
- **Opening the page** asks for a short run (`POST .../connections/oura/refresh`, above): the last 3 days of the 6 types the page shows, at most once per 30 minutes (the morning check does not count), all or nothing. When one is kept, the page reads workouts, last night and the nights list again.
- Lost access (`status` `error` or `revoked`) stops the runs until the person connects again. Every connect starts a fresh import.
- A run cut by stopping the gateway leaves nothing, and runs again at the next start.

It starts only when Oura is set up (`OURA_CLIENT_ID`, `OURA_CLIENT_SECRET`, `TOKEN_ENC_KEY`). **`OURA_SCHEDULER=off`** turns it off; anything else, or unset, leaves it on. The page's short run still works when it is off. The gateway reads `PLAN_AT_LOCAL` only to start the loop; a value that is not `HH:MM` stops the gateway with `PLAN_AT_LOCAL must be HH:MM`. Each run logs one line: `kind`, `outcome`, `duration_ms`, and the failed type names. No user id or health value.

Every scheduled run is one row in `sync_runs`: `kind` (`import`, `daily`, or `hourly` = a short run: a page's, the 18:00 one (3 days), or the morning check (2 days, sleep only)), `from_day`..`to_day`, `outcome` (`ok`, `partial` = kept minus the failed types, `failed` = undone, `discarded` = undone because access was lost) and `failed_types`. `connections.imported_at` is set when an import is kept. Read them with `psql`:

```sql
-- The newest runs.
SELECT kind, from_day, to_day, outcome, failed_types, started_at, finished_at - started_at AS took
FROM sync_runs
WHERE user_id = '<user id>' AND provider = 'oura'
ORDER BY started_at DESC
LIMIT 30;

-- Runs per day, by kind and outcome.
SELECT started_at::date AS day, kind, outcome, count(*)
FROM sync_runs
WHERE user_id = '<user id>' AND provider = 'oura'
GROUP BY 1, 2, 3 ORDER BY 1 DESC, 2, 3;

-- Has the import been kept?
SELECT status, imported_at, last_synced_at FROM connections
WHERE user_id = '<user id>' AND provider = 'oura';
```

### The worker builds nights

`make worker-run` starts the Python worker (`make worker-once` runs one pass and exits). It reads `DATABASE_URL` from `.env`, the same database as the gateway. It looks once a minute for who is due, and builds one `nights` row per night for each person with Oura sleep data (`plans/oura-nights.md`):

- A person's first build, a new label version, a fresh Oura import, or a change to their earliest sleep day gives a **full** build: every night from their first Oura sleep day. After that, a **recent** build every hour redoes the last 14 nights, and one also comes 5 minutes after the last build when a kept Oura run finished after the last good build.
- A night's date is the wake date (Oura's `day`). Its `labels` and `flags` are defined, one sentence each, in [docs/label-spec.md](docs/label-spec.md). Bad data is flagged, never deleted: `flags.usable_for_baseline` says whether a night counts in the 28-day baselines, and `flags.unusable_reasons` says why not.
- A build is all or nothing. A failed build leaves `nights` as it was and tries again an hour later, or 5 minutes later when an Oura run is newer than the last good build. A night whose values did not change is not rewritten (`updated_at` stays).
- Ctrl-C (or SIGTERM) stops it; a build cut that way leaves nothing.

Each build logs one JSON line: `kind`, `outcome`, `duration_ms`, `nights_written`. No user id, date or health value. Each build is one row in `label_runs`:

```sql
SELECT kind, label_version, from_day, to_day, outcome, nights_written, started_at
FROM label_runs WHERE user_id = '<user id>' ORDER BY started_at DESC LIMIT 20;

SELECT day, labels->>'total_sleep_minutes' AS asleep, labels->>'main_sleep_start_local_time' AS bed,
       flags->>'usable_for_baseline' AS usable, flags->'unusable_reasons' AS why_not
FROM nights WHERE user_id = '<user id>' ORDER BY day DESC LIMIT 14;
```

### The worker makes tonight's plan

After its night builds, each worker pass also makes **the plan for tonight** per person (`plans/sleep-plan.md`): when to be in bed, when to start winding down, the last time for caffeine and the last time to finish a hard workout, each with its reasons. It goes into `recommendations`, readable at `GET /v1/users/{id}/recommendations`.

- The first plan is made at or after **`PLAN_AT_LOCAL`** (default `05:00`) in the person's own zone, for the night ahead (the wake date). An evening the worker missed gets no plan. With Oura connected, it waits for last night (`plans/oura-fetch-times.md`): for a 14-day Oura run that started at or after `PLAN_AT_LOCAL` today and a good night build after it, until 12:30 at the latest (so with `OURA_SCHEDULER=off`, at 12:30). With no Oura connection it is made at `PLAN_AT_LOCAL`.
- **Re-plans** (`plans/day-plan.md`, phase 2; `plans/worker-scale.md`): when the busy blocks from 04:00 today to 12:00 tomorrow or last night's `nights` row change (or AI advice is turned off), the next pass makes a new plan as a new row: at least 30 minutes after the last attempt, at most 2 plans a night (`ok` and `skipped` count), never after the newest plan's bedtime. A change of `prep_minutes` or zone alone does not re-plan. With `PLANNER=claude` and AI on, a re-plan that would call the model is made only while no plan of that night came from a model answer (`plans/one-plan-a-day.md`): one model answer a night, so a calendar change or last night landing after the morning plan does not change it until 18:30. From 18:30 such a night may get its re-plan as a rule plan, with no call (`fallback_reason` `model_answered`, `advice` `[]`; `plans/oura-fetch-times.md`). A night stops after 3 failed runs. The newest row is the current plan; old rows never change. `plan_runs.replan_hash` is the SHA-256 of what re-plans; `plan_runs.inputs_hash` covers those plus `prep_minutes` and the zone.
- **Inactive people** (`plans/worker-scale.md`): each request stamps the token's `last_used_at`, at most once an hour. A person with no token used in 14 days gets no scheduled Oura or Google fetch, no night build and no plan. The first request after that stamps the token again; the next Oura run fetches everything since its last kept run, and the night build after it is a full one.
- **The calendar wake**: a busy block that starts between 04:00 and 12:00 tomorrow moves the wake to its start minus `prep_minutes`, at most 2 hours earlier, never later than the usual wake. Then the plan cites `first_commitment_minutes_after_6pm`.
- **Calendar warnings** (`plans/short-night-warning.md`): code adds two keys to every plan, whoever made it; plan times never move for them. `plan->'late_busy'` is the last busy block tonight (it starts at or after 04:00 on the evening, before the plan's wake, and ends by 04:00) when it ends after the plan's wind-down (`busy_into_wind_down`) or bedtime (`busy_past_bedtime`), as `{warning, start_utc, end_utc}`. `plan->'early_start'` is tomorrow's first busy block (04:00 to 12:00) when the plan's wake leaves less than `prep_minutes` before it, which happens when the 2-hour limit above holds the wake back, as `{start_utc, prep_minutes}`. Each is `null` otherwise; rows made before have neither key. The page shows them under tonight's plan in plain words, with the block's start and end only. With `PLANNER=claude`, a block added after the night's model plan makes no re-plan before 18:30, so until then that night shows no warning.
- **The day items** (`plan->'day'`): `wake_daylight` at today's wake, `coffee_by` (wake + 75 min, 30 min before the first busy block after wake, or the caffeine cutoff, whichever is first), `lunch_by` (the latest free 30 minutes between 11:30 and 13:30). Each has `at_local`, `at_utc` and `why` (a fact, a finding, or a block's start and end, never a title). Code makes them, whoever made the plan, and checks them (`plan->'engine'->'day_checks'`); a day that fails a check is `null`, and the night plan is kept.
- With `PLANNER` unset or `none` (the default), every plan is a **rule plan**: wake at the person's usual wake time (median of their usable nights in the last 28 days), or the calendar wake, bedtime = wake − sleep need (8 h from research, or their own once 10 nights are rated rested) − time to fall asleep, cutoffs from the rules file `worker/rules/rules-2.toml`. Each number in that file cites a research finding, checked against `RESEARCH_DIR` at start. Nothing leaves the machine.
- Every plan passes 9 checks before it is stored. It needs at least 7 usable nights in the last 28 days; with fewer, no plan (`plan_runs` says `skipped`, `not_enough_nights`).
- If `RESEARCH_DIR` (default `data/research`) or `RULES_FILE` (default `worker/rules/rules-2.toml`) cannot be read, or the rules file has no day knobs (`rules-1`), the worker logs one ERROR line and makes no plans; night builds go on. The research files come from their own pull request.

**Claude as the planner** (`plans/llm-planner.md`, opt-in). Set `PLANNER=claude` in `.env`. For the night's plan (one model answer a night, `plans/one-plan-a-day.md`; a re-plan calls the model only while the night has no model answer yet) the worker then sends the plan prompt (prompt-9, `plans/recap-advice.md`, `plans/advice-fixes.md`, `plans/advice-numbers.md` and `plans/advice-time-fixes.md`: tonight's facts, a 16-line **recap** of yesterday and last night, the recap lines farthest from usual worst first, and the research findings) to the Claude API, model `PLANNER_MODEL` (default `claude-haiku-5-5`). The recap is code-made: each line is a real number next to the person's own usual (sleep, time to fall asleep, bed and wake, efficiency, HRV, resting heart rate, readiness, workouts, naps, this morning's rested rating, yesterday's caffeine and alcohol logs, today's busy start and end times, tomorrow's first commitment, the rule plan's times). No nights table, no other night's date, no ids, name, log notes or event titles. Code checks the answer; if it fails a check, or the call fails, the rule plan is stored with `fallback_reason` `check_failed` or `model_error`. Claude may also give up to 5 **advice** items (`plan->'advice'`): things to do today, each with a category (`caffeine`, `exercise`, `nap`, `light`, `meal`, `alcohol`, `screens`, `wind_down`), a time, one sentence and 1 to 3 reasons (a recap line or a research finding). Each item is checked in code (`plan->'engine'->'advice_checks'`: time between today's wake and bedtime, not in a busy block (unless it sits at its own coffee or workout cutoff and names it), inside the cutoffs, cites only real lines and findings, no number that is not written in a line or Suggested action it cites, placed at the coffee or workout cutoff if its text names that time, a coffee item names no second stop time) and only items that pass are kept, only on an LLM plan. The prompt asks one item to answer the worst recap line; `plan->'engine'->'advice_answered_worst'` says whether a kept item did (`null` when no line is far from usual). The page always shows the code day items; an advice item at the same minute as a code row of its topic shares that row, the others get their own. A rule plan's `advice` is always `[]`; new plans store `tips` `[]` (older rows keep theirs). On an LLM plan, a `rule` or `your_nights` reason whose text has a number or clock time that is not its own value is dropped, and the plan is kept (`plan->'engine'->'reason_checks'`, `plans/reason-text-check.md`). `plan->'engine'->'model_call'` holds the served model, the stop reason and the token counts, never text.

**Per-person AI switch** (`users.settings.ai_advice`). Missing or `true`: on. `false`: off, and the worker sends nothing about that person to a model; its plans are rule plans with `fallback_reason` `ai_off_for_person` and the log says `planner: person_off`. The gateway takes only `true` or `false` (any other value is a 400 on `settings.ai_advice`); the worker reads anything else as off. Turning it off re-plans that night with a rule plan (no call), within the re-plan limits (30 minutes apart, 2 plans a night). Settings → AI advice turns it on and off and says what is sent.

**Batched morning plans** (`PLANNER_BATCH`, default `on`, `plans/worker-scale.md`). With `PLANNER=claude`, the night's first plan, made between `PLAN_AT_LOCAL` and an hour after 12:30 (the latest a first plan waits for last night), is sent in one Message Batch per pass, which costs half. A later pass (about every minute) reads it, runs the same checks and stores it; `plan->'engine'->'model_call'->'batch'` is `true`. The plan is stored by about 90 minutes after it was sent at worst; until then the page has no plan for that night. If the batch fails or is not done after 90 minutes (it is cancelled), the worker makes a direct call instead. An answer whose inputs changed meanwhile is still used: the checks run on the fresh inputs, and the `plan attempt` log says `inputs_changed`. A re-plan that calls the model (only while the night has no model answer) is always a direct call. Each request's `custom_id` is random, never a user id. Anthropic keeps batch requests and results for 29 days. `PLANNER_BATCH=off` makes every plan a direct call, stored in the same pass.

Credentials are the SDK's own; the worker never reads or stores a key. Either sign in once with `ant auth login` (a browser sign-in that saves a profile), or put `ANTHROPIC_API_KEY=...` in `.env`. With `PLANNER=claude` and no credentials, the worker logs `planner off: claude not configured` at start and makes rule plans. Any other `PLANNER` value stops the worker at start.

Each attempt logs one JSON line (`outcome`, `engine_kind`, `fallback_reason`, `planner`, `replan`, `advice_kept`, `duration_ms`; on an LLM plan, `reasons_dropped` and `advice_answered_worst`; when a model was asked, `model_stop_reason`, and on `model_error`, `model_error_class`) and is one row in `plan_runs`:

```sql
SELECT night, outcome, reason, engine_version, started_at, inputs_hash FROM plan_runs
WHERE user_id = '<user id>' ORDER BY started_at DESC LIMIT 14;

SELECT night, confidence, explanation, plan->>'bedtime_target_local' AS bed, plan->'engine'->>'fallback_reason' AS why_rules
FROM recommendations WHERE user_id = '<user id>' ORDER BY created_at DESC LIMIT 7;
```

The five `POST /v1/auth/` routes share a per-address limit: 10 calls, then one more every 30 s; over it, 429 `rate_limited` with `Retry-After` in seconds, before the body is read. A body declared over 1 MiB gets 413 `too_large` on any route.

Errors look like `{"error": {"code": "invalid", "message": "must be after start_at", "field": "end_at"}}`. Unknown JSON fields are rejected, so typos fail loudly. Oura permission errors from the sync route (409 `oura_not_connected` or `oura_reconnect_needed`) also carry an `action_url`, the authorize route above.

## Phone app (iPhone and Android)

`mobile/` is an Expo (React Native) app with the web page's screens: sign in, the demo, onboarding, the main screen, Settings (with Delete my account) and a Privacy screen. It uses the web page's own logic from `web/src/lib/`. Details: `docs/architecture.md`, "Phone app".

**Before you start.** The phone talks to the gateway only over HTTPS (or to a gateway on the phone itself, which never happens). So the app can load your data only once the gateway has a public HTTPS address (the `public-api` work). Until then it opens, shows the sign-in screen and the Privacy screen, and says it cannot reach the sleep planner.

**Try it on your own phone, free, with Expo Go** (no Apple developer account, no Expo account):

1. On the phone, install **Expo Go** from the App Store or Google Play.
2. On your Mac (same Wi-Fi as the phone), with Node 26 or newer: `make mobile-setup`.
3. Start Metro so the phone can reach it, with the gateway's HTTPS address:
   `cd mobile && EXPO_PUBLIC_API_URL=https://<the gateway's address> node_modules/.bin/expo start --lan --port 8091`
   This opens port 8091 on your Mac to your Wi-Fi. Metro sends only the app's code, no data and no secrets. It is your call; stop it with Ctrl-C when done.
4. Scan the QR code it prints: on iPhone with the Camera app, on Android from inside Expo Go. The app opens in Expo Go.

Other ways to reach Metro, each your call:

- **Android by USB, nothing on Wi-Fi:** run `make mobile-dev` (Metro on 127.0.0.1:8091 only), then `adb reverse tcp:8091 tcp:8091`, and open `exp://127.0.0.1:8091` in Expo Go.
- **Metro on homeserver, relayed by the Mac:** on the server, `cd mobile && REACT_NATIVE_PACKAGER_HOSTNAME=<the Mac's Wi-Fi address> EXPO_PUBLIC_API_URL=https://<the gateway's address> node_modules/.bin/expo start --localhost --port 8091`; on the Mac, `ssh -N -L 0.0.0.0:8091:127.0.0.1:8091 homeserver-dev`. This puts the dev server (not the API) on your Wi-Fi through the Mac.

**On the server for development** (no phone): `HTTP_ADDR=127.0.0.1:8090 make run` (port 8080 here is the shared LLM), then `make mobile-dev` (Metro on 127.0.0.1:8091). With no `EXPO_PUBLIC_API_URL` the app uses `http://127.0.0.1:8090`.

**The API address is a build setting.** `EXPO_PUBLIC_API_URL` must be `https://` with no path, or `http://` on the device itself (127.0.0.1, localhost). Anything else shows an error screen. Expo puts this value into the app's code, so never put a secret in an `EXPO_PUBLIC_` name.

**Your sign-in on the phone** stays in the phone's keychain (iPhone) or keystore (Android) through expo-secure-store, until you sign out or delete your account. It is never in plain storage, a file, a URL or a log.

**For other people:** Android users will get a free `.apk` download (to come, `BACKLOG.md`); iPhone users use the web page from a link, since Apple allows an iPhone app outside Expo Go only through the paid App Store or TestFlight.

Phone checks run with the rest: `make vet`, `make lint`, `make test-unit` and `make test-full` all cover `mobile/`, so they need Node 26+ and `make mobile-setup`.

## Design rules this follows

- **Safe to run twice.** Core rows are keyed by the provider's own ID, `(user_id, source, source_id)`, and a repeated create updates the row instead of duplicating it.
- **UTC everywhere.** Timestamps are `timestamptz`, the database session runs in UTC and the API returns UTC. Each event keeps the person's time zone at that moment in `tz` (an IANA name, or a fixed offset when that is all a provider gives).
- **Raw layer is append-only.** `raw_payloads` refuses updates at the database level. The Oura sync appends a row only when a document's content changed.
- **Least data.** `busy_blocks` has start, end and time zone only: there is no column for a title, attendees or a location.

## Privacy

Health data and work calendars are both sensitive, so these hold from the first version:

- OAuth tokens are stored only encrypted (AES-256-GCM, key from `TOKEN_ENC_KEY`). The API never returns them; a connection only reports `has_tokens`.
- Passwords are stored only as PBKDF2-HMAC-SHA256 keys (600000 rounds, a salt each), email codes only as salted hashes. Neither is ever returned or logged, and neither is the email address. Sign-in mail goes only over TLS.
- Every user route needs that user's API token. Tokens are stored only as SHA-256 hashes, shown once by `gateway token create`, never returned by the API and never logged, and they expire after 90 days.
- The gateway listens on `127.0.0.1` by default, so other devices on your network cannot reach it. On EC2 it is public only through the HTTPS edge (Caddy), never over plain HTTP. Invite codes are stored only as SHA-256 hashes and shown once.
- Request logs record the route pattern, status and duration only: no bodies, IDs, tokens or health values.
- Deleting a user deletes every row they own from the database at once, raw payloads included. The phone app's Settings has Delete my account. On EC2 the nightly backups made before that still hold those rows until they expire: the 7 newest good copies on the machine, and about 30 days in S3 (private and encrypted, `deploy/ec2/BACKUP.md`).
- The phone app keeps its sign-in only in the phone's keychain or keystore, has no trackers, analytics or ads, and opens one outside page: the source code link on its Privacy screen.
- Secrets live in `.env`, which is git-ignored, and so is every copy of it (`.env.swp`, `.env.bak`, ...). On EC2 they live in `/etc/sleep-planner/env`, outside the repo, readable by root only. The compose password `sleep-dev-only` is for local development only.

Still to come: per-source consent screens, export of all data as JSON and Parquet, and webhook verification.

## License

MIT, see [LICENSE](LICENSE). The plans and advice this software makes are not medical advice.
