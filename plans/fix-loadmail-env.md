# Plan: gateway config tests ignore the person's `.env`

_Status: frozen 2026-12-19. Asked by the user: "Yes, fix it", answering "Do you want me to fix `TestLoadMail` with the `feature` skill?"._

## Goal

1. **`make test-full` fails on a good `.env`.** With `.env` loaded it prints:
   `mail_config_test.go:69: loadConfig with SMTP_PORT=465: WEB_APP_URL: "http://localhost:5173" is not in CORS_ORIGINS; add it there too, want nil (the CLI sends no mail)` and `--- FAIL: TestLoadMail`.
   The Makefile does `-include .env` then `export`, so every `.env` setting reaches the `go test` process. `TestLoadMail` (`gateway/cmd/gateway/mail_config_test.go:63-70`) clears `DATABASE_URL`, `TOKEN_ENC_KEY`, `CORS_ORIGINS`, but not `WEB_APP_URL`. `loadConfig` (`main.go:86`) then gets the person's `WEB_APP_URL` with an empty CORS list, and `loadWebAppURL` refuses it. Why it matters: the verify step (`AGENTS.md`) needs `make test-full` green, so every feature is blocked on this machine.
2. **Other tests in the package leak the same way.** Each test that calls `loadConfig` clears only some of what it reads. The settings that can make `loadConfig` fail are `DATABASE_URL`, `TOKEN_ENC_KEY`, `CORS_ORIGINS`, `WEB_APP_URL` (the rest only pick defaults). Checked per test:

   | Test | Clears | Leaks in |
   |---|---|---|
   | `TestLoadMail` (loadConfig part) | DATABASE_URL, TOKEN_ENC_KEY, CORS_ORIGINS | WEB_APP_URL |
   | `TestListenDefault` (`main_test.go:29`) | DATABASE_URL, TOKEN_ENC_KEY, HTTP_ADDR | CORS_ORIGINS, WEB_APP_URL |
   | `TestCORSOriginsConfig` (`cors_config_test.go:45`) | DATABASE_URL, TOKEN_ENC_KEY, CORS_ORIGINS | WEB_APP_URL |
   | `TestWebAppURLConfig` | all four | none |
   | `TestCLIProcess` (`main_test.go:85`, child via `runGateway`, `os.Environ()`) | DATABASE_URL, TOKEN_ENC_KEY | CORS_ORIGINS, WEB_APP_URL |

   Today they pass only because the person's `CORS_ORIGINS` happens to hold their `WEB_APP_URL`. Why it matters: a test's result should not depend on the person's settings. Worse, `TestCLIProcess`'s "token create for an unknown user" case checks only exit 1 and one stderr line, so a leaked bad setting makes it pass for the wrong reason.
   `SMTP_*` and `PLAN_AT_LOCAL` are read only in `run()`'s server path, which no test reaches; `TestLoadMail` sets all five `SMTP_*` itself. Nothing under `gateway/internal` reads a setting (`grep 'os.Getenv("'` outside tests: no match).

**Done when** G1–G4 pass, and `make test-full`, `make vet`, `make lint`, `make build` pass (the person's own `make test-full`, with their `.env`, too).

## Design

The fix is test code only. `loadConfig`, `loadWebAppURL` and `loadMail` do not change: refusing a `WEB_APP_URL` that is not in `CORS_ORIGINS` is right.

### 1 and 2. Clear every gateway setting once, in `TestMain`

- `gateway/cmd/gateway/main_test.go`: add `var configEnv = []string{...}`, the 28 settings the package's non-test code reads:
  - `os.Getenv` in `main.go`: `DATABASE_URL`, `MIGRATE_ON_START`, `OURA_SCHEDULER`, `GCAL_SCHEDULER`, `TOKEN_ENC_KEY`, `CORS_ORIGINS`, `WEB_APP_URL`, `OURA_CLIENT_ID`, `OURA_CLIENT_SECRET`, `OURA_USE_SANDBOX`, `GCAL_CLIENT_ID`, `GCAL_CLIENT_SECRET`, `LOG_LEVEL`, `PLAN_AT_LOCAL` (14).
  - `envOr` in `main.go`: `HTTP_ADDR`, `MIGRATIONS_DIR`, `OURA_REDIRECT_URL`, `OURA_AUTH_URL`, `OURA_API_URL`, `GCAL_REDIRECT_URL`, `GCAL_AUTH_URL`, `GCAL_TOKEN_URL`, `GCAL_API_URL` (9).
  - `os.Getenv` in `mail_config.go`: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` (5).
  - Never `TEST_DATABASE_URL` or `GATEWAY_TEST_MAIN`: the database tests and the child process need them.
- `TestMain`: in the branch that runs the tests (not the `GATEWAY_TEST_MAIN=1` branch, which is the child gateway and must keep the env `runGateway` gives it), `os.Unsetenv` each name in `configEnv` before `m.Run()`. On an error, write the name (never a value) to stderr and `os.Exit(1)`.
- Why `TestMain` and not more `t.Setenv` lines in each test: one place covers every test in the package, now and later, and the `TestCLIProcess` child too, since `runGateway` builds its env from `os.Environ()`. Per-test lines need four edits in three files, and the next new test can forget again; `TestLoadMail` is that mistake. Each test still sets what it needs with `t.Setenv`, which restores to "unset" afterwards.
- Why unset and not set to "": `loadConfig` and `loadMail` read with `os.Getenv`, which gives "" for both. Unset is the true clean state.
- The existing `t.Setenv(..., "")` lines stay. They now repeat the clean state, but removing them is a drive-by edit.
- Why a fixed list and not "every var in `.env.example`": the list is what the code reads, checked by G3; `.env.example` also holds worker settings and `TEST_DATABASE_URL`.

### Keeping the list whole

- G3 below scans the package's non-test `.go` files for `os.Getenv("X")`, `os.LookupEnv("X")` and `envOr("X"` and fails if a name is missing from `configEnv`. So a new gateway setting without a `configEnv` entry fails `make test-unit`, naming it.
- G4 below guards the `TestMain` loop itself. G3's "unset" check proves nothing when the outer env is already empty (CI, `make test-unit` without `.env`), so G4 runs the package's config tests in a child of the test binary with leaked values it sets itself. Removing the loop then fails `make test-unit` on every machine.

### Docs

- `docs/project.md`, Style, one line: tests in `gateway/cmd/gateway` start with every gateway setting unset (`configEnv`, `TestMain`); a new setting goes in `configEnv`, or `TestConfigEnvCleared` fails.
- `handoff.md` rewritten whole. `BACKLOG.md`: the two out-of-scope lines below.

## Invariants this keeps

- Secrets stay server-side, never in logs (`AGENTS.md` Scope; `docs/project.md`: tokens never logged, passwords never logged). `.env` holds `TOKEN_ENC_KEY`, `SMTP_PASSWORD`, `OURA_CLIENT_SECRET`, `GCAL_CLIENT_SECRET`. `TestMain` and G3 print setting names only, never a value.
- Tests never call the network: unchanged. Clearing `OURA_API_URL` and the `GCAL_*_URL`s makes `loadConfig` pick the real hosts as defaults, but no test in this package makes a request to them.
- No invariant under `docs/project.md` "Invariants" changes.

## Gates

The bug is in test code, so the failing behavior is the test package taking settings from outside. G1 and G2 show it by giving `go test` an outer env, the way `make` does. They run `go test` directly from `gateway/`, never through `make`: the Makefile's `-include .env` beats shell variables (`docs/gotchas.md`), and the sandbox hides `.env`. G3 and G4 are the lasting guards inside the repo. Commit G3, G4 and the stub first, run G1–G4, paste each failure in the PR.

G2 and the verify step use this branch's own test database, never the shared `sleep_planner_test` (`docs/gotchas.md`: branches with different migrations clash there). Make it once: `createdb -h localhost sleep_planner_test_fix_loadmail_env`. Its URL, called `$TDB` below: `postgres://localhost:5432/sleep_planner_test_fix_loadmail_env?sslmode=disable`. Verify runs `make test-full TEST_DATABASE_URL="$TDB"`.

- **G1** the reported failure, by command. Values as in the person's `.env` (A1):
  `cd gateway && CORS_ORIGINS=http://localhost:5173 WEB_APP_URL=http://localhost:5173 go test -count=1 -run '^TestLoadMail$' ./cmd/gateway`
  Before: exit 1, exactly 1 `--- FAIL:` line (`TestLoadMail`), and the output holds `WEB_APP_URL: "http://localhost:5173" is not in CORS_ORIGINS`. After: exit 0, `ok`, 0 `--- FAIL:` lines.
- **G2** every leak, by command, database on:
  `cd gateway && TEST_DATABASE_URL="$TDB" CORS_ORIGINS='*' WEB_APP_URL=http://127.0.0.1:5173 TOKEN_ENC_KEY=not-base64 HTTP_ADDR=:1 go test -count=1 -v -run '^(TestLoadMail|TestListenDefault|TestCORSOriginsConfig|TestWebAppURLConfig|TestCLIProcess)$' ./cmd/gateway`
  Before: exactly 4 `--- FAIL:` lines, for `TestLoadMail`, `TestListenDefault`, `TestCORSOriginsConfig`, `TestCLIProcess` (its "user create" case exits 1), and 1 `--- PASS:` (`TestWebAppURLConfig`). `TOKEN_ENC_KEY` and `HTTP_ADDR` are guards: every test already sets them. After: 5 `--- PASS:` lines, 0 `--- FAIL:`, 0 `--- SKIP:` (`TestCLIProcess` must run, not skip).
- **G3** `TestConfigEnvCleared`, unit, `main_test.go`, no database. It globs `*.go` in its own directory, skips `_test.go`, and collects every name matched by `(?:os\.Getenv|os\.LookupEnv|envOr)\("([A-Z0-9_]+)"`. Asserts: at least 1 name found; every found name is in `configEnv` (the error lists the missing names and their count); `configEnv` holds neither `TEST_DATABASE_URL` nor `GATEWAY_TEST_MAIN`; and `os.LookupEnv` reports each `configEnv` name unset when the test runs (proof `TestMain` cleared them; under G2's env this part fails without the `TestMain` loop). Gate commit: `var configEnv []string`, commented "stub for the fix-loadmail-env gates". Before: fails with 28 names missing. After: passes.
- **G4** `TestConfigEnvIgnoresOuterEnv`, unit, `main_test.go`, no database. It runs `os.Args[0]` (the test binary, as `runGateway` does, but without `GATEWAY_TEST_MAIN=1`, so the child runs tests, not the gateway) with args `-test.v -test.run '^(TestLoadMail|TestListenDefault|TestCORSOriginsConfig)$'` and env `os.Environ()` plus `GATEWAY_TEST_MAIN=`, `CORS_ORIGINS=*`, `WEB_APP_URL=http://127.0.0.1:5173`, `TOKEN_ENC_KEY=not-base64`, `HTTP_ADDR=:1` (G2's leaked values), with a one-minute timeout. The pattern leaves out G4, so the child never starts another child. Asserts on the child's output and exit: exit 0, 0 `--- FAIL:` lines, exactly 3 `--- PASS:` lines. On failure it prints the child's output (values there are the fake ones above, never the person's). Before (no loop in `TestMain`): exit 1, 3 `--- FAIL:` lines, so G4 fails on any machine, `.env` or not. After: passes.

## Order of work

1. Gates: G3, G4 and the stub in `main_test.go`. Run G1, G2, G3, G4; check each fails for the reason above (not a compile error). Commit alone.
2. Build: fill `configEnv` (28 names), add the unset loop to `TestMain`. Run G1–G4: all pass. Run G2 once more with `-run TestConfigEnvCleared` added: passes.
3. Verify (`AGENTS.md`), then docs, review, ship.

## Assumptions

- A1. The person's `.env` has `WEB_APP_URL=http://localhost:5173` (from the error text) and a `CORS_ORIGINS` that holds it (their `make run` works, and `TestCORSOriginsConfig` passes for them). The sandbox cannot read `.env`, so G1 sets these values itself. The person's own `make test-full` is the final check.
- A2. Every setting read in the package's non-test code is read as `os.Getenv("X")`, `os.LookupEnv("X")` or `envOr("X", ...)` with a literal name. True today; G3 does not see a read with a computed name.
- A3. The `TestCLIProcess` child keeps the rest of `os.Environ()` (`PATH`, `HOME`, Go's cache dirs). Only the 28 settings are cleared.

## Out of scope (to `BACKLOG.md`, "Found while working")

- `TestCLIProcess`, "token create for an unknown user": it checks exit 1 and one stderr line, not the reason. A config error passes it. Asserting the message would make it exact.
- Worker (`worker/tests`) and web tests were not checked for the same `.env` leak (`PLANNER`, `PLAN_AT_LOCAL`, `RULES_FILE`, `PLANNER_BATCH`, all exported by `make test-full`).

## Review

1. **Low** — Gates, G1 and G2. Both are shell commands, not committed tests. The only gate that stays in the repo is G3. Its "unset" half checks nothing when the outer env is empty, which is the case for `make test-unit` without `.env` and for CI. A later edit that removes the `TestMain` loop passes everywhere except on a machine with a `.env`. Smallest fix: add one committed test that sets `WEB_APP_URL=http://localhost:5173` and `CORS_ORIGINS=` in a child run of the test binary (as `runGateway` does) and runs `TestLoadMail` there. Or state in the plan that the `TestMain` loop is guarded only by G1/G2 at build time.
2. **Low** — Gates, G2. The command needs a database named `sleep_planner_test` on `localhost:5432`, and `TestCLIProcess` writes a user into it. `docs/gotchas.md` says branches share that database and can clash. Smallest fix: name the database in G2 as a per-branch one, `sleep_planner_test_fix_loadmail_env`, created with `createdb`.

## Decisions

1. **Applied.** The claim holds: with an empty outer env, `os.LookupEnv` reports every name unset whether or not `TestMain` clears it. Added G4 `TestConfigEnvIgnoresOuterEnv`: a child of the test binary (like `runGateway`, without `GATEWAY_TEST_MAIN=1`) runs `TestLoadMail`, `TestListenDefault`, `TestCORSOriginsConfig` with G2's leaked values set by the test itself; it wants exit 0, 0 `--- FAIL:`, 3 `--- PASS:`. It runs all three, not only `TestLoadMail`, so it covers the `CORS_ORIGINS` leak too. Design, Gates, Done when and Order of work updated.
2. **Applied.** G2 and the verify step now use `sleep_planner_test_fix_loadmail_env`, made once with `createdb -h localhost`, as `docs/gotchas.md` says. This branch adds no migration, but its own database costs one command and rules out the clash.
