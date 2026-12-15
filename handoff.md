# Handoff

_Last updated: 2026-12-15 (web-app gates). The full older file is `git show f754c99:handoff.md`: every build decision, gate API, real-call log and verification up to PR #17._

## Current work: the web app (branch `web-app`, on `email-auth`; plan `plans/web-app.md`, frozen)

- Asked by the user, 2026-12-15: a web front end (login, dashboard of the day's activity, tonight's recommendation as the main part, step-by-step onboarding for new users; "sporty/lifestyle/resting" look), then "yes build what is still open": logout, change password, the login email for the page, the Oura return to the app. Packages approved: Vite, React, TypeScript, Recharts (+ type packages). Token in `sessionStorage`.
- Plan graded (10 findings), all decided under `## Decisions`; none left for the user. Vite 8 builds TSX with its own oxc option (`oxc.jsx`), so no `@vitejs/plugin-react` is needed.
- `web/` installed 2026-12-15 with `npm install --save-exact`: vite 8.4.4, react/react-dom 19.3.1, recharts 3.11.3, typescript 7.0.2, @types/react 19.3.4, @types/react-dom 19.3.0 (lockfile `web/package-lock.json`; `react-is` comes in as a Recharts peer, A8). In the sandbox npm needs `npm_config_cache` in the scratch area and network to registry.npmjs.org.
- **Gates seen failing before the code** (step 0, stubs marked "stub for the web-app gates"):
  - G1 `logout: status 404, 57 body bytes`; G2 `signed-up user: status 404`; G3 `right current password: status 404`; G4 `change password … with every slot taken: status 404`; G5 `handleSelf("GET /v1/me/login") panicked`; G6 `set: webAppURL "", err <nil>; want http://localhost:5173` and no error for `*`, `/app`, not-in-CORS; G7 `status 200 Location ""…; want 303 "http://localhost:5173/?oura=connected"` (and 400/502/503 JSON for the other four); G8 `GET /v1/me/login: 404`.
  - W1–W4, W6 (`node --test 'tests/*.test.ts'`): 32 tests, 0 pass. 25 `AssertionError` (e.g. `'' !== '9,312'`, `'' !== '2 h 15 min'`), 7 the stub client's `Error: stub for the web-app gates`. `tsc --noEmit` passes on the stubs.
  - W5 (`worker/tests/test_web_plan_fixture.py`) is a guard and passes at once (plan Decision 1): the fixture is a real `llm_fakes.make_plan(NoModel())` plan plus one tip.
- Next: build steps 1 to 5 of the plan, then verify, review, PR (base `email-auth`).

## Where things stand

- `main` has PRs #10 to #17: Go gateway (schema, CRUD, API tokens, CORS, Oura OAuth and sync, scheduler, night reads), research tables, the Python worker (nights, then one plan per person per evening; Claude when `PLANNER=claude`). Skills in `.claude/skills/` (`triage`, `feature`, `investigate`, `project-status`).
- Claude plans every evening from the main checkout (`make worker-run` in a Terminal tab; about 1.1 cents per evening).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only.
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`.
- API auth: 404 for another user's id; tokens `slp_…`, 90 days. Email sign-in tokens are the same kind, named `email login`.
- In the sandbox: `make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"`.

## Needs the user

1. Review and merge the email-auth PR (#19), then PR #20 (feature skill branches from `origin/main`; both edit `handoff.md`, so the second needs a one-file merge). Then, for your own user: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password to set one.
2. For email sign-in: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` in `.env` (e.g. Gmail with an app password). Agents cannot edit `.env`. No real mail has been sent yet: tests use a fake sender and a fake SMTP server.
3. On or after 2026-12-22: claim the Max plan's API credits (auto-reload off, $20 monthly limit). Reminder `claim-max-api-credits` fires 2026-12-22 09:00.
4. Read the evening plans; look at `label_runs` and `nights` after a while.
5. Not run yet: the first scheduled `daily` sync check; `make up`.
6. When the front end's dev server exists: `CORS_ORIGINS` in `.env` (e.g. `http://localhost:5173`).
7. The subagent rule for `AGENTS.md` (proposed in chat earlier) is not in the file yet.

## Open work

- `BACKLOG.md`: email sign-in follow-ups (logout, change password, email on `/v1/me`, sign-up from other devices, a mail queue); Oura connect ends on the callback JSON (task 2 fixes it); generic connections route resets `status`; error logs carry the panic value and `err`; LLM wind-down not tied to the 60-minute rule; `CORS_ORIGINS` port range.
- Accepted while on 127.0.0.1 only (plan A8, A9): anyone who can reach the gateway can use up the 100-mails-an-hour cap, or keep a known email locked.
