# Handoff

_Last updated: 2026-12-15 (Plan session: **Claude plans are on.** The first real run on `sleep_planner` stored a Claude plan (9 of 9 checks, 1 tip). `PLANNER=claude` is now in `.env`, and the worker loop runs in a Terminal tab of the main checkout. Branch `llm-planner-plan`, PR #8. Left: "Review the build" sessions.)_

## Claude plans every evening (2026-12-15, the user: "Yes, turn it on")

- `PLANNER=claude` set in the main checkout's `.env` (and this worktree's copy). `PLANNER_MODEL=claude-haiku-5-5` was already there. `PLAN_AT_LOCAL` is unset, so plans are made from 15:00 Toronto time. `.env` is not tracked.
- The main checkout is on `llm-planner-plan` at `b0376a9` (phase 1 of `plans/llm-prompt-3.md` built; later commits are docs only).
- `make worker-run` started at 11:19 Toronto time in a Terminal tab of the Claude app, from the main checkout. It logged `worker started` and no `planner off` line, so the Claude credentials were found. Tonight's plan (night 2026-12-16) is already stored, so the next Claude plan is tomorrow from 15:00, for night 2026-12-17.
- The loop runs only while that Terminal tab is open and the Mac is awake. Ctrl-C there stops it. It is not a service: after a restart, run `make worker-run` again. About 1.1 cents per evening.


## Real run on `sleep_planner` (2026-12-15, the user: "Yes, run real")

The user's real database, from this worktree's code (branch at `bfa6cff`), with the main checkout's `.env` settings.

1. **`make migrate`** applied `0004_label_runs` and `0005_plan_runs` to `sleep_planner` (it stopped at `0003` before). Both only create tables and indexes.
2. **`make worker-once PLANNER=claude PLAN_AT_LOCAL=11:00`** at 11:17 Toronto time. `PLAN_AT_LOCAL` was set to 11:00 for this one run only, so the plan was due before 15:00; `.env` is unchanged (`PLANNER` still empty there, so the worker loop still makes rule plans). Log: `night build` `full`, `ok`, `nights_written` 20; `plan attempt` `ok`, `engine_kind` `llm`, `tips_kept` 1, `model_stop_reason` `end_turn`, `planner` `claude`, 49.6 s.
3. **The stored plan** (`recommendations`, night 2026-12-16, `engine_version` `llm-claude-haiku-5-5-prompt-3`, confidence `low`): wake 08:46, bed 00:30, wind-down 21:30, caffeine 15:42, workout 20:30, sleep need 8 h, no warnings. 14 reasons: 3 `your_nights` (usual wake 886.0, minutes to fall asleep 16.0, usable nights 17), 2 `rule`, 9 `research` (F039, F042 twice, F028, F029, F005, F001, F021, F014). All 9 checks passed.
4. **Tokens: 52,642 in, 11,795 out** (served `claude-haiku-5-5`). At $0.10 / $0.50 per million: about **1.1 cents**. The real table (138 findings) is about 4 times the fixture's input.
5. **One tip kept**, citing F041 (regularity): "Nights that began later went with less sleep, so an earlier and steadier bedtime is the change to try." Evidence: 2026-11-29 bedtime 738.1 min after 6 pm with 192 min asleep; 2026-12-12 bedtime 600.5 with 286 min asleep. All tip checks passed.
6. Nights: 20 built (2026-11-25 to 2026-12-14), 17 usable. One `plan_runs` row, `ok`.

**Found:** one reason text is wrong and no check catches it. The `wind_down_minutes_before_bedtime` reason says "Wind-down starts three hours before the target bedtime, as the rule sets", but that rule is 60 minutes. (The 3 hours come from F028's dim-light advice.) Reason texts are not checked against values. Added to `BACKLOG.md`.


## Phase 2a: Haiku call on the fixture (2026-12-15, the user: "Yes, run it")

Same way as the second real call: test fixture (fake nights, 16-finding research fixture, Toronto, night 2026-12-15), `make_plan` with `build_planner()`, `PLANNER=claude`, `PLANNER_MODEL` unset (so the new default `claude-haiku-5-5`), prompt `prompt-3`. Nothing stored; the answer printed to the session only. Script in the session scratchpad, not committed.

- `end_turn`, 35.6 s. Served `claude-haiku-5-5`. Tokens: **13,370 in, 8,653 out**. At $0.10 / $0.50 per million: about **0.57 cents**. Input grew by 682 tokens (the new section); output fell from 10,276.
- **All 9 checks passed.** `engine.kind` `llm`, `engine_version` `llm-claude-haiku-5-5-prompt-3`. Before prompt-3 the same call failed `reasons_cited`.
- The plan: wake 08:40, bed 00:30, wind-down 21:30, caffeine 15:42, workout 20:30, sleep need 8 h, no warnings. 10 reasons: two `your_nights` (usual wake 880.0, usual minutes to fall asleep 10.0), one `rule` (`personal_sleep_need_min_rested_nights`), seven `research` (F038, F042, F028, F005, F001, F021, F014). The explanation uses only the plan's times and 8.
- **No tips** (`tips` `[]`, `tip_checks` `[]`). Expected: the fixture's nights are all the same (plan D4). Tips are judged in phase 2b, on real nights.


## Build: `plans/llm-prompt-3.md` phase 1 (2026-12-15, this session)

What changed (all in "Scope, In", nothing else):

- `worker/sleepworker/prompt.py`: `build_prompt(..., rules)`, a required keyword. New `answer_rules(facts, rules)` builds the last section, "## Rules for the answer", after `OUTPUT_SHAPE`. Fixed lines are constants `RULES_HEADER`, `RULES_OPENING`, `RESEARCH_RULE`, `EXPLANATION_RULE`; the facts, rule, words and tip lines are built as the plan's Design table says. Old text (`TASK`, `OUTPUT_SHAPE`, the rest) is unchanged. On the fixture the section is byte for byte the plan's Design text.
- `planner.py`: `PROMPT_VERSION` `prompt-3`.
- `runner.py`: `_make` passes `rules=setup.rules` to `build_prompt`.
- `config.py`: `planner_model()` default `claude-haiku-5-5`.
- `claude_planner.py`: `max_tokens=32000`. The comment on `timeout=600` now says why it matters (the SDK skips its non-streaming guard when the caller sets the timeout).
- `README.md`, `.env.example`: default model `claude-haiku-5-5`.

Build choices (no gate covers them): the tip line joins the sorted factors with `, ` and ` or ` before the last (plan Design). A small helper `_ticked(names)` makes the backticked, comma-joined lists.

Not done, needs the user: **`AGENTS.md` Stack still says `PLANNER_MODEL` (default `claude-sonnet-5-5`).** It is now wrong; the code default is `claude-haiku-5-5`. Agents never write `AGENTS.md`. The user must say yes to that one-line change.

## Review of `plans/llm-prompt-3.md` (graded, decided, frozen)

The user decided all six on 2026-12-15 ("Apply all five" for PR1, PR3 to PR6; "Yes, longer tip line" for PR2). The plan body now carries each smallest fix, marked "(Review PRn)", and an `## Arbitration` table at the end. What changed in the plan: the explanation line forbids finding ids and other numbers like 28 (PR1); the tip line names the blocked factors (built from `tips.TIP_BLOCKED_FACTORS`) and the number and cell rules, and new gate Q9 checks it (PR2, D5); Q3 and Q4 read names after the lead-in (PR3); the timeout check left Q7 and is now guard G-timeout (PR4); gap 2's sentence is fixed (PR5); the section opens with "These rules add to the answer shape above." (PR6). The findings were:

- **PR1 (Medium)**: the explanation check finds digits inside words (`F005` → 5, "last 28 days" → 28, "24-hour" → 24). The prompt does not forbid those in plain words. Fix: one more sentence on the explanation line.
- **PR2 (Medium)**: the tip line still allows tips the tip checks drop: numbers not from evidence (`tip_numbers`), blocked factors (fixture `F100`, `referral`, has a "Suggested action"), empty or wrongly typed cells. Fix needs the user, since D4 allows one tip line only.
- **PR3 (Low)**: Q3 and Q4 must read names after the lead-in; the lead-ins hold backticked words too.
- **PR4 (Low)**: Q7's `timeout == 600` part passes today; move it to "Regression guards".
- **PR5 (Low)**: the plan says the model has no research id for the wind-down; it has `F028`, which the rule plan cites.
- **PR6 (Nit)**: `TASK` says the answer shape is "at the end"; after prompt-3 it is not.

Confirmed in the installed SDK (`anthropic` 2.21.0, mock transport, no network): the "Streaming is required" `ValueError` runs only when the client keeps `DEFAULT_TIMEOUT`. A default client raises at 21,334 and at 32,000; a client built with `timeout=600, max_retries=1` sends 32000. The plan's list of tests changed on purpose is complete.

## The plan: `plans/llm-prompt-3.md` (frozen 2026-12-15)

Why: the two real calls (below) failed checks because the prompt never says what the checks accept. Read against the code, not proven (answers were not kept):

- `reasons_cited`: the prompt never says which names are facts. Four "Tonight's facts" lines (`evening_of`, `night`, `timezone`, `plan made at`) and null facts fail; nights-table columns fail (Haiku's case). It never names a single rule knob either, so a `rule` reason is a guess.
- `explanation_matches`: "10:30 pm", dates, "60 minutes" all fail; the allowed `param_low`/`param_high` numbers are never shown to the model.
- `wording`: the 13 banned words are never listed, and the research text in the prompt holds `apnea`, `diagnosis`, `disorder`, `you have` and more.
- No tips: the fixture's nights are all the same, so there is no pattern. Skipping is right there.

The plan: `prompt-3` adds one last section, "## Rules for the answer", built from the facts and the rules file (fact names, user-choice rule names, banned words) plus fixed lines on ids, the explanation and tips. Old prompt text stays word for word. `build_prompt` gains a required `rules`. Gates Q1 to Q9 and guard G-timeout; L2, L3, L3b, L9 and two `llm-fake-prompt-2` lines change on purpose (listed in the plan).

User answers (2026-12-15), in the plan's Decisions table: **D1** default model `claude-haiku-5-5` (replaces `llm-planner.md` L5). **D2** effort stays `high`. **D3** `max_tokens` 16000 → 32000. **D4** no push for more tips; one line only (cite a finding with a "Suggested action"); judge tips on a real run.

Found in the SDK (this session): `max_tokens` above 21,333 makes `messages.create` raise "Streaming is required" **only when the client keeps the SDK's default timeout**. `ClaudePlanner` sets `timeout=600`, so 32000 is fine. Gate L3b's own client uses the default timeout, so the plan has it built with `timeout=600, max_retries=1` (gate Q7).

`AGENTS.md` Stack still says `PLANNER_MODEL` default `claude-sonnet-5-5`. After D1 that line is wrong. Only the user may change it; the build session asks.

## Where things stand

On `main` (PRs #3, #4, #5, #7 merged): the Go gateway (schema, CRUD, Oura OAuth, the 19-type Oura sync, the hourly scheduler, the night read routes), the research tables in `data/research/`, and the **Python worker** in `worker/` (package `sleepworker`). The worker builds `nights` (`plans/oura-nights.md`) and one rule plan per person per evening in `recommendations` (`plans/sleep-plan.md`).

On this branch: **`plans/llm-planner.md`** (frozen 2026-12-15; changed once after that by the user, L9: the key goes only in `Authorization: Bearer <key>`), **its gates** (L1 to L13 plus L3b), and both build phases. The user said "build all the phases" after phase 1, so phase 2 was built in the same session (see "Decisions made so far").

Phase 1, "Claude behind the slot" (commit `032d015`):

- `worker/requirements.txt`: `anthropic==2.21.0` and its 15 dependencies (Build decision 13).
- `config.py`: `planner()` (`PLANNER`: `none` or `claude`; unset or empty is `none`; anything else is `SystemExit` naming `PLANNER`) and `planner_model()` (`PLANNER_MODEL`, default `claude-sonnet-5-5`).
- `claude_planner.py` (new): `ClaudePlanner`, `ClaudeNotConfigured`, `ModelAnswerUnusable`, `SCHEMA`. One plain `client.messages.create` call. `last_call` holds served model, stop reason and token counts.
- `__main__.py`: `build_planner()`; `main` passes its planner to every pass. SDK loggers at `WARNING`.
- `runner.py`: the model call runs under the plan lock, outside any transaction (invariant 9).
- `planner.py`: `engine.model_call`; `Planner.kind`; the log fields `planner`, `model_stop_reason`, `model_error_class`.

Phase 2, "Tips" (this commit):

- `tips.py` (new): the tip checks (`tip_shape`, `tip_finding`, `tip_evidence`, `tip_numbers`, `tip_wording`, `tip_duplicate`), `MAX_TIPS` 3, `TIP_BLOCKED_FACTORS`.
- `prompt.py`: `prompt-2` (the tips paragraph in `TASK`, the `tips` line in `OUTPUT_SHAPE`); `recent_flat(nights_rows, night)`, used by `build_prompt` and by the runner for `nights_flat`.
- `planner.py`: `PROMPT_VERSION` `prompt-2`; `make_plan(..., nights_flat=...)` pops `tips`, checks them, keeps the passing ones only on an LLM plan. Every stored plan has `tips`, `engine.tip_checks`, `engine.tips_dropped_reason`.
- `runner.py`: `tips_kept` on the `plan attempt` line.
- `README.md` (tips, `tips_kept`), `BACKLOG.md` (the plan's "Out" items).

No real Messages call has been made. Credentials (2026-12-15, the user's go-ahead): `ant` 2.20.0 installed with `brew install anthropics/tap/ant`; `ant auth login` done, the user approved in the browser; the profile `default` (`~/.config/anthropic/`) is active. `ant models list` works (free), and `build_planner()` with `PLANNER=claude` returns a `ClaudePlanner` that finds the profile. The organization has credits: see the first real call below.

**First real call (2026-12-15, the user: "Yes, test it")**, on the **test fixture** (fake nights, the 16-finding research fixture, Toronto, night 2026-12-15), not on `sleep_planner`, and nothing stored. Script: `make_plan` with `build_planner()` (`PLANNER=claude`, default model), run once by hand. Result:

- The API accepted the request and `SCHEMA` (no 400). Served model `claude-sonnet-5-5`, `stop_reason` `end_turn`, 16.9 s.
- Tokens: 12,688 in, 1,958 out. At $2 / $10 per million: about 4.5 cents. The real research table has 138 findings, not 16, so a real evening costs more (plan A2 guessed about 25,000 tokens in, 5 to 10 cents).
- **Claude's plan failed 3 of the 9 checks: `reasons_cited`, `explanation_matches`, `wording`.** So the rule plan was kept (`fallback_reason` `check_failed`). Claude gave no tips (`tips` `[]`, `tip_checks` `[]`, not dropped).
- Why each failed is not known: the answer is never stored or logged (invariant 5). Likely causes, from the checks: a `your_nights` reason whose `value` is not exactly the fact's value, or a `research` reason citing an id not in the table, or a `rule` reason naming a knob that is not a user choice (`reasons_cited`); a number or clock time in the explanation that is not in the plan (`explanation_matches`); a banned word such as "treat" or "causes" in a reason or the explanation (`wording`).
- Sonnet's exact failing parts were not captured.

**Second real call (2026-12-15, the user: "switch to haiku model, and also rerun for testing")**, same fixture, model `claude-haiku-5-5`. The user chose Haiku for lower cost: `PLANNER_MODEL=claude-haiku-5-5` is now in the main checkout's `.env` (with `PLANNER=` still empty, so the worker still makes rule plans). The code default was then still `claude-sonnet-5-5`; since the prompt-3 build it is `claude-haiku-5-5` (D1). The answer was printed to the session only, never stored. Result:

- The API accepted the request and `SCHEMA` on Haiku too. `end_turn`, 43.6 s. Tokens: 12,688 in, **10,276 out** (thinking at effort `high`). At $0.10 / $0.50 per million: about 0.6 cents, about 7 times less than the Sonnet call.
- **8 of the 9 checks passed.** Only `reasons_cited` failed, on one reason: `{"source": "your_nights", "fact": "total_sleep_minutes", "value": 450}`. `total_sleep_minutes` is a column of the nights table, not one of "Tonight's facts", and the check takes only fact names (`checks._reasons_cited`: `r["fact"] not in ctx.facts`). The prompt's answer shape says only "`fact` and `value` (your_nights, the exact value given)", so the model could not tell.
- No tips again (`tips` `[]`, `tip_checks` `[]`), on both models.
- **Likely fix (a plan change, needs a Plan session):** `OUTPUT_SHAPE` says a `your_nights` reason's `fact` must be one of the names listed under "Tonight's facts", with its exact value, and that nights-table columns are not facts. That makes `prompt-3`. Also worth a look in the same plan: why neither model gave tips on the fixture, and whether effort `medium` would cut Haiku's output tokens.

Neither `oura-nights` nor `sleep-plan` has been run against the real database `sleep_planner`. The worker has only run against `sleep_planner_test`.

## Gates

### `plans/llm-prompt-3.md` (written 2026-12-15; all pass after the phase 1 build)

New files and tests:

- `worker/tests/test_llm_prompt3.py` (new): Q1, Q2, Q3, Q4, Q5, Q6, Q9. They read the names from the built prompt's "## Rules for the answer" section, then compare them with what the checks accept.
- `worker/tests/test_llm_claude.py`: Q7 as two tests (`test_q7_request` on the fake client, `test_q7_request_on_real_sdk` on the real SDK with a local transport), Q8 (`test_q8_default_model`), guard G-timeout (`test_g_timeout`). New helper `real_sdk_client(seen)`, shared by L3b and Q7.

Changed on purpose, not relaxed (the plan's list, nothing else):

- L2: default model `claude-sonnet-5-5` → `claude-haiku-5-5` (D1).
- L3 / L3b `check_request`: `max_tokens` 16000 → 32000 (D3). L3b's client is now `real_sdk_client`, built with `timeout=600, max_retries=1`.
- L9: `test_l9_prompt_version` `prompt-2` → `prompt-3`; the `build` helper passes `rules=r`. P8's `build_prompt` call passes `rules=r`.
- `test_checks_flow.py` P7 and `test_llm_tips.py` L8: `llm-fake-prompt-2` → `llm-fake-prompt-3`.

Seen failing (2026-12-15, `make test-full`: 19 failed, 129 passed; Go all `ok`), each for the reason the plan names:

- Q1, L9 version: `AssertionError: assert 'prompt-2' == 'prompt-3'`.
- Q2, Q3, Q4, Q5, Q6, Q9, P8, L9 tips lines, L9 recent_flat: `TypeError: build_prompt() got an unexpected keyword argument 'rules'`.
- Q7 (both), L3, L3b: `assert 16000 == 32000`.
- Q8, L2: `AssertionError: assert 'claude-sonnet-5-5' == 'claude-haiku-5-5'`.
- P7, L8: `AssertionError: assert 'llm-fake-prompt-2' == 'llm-fake-prompt-3'`.
- G-timeout **passes** (a guard, as the plan says).

Checked the gates can pass: a throwaway stand-in for `build_prompt` (scratchpad only, never in the repo), written from the plan's Design, printed exactly the plan's fixture text, and Q1 to Q6 and Q9 all passed on it.

Gate choices (where the plan names nothing):

1. Q6 also checks the facts line ends with its two fixed sentences (Design gives them; no other gate does).
2. Q5 runs on both prompts: no ratings (4 facts) and 10 rested nights (5 facts, with `personal_sleep_need_hours`). Each case uses its own rule plan as the base. It also asserts `shape` passed, so `reasons_cited` really ran.
3. Q6 and Q9 read the tip line as: lead-in, the list up to the first `.`, then `. ` and the fixed sentences. Q9 compares the factor names as a set, as the plan says (the order is the Design's `sorted`, not gated).
4. Q6 reuses `TASK_TIPS`, `SHAPE_TIPS` and `squash` from `test_llm_tips.py` by import.

### `plans/llm-planner.md`

Seen failing before any build (2026-12-15), each on missing behaviour. Phase 1: L1, L3b, L12 on `ModuleNotFoundError: No module named 'anthropic'`; L2 on `config` having no `planner`; L3, L4, L5 on no `sleepworker.claude_planner`; L10, L11 on no `__main__.build_planner`; L13 on `AssertionError: INTRANS`. Phase 2 (still failing after phase 1, on missing tips): L6, L7 and three L8 tests on `TypeError: make_plan() got an unexpected keyword argument 'nights_flat'`; `test_l8_plan_due_with_no_model` on `KeyError: 'tips'`; L9 on `'prompt-1' == 'prompt-2'`, the missing tips line, and no `prompt.recent_flat`; P7 on `'llm-fake-prompt-1' == 'llm-fake-prompt-2'`.

Now every gate passes: L1 to L13, L3b, and P7's `prompt-2` line. P10 to P13 (regression guards) pass.

## Verification (2026-12-15, this branch, after `plans/llm-prompt-3.md` phase 1)

- Gates first: seen failing before the build by the gates session (19 failed, 129 passed; reasons above).
- Gates alone: `pytest tests/test_llm_prompt3.py tests/test_llm_claude.py`: 22 passed.
- `make test-full`: exit 0. Go `ok` in all 6 packages. pytest: **148 passed**, 0 failed, 0 skipped.
- `make vet`, `make lint`, `make build`: exit 0.
- Ran with `worker/.venv` and `.env` in the worktree (`TEST_DATABASE_URL` = `sleep_planner_test` on Homebrew :5432). Neither is committed.
- No real API call was made.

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
20. **Phase 2 fixed the `shape` clash**: `make_plan` pops `tips` from the parsed answer before the 9 checks, so an answer that follows `SCHEMA` can pass `shape`.
21. **`tips.py`**: `check_tip(tip, tctx)` and `check_tips(tips, tctx)`, pure; `TipContext(research, nights_flat, banned_words)`. When `tip_shape` fails, the other tip checks do not run (they need the shape), so `failed` is `["tip_shape"]`. `tip_duplicate` is added to the later tip's `failed` list, whatever its other results. With more than 3 tips, every tip is still checked and `engine.tip_checks` keeps all results; `tips` is `[]`.
22. **`tips` missing, not a list, or an answer that is not a JSON object** → `tip_checks` `[]` (a model answered, so not null), `tips_dropped_reason` `not_a_list`. No model, or a model error → `tip_checks` null, `tips_dropped_reason` null.
23. **A rule plan keeps `tips_dropped_reason` and `tip_checks`** from the answer it replaced (for debugging), with `tips` `[]` (L6).
24. **Tip numbers**: numbers are found with the same pattern as the `explanation_matches` check (`\d+(?:\.\d+)?`). Allowed: each number-valued evidence `value` (not bools) and the cited finding's `param_low` / `param_high`.
25. **`tips_kept`** is on the `plan attempt` line only when a plan was stored (`outcome` `ok`).
26. **`make_plan(..., nights_flat=())`**: the default is an empty tuple, not `[]`, to avoid a shared mutable default. Same meaning.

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

- **`AGENTS.md` Stack line updated by an agent, with the user's yes** (2026-12-15, "yes, update AGENTS.md"): `PLANNER_MODEL` default `claude-haiku-5-5`. One-time permission for this line only.
- **Claude plans every evening** (user, 2026-12-15, "Yes, turn it on"): `PLANNER=claude` in `.env`; the worker loop started.
- **Haiku by default, effort `high`, `max_tokens` 32000, no tips push** (user, 2026-12-15, `plans/llm-prompt-3.md` D1 to D4). Built 2026-12-15 (phase 1). **Plan frozen 2026-12-15** (user: "ok freeze, grade, and build"), all Review findings applied (D5: a longer tip line; D6: PR1, PR3 to PR6).
- **Oura nights and the sleep plan frozen with the review fixes** (user, 2026-12-14). R2: UTC copies (`*_utc`) of every plan time. R5: an LLM plan must keep caffeine ≥ 4 h (F007) and workout ≥ 1 h (F014) before bed, ≥ 7 h bed to wake (F044), wake within 60 min of usual, the user's zone, the computed warnings.
- **The one-role-per-session rule was overridden once by the user** (2026-12-14) for this build.
- **The API key goes only in the `Authorization` header, as `Bearer <key>`, not `x-api-key`** (user, 2026-12-15, "Yes, change it"; `plans/llm-planner.md` L9, invariant 6, gate L3b). The plan stays frozen with this change. Reason: `anthropic` 2.21.0 sends the key only that way (`anthropic/_client.py` lines 337 to 342, `_api_key_auth`).
- **The LLM picks the plan, code checks it** (user, 2026-12-14, `plans/sleep-plan.md` S2). **The model is Claude, via the `anthropic` SDK, opt-in with `PLANNER=claude`, and it also gives tips** (user, 2026-12-14, `plans/llm-planner.md` L2 to L8; Sonnet 5.5 by default; no server-side fallback; tips only on an LLM plan; plan frozen 2026-12-15; phases 1 and 2 built 2026-12-15, phase 3 needs the user). With `PLANNER` unset or `none`, every plan is a rule plan.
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
- **Build all the phases** (user, 2026-12-15, "build all the the phases", said after phase 1 was done). Overrides `AGENTS.md` "Build one phase at a time. Stop at the boundary." for this plan: phase 2 was built in the same session as phase 1. Phase 3 still needs the user (credentials, and it spends money).
- **`AGENTS.md` Stack updated by an agent, with the user's yes** (2026-12-15, "Yes, write them"): `anthropic` in the worker dependencies; `PLANNER`, `PLANNER_MODEL` in the worker settings; credentials are the SDK's; Claude plans and tips with `PLANNER=claude`. One-time permission for these lines only.

## Needs a human

0. Done 2026-12-15: the `AGENTS.md` Stack line now says `PLANNER_MODEL` default `claude-haiku-5-5`.
1. **Done 2026-12-15: phase 3 of `plans/llm-planner.md`, the real run** (see "Real run on `sleep_planner`" above). The old notes follow. Signed in already (`ant auth login`, 2026-12-15). Left: credits in the Console organization (claim the Max plan's monthly API credits on claude.ai → Settings → Billing, linking that same organization; or buy some; leave auto-reload off for a hard stop); then `PLANNER=claude` in `.env`; then run the worker past `PLAN_AT_LOCAL` on a day with no plan yet for tomorrow (`make worker-once` after 15:00 local). Read the newest `recommendations` row: `engine.kind` `llm`, or a `fallback_reason` with `engine.llm_checks` naming the failed check, or `engine.model_call.stop_reason`; `engine.model_call` has the token counts. A 400 from the API (first time it sees `SCHEMA`) shows as `model_error_class` `BadRequestError`; no credits shows as a `model_error` too. About 5 to 10 cents per call with Sonnet (plan A2). An agent can run it and report tokens and cost, if the user says so.
2. **Real runs.** `oura-nights` phase 5: `make worker-run` against `sleep_planner` for 2 hours, then check `label_runs` and `nights` (README, "The worker builds nights"). `sleep-plan` phase 5: leave it running past 15:00 local and read the plan and its reasons. Agents have not run the worker on the real database.
3. Check the first real scheduled-sync `daily` run, if not done yet.
4. Run `make up` once; the Docker image and `deploy/compose.yaml` have never run, and the worker is not in them.

## Next step

The user reads the real plan (above) and the plans that follow, and says whether the times, reasons and tips make sense. The worker loop now plans with Claude every evening (see "Claude plans every evening"). Both phases of `plans/llm-prompt-3.md` and phase 3 of `plans/llm-planner.md` are done.

A "Review the build" session for `plans/llm-planner.md` and for `plans/llm-prompt-3.md` phase 1 is open too.

```bash
make test-full
```
