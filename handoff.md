# Handoff

_Last updated: 2026-12-15 (Build session, phase 1 of `plans/llm-planner.md`, **stopped before any code**: the plan is wrong about the key header, "Needs a human" item 1; branch `llm-planner-plan`, PR #8)_

## Where things stand

On `main` (PRs #3, #4, #5, #7 merged): the Go gateway (schema, CRUD, Oura OAuth, the 19-type Oura sync, the hourly scheduler, the night read routes), the research tables in `data/research/`, and the **Python worker** in `worker/` (package `sleepworker`). The worker builds `nights` (`plans/oura-nights.md`) and one rule plan per person per evening in `recommendations` (`plans/sleep-plan.md`). No model is called: every plan has `fallback_reason` `no_model_configured`.

On this branch: **`plans/llm-planner.md`** (frozen 2026-12-15 by the user) and now **its gates**, L1 to L13 plus L3b. No implementation yet. The user's decisions are L1 to L8 in the plan (Claude API, `anthropic` SDK approved, Sonnet 5.5, tips dropped when the times fail, no server-side fallback, nightly heart-rate summaries may go to Anthropic).

What this session added:

- `worker/tests/llm_fakes.py`: test helpers. A fake Anthropic client, a local `APIConnectionError(Exception)`, a fake planner, the P3 proposal, tips, and the fixture's flat nights.
- `worker/tests/test_llm_claude.py`: L1, L2, L3, L3b, L4, L5, L11 (no database).
- `worker/tests/test_llm_tips.py`: L6, L7, L8 (the flow), L9 (no database).
- `worker/tests/test_llm_runner.py`: L8 (stored plan through `plan_due`), L10, L12, L13 (database).
- Research fixture: `F038` (regularity), `F100` (referral), `F003` (blank `recommendation`) copied from `data/research/findings.csv`, and sources `windred2024_regularity` and `kapur2017_aasm_osa_testing` from `sources.csv`. Byte-for-byte the same, except `F038`'s `summary`, which ends in ` SENTINEL-PROMPT` (L10).
- The one planned change: `worker/tests/test_checks_flow.py` line 159, `llm-fake-prompt-1` → `llm-fake-prompt-2`. It fails until phase 2.

Only L1, L3b and L12 import `anthropic` (Review LR13). `anthropic` is **not** installed; that is phase 1.

Neither `oura-nights` nor `sleep-plan` has been run against the real database `sleep_planner`. The worker has only run against `sleep_planner_test`.

## Gates seen failing (2026-12-15, before any build)

Each one fails on missing behaviour. None fails on a typo, a test import, or a fixture.

| Gate | Phase | Test(s) | Failure line |
| --- | --- | --- | --- |
| L1 | 1 | `test_l1_package` | `ModuleNotFoundError: No module named 'anthropic'` |
| L2 | 1 | `test_l2_settings` | `AttributeError: module 'sleepworker.config' has no attribute 'planner'` |
| L3 | 1 | `test_l3_request` | `ModuleNotFoundError: No module named 'sleepworker.claude_planner'` |
| L3b | 1 | `test_l3b_request_on_real_sdk` | `ModuleNotFoundError: No module named 'anthropic'` |
| L4 | 1 | `test_l4_answer`, `test_l4_unusable_answer_is_model_error[end_turn, max_tokens, refusal]`, `test_l4_sdk_error_is_model_error` | `ModuleNotFoundError: No module named 'sleepworker.claude_planner'` |
| L5 | 1 | `test_l5_schema` | `ModuleNotFoundError: No module named 'sleepworker.claude_planner'` |
| L6 | 2 | `test_l6_base_tip_passes`, `test_l6_one_change_one_failure[a to m]` (13), `test_l6_passing_cases` (3) | `TypeError: make_plan() got an unexpected keyword argument 'nights_flat'` |
| L7 | 2 | `test_l7_too_many`, `test_l7_duplicate_finding`, `test_l7_not_a_list[not_a_list, missing]` | `TypeError: make_plan() got an unexpected keyword argument 'nights_flat'` |
| L8 | 2 | `test_l8_llm_plan_keeps_passing_tips`, `test_l8_failed_times_drop_tips`, `test_l8_model_error_and_no_model` | `TypeError: make_plan() got an unexpected keyword argument 'nights_flat'` |
| L8 | 2 | `test_l8_plan_due_with_no_model` | `KeyError: 'tips'` |
| L9 | 2 | `test_l9_prompt_version` | `AssertionError: assert 'prompt-1' == 'prompt-2'` |
| L9 | 2 | `test_l9_tips_lines` | `assert "Also give up to 3 tips: ..." in "# Task Propose tonight's sleep plan ..."` |
| L9 | 2 | `test_l9_recent_flat_matches_prompt_csv` | `AttributeError: module 'sleepworker.prompt' has no attribute 'recent_flat'` |
| L10 | 1 | `test_l10_logs_and_secrets[plain, anthropic_log_debug]` | `AttributeError: module 'sleepworker.__main__' has no attribute 'build_planner'` |
| L11 | 1 | `test_l11_off_means_off` | `AttributeError: module 'sleepworker.__main__' has no attribute 'build_planner'` |
| L12 | 1 | `test_l12_no_credentials` | `ModuleNotFoundError: No module named 'anthropic'` |
| L13 | 1 | `test_l13_call_outside_transaction` | `AssertionError: INTRANS` (the model call runs inside the plan transaction today) |
| planned | 2 | `test_checks_flow.py::test_p7_llm_plan_kept` | `AssertionError: assert 'llm-fake-prompt-1' == 'llm-fake-prompt-2'` |

No gate passed before the work exists.

## Verification (2026-12-15, this branch)

- `make test-full`: exit 2. Go `ok` in all 6 packages. pytest: **44 failed, 93 passed**. The 44 are the 43 new gate tests above plus the planned P7 line. The other 93 (all tests from before) pass.
- `make vet`, `make lint`, `make build`: exit 0.
- Ran with `worker/.venv` linked to the main checkout's venv (no `anthropic`) and `.env` copied from the main checkout (`TEST_DATABASE_URL` = `sleep_planner_test` on Homebrew :5432).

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
- **LLM planner** (`plans/llm-planner.md`). Named by the plan: `config.planner()`, `config.planner_model()`; `sleepworker.claude_planner` with `ClaudePlanner(model, client=None)`, `.name`, `.last_call`, `.propose(prompt_text)`, `ClaudeNotConfigured`, `ModelAnswerUnusable`, `SCHEMA`; `__main__.build_planner()`; `planner.make_plan(..., nights_flat=[...])`; `planner.PROMPT_VERSION`; `prompt.recent_flat(nights_rows, night)`; plan keys `tips`, `engine.model_call`, `engine.tip_checks`, `engine.tips_dropped_reason`; `plan attempt` log fields `planner`, `model_stop_reason`, `model_error_class`; ERROR line `planner off: claude not configured` with only `error`.
- **Chosen by this session, where the plan names nothing:**
  1. **`ClaudePlanner.client`** is the attribute that holds the SDK client. L10 swaps it for the fake after `build_planner()`.
  2. **Tip results are read from `engine.tip_checks`**, each `{"finding_id", "result", "failed": [names]}`, through `make_plan`. L6 and L7 do not call `tips.check_tip` directly, so its `tctx` type is the build's choice.
  3. **`make_plan` is called with `nights_flat` as a keyword.** The flat nights are `nights.flatten_night` rows, oldest first, last 28 before the night, as the prompt shows them.
  4. **L3 asserts the `create` kwargs are exactly** `model`, `max_tokens`, `thinking`, `output_config`, `messages` (invariant 2: nothing else is sent), and `output_config.format.schema` is `SCHEMA`.
  5. **L4 asserts `last_call` is `None` before any call**, and `last_call.stop_reason` after each unusable answer.
  6. **L10 also asserts** the `httpx2` and `httpcore2` loggers are at `WARNING` (the plan's Design names all three), and that the fake got `SENTINEL-PROMPT` in its prompt, so the check is not empty.
  7. **L7 also covers `tips` missing** → `[]`, `not_a_list` (the plan's "The list as a whole").
  8. **L11 swaps `anthropic.Anthropic`** for a class that raises. If the SDK is not loaded, a stand-in module sits in `sys.modules` for the test; modules first loaded against it are dropped after.

## Decisions made so far

- **Oura nights and the sleep plan frozen with the review fixes** (user, 2026-12-14). R2: UTC copies (`*_utc`) of every plan time. R5: an LLM plan must keep caffeine ≥ 4 h (F007) and workout ≥ 1 h (F014) before bed, ≥ 7 h bed to wake (F044), wake within 60 min of usual, the user's zone, the computed warnings.
- **The one-role-per-session rule was overridden once by the user** (2026-12-14) for this build.
- **The LLM picks the plan, code checks it** (user, 2026-12-14, `plans/sleep-plan.md` S2). **The model is Claude, via the `anthropic` SDK, opt-in with `PLANNER=claude`, and it also gives tips** (user, 2026-12-14, `plans/llm-planner.md` L2 to L8; Sonnet 5.5 by default; no server-side fallback; tips only on an LLM plan; plan frozen 2026-12-15, not built). Until it is built, every plan is a rule plan.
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

1. **Plan defect, confirmed (Build session, 2026-12-15): invariant 6 and gate L3b say the key goes only in `x-api-key`. SDK 2.21.0 sends it in `Authorization: Bearer`.** The build stopped here, before any code (`AGENTS.md`: "Plan is wrong → stop"). Evidence:
   - Installed `worker/.venv/lib/python3.14/site-packages/anthropic/_client.py` lines 337 to 342: `def _api_key_auth(self)` ... `return {"Authorization": f"Bearer {api_key}"}`. `auth_headers` (line 335) is `{**self._bearer_auth, **self._api_key_auth}`. No line in `anthropic/` sets `X-Api-Key` for this client; it is only read, in `_validate_headers` (lines 371, 374). Only `lib/foundry.py` (Azure) sends `x-api-key`.
   - A local run (scratch script, `httpx2.MockTransport`, no network): `anthropic.Anthropic(api_key="sk-test-SENTINEL-KEY", http_client=...)`, then `messages.create(...)`. The request had `authorization: Bearer sk-test-SENTINEL-KEY` and no `x-api-key`.
   - So L3b (`worker/tests/test_llm_claude.py` lines 119 to 120: `req.headers.get("x-api-key") == lf.KEY`, and no other header holds the key) can never pass on this SDK without a workaround.
   - Smallest fix, the user's call: invariant 6 and L3b say "only in the `Authorization` header, as `Bearer <key>`" (and the gate asserts that header). Then a gates session changes L3b to match, and phase 1 starts again.
   - Every other name the plan asked to check is right in the installed source: `Anthropic.api_key`, `.auth_token`, `.credentials` (lines 194, 195, 252); env vars `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_PROFILE`, `ANTHROPIC_CONFIG_DIR` (`_client.py`, `lib/credentials/_chain.py`); `httpx2.MockTransport` (`httpx2/_transports/mock.py`); `messages.create` takes `model`, `max_tokens`, `messages`, `thinking`, `output_config` (and `system`; no `betas`/`fallbacks` on the plain endpoint); `APIConnectionError`, `RateLimitError`, `APIStatusError` (`_exceptions.py`); loggers `anthropic` and `httpx2` (`_utils/_logs.py`), and `httpcore2.*` (`httpcore2/_async/*.py`, children of `httpcore2`); psycopg `conn.info.transaction_status`.
   - The wheels-only dry run gave exactly the plan's 16 versions (`anthropic 2.21.0` and the 15 listed in the plan). Nothing is pinned or committed yet.
2. **Start a Build session, phase 1** (after item 1 is settled), on branch `llm-planner-plan` (or on `main` once PR #8 is merged) (package, settings, `ClaudePlanner`, `build_planner`, the runner change, `model_call`, logs). Gates L1 to L5, L10 to L13.
3. **Credentials for phase 3.** This Mac has no `ANTHROPIC_API_KEY` and no `ant` CLI. Before the real run: `ant auth login` (browser sign-in), or put `ANTHROPIC_API_KEY` in `.env`.
4. **Real runs.** `oura-nights` phase 5: `make worker-run` against `sleep_planner` for 2 hours, then check `label_runs` and `nights` (README, "The worker builds nights"). `sleep-plan` phase 5: leave it running past 15:00 local and read the plan and its reasons. Agents have not run the worker on the real database.
5. Check the first real scheduled-sync `daily` run, if not done yet.
6. Run `make up` once; the Docker image and `deploy/compose.yaml` have never run, and the worker is not in them.

## Next step

The user decides item 1 in "Needs a human" (the key header). Then: if the plan changes, a gates session fixes L3b; then a Build session on `plans/llm-planner.md`, **phase 1 only**. It installs `anthropic` from wheels (`worker/.venv/bin/pip install --only-binary=:all: anthropic==2.21.0`, pin all 16 in `worker/requirements.txt`). Phase 1 is green when L1 to L5 and L10 to L13 pass. L6 to L9 and P7's `prompt-2` line stay red until phase 2.

```bash
make test-full
```
