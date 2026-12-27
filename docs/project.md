# Project facts

Read fully before writing code, after `AGENTS.md`.

`AGENTS.md` holds the fixed rules: how a session works, when to stop and ask, boundaries. This file holds what changes as the project grows: commands, stack, style, invariants. Keep it current: when your work changes a command, the stack, a style rule or adds a fact, update it in the same pull request.

Changing or removing a rule under "Invariants" is a Stop-and-ask item (`AGENTS.md`). Adding a new invariant is not: state it in the pull request.

## Commands

```bash
make setup                                       # .env from .env.example if missing; go mod download; make web-setup; make worker-setup; make mobile-setup
make web-setup                                   # web/node_modules from web/package-lock.json (npm ci)
make mobile-setup                                # mobile/node_modules from mobile/package-lock.json (npm ci)
make worker-setup                                # worker/.venv from worker/requirements.txt (wheels only)
make test-unit                                   # test-fast: Go, pytest, web and phone-app unit tests only, no database
make test-full                                   # Go, pytest, web and phone-app tests, with database tests; fails if TEST_DATABASE_URL is unset
make test-one RUN=TestName PKG=./internal/api    # test-single: one Go test, verbose, no cache
make vet                                         # typecheck: go vet compiles the tests too; byte-compiles the worker; tsc over web/ and mobile/
make lint                                        # fails if any Go file is not gofmt-formatted, or web/ or mobile/ has a banned call or outside URL
make build                                       # binary at gateway/bin/gateway; the web app at web/dist
```

One worker test: `cd worker && .venv/bin/python -m pytest -q tests/test_x.py -k name`. Pass `TEST_DATABASE_URL`/`DATABASE_URL` yourself, as `make test-full` does.

One web test file: `cd web && node --test tests/api.test.ts`. All of them: `cd web && node --test 'tests/*.test.ts'`.

One phone-app test file: `cd mobile && node --test tests/config.test.ts`. All of them: `cd mobile && node --test 'tests/*.test.ts'`.

Dev server and database (allowed without asking):

```bash
make db-up                                       # Postgres in docker on localhost:55432
LC_ALL=en_US.UTF-8 pg_ctl -D /opt/homebrew/var/postgresql@16 -l /opt/homebrew/var/log/postgresql@16.log start   # or Homebrew Postgres on :5432
make migrate                                     # apply pending migrations
make run                                         # gateway on 127.0.0.1:8080 (on homeserver set HTTP_ADDR=127.0.0.1:18470: 8080 is the shared LLM)
make admin ARGS='token create --user <id>'       # CLI: user create|list|set-email, token create|list|revoke, invite create|list|revoke
make smoke                                       # curl every endpoint (gateway must be running)
make worker-run                                  # worker loop: a pass now, then one a minute; Ctrl-C stops it
make worker-once                                 # one worker pass, then exit
make web-dev                                     # the web app on http://localhost:5173; VITE_API_URL picks the gateway (a build ignores it)
make mobile-dev                                  # Metro for the phone app on 127.0.0.1:8091; EXPO_PUBLIC_API_URL picks the gateway (default http://127.0.0.1:8090)
make demo-snapshot [FROM=<id>] [FORCE=1]         # the demo's fixed snapshot, read only, to demo/snapshot.jsonl (the user runs it once)
```

`.env` is loaded by the Makefile only. A bare `go test` does not see it, so database tests skip. Run tests through `make`.

The main folder (the first line of `git worktree list`) is the copy that `make run` and `make worker-run` run. A merged pull request does not reach it until `git switch main && git merge --ff-only origin/main`, which `triage` step 0 runs when it is safe; a running gateway or worker keeps the old code until restarted. New branches never need it: they start from `origin/main`.

### Verify

Before a pull request (`feature` skill, step 7). Each must exit 0:

```bash
make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"
```

```bash
for t in vet lint build; do make $t >/dev/null 2>&1; echo "$t: $?"; done
```

`make vet` is the typecheck step.

Check that the database tests ran, not skipped: from `gateway/`, `go test -count=1 -v ./internal/... -run '<gates>'` with the same `TEST_DATABASE_URL`. `make: stat: .env: Operation not permitted` is the sandbox and is harmless.

### Databases

- `sleep_planner_test`: the test database. Use it freely. One Go test against it: `make test-one RUN=TestName PKG=./internal/api TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"`.
- `sleep_planner_try`: scratch database for a paid test run.
- `sleep_planner`: the user's real Oura data. Ask before reading it. The user moves it to EC2 with `deploy/ec2/DATA-MOVE.md`; from then on the live copy is in that machine's database and its backups (disk and S3), which agents never read. EC2 replaces homeserver (the user, 2026-12-26): do not run `deploy/homeserver/DATA-MOVE.md`. One exception: `make demo-snapshot` reads it once, read only, run by the user (approved 2026-12-21, `plans/demo-account.md`). Agents never run it there; tests use fixtures.

### Routes

List the API routes: `grep -n 'HandleFunc\|mount(\|s.handle(' gateway/internal/api/*.go`.

## Stack

- Go 1.25+ (`go.mod` says `go 1.25.0`). Module `sleepplanner/gateway`, in `gateway/`. Run Go commands from there, or through `make`.
- Go dependencies: `github.com/jackc/pgx/v5` and `github.com/google/uuid`. Nothing else. Lockfile is `gateway/go.sum`; source is under `$(go env GOMODCACHE)`.
- HTTP is the standard library `net/http` ServeMux with method and wildcard patterns (`"GET /v1/users/{userID}"`, `r.PathValue`). No router or framework.
- Logging is `log/slog`, JSON to stdout.
- Postgres 16. Docker compose maps it to host port 55432; Homebrew Postgres uses 5432. `.env.example` points at 55432.
- Public deploy (`plans/ec2-stack.md`): `deploy/ec2/`, one EC2 machine (t4g, arm64, Ubuntu 26.04). `compose.yaml` runs the gateway (`with-web`), the worker and Postgres; only the gateway is published, on `127.0.0.1:18471`, behind Caddy on the machine itself (`Caddyfile`, a DuckDNS name). `aws-create.sh` makes the AWS pieces, `backup.sh` the nightly copy to disk and S3. The user runs the guides (`SETUP.md`, `DATA-MOVE.md`, `BACKUP.md`); agents create and change nothing in AWS. The scripts must work in bash 3.2. `gateway/cmd/gateway/ec2_test.go` holds the rules. `deploy/homeserver/` (`plans/public-api.md`) is replaced and kept as it was. homeserver has no Go or Node for dev: run the toolchain in a container on dev's rootless Docker.
- The built web page is served by the gateway itself, on the API's own origin, when `WEB_DIR` names a build (`web/dist`; `internal/api/page.go`, `plans/public-web.md`). `gateway/Dockerfile` has two targets: the default is the API alone, `with-web` adds the page and sets `WEB_DIR`. The EC2 stack uses `with-web`.
- The pool forces every session to UTC and scans `timestamptz` as UTC (`internal/db/db.go`).
- Migrations are plain SQL in `db/migrations/NNNN_name.up.sql` and `.down.sql`, run by the gateway (`gateway migrate`, `gateway migrate down`). Database tests apply them on start.
- Python worker in `worker/` (package `sleepworker`), Python 3.14. It shares the database and the migrations folder; the gateway runs the migrations, the worker never does. Each pass builds `nights`, then tonight's plan in `recommendations`; with `PLANNER=claude` a model proposes the plan and advice and code checks them.
- Worker dependencies: `psycopg[binary]`, `pandas`, `pytest`, `anthropic`. Nothing else. Pinned, with what they pull in, in `worker/requirements.txt`; installed in `worker/.venv`, source under `worker/.venv/lib`.
- Web app in `web/`, run by Node 25+ (`.ts` runs as is; tests use `node --test`, no test library). Packages pinned in `web/package.json`, locked in `web/package-lock.json`: `react`, `react-dom`, and dev only `vite`, `typescript`, `@types/react`, `@types/react-dom`. Nothing else: no chart library (`recharts` was removed in `plans/sleep-focus-page.md`), no `@vitejs/plugin-react`, no `@types/node`.
- Phone app in `mobile/` (`plans/mobile-app.md`): Expo SDK 58, TypeScript, run by Node 26+ (Expo 58's `engines`). Because `make vet`, `lint`, `test-unit` and `test-full` run the phone app's checks, every verify run needs Node 26+ and `make mobile-setup` first. Packages pinned in `mobile/package.json`, locked in `mobile/package-lock.json`: `expo` 58.1.5, `react` 19.3.0, `react-native` 0.88.2, `expo-secure-store` 58.0.4, `react-native-safe-area-context` 5.11.1, and dev only `typescript` 7.0.2, `@types/react` 19.3.4. Nothing else: no svg, chart, navigation or state library. It imports `web/src/lib/` by relative path (Metro `watchFolders` in `mobile/metro.config.cjs`), never copies it. The API base is the build setting `EXPO_PUBLIC_API_URL`: `https://` for any host, `http://` only for `localhost`, `127.0.0.1` or `[::1]`.
- How each part works (Google Calendar, Oura scheduler, sign-in mail, the worker's plan and advice rules, its settings, the web app's screens): `docs/architecture.md`. Read the part you touch. A change to a part's behavior or settings updates it in the same pull request.
- Claude credentials are the SDK's own, never a setting of ours: `ANTHROPIC_API_KEY` in `.env`, or a profile from `ant auth login`. The worker never reads, logs or stores a key. Tests never call the network.
- Paid calls: the worker with `PLANNER=claude` bills `ANTHROPIC_API_KEY`, not the Claude plan (one Messages call or Message Batch request per model plan). A default run (`PLANNER` unset or `none`) and every test reach none. Nothing else costs money.

## Style

- A new user-owned table is: a migration, a model, an `XInput` with `Normalize()` and `Args()`, a `tableSpec`, a field in `store.Store`, and one `mount(...)` line in `internal/api/server.go`. Never hand-write CRUD handlers or CRUD SQL. Exception: tables that hold secrets (`api_tokens`, `user_logins`, `auth_emails`, `invite_codes`) are never mounted; their stores are hand-written and no route returns their rows. The worker-only tables (`plan_runs`, `plan_batch_requests`) are never mounted either: only the worker writes them.
- The five sign-in routes register through `s.handleAuth` (`internal/api/email_auth.go`), which refuses any other pattern.
- Per-IP limits are applied only by `s.limited(pattern, h)` (`internal/api/ratelimit.go`), called by `handleAuth` and `mountDemo`; the client key is `clientKey` (`clientip.go`). Security headers, HSTS and the 413 body cap live in `withEdge` (`edge.go`), in `NewServerWithConfig`; only `writePage` (`page.go`) replaces its CSP, for the web page's own files. A new kind of file in the web build (an image, a font) or an inline style needs `LoadPage` or the CSP changed with it. `web/tests/build.test.ts` catches a new output file, anything in `web/public`, inline script or style in the HTML, and `url(` or `@import` in the CSS. It does not catch a `data:` URI inside the script (Vite inlines assets under 4 KB there): check that against the CSP by hand. Tests that go past the bursts set `Config.RateLimitOff`; `cmd/gateway` never does.
- Routes that need a token register through `s.handle` (path has `/v1/users/{userID}`; the owner is checked). The four token-only routes with no id (`GET /v1/me`, `GET /v1/me/login`, `POST /v1/me/logout`, `POST /v1/me/password`) use `s.handleSelf`, which refuses any other pattern.
- All input checks live in `Normalize()`, built from the helpers in `internal/store/validate.go` (`required`, `oneOf`, `validTZ`, `validDay`, `utcRange`, `trimPtr`, `utcPtr`, `jsonObject`, `validEmail`, `validPassword`, `validCode`).
- A bad input returns `*store.ValidationError`. The API turns it into a 400 that names the field.
- Errors go out through `writeError` / `writeStoreError` as `{"error": {"code", "message", "field"}}`. Never `http.Error`.
- Nullable columns are pointer fields (`*int32`, `*string`, `*time.Time`). Dates are `YYYY-MM-DD` strings.
- Enums are `text` with a `CHECK (x IN (...))`, mirrored by `oneOf` in `Normalize()`. No Postgres enum types.
- Every user-owned table has `user_id ... REFERENCES users (id) ON DELETE CASCADE` and an `updated_at` trigger.
- Comments say why, briefly. Every package has a doc comment.
- Tests use the standard `testing` package only. No assertion library.
- Unit tests sit in the package (`package store`). HTTP tests are black-box (`package api_test`) against a real Postgres through `newTestServer`, which skips when `TEST_DATABASE_URL` is unset. Each test makes its own user and deletes it.
- Tests in `gateway/cmd/gateway` start with every gateway setting unset: `TestMain` clears `configEnv`, since `make` exports the person's `.env` (`plans/fix-loadmail-env.md`). A new setting goes in `configEnv`, or `TestConfigEnvCleared` fails.

- Web app: logic lives in `web/src/lib/` as plain functions with no React, tested under `node --test`; screens in `web/src/ui/` stay thin. The page shows only data that can change sleep: no steps, calories or heart-rate series (`plans/sleep-focus-page.md`). `src/lib/focus.ts` mirrors `WORST_ORDER`, `OFF_RULES`, `RESTED_OFF_AT` and the readiness window from `worker/sleepworker/recap.py`, and `web/tests/focus.test.ts` (G8) reads that file to check them: change both together. Imports name the `.ts`/`.tsx` file. All API calls go through `createApi` in `src/lib/api.ts`. A production build always calls its own origin; `VITE_API_URL` counts only for `make web-dev`. Times show in the person's zone (`src/lib/time.ts`), 24-hour. A missing number shows as `DASH`, never 0. Colours: `web/src/styles.css` sets every text colour, and every background text sits on, from a `--t-` variable made by `themeVars` (`src/lib/theme.ts`); a new text/background pair goes in `TEXT_PAIRS`, and G3 (`web/tests/theme.test.ts`) needs it at 4.5:1 at every minute, in every look. Literal colours only on the selectors `web/tests/theme_css.test.ts` allows (decoration and the in-bed block), plus the low sun's inline orange in `Dashboard.tsx` (decoration, no text; G4 reads only `styles.css`); no `opacity` below 1 on text. `useLoad` and `useNow` live in `src/ui/common.tsx`. `make lint` refuses `localStorage`, `document.cookie`, `console.`, `dangerouslySetInnerHTML` and any URL off this machine, in comments too.
- Phone app: the same split as web. Logic in `mobile/src/lib/` (no React or native import, tested under `node --test` in `mobile/tests/`); screens in `mobile/src/ui/` stay thin. A function web already has is imported from `web/src/lib/`, never copied (G9 and `mobile/scripts/lint.ts` refuse a top-level name a web lib export uses). `greeting` and `message` are copies of web's screen code, checked against web's source by G6. `longDay` (web's `Dashboard.tsx`) and `nightStats` (web's last-night tiles) are copies too, pinned by their values in G6 and G7, not against web's source: change them with web's. Text colours come from web's `themeVars` through `palette` (`src/lib/colors.ts`); a new text/background pair goes in `MOBILE_PAIRS` and must be one of web's `TEXT_PAIRS` (G4). The route is a state value holding web's hash strings, so `chooseScreen` decides every screen but Privacy. `make lint` runs `mobile/scripts/lint.ts`: web's rules, plus `AsyncStorage`, WebView, `innerHTML`, `sessionStorage`, locale time formats, 12-hour clocks, `XMLHttpRequest` and non-sleep fields; no `globalThis`; `Linking` only in `src/ui/Privacy.tsx`; the names `fetch`, `process.env`, `openURL` and `setItemAsync` each once in code, in `src/ui/App.tsx`, `src/config.ts`, `src/ui/Privacy.tsx` (with `SOURCE_URL` on the line) and `src/secure.ts` (with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`), so an alias is a second hit; expo-secure-store imported (static or dynamic) only in `src/secure.ts`; and one outside URL, the source link, only in `src/lib/privacy.ts`. These are text checks: a reviewer still reads each new call. The Privacy text (`src/lib/privacy.ts`) cites the Invariants that make each section true; G13 pins it word for word: change a line only with the rule behind it.

```go
func (in *ConnectionInput) Normalize() error {
	if err := oneOf("provider", in.Provider, "oura", "whoop", "gcal", "msgraph"); err != nil {
		return err
	}
	if in.Status == "" {
		in.Status = "pending"
	}
	in.TokenExpiresAt = utcPtr(in.TokenExpiresAt)
```

## Invariants

- Every timestamp is `timestamptz` and UTC: stored, in the database session, and in API output. The person's zone at that moment goes in `tz` (IANA name, or a fixed offset like `-05:00`).
- Core rows are unique on `(user_id, source, source_id)`. Writers upsert on it. Running any fetch twice changes nothing.
- `connections` are unique on `(user_id, provider)`. `nights` are unique on `(user_id, day)`.
- A re-plan inserts a new `recommendations` row. The newest row for a night is the current plan. Plans are never overwritten.
- With a model planner, a night's plans hold at most one model answer: a re-plan calls a model only when no plan of that night came from one (`plan->'engine'->'model_call'` null on all of them; `plans/one-plan-a-day.md`).
- A person whose every API token went unused for 14 days (`api_tokens.last_used_at`, database clock) is inactive: no scheduled fetch, no night build, no plan (`plans/worker-scale.md`). A night is sent in a batch at most once (`plan_batch_requests` unique on `(user_id, night)`), and its `custom_id` is random, never a user id.
- `raw_payloads` is append-only. No UPDATE, ever. Rows go only when their user is deleted.
- `busy_blocks` hold start, end and `tz` only. No title, attendees, location or description, in any column.
- OAuth tokens are stored only AES-GCM encrypted, in `access_token_enc` / `refresh_token_enc`. The key comes from the environment. Tokens are never returned by the API and never logged. The API exposes only `has_tokens`.
- Request logs hold method, route pattern, status and duration. Never bodies, IDs, query strings or health values.
- Deleting a user deletes every row they own, `raw_payloads` included.
- Unknown JSON fields in a request are rejected with a 400.
- Passwords are stored only as PBKDF2-HMAC-SHA256 (600000 rounds, 16-byte salt), email codes only as salted SHA-256. Neither is returned or logged. Emails are stored lowercase, ASCII, one login per address (`plans/email-auth.md`).
- The `/v1/auth/` routes never tell whether an email has an account: signup and forgot answer the same bytes and send one mail either way, login has one 401 body, every bad code is one 400 body, none answers 409. With `SIGNUP=invite`, signup needs an invite code from `gateway invite create`: a missing, wrong, used or expired code gets one 403 body for every caller and sends no mail, and verify uses the code up when it makes the account. Invite codes are stored only as SHA-256 and shown once (`plans/public-api.md` U6). At most 4 password hashes run at once (429 past that). A password reset revokes every other token of that user.
- A missing value stays null. Never fill it with zero or a guess.
- A person whose `settings.ai_advice` is not missing or `true` is never sent to a model. The prompt holds the recap's lines, never a per-night table (`plans/recap-advice.md`).
- `POST /v1/me/logout` revokes exactly the calling token, no other (`plans/web-app.md`).
- Demo users (`users.is_demo`, set only by `POST /v1/demo/start`, in no input) come from the snapshot file with no password: `GET /v1/demo` and `POST /v1/demo/start` need no token. A demo user is deleted at the first clean-up after 24 h (at most 25 h while the gateway runs), and no other user is ever deleted by time. A demo user is never sent to a model (`plans/demo-account.md`).
- The web page keeps its token only in `sessionStorage`: never in a URL, a log, a cookie or `localStorage`. Text from a plan or a model shows only as plain text, never as HTML.
- The phone app keeps its token and user id only through expo-secure-store: on iOS in the keychain with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`, on Android encrypted with an Android Keystore key and, in an app build, kept out of backups by the `expo-secure-store` plugin. Never AsyncStorage, an unencrypted file, a URL or a log. It stays across restarts; signing out or deleting the account deletes it (`plans/mobile-app.md`).
- The phone app sends data only to the gateway: no analytics, trackers or ads. The one outside page it opens is the source link, on a tap (`mobile/scripts/lint.ts`).
- Every API route but `GET /healthz`, the Oura callback, the Google Calendar callback (`plans/day-plan.md` Q3), the five `POST /v1/auth/` routes, and `GET /v1/demo` and `POST /v1/demo/start` (`plans/demo-account.md`) needs a Bearer token (`plans/api-auth.md`, `plans/email-auth.md` D1). With `WEB_DIR` set, the gateway also serves the built web page with no token: `GET /` and `GET /assets/{file}`, only files read from that folder at start, which hold no user data (`plans/public-web.md`). The gateway is reached from outside this machine only through the HTTPS edge (`deploy/ec2/SETUP.md`), which ends TLS and forwards to a port published on 127.0.0.1 only. Every compose file publishes every port on 127.0.0.1 only, and the API is never served over plain HTTP beyond this machine. `X-Forwarded-For` is read only from peers in `TRUSTED_PROXIES`; `X-Forwarded-Proto` is never read. The `/v1/auth/` routes and `POST /v1/demo/start` are rate-limited per client IP (`plans/public-api.md`).
- The EC2 machine's role may only add new objects (never overwrite, read, list or delete) under the backup bucket's `db/`. Backups are private and encrypted; S3 drops each after about 30 days, and the machine keeps the 7 newest (`plans/ec2-stack.md`).

## Auto-merge

<!-- The forbidden list. Add to it freely. Removing a line is the user's call. -->

A `feature` pull request turns on GitHub auto-merge by itself (`feature` skill, step 10) unless it touches anything below. Then it waits for the user to merge.

- All of `gateway/`: auth, tokens, keys, who can reach the API, and every read, write and delete of user data.
- All of `worker/`, plus `data/research/` and `docs/label-spec.md`, which it loads: anything that can charge, changes what is sent to a model, or rewrites stored nights. Its tests too: their fakes keep the paid client out.
- Deploy, Docker, CI, server config: `.github/`, `deploy/`, `.dockerignore`.
- The web app's token, sign-in, settings and page shell: `web/index.html`, `web/src/main.tsx`, `web/src/config.ts`, `web/src/lib/api.ts`, `web/src/lib/demo.ts`, `web/src/lib/onboarding.ts`, `web/src/lib/screens.ts`, `web/src/lib/settings.ts`, `web/src/ui/App.tsx`, `web/src/ui/Auth.tsx`, `web/src/ui/Onboarding.tsx`, `web/src/ui/Settings.tsx`, `web/src/ui/common.tsx`.
- Other ways to leak or delete user data: `scripts/` (runs with every setting of the secrets file), and `.gitignore`, which keeps that file and the health-data snapshot out of this public repo.
- The phone app: its token storage, gateway address and HTTPS check, sign-in, account, settings, privacy and onboarding code, shared input code, app shell and entry point, lint script, TypeScript, bundler and app config, and package files.
- Any migration: `db/migrations/`. Any new delete of stored data.
- Dependencies: `web/package.json`, `web/package-lock.json`, or any new package file (Go's and Python's are under the folders above).
- The check itself: `Makefile`, `.env.example`, `web/scripts/lint.ts`, `web/tsconfig.json`, `web/vite.config.ts`, `web/src/node-shims.d.ts`, `web/src/vite-env.d.ts`, or any new type-declaration file, makefile, .env file or build config file; any test deleted, skipped or loosened. A pull request runs its own copy of these, so it could turn its own check green.
- The rules: `AGENTS.md`, `CLAUDE.md`, `.claude/`, and in `docs/project.md` the Commands, Style, Invariants, Auto-merge, and Agents and skills sections and the Paid calls line.

The check is the GitHub job `checks` (`.github/workflows/ci.yml`): `make setup`, `test-full` with database tests (a test that is skipped, marked todo or expected to fail turns it red), `vet`, `lint`, `build`. A ruleset on `main` requires it for every merge, the owner's too. A branch made before `ci.yml` needs `origin/main` merged in, or the check never starts.

Turn it off (the user's call): `gh api -X PATCH repos/yoman321/sleep_recommendation -F allow_auto_merge=false`. Drop the rule on `main`: `gh api repos/yoman321/sleep_recommendation/rulesets` lists its id, then `gh api -X DELETE repos/yoman321/sleep_recommendation/rulesets/<id>`.

## Agents and skills

The shared agents (`planner`, `plan-grader`, `build-reviewer`, `verifier`) and skills (`triage`, `feature`, `investigate`, `project-status`, `research`, `project-setup`) come from the user's agent kit, through `~/.claude/agents/` and `~/.claude/skills/`; each agent's model and effort are set in its own file there; the main session's come from the user's `~/.claude/settings.json`. The shared skills read this file by heading (Commands → Verify, Databases, Routes; Stack → Paid calls; Invariants): keep those headings. A skill for this repo only goes in `.claude/skills/<name>/SKILL.md`, with a name no shared skill uses: a shared skill wins a name clash. This repo's own skill is `test` (`.claude/skills/test/`): a full regression that brings the worker, web and phone-app packages up to date, then runs `make build`, `vet`, `lint`, `test-full`, and reports each.

The worker's planner model is a product setting, not an agent's: `PLANNER_MODEL` (`docs/architecture.md`). A costlier default there is a Stop-and-ask item.
