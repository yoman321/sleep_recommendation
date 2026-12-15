# Handoff

_Last updated: 2026-12-15 (Build session, **phase 1 of `plans/llm-planner.md` done**; branch `llm-planner-plan`, PR #8. Stopped at the phase boundary. Next: a Build session, phase 2.)_

## Where things stand

On `main` (PRs #3, #4, #5, #7 merged): the Go gateway (schema, CRUD, Oura OAuth, the 19-type Oura sync, the hourly scheduler, the night read routes), the research tables in `data/research/`, and the **Python worker** in `worker/` (package `sleepworker`). The worker builds `nights` (`plans/oura-nights.md`) and one rule plan per person per evening in `recommendations` (`plans/sleep-plan.md`).

On this branch: **`plans/llm-planner.md`** (frozen 2026-12-15; changed once after that by the user, L9: the key goes only in `Authorization: Bearer <key>`), **its gates** (L1 to L13 plus L3b), and now **phase 1, "Claude behind the slot"**:

- `worker/requirements.txt`: `anthropic==2.21.0` and its 15 dependencies (Build decision 13).
- `worker/sleepworker/config.py`: `planner()` (`PLANNER`: `none` or `claude`; unset or empty is `none`; anything else is `SystemExit` naming `PLANNER`) and `planner_model()` (`PLANNER_MODEL`, default `claude-sonnet-5-5`).
- `worker/sleepworker/claude_planner.py` (new): `ClaudePlanner(model, client=None)`, `ClaudeNotConfigured`, `ModelAnswerUnusable`, `SCHEMA`. One `client.messages.create` call: `model`, `max_tokens` 16000, `thinking` adaptive, `output_config` effort `high` with the JSON schema, one user message. Client `timeout` 600, `max_retries` 1. `last_call` holds served model, stop reason and token counts.
- `worker/sleepworker/__main__.py`: `build_planner()`; `main` passes its planner to every pass.
- `worker/sleepworker/runner.py`: the model call runs under the plan lock but outside any transaction (invariant 9).
- `worker/sleepworker/planner.py`: `engine.model_call`; `Planner.kind`; the model log fields.
- `README.md` ("The worker makes tonight's plan") and `.env.example`: `PLANNER`, `PLANNER_MODEL`, credentials (`ant auth login`, or `ANTHROPIC_API_KEY` in `.env`).

No real API call was made. There are no credentials on this Mac.

Not done (phase 2, "Tips"): `tips.py`, `prompt-2`, the tip parts of `make_plan` (`nights_flat`, `tips`, `engine.tip_checks`, `engine.tips_dropped_reason`), `prompt.recent_flat`, `tips_kept` in the log, the plan's "Out" items in `BACKLOG.md`.

Neither `oura-nights` nor `sleep-plan` has been run against the real database `sleep_planner`. The worker has only run against `sleep_planner_test`.

## Gates

Seen failing before any build (2026-12-15), each on missing behaviour: L1, L3b, L12 on `ModuleNotFoundError: No module named 'anthropic'`; L2 on `config` having no `planner`; L3, L4, L5 on no `sleepworker.claude_planner`; L10, L11 on no `__main__.build_planner`; L13 on `AssertionError: INTRANS`.

After phase 1 (2026-12-15), all phase 1 gates pass: L1, L2, L3, L3b, L4 (5 tests), L5, L10 (`plain`, `anthropic_log_debug`), L11, L12, L13.

Still failing, all phase 2, each on missing tips behaviour:

| Gate | Test(s) | Failure line |
| --- | --- | --- |
| L6 | `test_l6_base_tip_passes`, `test_l6_one_change_one_failure[a to m]` (13), `test_l6_passing_cases` (3) | `TypeError: make_plan() got an unexpected keyword argument 'nights_flat'` |
| L7 | `test_l7_too_many`, `test_l7_duplicate_finding`, `test_l7_not_a_list[not_a_list, missing]` | same `TypeError` |
| L8 | `test_l8_llm_plan_keeps_passing_tips`, `test_l8_failed_times_drop_tips`, `test_l8_model_error_and_no_model` | same `TypeError` |
| L8 | `test_l8_plan_due_with_no_model` | `KeyError: 'tips'` |
| L9 | `test_l9_prompt_version` | `AssertionError: assert 'prompt-1' == 'prompt-2'` |
| L9 | `test_l9_tips_lines` | `assert "Also give up to 3 tips: ..." in "# Task Propose tonight's sleep plan ..."` |
| L9 | `test_l9_recent_flat_matches_prompt_csv` | `AttributeError: module 'sleepworker.prompt' has no attribute 'recent_flat'` |
| planned | `test_checks_flow.py::test_p7_llm_plan_kept` | `AssertionError: assert 'llm-fake-prompt-1' == 'llm-fake-prompt-2'` |

## Verification (2026-12-15, this branch, after phase 1)

- `make test-full`: exit 2. Go `ok` in all 6 packages. pytest: **29 failed, 108 passed**. The 29 are exactly the phase 2 tests in the table above (17 L6, 4 L7, 4 L8, 3 L9, P7). Every older test passes, P10 to P13 included.
- `make vet`, `make lint`, `make build`: exit 0.
- Ran with a fresh `worker/.venv` in the worktree (`make worker-setup`) and `.env` copied from the main checkout (`TEST_DATABASE_URL` = `sleep_planner_test` on Homebrew :5432). Neither is committed.

## Build decisions (no gate covers them)

1. **Packages** (approved in `oura-nights` D5), from wheels only: `psycopg[binary]==3.3.10`, `pandas==3.1.2`, `pytest==9.2.0`. Pulled in and pinned too: `psycopg-binary==3.3.10`, `numpy==2.5.5`, `python-dateutil==4.0.0`, `tzdata==2026.6`, `iniconfig==2.3.1`, `packaging==26.4`, `pluggy==1.7.0`, `Pygments==2.21.0`. Python 3.14.4 (Homebrew).
2. **`db.connect`** is autocommit; transactions are `conn.transaction()`. The night build sets `isolation_level = REPEATABLE_READ` on the connection (psycopg puts it in its own `BEGIN`), after taking the session lock.
3. **Night writes** use `INSERT ... ON CONFLICT (user_id, day) DO UPDATE ... WHERE (...) IS DISTINCT FROM (...)`, so an unchanged night is not touched. `computed_at = now()` (database time) on a real change.
4. **`input_range`**: sessions and documents from `window_from − 29` days, scores one day more, workouts and battery samples from `window_from − 31` days 00:00 UTC to `window_to + 2` days, half-open.
5. **The full window** follows the plan: `from_day = min(first_day, earliest nights.day)`. When stale rows before `first_day` exist, the next build is `full` once more (the last full's `from_day` differs from `first_day`), then `recent`. The plan's rule, not a bug.
6. **Log lines** carry `time`, `level`, `msg` plus fields. Night build: `night build` with `kind`, `outcome`, `duration_ms`, `nights_written`. Plan: `plan attempt` with `outcome`, `engine_kind`, `fallback_reason`, `planner`, `duration_ms` (and `reason` when skipped; `model_stop_reason` when a model was asked; `model_error_class` on `model_error`). Errors: class name and SQLSTATE only.
7. **`plan_due` takes `setup=PlanSetup(research, rules, legend, plan_at)`**: the plan names `plan_due(conn, now, planner, after_due_check=None)`, but research and rules are loaded once at start, so they come in this way.
8. **Rule plan reason texts**: research reasons use the finding's `recommendation`. Personal ones are short sentences ("Your usual wake time over 18 usable nights in the last 28 days is 08:40."). The wind-down rule reason says "Start winding down an hour before bed."
9. **An LLM plan's `confidence`** is the rule plan's (same facts). An LLM plan that passes has `engine.checks` = `engine.llm_checks`.
10. **Migration round trips**: `gateway/internal/db/migrate_copy_test.go` `migrationsUpTo(t, "NNNN")`. G21 now uses it for `0003`; G1 (`0004`) and P15 (`0005`) too.
11. **Research fixture** (`worker/tests/fixtures/research/`): 13 real findings (F001, F005 to F008, F010, F014, F016, F021, F028, F029, F042, F044) and their 9 sources, copied from branch `claude/sleep-research-4f312b`.
12. **Read routes (phase 4)**: `labels.refs` is decoded in Go, not cast in SQL, so a non-UUID entry is simply skipped (Review 17). R3's allowed types come from `oura.DataTypes` (all but `ShapeSamples`), passed into `store.DocumentQuery.Types`, so the store does not import `oura`. `from`/`to` on R3 are cast to a date in UTC.
13. **LLM planner packages** (approved, `plans/llm-planner.md` L3), wheels only, `make worker-setup`: `anthropic==2.21.0`, plus `annotated-types==0.8.0`, `anyio==4.16.0`, `docstring_parser==0.18.0`, `h11==0.16.0`, `httpcore2==2.18.1`, `httpx2==2.18.1`, `idna==3.22`, `jiter==0.19.0`, `opentelemetry-api==1.46.1`, `pydantic==2.14.4`, `pydantic_core==2.50.5`, `sniffio==1.3.1`, `truststore==0.10.5`, `typing-inspection==0.4.5`, `typing_extensions==4.16.0`. Exactly the plan's dry-run list. `pip freeze` of the fresh venv shows these 16 plus the 11 older pins, nothing else.
14. **`anthropic.CredentialsError` at build counts as "not configured".** The plan says `Anthropic()` with no credentials does not raise. That holds only when `ANTHROPIC_PROFILE` and `ANTHROPIC_CONFIG_DIR` are unset and no profile is on disk. With `ANTHROPIC_CONFIG_DIR` set to a folder with no profile (L12's own setup), or a named profile that is missing, the constructor raises `anthropic.CredentialsError` (`anthropic/lib/credentials/_chain.py`, steps 3 and 5: "failures propagate"). `ClaudePlanner.__init__` turns that one class into `ClaudeNotConfigured`, so it gives the same ERROR line and `NoModel`, as invariant 4 asks (the worker does not stop). Checked both paths: L12 (config dir set) and by hand with all `ANTHROPIC_*` unset (the `api_key`/`auth_token`/`credentials` all-`None` check).
15. **`Planner.kind`** is the `planner` log field: `"none"` on the base class (so `NoModel` and test fakes log `none`), `"claude"` on `ClaudePlanner`. `name` stays the model id, for `engine_version`.
16. **`make_plan` returns one more key, `"log"`**: the model fields of the `plan attempt` line. `model_stop_reason` is there when a model was asked (`propose` did not raise `NoModelConfigured`): `last_call.stop_reason`, or null when the call raised. `model_error_class` is the exception's class name on `model_error`, `ModelAnswerUnusable` included. `engine.model_call` is a copy of `pl.last_call` (or null) on every stored plan, rule plans too.
17. **Runner**: `_plan_person` re-checks due and calls `after_due_check` with no transaction, then `_make` (inputs, facts, prompt, `make_plan`; writes nothing), then `with conn.transaction()`: re-check due again, then `_store` (the `recommendations` and `plan_runs` inserts, or the `skipped` row). The `failed` row and the unlock are as before.
18. **`SCHEMA`**: built from `checks.REQUIRED` and `checks.REASON_KEYS`. A reason's `source` is `{"type": "string", "enum": [<its source>]}`; `value` is a number. A tip's evidence `value` is `{"type": ["number", "string", "boolean"]}`. Two union nodes in all. No count limits. The real API has not seen it yet (phase 3).
19. **`build_planner`** imports `claude_planner` (and so `anthropic`) only when `PLANNER=claude`. It sets the `anthropic`, `httpx2` and `httpcore2` loggers to `WARNING` in a `finally`, so after the not-configured path too (the SDK's import has already read `ANTHROPIC_LOG` by then). `main` calls it once at start, after `load_plan_setup`; a bad `PLANNER` value stops the worker there.
20. **Until phase 2, a real Claude answer always fails `shape`.** `SCHEMA` asks for `tips` (L5), but `checks._shape` wants the keys of `REQUIRED` exactly. Phase 2 pops `tips` before the checks. So every `PLANNER=claude` plan would be `check_failed` today. Phase 3 must wait for phase 2 (the plan's order already says so).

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
- **The API key goes only in the `Authorization` header, as `Bearer <key>`, not `x-api-key`** (user, 2026-12-15, "Yes, change it"; `plans/llm-planner.md` L9, invariant 6, gate L3b). The plan stays frozen with this change. Reason: `anthropic` 2.21.0 sends the key only that way (`anthropic/_client.py` lines 337 to 342, `_api_key_auth`).
- **The LLM picks the plan, code checks it** (user, 2026-12-14, `plans/sleep-plan.md` S2). **The model is Claude, via the `anthropic` SDK, opt-in with `PLANNER=claude`, and it also gives tips** (user, 2026-12-14, `plans/llm-planner.md` L2 to L8; Sonnet 5.5 by default; no server-side fallback; tips only on an LLM plan; plan frozen 2026-12-15; phase 1 built 2026-12-15, tips not yet). With `PLANNER` unset or `none`, every plan is a rule plan.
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

1. **`AGENTS.md` Stack is out of date** (agents may not write it). It should say: worker dependencies now include `anthropic` (with what it pulls in, pinned in `worker/requirements.txt`; approved in `plans/llm-planner.md` L3); worker settings now include `PLANNER` (`none` or `claude`) and `PLANNER_MODEL` (default `claude-sonnet-5-5`); credentials are the SDK's (`ANTHROPIC_API_KEY`, or a profile from `ant auth login`); and "No LLM is called yet" no longer holds when `PLANNER=claude`.
2. **Start a Build session, phase 2** ("Tips"), on branch `llm-planner-plan`. Gates L6 to L9 and P7's `prompt-2` line.
3. **Credentials for phase 3.** This Mac has no `ANTHROPIC_API_KEY` and no `ant` CLI. Before the real run: `ant auth login` (browser sign-in), or put `ANTHROPIC_API_KEY` in `.env`. Do the real run only after phase 2 (Build decision 20).
4. **Real runs.** `oura-nights` phase 5: `make worker-run` against `sleep_planner` for 2 hours, then check `label_runs` and `nights` (README, "The worker builds nights"). `sleep-plan` phase 5: leave it running past 15:00 local and read the plan and its reasons. Agents have not run the worker on the real database.
5. Check the first real scheduled-sync `daily` run, if not done yet.
6. Run `make up` once; the Docker image and `deploy/compose.yaml` have never run, and the worker is not in them.

## Next step

A Build session on `plans/llm-planner.md`, **phase 2 only** ("Tips"), on branch `llm-planner-plan`: `tips.py`, `prompt-2`, the tip parts of `make_plan`, `prompt.recent_flat`, `tips_kept` in the log, and the plan's "Out" items in `BACKLOG.md`. Phase 2 is green when L6 to L9 and P7 pass and every phase 1 gate still passes.

```bash
make test-full
```
