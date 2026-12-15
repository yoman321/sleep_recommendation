# Backlog

Work not yet started. Roughly in build-plan order.

- Oura webhooks: subscriptions, GET challenge, `x-oura-signature` check. Needs a public HTTPS URL, so it comes after TLS and a public URL (API auth exists).
- Scheduled sync phase 5 (`plans/oura-scheduled-sync.md`): check a real `daily` run on the user's ring. Needs a human.
- Frontend: show Oura permission errors and notices, with their `action_url` as a button.
- Disconnect that also revokes the token at Oura.
- Whoop in: same shape as Oura.
- Work calendar in (Google, Microsoft): busy times only, into `busy_blocks`.
- The offline eval suite for LLM plans (50 to 100 cases, pass rate). Possible now that a model is wired; its own plan. Out of `plans/llm-planner.md`.
- Per-person consent to send a person's data to a model. v1 has one switch, `PLANNER`, for the whole worker (`plans/llm-planner.md`, A1).
- Tips in the rule plan. A rule plan has `tips` `[]`, always (`plans/llm-planner.md`, L6).
- Prompt caching for the planner call. One call per person per evening, so a 5-minute cache would never be hit today.
- A frontend that shows a plan's tips.
- Plan delivery: calendar events and notifications.
- Re-plans in the evening (a calendar change), including re-asking the model. One plan per night for now.
- Wake time from the calendar (first commitment − prep time). The usual wake is used for now.
- Personal statistics (Layer 2) and experiments (Layer 3) for plans.
- A way to log rested ratings and caffeine (a form). `POST .../manual-logs` exists.
- The worker in `deploy/compose.yaml`. Agents may not edit it; the worker runs by hand (`make worker-run`).
- Whoop, calendar and manual-log labels on nights (strain, busy hours, caffeine, rested rating).
- Workout reconciling (`workout_links`) across sources.
- Removing the `nights` CRUD write routes; the worker owns those rows.
- Parquet export of nights.
- Write the plan back into the person's calendar.
- Webhooks from providers, with verification.
- TLS, CORS and a public URL for the gateway. Token auth exists (`plans/api-auth.md`); the gateway stays on 127.0.0.1 until TLS.
- Rate limits on failed tokens (401s). Needed once the gateway is reachable beyond localhost.
- A JSON answer from the Oura authorize route, `{"authorize_url": ...}`, for a frontend (`plans/api-auth.md`, U4). Today the person gets the link with curl.
- `last_used_at` on API tokens, to spot unused ones (cut from `plans/api-auth.md`).
- Clean up expired and revoked `api_tokens` rows. They stay until their user is deleted.
- Per-source consent screens.
- Export all of a user's data as JSON and Parquet.
- Tables not made yet: `jobs` (`label_runs` and `plan_runs` plus a timer are enough for one worker), `deliveries`, `eval_results`.
- No endpoints yet for `workout_links` and `raw_payloads`. Add only if something needs them.

## Found while working

- `deploy/compose.yaml` publishes Postgres as `"55432:5432"`, on every network interface, with the dev password. Other devices on the network can reach it. Fix: `"127.0.0.1:55432:5432"`. Found while moving the gateway port to 127.0.0.1 (`plans/api-auth.md`).
- `raw_payloads` keeps an exact copy of every provider response, but `busy_blocks` must never hold titles, attendees or locations. A full calendar events response would put those in `raw_payloads`. Decide before calendar work: use free/busy-only APIs, or strip fields before storing raw.
- The public `Connection` (and so the callback's 200 body and `GET /connections`) does not show `missing_scopes`. The plan surfaces refused scopes only through the sync `notice`. Decide whether the connection should show them too.
- `PUT`/`POST /v1/users/{userID}/connections` can still set an `oura` row to `status=active` by hand, with no tokens. The plan's permission checks (phase 3 and 4) should treat "active but no tokens" as not connected, or the generic route should refuse it.
- `internalError` in `gateway/internal/api/respond.go` logs `r.URL.Path`, which holds user ids (seen as `path=/v1/users/<uuid>/...`). `AGENTS.md` says logs hold the route pattern, never ids. Log `r.Pattern` instead. Found while writing the phase 3 gates.
- An Oura refresh holds a database transaction (one pool connection) open across the HTTP call to the token URL, up to its 15 s timeout. The plan asks for this (row lock), and it is fine for one person. With many users syncing at once it could use up the pool. Still open: the scheduler (2026-12-13) runs one person at a time, so it holds at most one such connection. Revisit when runs go parallel.
- A sync's 5xx and 429 retries really wait (1 s, 2 s, or `Retry-After` up to 60 s), inside the HTTP request. A sync with many failing types can take minutes, and the caller's HTTP timeout may cut it off. Found while building phase 4. Still open for the hand route: the scheduler (2026-12-13) has no HTTP caller, so there the waits are harmless, under its 10-minute run limit.
- Two gateways on one database: an undone run (`failed`, `discarded`) writes its `sync_runs` row after its rollback, so after the per-person lock is let go. In that gap a second gateway can take the lock, find the person still due, and run them again. The plan puts the row there on purpose, and accepts one gateway (A8). G18 covers only a kept run. Fix if two gateways ever run: undo the data to a savepoint inside the run's transaction, then add the row and commit, so the lock is held until the row is in. Found while building scheduled-sync phase 4.
- Daytime heart-rate gaps: v1 night flags look only at what touches the main sleep. Out of `plans/oura-nights.md`.
- `research` reason texts are not checked for numbers (`not_checked` in `engine.reason_checks`). Their text paraphrases free research text with many numbers, so an allowed set would be large. Out of `plans/reason-text-check.md`.
- `explanation_matches` reads digits only. "three hours" in an explanation passes. `checks.check_reason` reads number words; the explanation check could too. Out of `plans/reason-text-check.md`.
- An LLM plan's wind-down is not tied to `wind_down_minutes_before_bedtime`. The first real Claude plan winds down 3 hours before bed while citing the 60-minute rule. Decide whether `times_within_rules` should check it. Out of `plans/reason-text-check.md`.
