# Gotchas

Symptom → fix. Delete an entry once its cause is fixed.

- Homebrew Postgres exits with "postmaster became multithreaded during startup" → start it with `LC_ALL=en_US.UTF-8` in front (`LC_ALL=en_US.UTF-8 pg_ctl -D /opt/homebrew/var/postgresql@16 start`).
- `TEST_DATABASE_URL=... make test-full` still uses the `.env` value (the Makefile's `-include .env` + `export` beats the shell) → pass it as a make variable: `make test-full TEST_DATABASE_URL=...`, or set it in `.env`.
- A migration round-trip gate (like `TestMigration0003RoundTrip`) fails right after a new migration is added: `MigrateDown` undoes the newest one → run it on `migrationsUpTo(t, "NNNN")` (`gateway/internal/db/migrate_copy_test.go`).
