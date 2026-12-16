# Handoff

_Last updated: 2026-12-15 (day-plan graded, waiting on the user's answers). Older detail: `git show a57e301:handoff.md` (web-app) and `git show f754c99:handoff.md` (up to PR #17)._

## Current work: advice all day (branch `day-plan`, on `web-app`; plan `plans/day-plan.md`, graded, NOT frozen)

- Asked by the user, 2026-12-15: advice at every time of day the app is opened, from calendar and health data ("coffee by 9", "lunch", "no more coffee"); then "Yes, start the plan" for all-day advice with the calendar first. A design mockup of five moments is in the user's Design artifact "Sleep planner, deeper dashboard" (not code).
- Branch `day-plan` is made from `web-app` (PR #21 is not merged), because phase 3 needs `web/`. An assumption, stated to the user.
- Three phases, one PR each, stacked: 1 calendar in (Google free/busy into `busy_blocks`, gates C1–C8); 2 day plan in the worker (`rules-2.toml`, calendar wake, `wake_daylight`/`coffee_by`/`lunch_by`, first plan 05:00, re-plans on change, gates D1–D7); 3 the page (`web/src/lib/now.ts`, gates N1–N4).
- Graded: 9 findings (1 high, 5 medium, 3 low). All decided under `## Decisions`: 7 Applied, 2 Applied pending a user answer (Q4, Q6).
- **Blocked on the user:** Q1–Q11 under `## Questions for the user`. Once answered: apply them, set the status to frozen, then phase 1 gates.
- Before any phase 1 code: check A1 (Google `freeBusy` shape, scope, token URL, PKCE with a secret, 127.0.0.1 redirect) against Google's docs or a real call.

## Before that: the web app (branch `web-app`, PR #21, plan `plans/web-app.md`, frozen)

- Built, verified and reviewed 2026-12-15. `make test-full` (9 Go packages, 161 worker tests, 32 web tests), `vet`, `lint`, `build` all exit 0; the 8 Go gates ran. Build review: 1 finding, Applied. Full details: `git show a57e301:handoff.md`.
- Demo left running by that session (test database only): gateway on 127.0.0.1:18080, page on localhost:5174 (5173 is used by another app on this Mac). Look users `pat-look@example.com` and `nova-look@example.com` are in `sleep_planner_test`.

## Where things stand

- `main` has PRs #10 to #17: Go gateway (schema, CRUD, API tokens, CORS, Oura OAuth and sync, scheduler, night reads), research tables, the Python worker (nights, then one plan per person per evening; Claude when `PLANNER=claude`). Skills in `.claude/skills/` (`triage`, `feature`, `investigate`, `project-status`).
- Open PRs: #19 email sign-in (`email-auth`), #20 feature skill branches from `origin/main`, #21 web app (`web-app`, on `email-auth`). `day-plan` sits on `web-app`, not pushed.
- Claude plans every evening from the main checkout (`make worker-run` in a Terminal tab; about 1.1 cents per evening).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only.
- `sleep_planner` holds the user's real Oura data; tests and the browser look use `sleep_planner_test`.
- API auth: 404 for another user's id; tokens `slp_…`, 90 days. Email sign-in tokens are the same kind, named `email login`.
- Change password revokes every token, the caller's too, and returns one new token (as reset does). Logout revokes only the caller's.
- In the sandbox: `make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"`. npm needs `npm_config_cache` in the scratch area; Vite's watcher does not fire, so restart `make web-dev` after an edit (`docs/gotchas.md`).

## Needs the user

1. Review and merge the email-auth PR (#19), then PR #20 (both edit `handoff.md`, so the second needs a one-file merge), then the web-app PR. Then, for your own user: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password to set one.
2. For email sign-in: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` in `.env` (e.g. Gmail with an app password). Agents cannot edit `.env`. No real mail has been sent yet.
3. For the web app: `CORS_ORIGINS=http://localhost:5173` and `WEB_APP_URL=http://localhost:5173` in `.env`, restart the gateway, then `make web-dev`.
4. On or after 2026-12-22: claim the Max plan's API credits (auto-reload off, $20 monthly limit). Reminder `claim-max-api-credits` fires 2026-12-22 09:00.
5. Read the evening plans; look at `label_runs` and `nights` after a while.
6. Not run yet: the first scheduled `daily` sync check; `make up`; a real Oura connect through the web app.
7. The subagent rule for `AGENTS.md` (proposed in chat earlier) is not in the file yet.

## Open work

- `BACKLOG.md`: sign-up from other devices (TLS), a mail queue; web follow-ups (serve `web/dist`, sync now and notices, delete account, themes, Oura permission notices); generic connections route resets `status`; error logs carry the panic value and `err`; LLM wind-down not tied to the 60-minute rule; `CORS_ORIGINS` port range.
- Accepted while on 127.0.0.1 only (email-auth A8, A9; web-app A7): anyone who can reach the gateway can use up the 100-mails-an-hour cap, or keep a known email locked; a stolen token can lock its own login via wrong current passwords.
