# Gotchas

Symptom → fix. Delete an entry once its cause is fixed.

- Homebrew Postgres exits with "postmaster became multithreaded during startup" → start it with `LC_ALL=en_US.UTF-8` in front (`LC_ALL=en_US.UTF-8 pg_ctl -D /opt/homebrew/var/postgresql@16 start`).
- `TEST_DATABASE_URL=... make test-full` still uses the `.env` value (the Makefile's `-include .env` + `export` beats the shell) → pass it as a make variable: `make test-full TEST_DATABASE_URL=...`, or set it in `.env`.
- In a Claude session, `make test-full` says "TEST_DATABASE_URL is not set" → the sandbox hides `.env` from `make`. Pass it as a make variable: `make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"`.
- In a Claude session, `git checkout` or `git stash` fails with "unable to unlink 'AGENTS.md': Operation not permitted" → the sandbox keeps `AGENTS.md` read-only. Run that git command in your own terminal.
- In a Claude session, `gh` fails with "x509: OSStatus -26276" → the sandbox blocks the macOS certificate check for Go tools. Run `gh` outside the sandbox.
- A migration round-trip gate (like `TestMigration0003RoundTrip`) fails right after a new migration is added: `MigrateDown` undoes the newest one → run it on `migrationsUpTo(t, "NNNN")` (`gateway/internal/db/migrate_copy_test.go`).
- In a Claude session, `make worker-setup` fails with "SSLCertVerificationError('OSStatus -26276')" → the sandbox blocks pip's certificate check. In a worktree, reuse the main checkout's packages: add a `.pth` file in `worker/.venv/lib/python3.14/site-packages/` holding the main `worker/.venv/.../site-packages` path.
- Two sessions run `make test-full` on one test database, and one has a migration the other lacks → give each branch its own: `createdb -h localhost sleep_planner_test_<name>`, then `make test-full TEST_DATABASE_URL='postgres://<you>@localhost:5432/sleep_planner_test_<name>?sslmode=disable'`.
- In a fresh worktree, `make test-full` or `make vet` fails with "worker/.venv/bin/python: No such file", and `make worker-setup` in the sandbox fails with "OSStatus -26276" → link the main checkout's venv: `ln -s <main checkout>/worker/.venv worker/.venv` (same `requirements.txt`), or run `make worker-setup` in your own terminal.
- In a Claude session, `git push -u` prints "could not lock config file .git/config: Operation not permitted" → the sandbox blocks `.git/config`; the push itself worked ("Everything up-to-date" on a retry). Ignore it, or set the upstream in your own terminal.
- A new feature branch is missing commits that are on GitHub, or `git checkout -b` prints "could not lock config file .git/config" in a Claude session → local `main` was stale, and tracking writes `.git/config`. Run `git fetch origin`, then `git checkout --no-track -b <feature> origin/main`.
- In a Claude session, a shell command that writes under `.claude/skills/` fails with "Operation not permitted" → the sandbox blocks that folder for shell commands. Use the Edit or Write tool, which works there.
- In a Claude session, `npm ci` (or `make web-setup`) fails with "EPERM" on `~/.npm/_cacache` → the sandbox blocks the home npm cache. Set `npm_config_cache` to a folder in the session scratch area, and allow network to registry.npmjs.org; or run `make web-setup` in your own terminal.
- In a Claude session, the page from `make web-dev` keeps showing old code after an edit → Vite's file watcher gets no events in the sandbox. Restart the dev server (with `--force` to clear its cache), then reload the page.
- A skill typed as `/name` does nothing, or opens something else → its name is a built-in command (`/status` was). Rename the skill folder and its `name:` line; never reuse a built-in command name.
