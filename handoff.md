# Handoff

_Last updated: 2026-12-16 (day-plan phase 3 built, reviewed, verified; PR #25 open, base `day-plan-2`). Older detail: `git show 0e36947:handoff.md` (phase 2), `git show d5b1563:handoff.md` (phase 1), `git show a57e301:handoff.md` (web-app)._

## Current work: advice all day, phase 3, the web page (branch `day-plan-3`, stacked on `day-plan-2` at 0e36947; plan `plans/day-plan.md`, frozen)

- Asked by the user, 2026-12-16: "run phase 3 first", before merging PR #24 (phase 2). So this branch sits on `day-plan-2`, and its PR's base is `day-plan-2`. When #24 merges, GitHub moves this PR's base to `main` by itself, or retarget it by hand.
- **Gates** `fcdbc4c`: N1–N3 in `web/tests/now.test.ts`, N4 in `web/tests/api.test.ts`. W5 (`worker/tests/test_web_plan_fixture.py`) moved: a stored plan is `make_plan` keys plus `day`, and each web fixture's day must equal the worker's `make_day`. Seen failing for missing behavior: 9 web tests (stubs return null, `[]`, `""`; the old URL). Names in `/private/tmp/claude-501/s/514164067060/scratchpad/gates3-fail.txt`.
- Fixtures made by the worker's own code: `web/tests/fixtures/plan.json` gained its `day`; `web/tests/fixtures/day-plan.json` is the plan's fixed example (Toronto, evening 2026-12-15, blocks 09:30–10:00, 14:00–16:00 and 08:30–09:00 next day).
- **Build** `c6ab100`, `b5f75df`:
  - `web/src/lib/now.ts`: `pickCurrent`, `dayStrip`, `nowCard`, `whyLines`. Texts are fixed there.
  - `api.ts`: the tonight read is `recommendations?from=D&to=D+2&limit=50` and picks the plan for right now; `gcalAuthorize()`. `plan.ts`: `Day`, `DayItem`, `Why` types; `newestFirst`. `onboarding.ts`: `gcalReturn`.
  - `Dashboard.tsx`: `NowCard` (message, "Why now", the 7-item strip) above the old cards. `Settings.tsx`: `GcalCard`, `GCAL_WORDS`. `App.tsx`: the `?gcal=` banner. `Icons.tsx`: `Calendar`, `Bowl`. `styles.css`: the strip (7 columns, 4 under 900 px, 2 under 480 px).
  - `common.tsx`: Google Calendar's 503 `not_configured` gets its own words (the browser look showed the email text).
- **Verified** 2026-12-16: `make test-full` on `sleep_planner_test_dayplan2` exit 0 (Go all ok, 179 worker, 39 web), `vet`, `lint`, `build` exit 0. Run again after the review fixes.
- **Browser look** on test database `sleep_planner_test_dayplan3` only (own gateway on 127.0.0.1:18083, Vite on 5176, the page's clock faked in the tab). At 1280 and 390 px, the five moments said exactly the N2 texts; strip 7 items, one next; no sideways scroll; no label cut off; no title shown. Settings card, `?gcal=connected` banner and URL clean-up work.
- **Build review** `plans/day-plan-3.impl-review.md`: no findings. Checks run again after it: all four exit 0.
- **Real Google test** 2026-12-16, asked by the user: a test event 12-17 08:30–09:00 synced into `busy_blocks` (start, end, tz only); the worker re-planned at 15:11 (wake 08:48 → 07:30, bed 00:32 → 23:15, reason names the 08:30 commitment, 7 day checks passed); the real page at 1280 and 390 px showed the right card, strip and Settings "Connected." Cleaned up: event deleted, block gone after a sync, token `page-test` revoked (401). The user's setup step is not `done`, so the real page opens on setup.
- **PR #25** https://github.com/yoman321/sleep_recommendation/pull/25, base `day-plan-2`. Next: the user merges #24, then #25.

## Decisions made while building (for the PR)

- The N4 tonight test runs at Toronto midnight, before last night's bed. At noon the old code passed it, which is no gate.
- The N4 authorize URL in the test is a local stand-in: `make lint` refuses any URL off this machine, in tests too.
- `nowCard` after bed: bed's own "after" words ("Time to sleep. Lights out.") until midnight. From midnight to the 05:00 plan there is no current plan, so the card hides.
- `whyLines` for the evening items reads the plan's own `reasons` (by `about`); wind-down and bed add "Alarm HH:MM" and the wake reasons.
- `TonightCard` stays as it was, but now gets the current plan, so after midnight it shows last night's plan until its bedtime.

## Where things stand

- `main` has PRs #10 to #23. PR #24 (phase 2) is open, clean and mergeable; the user asked for phase 3 first.
- The main folder is on `day-plan-3` now. The user's worker (PID 59110) runs phase 2 code from `day-plan-2`; the web page needs nothing new from it.
- The look's gateway (18083) and Vite (5176) are stopped. Database `sleep_planner_test_dayplan3` was for the look only and can be dropped.
- Claude plans from the main checkout (`make worker-run`; about 1.1 cents a plan, up to 6 plans a night).

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only.
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test` (this branch: `sleep_planner_test_dayplan2`).
- API auth: 404 for another user's id; tokens `slp_…`, 90 days.
- In the sandbox: `make test-full TEST_DATABASE_URL=...`; `gh` runs outside it; Vite needs a restart after edits (`docs/gotchas.md`).

## Needs the user

1. Merge PR #24 (phase 2), then the phase 3 PR.
2. An untracked `.env.swp` sits in the repo root. It may be a vim copy of `.env` with secrets. It is not in `.gitignore`; agents never add it. Delete it if vim is closed.
3. Your own login: `make admin ARGS='user set-email --user <id> --email <you>'`, then Forgot password.
4. For email sign-in: the `SMTP_*` settings in `.env`. No real mail has been sent yet.
5. Google Calendar: reconnect about 2026-12-23 (Testing mode ends it every 7 days). Now the Settings page can do it.
6. For the web app: `CORS_ORIGINS=http://localhost:5173` and `WEB_APP_URL=http://localhost:5173` in `.env`, restart the gateway, then `make web-dev`.
7. On or after 2026-12-22: claim the Max plan's API credits (reminder `claim-max-api-credits`).
8. Not run yet: the first scheduled `daily` sync check; `make up`; a real Oura connect through the web app.
11. Your gateway now runs with `CORS_ORIGINS` and `WEB_APP_URL` on the command line (port 5177). To keep them, put them in `.env`. Your account's setup is not finished, so the page opens on setup first.
9. The subagent rule for `AGENTS.md` (proposed in chat earlier) is not in the file yet.
10. Old branches `email-auth`, `web-app`, `day-plan` are merged and still on GitHub; you may delete them.

## Open work

- Phase 4 of `plans/day-plan.md`: the real run against the real calendar.
- `BACKLOG.md` "Found while working": a wake after 11:30 nulls the day; the 8 day knobs in the prompt's rule list. Older: TLS, mail queue, web follow-ups, generic connections route resets `status`, error logs, LLM wind-down vs the 60-minute rule, `CORS_ORIGINS` port range.
