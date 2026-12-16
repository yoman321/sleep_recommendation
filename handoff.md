# Handoff

_Last updated: 2026-12-15 (web-app built, reviewed, PR open). The full older file is `git show f754c99:handoff.md`: every build decision, gate API, real-call log and verification up to PR #17._

## Current work: the web app (branch `web-app`, on `email-auth`; plan `plans/web-app.md`, frozen)

- Asked by the user, 2026-12-15: a web front end (login, dashboard of the day's activity, tonight's recommendation as the main part, step-by-step onboarding for new users; "sporty/lifestyle/resting" look), then "yes build what is still open": logout, change password, the login email for the page, the Oura return to the app. Packages approved: Vite, React, TypeScript, Recharts (+ type packages). Token in `sessionStorage`.
- Plan graded (10 findings), all decided under `## Decisions`; none left for the user. Vite 8 builds TSX with its own `oxc.jsx` option, so no `@vitejs/plugin-react`.
- **Built** (commits after the gates `778adf4`): step 1 `/v1/me/login`, `/v1/me/logout`, `/v1/me/password` (`internal/api/self.go`); step 2 `WEB_APP_URL` and the Oura 303 return (`cmd/gateway`, `internal/api/oura.go`); step 3 `web/src/lib`; step 4 the screens, styles, lint, Vite config and make targets; then fixes from the browser look (`94861c3`); then the docs.
- **Gates seen failing before the code** (step 0, stubs marked "stub for the web-app gates"):
  - G1 `logout: status 404, 57 body bytes`; G2 `signed-up user: status 404`; G3 `right current password: status 404`; G4 `change password … with every slot taken: status 404`; G5 `handleSelf("GET /v1/me/login") panicked`; G6 `set: webAppURL "", err <nil>; want http://localhost:5173` and no error for `*`, `/app`, not-in-CORS; G7 `status 200 Location ""…; want 303 "http://localhost:5173/?oura=connected"` (and 400/502/503 JSON for the other four); G8 `GET /v1/me/login: 404`.
  - W1–W4, W6 (`node --test 'tests/*.test.ts'`): 32 tests, 0 pass. 25 `AssertionError`, 7 the stub client's `Error: stub for the web-app gates`.
  - W5 (`worker/tests/test_web_plan_fixture.py`) is a guard and passes at once (plan Decision 1).
- **Gate fixed during the build:** G3 counted one failed login from its own "old password → 401" check, so `failed_logins` was 2, not 1. A good login with the new password now clears the count first. Not relaxed: it still asserts exactly 1 after one wrong current password.
- **Browser look, 2026-12-15** (test database only, gateway on 127.0.0.1:18080, page on localhost:5173, seeded by a throwaway script; the look users were deleted after):
  - 1280 px: sign-in; dashboard (tonight card with timeline, explanation, warning, tip, reasons; today's stats, 7-day steps with a missing day empty and today in coral, heart-rate line, workouts; last night tiles); settings (email shown, wrong current password shows the field error).
  - 390 px: sign-in, dashboard (no sideways scroll: `scrollWidth` = `innerWidth`), onboarding for a user with no `onboarding_step` (5 steps; a reload kept step 4; Oura not set up shows its own message; skip → done → empty dashboard with dashes, not zeros), sign-up showing the "email not set up" message.
  - Fixed from it: the Oura 503 showed the email text; workouts were newest first; numbers wrapped in tiles; settings opened scrolled down; an empty plan card was too tall on phones; lowercase gateway messages.
  - `make smoke` (with the new `/v1/me/login` and logout checks) passed against a test-database gateway.
- Verified 2026-12-15: `make test-full` (9 Go packages ok, 161 worker tests, 32 web tests), `vet`, `lint`, `build` all exit 0; the 8 Go gates ran, none skipped. Build review: 1 finding (medium, the G3 change), Applied, in `plans/web-app.impl-review.md`.
- Next: the user reviews the web-app PR (base `email-auth`).

## Where things stand

- `main` has PRs #10 to #17: Go gateway (schema, CRUD, API tokens, CORS, Oura OAuth and sync, scheduler, night reads), research tables, the Python worker (nights, then one plan per person per evening; Claude when `PLANNER=claude`). Skills in `.claude/skills/` (`triage`, `feature`, `investigate`, `project-status`).
- Open PRs: #19 email sign-in (`email-auth`; the web app, PR #21, is merged into it). `day-plan` (PR #22) sits on `web-app`.
- Merged into `main`: PR #20, the `feature` skill now branches from `origin/main` (`git fetch origin`, then `git checkout --no-track -b <feature> origin/main`; review diff `origin/main...<feature>`). `main` was merged into `email-auth` to clear its `handoff.md` conflict.
- Claude plans every evening from the main checkout (`make worker-run` in a Terminal tab; about 1.1 cents per evening).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only.
- `sleep_planner` holds the user's real Oura data; tests and the browser look use `sleep_planner_test`.
- API auth: 404 for another user's id; tokens `slp_…`, 90 days. Email sign-in tokens are the same kind, named `email login`.
- Change password revokes every token, the caller's too, and returns one new token (as reset does). Logout revokes only the caller's.
- In the sandbox: `make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"`. npm needs `npm_config_cache` in the scratch area; Vite's watcher does not fire, so restart `make web-dev` after an edit (`docs/gotchas.md`).

## Needs the user

1. Review and merge the email-auth PR (#19); it now holds the web app too. Then point PR #22 at `main`. Then, for your own user: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password to set one.
2. For email sign-in: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` in `.env` (e.g. Gmail with an app password). Agents cannot edit `.env`. No real mail has been sent yet.
3. For the web app: `CORS_ORIGINS=http://localhost:5173` and `WEB_APP_URL=http://localhost:5173` in `.env`, restart the gateway, then `make web-dev`.
4. On or after 2026-12-22: claim the Max plan's API credits (auto-reload off, $20 monthly limit). Reminder `claim-max-api-credits` fires 2026-12-22 09:00.
5. Read the evening plans; look at `label_runs` and `nights` after a while.
6. Not run yet: the first scheduled `daily` sync check; `make up`; a real Oura connect through the web app.
7. The subagent rule for `AGENTS.md` (proposed in chat earlier) is not in the file yet.

## Open work

- `BACKLOG.md`: sign-up from other devices (TLS), a mail queue; web follow-ups (serve `web/dist`, sync now and notices, delete account, themes, Oura permission notices); generic connections route resets `status`; error logs carry the panic value and `err`; LLM wind-down not tied to the 60-minute rule; `CORS_ORIGINS` port range.
- Accepted while on 127.0.0.1 only (email-auth A8, A9; web-app A7): anyone who can reach the gateway can use up the 100-mails-an-hour cap, or keep a known email locked; a stolen token can lock its own login via wrong current passwords.
