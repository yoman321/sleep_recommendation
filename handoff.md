# Handoff

_Last updated: 2026-12-16 (day-plan phase 1 ready to merge; real Google test passed). Older detail: `git show 81d2574:handoff.md` (phase 1 build log), `git show a57e301:handoff.md` (web-app), `git show f754c99:handoff.md` (up to PR #17)._

## Current work: advice all day, phase 1 calendar in (branch `day-plan`, PR #22, base `main`; plan `plans/day-plan.md`, frozen)

- Asked by the user, 2026-12-15: advice at every time of day the app is opened, from calendar and health data. "Take all picks" for Q1–Q11 (Google only, free/busy only, open callback route, delete cancelled busy rows in the window and keep old ones, the day items and numbers, wake check, 05:00 first plan and re-plans, Claude on every re-plan capped at 6, two calendar numbers to Claude, no meeting names, day items from code only).
- **Phase 1 built and reviewed:** gates `d6ef48a`, build `b433d3c`, docs `9315627`, review decisions `de87d28` (4 low findings: 2 applied, 1 rejected, 1 no change; `plans/day-plan.impl-review.md`). Gates were seen failing for missing behavior first. `make test-full`, `vet`, `lint`, `build` pass, re-run after merging `email-auth` in (`81d2574`).
- **Real Google test passed, 2026-12-16** (the user's own Google Cloud project "Sleep recommendation", consent screen in Testing): authorize 200, callback 200 (so Google accepts our PKCE login: plan A9 settled), sync `{"busy_blocks":0}` on an empty calendar, the 15-minute loop logged `outcome: ok`. Then a Busy test event tomorrow 10:00–11:00 Toronto: sync gave 1 row, `start_at` 15:00Z, `end_at` 16:00Z, `tz` America/Toronto, no title anywhere; event deleted, sync gave 0 rows. The test tokens `gcal-test` and `gcal-test-2` are revoked.
- PR #19 (email sign-in, holding the web app, PR #21) is merged into `main`. PR #22 now targets `main`: mergeable, 21 files, all phase 1.
- Next: the user merges PR #22. Then phase 2 on `day-plan-2` from `origin/main` (worker: day items, wake check, re-plans; plan section D1–D7), then phase 3 on `day-plan-3` (web: N1–N4).

## Where things stand

- `main` has PRs #10 to #21: Go gateway (schema, CRUD, API tokens, CORS, Oura OAuth and sync, scheduler, night reads), research tables, the Python worker (nights, then one plan per person per evening; Claude when `PLANNER=claude`), skills, email and password sign-in, the web app in `web/`.
- The user's local setup: `make migrate` ran 0007 and 0008 on `sleep_planner` (0008 is from PR #22, not merged yet; if its file changes before merging, the local database needs a look). The gateway runs from the main checkout (`day-plan`) with `GCAL_*` set; Google Calendar is connected for the user `me`.
- Old branches `email-auth` and `web-app` are merged and still on GitHub; the user may delete them.
- Claude plans every evening from the main checkout (`make worker-run` in a Terminal tab; about 1.1 cents per evening).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only.
- `sleep_planner` holds the user's real Oura data; tests and the browser look use `sleep_planner_test`.
- API auth: 404 for another user's id; tokens `slp_…`, 90 days. Email sign-in tokens are the same kind, named `email login`.
- Change password revokes every token, the caller's too, and returns one new token (as reset does). Logout revokes only the caller's.
- In the sandbox: `make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"`. npm needs `npm_config_cache` in the scratch area; Vite's watcher does not fire, so restart `make web-dev` after an edit (`docs/gotchas.md`).

## Needs the user

1. Merge PR #22 (phase 1). Then `git pull` on `main` before phase 2 starts.
2. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password to set one.
3. For email sign-in: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` in `.env` (e.g. Gmail with an app password). Agents cannot edit `.env`. No real mail has been sent yet.
4. Google Calendar: done. While the consent screen is in Testing, Google ends the connection every 7 days (about 2026-12-23): connect again (authorize link, then Allow). An unused token `gcal-setup` (`ce718ffb-…`) can be revoked.
5. For the web app: `CORS_ORIGINS=http://localhost:5173` and `WEB_APP_URL=http://localhost:5173` in `.env`, restart the gateway, then `make web-dev`.
6. On or after 2026-12-22: claim the Max plan's API credits (auto-reload off, $20 monthly limit). Reminder `claim-max-api-credits` fires 2026-12-22 09:00.
7. Read the evening plans; look at `label_runs` and `nights` after a while.
8. Not run yet: the first scheduled `daily` sync check; `make up`; a real Oura connect through the web app.
9. The subagent rule for `AGENTS.md` (proposed in chat earlier) is not in the file yet.

## Open work

- `BACKLOG.md`: sign-up from other devices (TLS), a mail queue; web follow-ups (serve `web/dist`, sync now and notices, a Connect Google Calendar button (phase 3), delete account, themes, Oura permission notices); generic connections route resets `status`; error logs carry the panic value and `err`; LLM wind-down not tied to the 60-minute rule; `CORS_ORIGINS` port range.
- Accepted while on 127.0.0.1 only (email-auth A8, A9; web-app A7): anyone who can reach the gateway can use up the 100-mails-an-hour cap, or keep a known email locked; a stolen token can lock its own login via wrong current passwords.
