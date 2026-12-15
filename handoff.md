# Handoff

_Last updated: 2026-12-15 (email-auth). The full older file is `git show f754c99:handoff.md`: every build decision, gate API, real-call log and verification up to PR #17._

## Current work: email + password sign-in (branch `email-auth`, plan `plans/email-auth.md`, frozen)

- Asked by the user, 2026-12-15: email/password sign-up with a 6-digit email code, so people make their own account. User picks ("Yes, all four picks"): D1 the five `POST /v1/auth/` routes need no token (invariant change approved); D2 mail through stdlib `net/smtp`, `SMTP_*` in `.env`; D3 front end packages Vite, React, TS, Recharts (task 2); D4 front end keeps the token in sessionStorage (task 2). D5 (answered in chat): a password reset revokes every other token of the user.
- Done: plan written, graded (11 findings), decided (all applied, #1 another way), frozen. Gates committed alone with compile-only stubs (each stub commented "stub for the email-auth gates").
- **Gates seen failing (2026-12-15, before any implementation):**
  - G1 `TestPasswordHash`: `hash 0 bytes, salt 0 bytes, iter 0; want 32, 16, 600000`. `TestEmailCode`: `code "" is not 6 digits`.
  - G2 `TestEmailAuthInputs`: `email = " Ann@Example.COM ", want ann@example.com`; every bad email/password/code/zone `err = <nil>, want a ValidationError`.
  - G3 `TestFormat`: `no blank line between headers and body: ""`. `TestSendNeedsSTARTTLS`, `TestSendGood`, `TestSendWrongCertName`: `the fake SMTP server did not finish` (the stub Send never connects).
  - G4 `TestLoadMail`: `a full setting: loadMail = <nil>, <nil>; want a sender`.
  - G5 `TestMigration0007RoundTrip`: `schema_migrations = [0001 … 0006], want 0001 to 0007`.
  - G6–G11, G14–G16: `signup …: status 404, want 202` (no route). G11 first fails on `user set-email: unknown command`.
  - G12 `TestEmailAuthMailOff`: `status 404` for signup/forgot, then at a fixture: `relation "auth_emails" does not exist`. G13 `TestEmailAuthRoutesOpen`: `with an extra field: status 404`, then the same missing relation. Rerun both after step 1 (plan, Order of work 0).
  - G13 unit `TestHandleAuthOnlyFive`: `handleAuth("GET /v1/users/{userID}") did not panic`.
  - G17 `TestUserSetEmail`: `unknown command "user set-email"`.
  - G18 `TestHashSlots`: `hash slots: 0, want 4`.
- G11 note: the D5 part uses a user from signup+verify, so the user's `api_tokens` are exactly 3 (verify, CLI, reset), as the plan says.
- Next: step 1 of the plan's Order of work (migration, `auth` functions, stores, inputs), then mail, routes, CLI, docs; verify; build review; PR. Then task 2: the web front end (`web/`), same flow, with the Oura return fix.

## Where things stand

- `main` has PRs #10 to #17: Go gateway (schema, CRUD, API tokens, CORS, Oura OAuth and sync, scheduler, night reads), research tables, the Python worker (nights, then one plan per person per evening; Claude when `PLANNER=claude`). Skills in `.claude/skills/` (`triage`, `feature`, `investigate`, `project-status`).
- Claude plans every evening from the main checkout (`make worker-run` in a Terminal tab; about 1.1 cents per evening).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only.
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`.
- API auth: 404 for another user's id; tokens `slp_…`, 90 days.
- In the sandbox: `make test-full TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"`.

## Needs the user

1. Make a token for your real user (`make admin ARGS='token create --user <id> --name laptop'`), or, once email-auth merges, `make admin ARGS='user set-email --user <id> --email <you>'` and use Forgot password.
2. On or after 2026-12-22: claim the Max plan's API credits (auto-reload off, $20 monthly limit). Reminder `claim-max-api-credits` fires 2026-12-22 09:00.
3. Read the evening plans; look at `label_runs` and `nights` after a while.
4. Not run yet: the first scheduled `daily` sync check; `make up`.
5. When the front end's dev server exists: `CORS_ORIGINS` in `.env` (e.g. `http://localhost:5173`).
6. For email sign-in: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` in `.env` (e.g. Gmail with an app password). Agents cannot edit `.env`.
7. The subagent rule for `AGENTS.md` (proposed in chat earlier) is not in the file yet.

## Open work

- `BACKLOG.md`: Oura connect ends on the callback JSON (task 2 fixes it); generic connections route resets `status`; error logs carry the panic value and `err`; LLM wind-down not tied to the 60-minute rule; `CORS_ORIGINS` port range.
