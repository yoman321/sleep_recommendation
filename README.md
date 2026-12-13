# Sleep planner

Tells busy people when to wind down, stop training and cut caffeine tonight, based on tomorrow's calendar, today's training load and their own sleep history. Data comes from Oura, Whoop and a work calendar; the plan goes back into the person's calendar.

The full design is in the project's architecture doc ("Sleep planner: system architecture"). Two services share one Postgres database: a **Go gateway** that talks to the outside world, and a **Python worker** that labels nights, decides plans and explains them.

**What exists today:** the Postgres schema, the Go gateway's basic CRUD API over every core table, and connecting an Oura account through OAuth (tokens stored sealed). No Oura data sync, webhooks, scheduler, Python worker or LLM yet. See [handoff.md](handoff.md) for what comes next.

## Layout

```
AGENTS.md                 rules for coding agents (CLAUDE.md imports it)
BACKLOG.md                work not yet started
handoff.md                where the work stands, next step
plans/                    one spec per feature (made by plan sessions)
docs/gotchas.md           known issues, symptom → fix
db/migrations/            SQL migrations shared by the gateway and (later) the worker
gateway/                  Go service
  cmd/gateway/            entry point: serve, or `migrate` / `migrate down`
  internal/api/           HTTP routes, JSON errors, request logging
  internal/store/         table specs, models, input validation, generic CRUD
  internal/auth/          token sealing (AES-256-GCM), OAuth state, PKCE and code exchange
  internal/db/            Postgres pool (UTC everywhere) and the migration runner
  Dockerfile
deploy/compose.yaml       Postgres + gateway for local use
scripts/smoke.sh          curl walkthrough of every endpoint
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

**With a Homebrew Postgres instead:** create a database (`createdb sleep_planner`), set `DATABASE_URL` and `TEST_DATABASE_URL` in `.env` to point at it (for example `postgres://localhost:5432/sleep_planner?sslmode=disable`), then `make migrate` and `make run`.

Then check it:

```bash
curl -s localhost:8080/healthz
```

```bash
make smoke
```

**`TOKEN_ENC_KEY`** is the key that seals OAuth tokens before they are stored. Make one with `openssl rand -base64 32` and put it in `.env`. It must be base64 of exactly 32 bytes, or the gateway stops at start with an error naming the var. Leave it empty if you don't need provider connections yet: the gateway still starts.

**Oura.** Register an app at `https://cloud.ouraring.com/oauth/applications` with redirect URI `http://localhost:8080/v1/oauth/oura/callback`. Put `OURA_CLIENT_ID` and `OURA_CLIENT_SECRET` in `.env`, next to `TOKEN_ENC_KEY`. `OURA_REDIRECT_URL`, `OURA_AUTH_URL` and `OURA_API_URL` have working defaults (see `.env.example`). `OURA_USE_SANDBOX=true` makes the Oura client read Oura's sample data (`/v2/sandbox/usercollection/...`) instead of the person's own; the default is `false`. If the id, the secret or the key is missing, the gateway still starts, and the Oura routes answer 503 `not_configured`.

`make setup` makes `.env` from `.env.example` if it's missing and downloads Go modules. `make test-unit` runs the unit tests only. `make test-full` also runs the database tests, and fails if `TEST_DATABASE_URL` is not set rather than skipping them. `make test-one RUN=TestCRUD PKG=./internal/api` runs one test. `make vet` typechecks, `make lint` checks gofmt formatting. The database tests create their own user and delete it afterwards, so pointing them at the dev database is safe. Run tests through `make`: a bare `go test` doesn't load `.env`. `make help` lists every target.

## API

All routes are JSON. IDs are UUIDs. Every time is RFC 3339 on the way in (any offset) and UTC on the way out.

| Route | What it does |
| --- | --- |
| `GET /healthz` | 200 when the database is reachable |
| `POST /v1/users`, `GET /v1/users` | Create, list |
| `GET`, `PUT`, `DELETE /v1/users/{userID}` | Read, replace, delete. Delete removes all of the user's data. |
| `POST /v1/users/{userID}/{resource}` | Create, or update the existing row with the same natural key (201 when new, 200 when updated) |
| `GET /v1/users/{userID}/{resource}` | List, newest first. `?from=&to=` (date or RFC 3339, half-open `[from, to)`) and `?limit=` (default 100, max 1000) |
| `GET`, `PUT`, `DELETE /v1/users/{userID}/{resource}/{id}` | Read, replace, delete one row |
| `GET /v1/users/{userID}/connections/oura/authorize` | Open in a browser. Saves a one-time state (10 minutes) and sends a 302 to Oura's allow screen. Unknown user: 404. |
| `GET /v1/oauth/oura/callback?code=&state=` | Where Oura sends the person back. Stores the `oura` connection as `active`, with its tokens sealed, and returns it. Bad, used or expired state: 400 `invalid_state`. Person said no: 400 `oauth_denied`. Oura refused the code: 502 `oauth_exchange_failed`. |

| Resource | Natural key (upsert) | Filtered on |
| --- | --- | --- |
| `connections` | provider | created_at |
| `sleep-sessions` | source, source_id | start_at |
| `workouts` | source, source_id | start_at |
| `busy-blocks` | source, source_id | start_at |
| `daily-scores` | source, source_id | day |
| `manual-logs` | source, source_id (made by the server if omitted) | occurred_at |
| `nights` | day | day |
| `recommendations` | none: every POST adds a plan run; the newest for a night is current | night |

Example:

```bash
curl -s -X POST localhost:8080/v1/users/$USER_ID/workouts -H 'Content-Type: application/json' -d '{
  "source": "whoop", "source_id": "abc123", "sport": "running",
  "start_at": "2026-12-12T18:30:00-05:00", "end_at": "2026-12-12T19:15:00-05:00",
  "tz": "America/Toronto", "strain": 10.8 }'
```

Errors look like `{"error": {"code": "invalid", "message": "must be after start_at", "field": "end_at"}}`. Unknown JSON fields are rejected, so typos fail loudly. Oura permission errors (409 `oura_not_connected` or `oura_reconnect_needed`) will also carry an `action_url`, the authorize route above. No route returns them yet: the sync route comes in a later phase.

## Design rules this follows

- **Safe to run twice.** Core rows are keyed by the provider's own ID, `(user_id, source, source_id)`, and a repeated create updates the row instead of duplicating it.
- **UTC everywhere.** Timestamps are `timestamptz`, the database session runs in UTC and the API returns UTC. Each event keeps the person's time zone at that moment in `tz` (an IANA name, or a fixed offset when that is all a provider gives).
- **Raw layer is append-only.** `raw_payloads` refuses updates at the database level. Nothing writes to it yet; the fetchers will.
- **Least data.** `busy_blocks` has start, end and time zone only: there is no column for a title, attendees or a location.

## Privacy

Health data and work calendars are both sensitive, so these hold from the first version:

- OAuth tokens are stored only encrypted (AES-256-GCM, key from `TOKEN_ENC_KEY`). The API never returns them; a connection only reports `has_tokens`.
- Request logs record the route pattern, status and duration only: no bodies, IDs or health values.
- Deleting a user deletes every row they own, raw payloads included.
- Secrets live in `.env`, which is git-ignored. The compose password `sleep-dev-only` is for local development only.

Still to come: per-source consent screens, export of all data as JSON and Parquet, and webhook verification.
