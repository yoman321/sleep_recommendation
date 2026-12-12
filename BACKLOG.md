# Backlog

Work not yet started. Roughly in build-plan order.

- Oura in (Week 1): OAuth with encrypted tokens, rate-limited client, backfill into `raw_payloads`, map into `sleep_sessions` and `daily_scores`. Needs a plan first: `plans/oura-ingest.md`.
- Whoop in: same shape as Oura.
- Work calendar in (Google, Microsoft): busy times only, into `busy_blocks`.
- Python worker: night labeller, rules engine, plan explanations (LLM, with a template fallback).
- Write the plan back into the person's calendar.
- Webhooks from providers, with verification.
- Auth on the API. Required before the gateway is reachable from anywhere but localhost.
- Per-source consent screens.
- Export all of a user's data as JSON and Parquet.
- Tables not made yet: `jobs`, `deliveries`, `eval_results`.
- No endpoints yet for `workout_links` and `raw_payloads`. Add only if something needs them.

## Found while working

- `raw_payloads` keeps an exact copy of every provider response, but `busy_blocks` must never hold titles, attendees or locations. A full calendar events response would put those in `raw_payloads`. Decide before calendar work: use free/busy-only APIs, or strip fields before storing raw.
