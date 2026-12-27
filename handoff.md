# Handoff

_Last updated: 2026-12-26 (public-web built, reviewed, pull request open). Older detail: `git show 7aea873:handoff.md` (phone-section-tabs, mobile-app, public-api, auto-merge, and pointers to everything before)._

## Direction: EC2 replaces homeserver

The user, 2026-12-26, through the top session: "I plan to run this as an ec2 instance, normally fe and be can be on the instance, but the phone app might not be able to be there" and "EC2 replaces homeserver. I start the build for EC2. Real data goes there, not to homeserver". This overrides the hosting choice in `plans/public-api.md` and `deploy/homeserver/`. Nothing is deployed on EC2 yet, and the domain name is not chosen.

Three `feature` tasks, one after another:
1. **public-web** (this one): page and API on one public address, invite code on both sign-up forms.
2. **EC2 stack and guide**: `deploy/ec2/`, Caddy, moving the data. Starts from the list below.
3. **Android APK**, once the address is live. iPhone users open the web page.

## In progress: ec2-stack (branch `claude/ec2-stack-372e5b`, plan `plans/ec2-stack.md`, risk high)

- User answers U1-U4 are in the plan. #50 is merged; this branch is on `main`.
- Round 1 graded and decided. Round 2 graders: invariants `a191c45c43d04fd5d`, gates `a30b8199974e99105`, scope `a13c5a9afdc3fe37d`; planner `ad4bdb8ca7a61d8eb`.

## Current work: public-web (branch `public-web`, plan `plans/public-web.md`, risk high)

- The gateway serves the built page itself when `WEB_DIR` names a build. Oura and Google consent then return to `PUBLIC_URL`. Both sign-up forms have "Invite code". A 429 says how long to wait.
- User answers, 2026-12-26 (Stop-and-ask): the new line in Invariants, yes (after asking what `/assets` is for); consent returns to `PUBLIC_URL` only, yes; `node:26-bookworm-slim` as a build-only image, yes.
- Plan: three grading rounds (13 findings, then 1, then 0; all applied). Gates G1–G8 committed red, then built.
- B1 (Docker) and B2 (Chromium against the real gateway, 390 and 1280 px) passed: 0 CSP violations, every call to the gateway's own address, wrong and real invite codes, the wait text, the day line, the return banner, `make web-dev`.
- Not checked: the phone form on a real phone or simulator; real Oura or Google consent on a public host (no host yet).
- Build review: round 1 had 7 low or medium findings, all fixed; round 2 had one low note, done (`plans/public-web.impl-review.md`, `.r2.md`).
- Verified 2026-12-26 in Docker: `make test-full`, `vet`, `lint`, `build` all 0. Go 223 passed and none skipped, worker 283, web 128, phone 51.
- Pull request open from `public-web` to `main`. The user checks and merges. Auto-merge: off (the diff touches `gateway/`, sign-in screens and Invariants, and Stop-and-ask items came up).
- After merge: nothing to migrate or install. A running gateway needs a restart.

### What the EC2 task needs from here

- **Build:** `docker build -f gateway/Dockerfile --target with-web .` from the repo root (in compose: `target: with-web`). One image holds the API and the page. Use BuildKit (Compose does); the default target is the API alone.
- **Settings:** `PUBLIC_URL=https://<name>` and `SIGNUP=invite`. Leave `WEB_DIR` (the image sets `/web`), `WEB_APP_URL` (defaults to `PUBLIC_URL`) and `CORS_ORIGINS` unset.
- **Without Docker:** `make build`, then `WEB_DIR=../web/dist`, with `HTTP_ADDR` on 127.0.0.1. A new build needs a gateway restart.
- **Port:** the image listens on `:8080` inside. Publish it on 127.0.0.1 only. The security group opens only 80 and 443 for the app.
- **HTTPS edge:** one `reverse_proxy` to the gateway for every path. No CSP and no `Cache-Control` of its own: the gateway sets both. `encode gzip` for `/assets/*` only.
- **Ask first:** the Invariants say every compose file publishes only on 127.0.0.1, and name `deploy/homeserver/EDGE.md` as the edge. Caddy as a compose service on 80/443, or a new edge document, changes that rule: Stop-and-ask.
- **Also needed:** worker and Postgres; backups (homeserver's nightly job read the `backup.postgres` labels; EC2 has none); the same `TOKEN_ENC_KEY` as the moved data; new redirect addresses registered at Oura and Google (`<PUBLIC_URL>/v1/oauth/oura/callback`, `.../gcal/callback`); SMTP; the phone build's `EXPO_PUBLIC_API_URL`.
- `deploy/homeserver/` was not touched. Its stack still builds and serves the API with no page.

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `PLANNER_BATCH` on by default: the night's first plan goes in a batch (stored by ~90 min after `PLAN_AT_LOCAL` at worst).
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`. A paid test run uses its own scratch database (`sleep_planner_try`).
- Phone app: Expo; others get an Android APK, iPhone users the web page from a link (no paid Apple account).
- Auto-merge: the repo setting is on, with the `checks` job required on `main` (`docs/project.md`, "Auto-merge"). Agents keep it off until `AGENTS.md` has the line that allows it (Needs the user, 10).
- Shared skills and agents live in the agent kit, not this repo. A change to them is made there, never by PR here.
- homeserver has no Go or Node: run the toolchain in Docker (`docs/gotchas.md`, last entry). The Mac's sandbox notes are there too.

## Local branches on the Mac: prompt-test-9, prompt-size-test, prompt-test-8 (not pushed)

- `prompt-test-9` = `advice-time-fixes` (prompt-9) plus `scripts/prompt_size_test.py`. The user wants a model call near 10 s (it is ~80 s, mostly thinking). Paid run not done yet: `run --paid --variants A --runs 5 --effort off,low` (`plans/prompt-size-test.md` on that branch).
- `prompt-test-8` has the real prompt-8 results. `prompt-size-test` is the older copy on prompt-7.

## Needs the user

- Do not follow the homeserver runbooks for real data: EC2 replaces it. Wait for the EC2 guide.
- Update the `~/SERVER.md` line "the sleep planner's real Oura data stays on the Mac" once the data has moved (agents cannot edit it).
1. On the Mac's database: `make migrate` (0010, 0011, 0012 if not done), then restart the gateway and the worker. `make demo-snapshot` once in the main folder.
2. The paid speed run on `prompt-test-9` (above).
3. An untracked `.env.swp` was seen in the Mac's repo root. It may hold secrets. Agents never add it. Delete it if vim is closed.
4. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password.
5. For email sign-in: the `SMTP_*` settings. No real mail has been sent yet.
6. Google Calendar in Testing mode ends every 7 days (last known reconnect date: about 2026-12-23).
7. On or after 2026-12-22: claim the Max plan's API credits.
8. Old merged branches on GitHub may be deleted.
9. The phone app was never tried on a real phone: Expo Go (README, "Phone app"), and check its clock times there.
10. Auto-merge: `cp /home/dev/agent-kit/AGENTS.md AGENTS.md` on a branch, then merge it (agents are denied that file). Until that line is on `main`, auto-merge stays off.

## Open work

- Add `Auto-merge` to the "read this file by heading" line in `docs/project.md`, "Agents and skills".
- `BACKLOG.md`. Phase 4 of `plans/day-plan.md`: the real run against the real calendar.
- The worker checks once a minute (`TICK_SECONDS = 60`); a direct model call takes ~80 s.
