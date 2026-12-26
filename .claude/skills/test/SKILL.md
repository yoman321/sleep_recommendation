---
name: test
description: Use when the user asks to run the tests, a full regression, or types /test. Brings the worker, web and phone-app packages up to date, builds everything, then runs vet, lint and every Go, Python, web and phone-app test (make test-full), and reports what passed and what failed. Changes no code.
---

# Test: full regression, change nothing

Bring every part up to date, build it, then run every check. Run from the repo root (or the worktree you are working in).

## Rules

- Change no code, plans or docs. No commits. Installing packages from the lock files is allowed: that is what `make worker-setup` and `make web-setup` do.
- Run everything through `make`. A bare `go test` does not load `.env`, so database tests skip.
- Never print `.env`, tokens or keys.
- Run every step even if one before it failed, so the user sees every problem at once. The one exception: if step 1 or 2 fails, say the later results may be stale.

## Steps

1. **Worker packages.** Run `make worker-setup`. It installs `worker/requirements.txt` into `worker/.venv` and skips what is already there. If it fails with `OSStatus -26276` or a certificate error, that is the sandbox: run it again outside the sandbox. If `worker/.venv` is a symlink (a worktree), skip this step: the main folder owns it.
2. **Web packages.** Run `make web-setup` only if `web/node_modules` is missing, or `web/package-lock.json` is newer than `web/node_modules/.package-lock.json`:
   `[ ! -d web/node_modules ] || [ web/package-lock.json -nt web/node_modules/.package-lock.json ] && echo stale`.
   It wipes and reinstalls `node_modules`, so never run it when nothing changed. Run it outside the sandbox from the start: in the sandbox npm cannot write `~/.npm` (it says "root-owned files" or `EPERM`), and it has already wiped `node_modules` by then. If `web/node_modules` is a symlink (a worktree), skip this step.
2b. **Phone-app packages.** Run `make mobile-setup` only if `mobile/node_modules` is missing, or `mobile/package-lock.json` is newer than `mobile/node_modules/.package-lock.json`:
   `[ ! -d mobile/node_modules ] || [ mobile/package-lock.json -nt mobile/node_modules/.package-lock.json ] && echo stale`.
   Same cautions as the web step: it wipes `node_modules`, run it outside the sandbox, skip it if `mobile/node_modules` is a symlink. It needs Node 26+.
3. **Build.** `make build`: the gateway binary and the web app.
4. **Typecheck.** `make vet`: Go, the worker byte-compiled, TypeScript.
5. **Lint.** `make lint`.
6. **Every test.** `make test-full`: Go, Python, web and phone-app tests, database tests too. It applies the migrations to the test database first.
   - If `make` prints `.env: Operation not permitted`, the sandbox hid `.env`, so `TEST_DATABASE_URL` looks unset. Run `make test-full` again outside the sandbox, and tell the user it ran without the sandbox.
   - `make test-full` stops at the first Go failure, so the worker and web tests do not run. If Go failed, run the rest yourself, outside the sandbox, with `.env` loaded but never printed:
     `( set -a; . ./.env; set +a; export DATABASE_URL="$TEST_DATABASE_URL"; (cd gateway && go run ./cmd/gateway migrate >/dev/null); (cd worker && .venv/bin/python -m pytest -q); (cd web && node --test 'tests/*.test.ts'); (cd mobile && node --test 'tests/*.test.ts') )`
   - If it still fails because `TEST_DATABASE_URL` is unset or the database is down, say so. Do not count it as a test failure. Point to `make db-up` or the Homebrew Postgres line in `docs/project.md`.

## Answer

- Lead with one line: all passed, or what failed.
- A table: each step, what it did (for steps 1 and 2: ran, skipped up to date, or skipped symlink), pass or fail.
- The test counts: Go packages ok, worker tests passed, web tests passed, phone-app tests passed, and how many skipped.
- For each failure: the step, the failing test or check, and the lines it printed that show why. Paste the real output, trimmed to what matters.
- If a gateway or worker is running, say it still runs the old code until restarted (`docs/project.md`, Commands). Do not restart it.
- Do not fix anything. If something needs fixing, say what in one line, and ask whether to fix it with the `feature` skill (or `investigate` if the cause is not clear).
