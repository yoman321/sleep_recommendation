# Handoff

_Last updated: 2026-12-15 (email-auth). The full older file is `git show f754c99:handoff.md`: every build decision, gate API, real-call log and verification up to PR #17._

## Current work: email + password sign-in (branch `email-auth`, plan `plans/email-auth.md`, frozen)

- Asked by the user, 2026-12-15: email/password sign-up with a 6-digit email code, so people make their own account. User picks ("Yes, all four picks"): D1 the five `POST /v1/auth/` routes need no token (invariant changed in `docs/project.md`); D2 mail through stdlib `net/smtp`, `SMTP_*` in `.env`; D3 front end packages Vite, React, TS, Recharts (task 2); D4 front end keeps the token in sessionStorage (task 2). D5 (answered in chat): a password reset revokes every other token of the user.
- **Built**, all plan steps 1 to 5: migration `0007_email_auth` (`user_logins`, `auth_emails`); `internal/auth` `HashPassword`/`CheckPassword`/`DummyCheck` (PBKDF2-SHA256, 600000) and `NewEmailCode`/`CheckEmailCode`; `internal/store/email_auth.go` (inputs, `Logins`, `AuthEmails`), `APITokens.RevokeAll`; new package `internal/mail` (STARTTLS required, cert checked, 20 s bound); `loadMail` in `cmd/gateway`, called only in `run()`; `internal/api/email_auth.go` (five routes via `handleAuth`, 4 hash slots, mail sent after commit); CLI `user set-email`; docs (README, `.env.example`, `docs/project.md`, `scripts/smoke.sh`, BACKLOG).
- **Gates seen failing before the code** (gates commit `4eff732`): G1 `hash 0 bytes, salt 0 bytes, iter 0; want 32, 16, 600000`; G2 `email = " Ann@Example.COM ", want ann@example.com`; G3 `no blank line between headers and body: ""` and `the fake SMTP server did not finish`; G4 `a full setting: loadMail = <nil>, <nil>; want a sender`; G5 `schema_migrations = [0001 … 0006], want 0001 to 0007`; G6–G11, G14–G16 `signup …: status 404, want 202`; G12, G13 `status 404` (then a missing relation; rerun after step 1: only the 404); G13 unit `handleAuth("GET /v1/users/{userID}") did not panic`; G17 `unknown command "user set-email"`; G18 `hash slots: 0, want 4`.
- **Verified 2026-12-15** (after the review fixes): `make test-full TEST_DATABASE_URL=…sleep_planner_test` all Go packages ok, worker 157 passed; `make vet`, `make lint`, `make build` exit 0. `scripts/smoke.sh` against a gateway on the test database (port 18080): passed, login with an unknown email → 401.
- **Build review** (`plans/email-auth.impl-review.md`): 0 high, 1 medium, 3 low; all applied (handoff rewrite; `SetEmail` claims earlier mail rows; mail sent with `context.WithoutCancel`; Style line).
- Next: push `email-auth`, open the PR. Then task 2: the web front end (`web/`), same flow (plan → grade → gates → build → review → PR), with the Oura return fix. CORS already allows `POST` + `Content-Type`, so a page can call the sign-in routes.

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

1. Review and merge the email-auth PR. Then, for your own user: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password to set one.
2. For email sign-in: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` in `.env` (e.g. Gmail with an app password). Agents cannot edit `.env`. No real mail has been sent yet: tests use a fake sender and a fake SMTP server.
3. On or after 2026-12-22: claim the Max plan's API credits (auto-reload off, $20 monthly limit). Reminder `claim-max-api-credits` fires 2026-12-22 09:00.
4. Read the evening plans; look at `label_runs` and `nights` after a while.
5. Not run yet: the first scheduled `daily` sync check; `make up`.
6. When the front end's dev server exists: `CORS_ORIGINS` in `.env` (e.g. `http://localhost:5173`).
7. The subagent rule for `AGENTS.md` (proposed in chat earlier) is not in the file yet.

## Open work

- `BACKLOG.md`: email sign-in follow-ups (logout, change password, email on `/v1/me`, sign-up from other devices, a mail queue); Oura connect ends on the callback JSON (task 2 fixes it); generic connections route resets `status`; error logs carry the panic value and `err`; LLM wind-down not tied to the 60-minute rule; `CORS_ORIGINS` port range.
- Accepted while on 127.0.0.1 only (plan A8, A9): anyone who can reach the gateway can use up the 100-mails-an-hour cap, or keep a known email locked.
