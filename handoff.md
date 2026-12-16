# Handoff

_Last updated: 2026-12-16 (day-plan phase 1 built, verified, reviewed, PR open). Older detail: `git show a57e301:handoff.md` (web-app) and `git show f754c99:handoff.md` (up to PR #17)._

## Current work: advice all day, phase 1 calendar in (branch `day-plan`, on `web-app`; plan `plans/day-plan.md`, frozen)

- Asked by the user, 2026-12-15: advice at every time of day the app is opened, from calendar and health data; "Yes, start the plan"; then "Take all picks" for Q1–Q11 (Google only, free/busy only, open callback route, delete cancelled busy rows in the window and keep old ones, the day items and numbers, wake check, 05:00 first plan and re-plans, Claude on every re-plan with a cap of 6, two calendar numbers to Claude, no meeting names, day items from code only).
- Plan graded (9 findings, all decided), A1 checked against Google's docs (changed: `groups` accepted only empty, any RFC 3339 offset, redirect on `localhost` not `127.0.0.1`), the change re-graded (6 findings, all applied), then frozen.
- Branch `day-plan` was made from `web-app`, because phase 3 needs `web/`. `web-app` is now merged into `email-auth`, so PR #22's base is `email-auth`.
- **Phase 1 built:** gates `d6ef48a` (C1–C8, plus `TestAuthCodeURLExtraParams` and `TestMigration0008RoundTrip`), then `b433d3c`: `auth.Client.ExtraParams`; migration `0008_gcal_sync` (`sync_runs.kind` adds `window`; its down deletes `window` rows); `internal/providers/gcal` (client, `checkBody`, token refresh and 401 path, scheduler every 15 min); `internal/api/gcal.go` (authorize, public callback, sync); `GCAL_*` and `GCAL_SCHEDULER` in `cmd/gateway`. Then the docs.
- **Gates seen failing before the code:** ExtraParams `query has 7 keys, want 9`; 0008 `schema_migrations … want 0001 to 0008`; every route gate `404 "not_found"`; C3 `stub for the day-plan gates`; C7 `0 runs, want 1`. C8's time check first flagged each log line's own `time` stamp; it now skips that key with `schedLogValues`, as the Oura gates do (not relaxed: data values are still checked).
- Verified 2026-12-16: `make test-full` passes (9 Go packages, 161 worker tests, web tests); `vet`, `lint`, `build` exit 0; the gcal gates ran with `-v`, none skipped; `scripts/smoke.sh` passed against a test-database gateway on 18081 (stopped after). The first `make test-full` had 2 worker failures (W17, P10) that did not come back in 4 runs (`BACKLOG.md`, Found while working).
- Assumptions made while building: `GCAL_SCHEDULER=off` mirrors `OURA_SCHEDULER`; the sync route answers `{"busy_blocks": n}`, 409 `gcal_not_connected` with no connection, 502 `gcal_failed` for a refused reply.
- Build review: 4 low findings (`plans/day-plan.impl-review.md`): 2 applied (`checkBody` checks `kind`, `timeMin`, `timeMax` values; README names every `GCAL_*`), 1 rejected (the hand sync route writes no `sync_runs` row, as Oura's), 1 no change. Checks re-run after: all pass.
- Next: the user reviews the phase 1 PR (base `web-app`). Then phase 2 (`day-plan-2`, worker) and phase 3 (`day-plan-3`, web). Phase 4 needs the user: a Google Cloud OAuth client in `.env`, then connect.

## Before that: the web app (branch `web-app`, PR #21, plan `plans/web-app.md`, frozen)

- Built, verified and reviewed 2026-12-15. `make test-full` (9 Go packages, 161 worker tests, 32 web tests), `vet`, `lint`, `build` all exit 0; the 8 Go gates ran. Build review: 1 finding, Applied. Full details: `git show a57e301:handoff.md`.
- Demo left running by that session (test database only): gateway on 127.0.0.1:18080, page on localhost:5174 (5173 is used by another app on this Mac). Look users `pat-look@example.com` and `nova-look@example.com` are in `sleep_planner_test`.

## Where things stand

- `main` has PRs #10 to #17: Go gateway (schema, CRUD, API tokens, CORS, Oura OAuth and sync, scheduler, night reads), research tables, the Python worker (nights, then one plan per person per evening; Claude when `PLANNER=claude`). Skills in `.claude/skills/` (`triage`, `feature`, `investigate`, `project-status`).
- Open PRs: #19 email sign-in (`email-auth`; the web app, PR #21, is merged into it, and so is `main`), #22 day-plan phase 1 (`day-plan`, base `email-auth`; `email-auth` merged into it).
- Merged into `main`: PR #20, the `feature` skill now branches from `origin/main` (`git fetch origin`, then `git checkout --no-track -b <feature> origin/main`; review diff `origin/main...<feature>`).
- Claude plans every evening from the main checkout (`make worker-run` in a Terminal tab; about 1.1 cents per evening).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only.
- `sleep_planner` holds the user's real Oura data; tests and the browser look use `sleep_planner_test`.
- API auth: 404 for another user's id; tokens `slp_…`, 90 days. Email sign-in tokens are the same kind, named `email login`.
- Change password revokes every token, the caller's too, and returns one new token (as reset does). Logout revokes only the caller's.
- In the sandbox: `make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"`. npm needs `npm_config_cache` in the scratch area; Vite's watcher does not fire, so restart `make web-dev` after an edit (`docs/gotchas.md`).

## Needs the user

1. Review and merge the email-auth PR (#19); it holds the web app too. Then PR #22 (its base moves to `main` once `email-auth` is merged and deleted, or by hand). Then, for your own user: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password to set one.
2. For email sign-in: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` in `.env` (e.g. Gmail with an app password). Agents cannot edit `.env`. No real mail has been sent yet.
3. For Google Calendar (after phase 1 merges): make a Google Cloud OAuth client (README, "Google Calendar"), put `GCAL_CLIENT_ID` and `GCAL_CLIENT_SECRET` in `.env`, restart the gateway.
4. For the web app: `CORS_ORIGINS=http://localhost:5173` and `WEB_APP_URL=http://localhost:5173` in `.env`, restart the gateway, then `make web-dev`.
5. On or after 2026-12-22: claim the Max plan's API credits (auto-reload off, $20 monthly limit). Reminder `claim-max-api-credits` fires 2026-12-22 09:00.
6. Read the evening plans; look at `label_runs` and `nights` after a while.
7. Not run yet: the first scheduled `daily` sync check; `make up`; a real Oura connect through the web app.
8. The subagent rule for `AGENTS.md` (proposed in chat earlier) is not in the file yet.

## Open work

- `BACKLOG.md`: sign-up from other devices (TLS), a mail queue; web follow-ups (serve `web/dist`, sync now and notices, delete account, themes, Oura permission notices); generic connections route resets `status`; error logs carry the panic value and `err`; LLM wind-down not tied to the 60-minute rule; `CORS_ORIGINS` port range.
- Accepted while on 127.0.0.1 only (email-auth A8, A9; web-app A7): anyone who can reach the gateway can use up the 100-mails-an-hour cap, or keep a known email locked; a stolen token can lock its own login via wrong current passwords.
