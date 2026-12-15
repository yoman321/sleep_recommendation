# Backlog

Work not yet started. Roughly in build-plan order.

- Oura in (Week 1): `plans/oura-ingest.md` (frozen). Phases 1 to 6 done. Real ring synced 2026-12-13, all 19 types ok. See `handoff.md` "Phase 6 results".
- Oura webhooks: subscriptions, GET challenge, `x-oura-signature` check. Needs a public HTTPS URL, so it comes after API auth.
- Scheduled sync: `plans/oura-scheduled-sync.md` (frozen). Phases 1 to 4 built and green. Phase 5, a real run against the user's ring for a day, needs a human. See `handoff.md`.
- Frontend: show Oura permission errors and notices, with their `action_url` as a button.
- Disconnect that also revokes the token at Oura.
- Oura nights phase 5 and sleep plan phase 5: real runs on the user's data. Need a human, and the research PR merged for the plans.
- Whoop in: same shape as Oura.
- Work calendar in (Google, Microsoft): busy times only, into `busy_blocks`.
- Python worker: night labeller, rule plans and the Claude planner with tips are built (`plans/oura-nights.md`, `plans/sleep-plan.md`, `plans/llm-planner.md` phases 1 and 2). The Claude planner's phase 3, a real run with the user's credentials, needs a human.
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
- Auth on the API. Required before the gateway is reachable from anywhere but localhost.
- Per-source consent screens.
- Export all of a user's data as JSON and Parquet.
- Tables not made yet: `jobs` (`label_runs` and `plan_runs` plus a timer are enough for one worker), `deliveries`, `eval_results`.
- No endpoints yet for `workout_links` and `raw_payloads`. Add only if something needs them.

## Found while working

- `raw_payloads` keeps an exact copy of every provider response, but `busy_blocks` must never hold titles, attendees or locations. A full calendar events response would put those in `raw_payloads`. Decide before calendar work: use free/busy-only APIs, or strip fields before storing raw.
- The public `Connection` (and so the callback's 200 body and `GET /connections`) does not show `missing_scopes`. The plan surfaces refused scopes only through the sync `notice`. Decide whether the connection should show them too.
- `PUT`/`POST /v1/users/{userID}/connections` can still set an `oura` row to `status=active` by hand, with no tokens. The plan's permission checks (phase 3 and 4) should treat "active but no tokens" as not connected, or the generic route should refuse it.
- The authorize route is a plain GET with no auth, so anyone who can reach localhost can start a connect for any user id. Fine while the API stays on localhost; fix with API auth.
- `internalError` in `gateway/internal/api/respond.go` logs `r.URL.Path`, which holds user ids (seen as `path=/v1/users/<uuid>/...`). `AGENTS.md` says logs hold the route pattern, never ids. Log `r.Pattern` instead. Found while writing the phase 3 gates.
- An Oura refresh holds a database transaction (one pool connection) open across the HTTP call to the token URL, up to its 15 s timeout. The plan asks for this (row lock), and it is fine for one person. With many users syncing at once it could use up the pool. Still open: the scheduler (2026-12-13) runs one person at a time, so it holds at most one such connection. Revisit when runs go parallel.
- A sync's 5xx and 429 retries really wait (1 s, 2 s, or `Retry-After` up to 60 s), inside the HTTP request. A sync with many failing types can take minutes, and the caller's HTTP timeout may cut it off. Found while building phase 4. Still open for the hand route: the scheduler (2026-12-13) has no HTTP caller, so there the waits are harmless, under its 10-minute run limit.
- In `syncSamples` (`gateway/internal/providers/oura/sync.go`), a sample window that fails (status `failed`) and a later window refused for a missing scope leave the type `skipped_scope`. The failure is lost, so the run is kept with the windows that worked, not undone as D5 of `plans/oura-scheduled-sync.md` wants. Rare (a 5xx, then a scope refusal, in one type). Fix: keep `failed` once set. No gate covers it. Found while building scheduled-sync phase 2.
- Two gateways on one database: an undone run (`failed`, `discarded`) writes its `sync_runs` row after its rollback, so after the per-person lock is let go. In that gap a second gateway can take the lock, find the person still due, and run them again. The plan puts the row there on purpose, and accepts one gateway (A8). G18 covers only a kept run. Fix if two gateways ever run: undo the data to a savepoint inside the run's transaction, then add the row and commit, so the lock is held until the row is in. Found while building scheduled-sync phase 4.
- Daytime heart-rate gaps: v1 night flags look only at what touches the main sleep. Out of `plans/oura-nights.md`.
- An LLM plan's reason `text` is never checked against the plan's values. The first real Claude plan (2026-12-15) said the wind-down rule sets "three hours", but `wind_down_minutes_before_bedtime` is 60. Decide: check numbers in reason texts as `explanation_matches` does, or accept it. Found in the real run of `plans/llm-prompt-3.md` phase 2b.
