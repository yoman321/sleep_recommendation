# Handoff

_Last updated: 2026-12-14 (Python worker: `oura-nights` phases 1 to 4 and `sleep-plan` phases 1 to 4 built, on branch `claude/upbeat-panini-634f88`, PR #5)_

## Where things stand

The Go gateway is in place: schema, migrations, CRUD over every core table, Oura OAuth, the Oura sync of 19 data types, and the hourly sync scheduler (all merged to `main`, PR #3).

New on this branch, the **Python worker** in `worker/` (package `sleepworker`):

- **Nights** (`plans/oura-nights.md`, frozen 2026-12-14): one `nights` row per night with labels, flags and 28-day baselines, logged in `label_runs`. Phases 1 to 4 built. Phase 4, the Go read routes R1 to R3 (`gateway/internal/api/reads.go`, `gateway/internal/store/reads.go`), was built last, after the sleep plan, at the user's request. Phase 5 (real run) needs a human.
- **Tonight's plan** (`plans/sleep-plan.md`, frozen 2026-12-14): one rule plan per person per evening in `recommendations`, logged in `plan_runs`. Phases 1 to 4 built. No model is called (S4): every plan is a rule plan, `fallback_reason` `no_model_configured`. Phase 5 (real run) needs a human and the research PR merged.

How it went: the user asked the grade session of `plans/sleep-plan.md` to take over ("freeze the plan now and start building, I overwrite the command"), overriding the one-role-per-session rule. The same session froze both plans, wrote every gate, saw it fail, then built. Answers the user gave (2026-12-14): build part 1 then part 2; R2 add UTC copies of plan times; R5 loosest research limits; every other finding (both plans) gets its smallest fix. The fixes are in the plan bodies, marked "(Review n)"; each plan's "Arbitration" note at the end says so.

Neither plan has been run against the real database `sleep_planner`. The worker has only run against `sleep_planner_test`.

## Verification (2026-12-14, last commit on the branch)

`make test-full` exit 0: Go `ok` in all 6 packages; pytest 93 passed, 1 skipped (P2b: waits for `data/research/findings.csv`). `make test-unit` 80 passed, 14 skipped (database tests). `make vet`, `make lint`, `make build` exit 0.

G2 to G4 (`gateway/internal/api/nights_read_test.go`) first failed with 404 `no such route`, then passed. Each gate was seen failing before its build: the Go migration gates on the missing migration (`schema_migrations = [... 0003]`, `[... 0004]`), the Python gates on the missing modules or functions, then on their asserts. Extra checks, with throwaway changes, not kept:

- W6 fails when `input_range` reads sessions from only 5 days back.
- W15 cannot pass without the label lock: it waits for two lock waiters.
- P12 fails with the plan lock made a no-op ("P12 one recommendations row").
- `python -m sleepworker once` and `run` (SIGTERM after 2 s) on the test database: exit 0, `worker started` / `worker stopped`. With no research files: one ERROR line `plan step off: research or rules not loaded`, exit 0.

## Build decisions (no gate covers them)

1. **Packages** (approved in `oura-nights` D5), from wheels only: `psycopg[binary]==3.3.10`, `pandas==3.1.2`, `pytest==9.2.0`. Pulled in and pinned too: `psycopg-binary==3.3.10`, `numpy==2.5.5`, `python-dateutil==4.0.0`, `tzdata==2026.6`, `iniconfig==2.3.1`, `packaging==26.4`, `pluggy==1.7.0`, `Pygments==2.21.0`. Python 3.14.4 (Homebrew).
2. **`db.connect`** is autocommit; transactions are `conn.transaction()`. The night build sets `isolation_level = REPEATABLE_READ` on the connection (psycopg puts it in its own `BEGIN`), after taking the session lock.
3. **Night writes** use `INSERT ... ON CONFLICT (user_id, day) DO UPDATE ... WHERE (...) IS DISTINCT FROM (...)`, so an unchanged night is not touched. `computed_at = now()` (database time) on a real change.
4. **`input_range`**: sessions and documents from `window_from − 29` days, scores one day more, workouts and battery samples from `window_from − 31` days 00:00 UTC to `window_to + 2` days, half-open.
5. **The full window** follows the plan: `from_day = min(first_day, earliest nights.day)`. When stale rows before `first_day` exist, the next build is `full` once more (the last full's `from_day` differs from `first_day`), then `recent`. The plan's rule, not a bug.
6. **Log lines** carry `time`, `level`, `msg` plus fields. Night build: `night build` with `kind`, `outcome`, `duration_ms`, `nights_written`. Plan: `plan attempt` with `outcome`, `engine_kind`, `fallback_reason`, `duration_ms` (and `reason` when skipped). Errors: class name and SQLSTATE only.
7. **`plan_due` takes `setup=PlanSetup(research, rules, legend, plan_at)`**: the plan names `plan_due(conn, now, planner, after_due_check=None)`, but research and rules are loaded once at start, so they come in this way.
8. **Rule plan reason texts**: research reasons use the finding's `recommendation`. Personal ones are short sentences ("Your usual wake time over 18 usable nights in the last 28 days is 08:40."). The wind-down rule reason says "Start winding down an hour before bed."
9. **An LLM plan's `confidence`** is the rule plan's (same facts). An LLM plan that passes has `engine.checks` = `engine.llm_checks`.
10. **Migration round trips**: `gateway/internal/db/migrate_copy_test.go` `migrationsUpTo(t, "NNNN")`. G21 now uses it for `0003`; G1 (`0004`) and P15 (`0005`) too.
11. **Research fixture** (`worker/tests/fixtures/research/`): 13 real findings (F001, F005 to F008, F010, F014, F016, F021, F028, F029, F042, F044) and their 9 sources, copied from branch `claude/sleep-research-4f312b`.
12. **Read routes (phase 4)**: `labels.refs` is decoded in Go, not cast in SQL, so a non-UUID entry is simply skipped (Review 17). R3's allowed types come from `oura.DataTypes` (all but `ShapeSamples`), passed into `store.DocumentQuery.Types`, so the store does not import `oura`. `from`/`to` on R3 are cast to a date in UTC.

## Gate APIs to keep

- Part 1: `nights.Inputs(sessions, workouts, scores, hr_docs, battery)` with `SESSION_COLUMNS`, `WORKOUT_COLUMNS`, `SCORE_COLUMNS`, `HR_DOC_COLUMNS`, `BATTERY_COLUMNS`; `nights.build_nights(inp, window_from, window_to, first_day=None, last_day=None) -> [{"day", "main_sleep_id", "labels", "flags"}]`; `nights.input_range`, `nights.flatten_night`, `nights.LABEL_KEYS`, `FLAG_KEYS`, `BASELINE_METRICS`; `baselines.for_night(day, values, history) -> (baseline, difference)`; `schedule.State`, `schedule.Run(kind, from_day, to_day)`, `schedule.next_run`; `zones.today`; `runner.run_due(conn, now)`; `jsonlog.JsonFormatter`; `db.connect`.
- Part 2: `research.load_research(dir)`, `ResearchError`; `rules.load_rules(path, research_df) -> Rules(version, knobs)`, `.value`, `.is_user_choice`, `RulesError`; `facts.compute_facts(nights_rows, ratings, night, rules)`, `facts.no_plan_reason`; `rule_plan.make_rule_plan(facts, rules, research, *, tz, night, plan_time) -> {"proposal", "confidence"}`, `rule_plan.utc_times`; `template.explain(plan)`; `checks.Context(night, tz, plan_time, facts, rules, research)`, `checks.run_checks(p, ctx) -> [{"name", "result"}]` (`passed`/`failed`/`not_run`); `planner.Planner`, `NoModel`, `NoModelConfigured`, `planner.make_plan(pl, *, prompt_text, night, tz, plan_time, facts, rules, research)`; `prompt.build_prompt(...)`, `prompt.load_legend`, `NIGHTS_HEADER`, `LEGEND_HEADER`; `runner.read_plan_inputs(conn, uid, night)`, `runner.PlanSetup`, `runner.plan_due(conn, now, pl, *, setup, after_due_check=None)`.

## Decisions made so far

- **Oura nights and the sleep plan frozen with the review fixes** (user, 2026-12-14). R2: UTC copies (`*_utc`) of every plan time. R5: an LLM plan must keep caffeine ≥ 4 h (F007) and workout ≥ 1 h (F014) before bed, ≥ 7 h bed to wake (F044), wake within 60 min of usual, the user's zone, the computed warnings.
- **The one-role-per-session rule was overridden once by the user** (2026-12-14) for this build.
- **The LLM picks the plan, code checks it; no model yet** (user, 2026-12-14, `plans/sleep-plan.md` S2, S4). Until a model is chosen, every plan is a rule plan.
- **Python is the worker's language, with psycopg, pandas and pytest only** (user, 2026-12-14, `plans/oura-nights.md` D5).

- **Upserts by natural key** live in `internal/store` table specs (`conflict` field). Recommendations are the exception. `Tokens.Connect`, `Tokens.Locked` and `SyncState` are hand-written connection SQL, not CRUD. `DeleteBySource` is generated from the spec.
- **Manual logs** take an optional client `source_id` so a retried submit doesn't duplicate.
- **Labels and flags on `nights` are JSONB**, so the Python labeller can version them without a migration per label.
- **`tz` columns** accept an IANA zone or a fixed offset like `-05:00`.
- **Migrations** are plain SQL with a small runner in the gateway, so the Python worker can share the files.
- **Lint is `gofmt -l` only.** Adding a linter needs dependency approval.
- **Oura: take every data type, not just sleep** (user, 2026-12-12). `email` is the one scope not asked for.
- **Ask Oura for 10 scopes, not the plan's 8** (user, 2026-12-13): `personal`, `daily`, `heartrate`, `workout`, `tag`, `session`, `spo2`, `heart_health`, `ring_configuration`, `stress`. Still no `email`. Replaces the plan's list; the plan text stays frozen. Built 2026-12-13.
- **Ignore Oura's `extapi:` scope prefix when checking granted scopes** (user, 2026-12-13, after phase 6 found it). Built and gated.
- **Sync shape: one import, then hourly** (user, 2026-12-13). A person's first sync is an import that backfills their history. After that, a sync runs every hour and only fetches recent data, adding to their data as an append-only log. Planned in `plans/oura-scheduled-sync.md` (frozen 2026-12-13), with the user's answers D1 to D9 there: 180-day import, last 3 days hourly plus last 14 days daily, timer inside the gateway, any failure undoes the run. Phases 1 to 5 done.
- **Tests use their own database, `sleep_planner_test`**; `sleep_planner` holds the user's real Oura data (2026-12-13).
- **Oura connect is a one-time setup** (user, 2026-12-12). The person is asked again only when access is lost or a scope is refused; then the error or `notice` carries a plain `message` and an `action_url`.
- **`make test-full` refuses to run without `TEST_DATABASE_URL`.**
- **Oura plan frozen without a Grade session** (user, 2026-12-12).
- **G14 stays as written, paired with G14b** (user, 2026-12-12).
- **The hand route and `NextRun` share one day rule** (plan, phase 3): `oura.Today` and `oura.ImportDays`. The route's default range is now exactly 180 calendar days in every zone (phase 3 decision 1).
- **Scheduled-sync G6, G9 and G17 stay unchanged as regression guards** (user, 2026-12-13), though they passed before their builds (G6 and G9 phase 2, G17 phase 4).
- **Every sync is one transaction; any failure undoes it** (plan D5; user, 2026-12-13: 'all failures count, network and outages too'). Built in phase 2, for the hand route too. Only the scheduler's 3rd failed try in a row keeps the types that worked (`KeepPartial`, built in phase 4).
- **A failed refresh with `invalid_grant` sets `status=error`** (user, 2026-12-12), not `revoked` as the plan's "Token refresh" section says. **A 401 straight after a good refresh sets `status=revoked`**, as the plan says. Both give 409 `oura_reconnect_needed` with the same `action_url` and the same message, the user's text in `ouraPermissionErrors` (user, 2026-12-12: one message; do not invent a second).
- **Gate APIs to keep**: phase 1 `NewSealer(key []byte)`, `OAuthStates.Save(ctx, OAuthState)`, `RawPayloads.Append(ctx, userID, RawPayloadInput) (bool, error)`, `TimeSeries.Upsert(ctx, userID, []Sample) (inserted, updated int, err error)`. Phase 2 `api.Config{Sealer, Oura}`, `api.OuraConfig{ClientID, ClientSecret, RedirectURL, AuthURL, APIURL, UseSandbox}`, `api.NewServerWithConfig`, `ouraPermission`, `ouraNotConnected`, `ouraReconnectNeeded`, `writeOuraPermissionError(w, userID, p)`. Phase 3 package `oura` with `Config`, `Client`, `Session`, `NewClient`, `Client.Start`, `Session.List`, `ErrReconnectNeeded`; `(*api.Server).requireOuraConnection(w, r, userID) bool`. Phase 4 `normalize.OuraSleep`, `OuraWorkout`, `OuraDailyScore`; the sync response shape `{"types": {"<type>": {"status", "fetched", "inserted", "updated", "deleted", "raw_appended", "rejected"}}, "notice": {...}}`. Phase 5 `oura.DataTypes`, `oura.LookupType`.
- **The scheduler runs inside the gateway, on by default when Oura is configured** (plan D3). `OURA_SCHEDULER=off` turns it off. Built in phase 4.
- **Agents may commit, push a feature branch and open a pull request; never push to `main`, merge, tag or force-push** (user, 2026-12-14, `AGENTS.md` Boundaries). Before a PR: `make test-full`, `make vet`, `make lint`, `make build` pass and this file is current.


## Needs a human

1. **Merge the research PR** (#4, branch `claude/sleep-research-4f312b`), so `data/research/` exists. Until then the worker logs `plan step off` and makes no plans; gate P2b skips.
2. **Real runs.** `oura-nights` phase 5: `make worker-run` against `sleep_planner` for 2 hours, then check `label_runs` and `nights` (README, "The worker builds nights"). `sleep-plan` phase 5: leave it running past 15:00 local and read the plan and its reasons. Agents have not run the worker on the real database.
3. **Review and merge this branch's pull request.** Agents may not merge.
4. **`AGENTS.md`** still says the Python worker is "planned, not started" and lists no worker commands (`make worker-setup`, `worker-run`, `worker-once`). Agents may not edit it.
5. Check the first real scheduled-sync `daily` run (from the last handoff), if not done yet.
6. Run `make up` once; the Docker image and `deploy/compose.yaml` have never run, and the worker is not in them.

## Next step

Merge the research PR, then run the worker against the real data (item 2 above):

```bash
make worker-run
```

Then, in another terminal:

```bash
set -a; . ./.env; set +a; psql "$DATABASE_URL" -c "SELECT kind, from_day, to_day, outcome, nights_written, started_at FROM label_runs ORDER BY started_at DESC LIMIT 5"
```

What to see: one `full` row, `ok`, then about one `recent` row an hour with `nights_written` mostly 0. After 15:00 local, one `plan_runs` row `ok` and one `recommendations` row for tomorrow, `rules-1`, `low`, bedtime near 00:30. Then `GET /v1/users/{id}/nights/2026-12-07/detail` should show 1 main sleep and 1 fragment.
