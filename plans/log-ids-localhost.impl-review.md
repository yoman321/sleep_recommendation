# Impl review: log-ids-localhost

Gates: G1, G2, G3 files unchanged between e73f76b and HEAD. No gate finding.

1. **Medium** — plan Design 2 build check, `handoff.md:10`. The plan says to run `make db-up` and connect with `psql` through the `.env.example` URL (`localhost:55432`), to prove the move to IPv4-only `127.0.0.1` still works when `localhost` resolves to `::1` first. The build skipped it ("Docker Desktop was not running"). Why it breaks: the plan step is not built, and the claim that the dev database still connects is unchecked. Fix: start Docker, run `make db-up`, connect with `psql` through the `.env.example` URL, and record the result in `handoff.md`. If it fails, change `.env.example` and the `db-up` text to `127.0.0.1`.

2. **Low** — `gateway/internal/api/middleware.go:28` and `respond.go:74`. The `panic` value, the `stack` and `err` are still logged and can quote an id. Why it breaks: the invariant says "never ids". The plan accepts this (A1, A2) and `BACKLOG.md` now lists it, so this is a known gap, not a defect in the build. Fix: none now. Keep the BACKLOG entry.

## Decisions

1. **Applied, another way.** Docker Desktop was not running, and the sandbox cannot start it. The question the check asks: does `localhost:55432` still connect when the server listens on `127.0.0.1` only? Tested without Docker: a listener on `127.0.0.1:55439` only, then `psql "postgres://sleep:x@localhost:55439/sleep_planner"`. libpq tried `::1` (refused), then `127.0.0.1`, and the listener logged `ACCEPTED from ('127.0.0.1', ...)`. The worker uses libpq (psycopg). The gateway uses pgx, which resolves the host and tries each address in turn (`pgconn/pgconn.go` L217 to L223, v5.13.0). `make db-up` itself is still not run; listed in the PR as open.
2. **No change.** Known gap (plan A1, A2), listed in `BACKLOG.md`.
