# Backlog

Work not yet started. Roughly in build-plan order.

- Oura in (Week 1): `plans/oura-ingest.md` (frozen). Phases 1 to 5 built and green. Phase 6 (real data, needs a human) not started.
- Oura webhooks: subscriptions, GET challenge, `x-oura-signature` check. Needs a public HTTPS URL, so it comes after API auth.
- Scheduled sync for connected accounts.
- Frontend: show Oura permission errors and notices, with their `action_url` as a button.
- Disconnect that also revokes the token at Oura.
- API routes to read Oura data beyond the typed tables (`provider_documents`, `time_series`). Decide with the LLM plan.
- Whoop in: same shape as Oura.
- Work calendar in (Google, Microsoft): busy times only, into `busy_blocks`.
- Python worker: night labeller, rules engine, plan explanations (LLM, with a template fallback).
- LLM plan: which data the model may see, where it runs, and what leaves the machine. A privacy decision.
- Write the plan back into the person's calendar.
- Webhooks from providers, with verification.
- Auth on the API. Required before the gateway is reachable from anywhere but localhost.
- Per-source consent screens.
- Export all of a user's data as JSON and Parquet.
- Tables not made yet: `jobs`, `deliveries`, `eval_results`.
- No endpoints yet for `workout_links` and `raw_payloads`. Add only if something needs them.

## Found while working

- `raw_payloads` keeps an exact copy of every provider response, but `busy_blocks` must never hold titles, attendees or locations. A full calendar events response would put those in `raw_payloads`. Decide before calendar work: use free/busy-only APIs, or strip fields before storing raw.
- The public `Connection` (and so the callback's 200 body and `GET /connections`) does not show `missing_scopes`. The plan surfaces refused scopes only through the sync `notice`. Decide whether the connection should show them too.
- `PUT`/`POST /v1/users/{userID}/connections` can still set an `oura` row to `status=active` by hand, with no tokens. The plan's permission checks (phase 3 and 4) should treat "active but no tokens" as not connected, or the generic route should refuse it.
- The authorize route is a plain GET with no auth, so anyone who can reach localhost can start a connect for any user id. Fine while the API stays on localhost; fix with API auth.
- `internalError` in `gateway/internal/api/respond.go` logs `r.URL.Path`, which holds user ids (seen as `path=/v1/users/<uuid>/...`). `AGENTS.md` says logs hold the route pattern, never ids. Log `r.Pattern` instead. Found while writing the phase 3 gates.
- An Oura refresh holds a database transaction (one pool connection) open across the HTTP call to the token URL, up to its 15 s timeout. The plan asks for this (row lock), and it is fine for one person. With many users syncing at once it could use up the pool. Revisit with the scheduler.
- A sync's 5xx and 429 retries really wait (1 s, 2 s, or `Retry-After` up to 60 s), inside the HTTP request. A sync with many failing types can take minutes, and the caller's HTTP timeout may cut it off. Fine while it runs by hand; revisit with the scheduler. Found while building phase 4.
- A sync that stops with 409 `oura_reconnect_needed` part way through keeps the rows it already wrote but does not set `last_synced_at`. Decide whether a partial sync should count. Found while building phase 4.
