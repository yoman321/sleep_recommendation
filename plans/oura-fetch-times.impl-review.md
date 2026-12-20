# Build review: oura-fetch-times

Ran: `go test ./internal/providers/oura ./internal/store ./internal/api` (test DB) and worker `pytest`: all pass.

## Findings

1. **low**, `gateway/internal/providers/oura/schedule.go:149-170` (`NextRun`). A person who connects after today's morning slot gets an import kept after the slot. Rule 1 then returns the evening branch, so there are no probes and no daily that day. The worker's `_morning_ready` (`runner.py`, `_morning_ready`) is true at once (a kept import started at or after `plan_at`, then an ok build). So the first plan is made right after the import. If the ring has not synced yet, the plan lacks last night, and with a model planner that is the night's one model answer. The evening run brings the night only at 18:00, and the evening re-plan is a rule plan. This is not a regression and the plan does not claim to cover it. Fix: say so in the plan's Assumptions or `docs/project.md`, or, for a smaller change, let the probe branch run when today's only kept sweep is an import and `SleepDay` is not today.

2. **low**, `gateway/internal/api/oura_sched_test.go:167-175`, commit b6808fa (deviation 11). A gate file changed after 8fea9b9. I judge it not a relaxation. The plan counts "first pages only" (Oura requests table, G5, G8). The test still asserts exactly 1 first-page `sleep` request with `end_date` 2026-12-15, and the fake pages `sleep`, so the old `len(reqs) == 1` counted next-page requests, which the plan does not count. Fix: none to the code. Name the change and the reason in the pull request body, since the plan's Decisions do not.

## Deviations judged

1. `schedT0` to 17:30Z, and 2. `TestOuraNextRunMorning` times: fit "Replaced, not relaxed" (slot moves to 17:00Z). Accepted.
3. Start at local midnight: accepted. It keeps the walk free of probes, as the plan says for the 12h scenarios.
4. The 10-min retry is for dailies only: matches Design 2 and `schedule.go` rule 2 (`imported && todaySlot`). Accepted.
5. `SleepDay >= today` (`nightIn`): same as the plan's "= D" except for an impossible later day. Accepted.
6. G1b also covers 422: matches Design 1 (`endRefused`, `sync.go`). Accepted.
7. The fake serves sleep only before `end_date`: matches G2. Accepted.
8. Reading of G5 and W2: consistent with the plan text. Accepted.
9. W4 uses a rule reply: fine; `ModelAnswered` makes no call (`planner.py`). Accepted.
10. `ModelAnswered` for any re-plan of a model-answered night while AI is on (`runner.py`, `_plan_person`): matches Design 5, and the `model_error` re-plan with a call is kept because `_model_planned` is false there. Accepted.
11. See finding 2.

## Checked, no finding

- Gates: after 8fea9b9 only `oura_sched_test.go` changed (finding 2).
- Invariants: `MAX_PLANS` is unchanged. Re-plans insert rows. `ModelAnswered` leaves `model_call` null, so one model answer a night holds. Inactive people are still excluded (`syncPersonSQL` and `ACTIVE_SQL` are unchanged). Runs are all or nothing (`runOne` is unchanged apart from the names list).
- Logs: the one new log line holds the type name only. No id, token or health value.
- Money: no new paid call. `ModelAnswered.propose` raises. The batch window grows, but a batch is the same price per plan.
- Time zones: all new clock times use `localAt` (`time.Date` in the zone) or `datetime.combine(..., zones.zone)`. No midnight plus a duration.
- Races: `ready` needs an ok build that started after the sweep's `finished_at`, and the `sync_runs` row is written at the end of the run. A build that overlaps a sweep cannot count as after it.
- Scope: only the files the plan names changed.

## Decisions (main session)

1. Rejected as a code change, logged: it happens once per person (the connect day, after the slot), it is not a regression, and the plan does not cover it. Added to `BACKLOG.md` with the reviewer's small fix (probe when today's only kept sweep is an import and `SleepDay` is not today).
2. No code change: named, with its reason, in the pull request body.
