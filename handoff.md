# Handoff

_Last updated: 2026-12-12_

## Where things stand

The baseline Go gateway is in place: Postgres schema (`db/migrations/0001_init`), a migration runner, and CRUD endpoints for users, connections, sleep sessions, workouts, busy blocks, daily scores, manual logs, nights and recommendations.

The repo now follows `AGENTS.md`, filled in from `AGENTS_template.md`. `CLAUDE.md` imports it. New make targets match its Commands block: `setup`, `test-unit`, `test-full`, `test-one`, `lint`. `BACKLOG.md` and `docs/gotchas.md` exist. No `plans/` yet.

Checked on 2026-12-12 against Homebrew Postgres 16 with a scratch database (dropped after): `make test-unit`, `make test-full`, `make test-one RUN=TestCRUD PKG=./internal/api`, `make vet`, `make lint`, `make build` all pass. `make test-full` exits 1 when `TEST_DATABASE_URL` is unset. `make lint` exits 1 on a badly formatted file. `make setup` makes `.env` in a scratch copy of the repo. A second run the same day also passed: migrations down and up, the built `gateway/bin/gateway` served `/healthz`, `scripts/smoke.sh` passed (21 calls, all 2xx), and request logs held no IDs. Docker was not running, so `make up` is still unchecked.

## Next step

**Plan session for Week 1, Oura in.** Write `plans/oura-ingest.md`. Notes to plan from:

1. Register an Oura API application (OAuth only; personal access tokens were retired in December 2025). Note the redirect URL.
2. `internal/auth`: the Oura OAuth flow. Tokens encrypted with AES-GCM before they go into `connections.access_token_enc` / `refresh_token_enc`. Key from an env var, added to `.env.example`, never to the repo.
3. `internal/providers/oura`: a client with a rate limiter and backoff. Backfill sleep sessions and daily sleep and readiness scores into `raw_payloads`, append-only, with a content hash.
4. `internal/normalize`: map Oura responses into `sleep_sessions` and `daily_scores` through the store's `Create`, which already upserts on `source_id`.
5. Done when months of real sleep data can be queried in Postgres.

Check Oura's current field names, scopes and rate limits before planning the client. A rate limiter must be local code or get dependency approval (`AGENTS.md` Boundaries).

## Needs a human

Agents may not do these under `AGENTS.md` Boundaries:

- `git init` and the first commit. `.gitignore` already keeps `.env` out.
- Run `make up` once and fix what breaks. The Docker image and `deploy/compose.yaml` have never run. Both count as deploy manifests.

## Decisions made so far

- **Upserts by natural key** live in `internal/store` table specs (`conflict` field). Recommendations are the exception.
- **Manual logs** take an optional client `source_id` so a retried submit doesn't duplicate. The server makes a UUID when it's missing.
- **Labels and flags on `nights` are JSONB** for now, so the Python labeller can version them without a migration per label. Move hot labels to columns if queries need it.
- **`tz` columns** accept an IANA zone or a fixed offset like `-05:00`, since providers differ.
- **Migrations** are plain SQL with a small runner in the gateway, so the Python worker can share the files.
- **Lint is `gofmt -l` only.** No golangci-lint or staticcheck, since adding one needs dependency approval.
- **`make test-full` refuses to run without `TEST_DATABASE_URL`**, so a gate can't look green just because the database tests skipped.
