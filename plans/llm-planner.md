# Plan: a real AI planner (Claude picks tonight's times and gives tips)

_Status: **draft**, written 2026-12-14 by a Plan session. Not frozen. Next: a "Grade the plan" session writes `## Review`, the user arbitrates and freezes it, then a "Write the gates" session. Builds on `plans/sleep-plan.md` (frozen, built): it fills the `Planner` slot that plan left empty (its S4) and adds tips._

## Goal

Today every stored plan is a rule plan, with `fallback_reason` `no_model_configured`. This plan adds a **real `Planner` that calls Claude**. Claude reads the same prompt the worker already builds (tonight's facts, the last 28 nights, the research findings) and proposes tonight's four times with reasons. It also gives **up to 3 tips**: short actions tied to the person's own nights and to a research finding.

Code still checks everything the model says. The 9 existing checks decide whether the times are used. New tip checks decide which tips are kept. Anything that fails, or any model error, falls back to the rule plan, as today.

**Done when** the worker, with `PLANNER=claude` and working credentials, writes a plan for the user's real night with `engine.kind` `llm` (or a named `fallback_reason`); every stored tip passed its checks; and every gate below passes.

## Decisions (the user, 2026-12-14)

Asked by this session.

| # | Question | Answer |
| --- | --- | --- |
| L1 | Plan only, or plan and build now? | **Plan only.** The normal flow in `AGENTS.md`: grade, freeze, gates, build. |
| L2 | Which model, and where? (`sleep-plan.md` S4) | **The Claude API.** The prompt (S5: night summaries, tonight's facts, research; no heart-rate series, ids or name) goes to Anthropic once per person per evening. Default model: see L5. |
| L5 | Which Claude model? | **Sonnet, not Opus**: "there is simple data, it will only need something like sonnet". Default `claude-sonnet-5-5`. First chosen `claude-opus-5-5`, changed the same day. |
| L3 | New package? | **Yes: the official `anthropic` Python SDK.** Approved for this feature, with what it pulls in (list below). |
| L4 | What should the AI recommend? | **The four times plus 1 to 3 tips.** Each tip is picked from the person's data, cites a research finding, and is checked by code. |

Carried over from `plans/sleep-plan.md`, unchanged: S2 (the LLM picks, code checks, rule plan on failure), S5 (what the model may see), S11 (UTC copies), S12 (hard limits on an LLM plan).

## What exists today (read before building)

- `worker/sleepworker/planner.py`: `Planner` with `name` and `propose(prompt_text) -> str`; `NoModel` raises `NoModelConfigured`; `make_plan(pl, *, prompt_text, night, tz, plan_time, facts, rules, research)` parses the answer, runs the 9 checks, and falls back. Any exception from `propose` other than `NoModelConfigured` is `model_error`. `PROMPT_VERSION = "prompt-1"`. An LLM plan's `engine_version` is `llm-<pl.name>-<PROMPT_VERSION>`.
- `prompt.py`: `build_prompt(...)` makes one plain-text prompt: task, tonight's facts, the last 28 nights as CSV (`nights.flatten_night`, with a `day` column), the column legend, all research findings, the answer shape.
- `checks.py`: the 9 checks. `shape` demands that the proposal's keys equal `REQUIRED` exactly.
- `runner._plan_person`: takes the advisory plan lock, opens a transaction, re-checks that the plan is due, then `_make_and_store`. **The model call happens inside that transaction** (see Assumption A4).
- `__main__.py` line 43: `runner.plan_due(conn, now, planner.NoModel(), setup=setup)`. The planner is fixed to `NoModel`.
- `data/research/findings.csv`: 138 findings in 18 factors. Rows with a `recommendation` are the ones a tip can cite.
- Tests that pin today's behaviour and that this plan changes on purpose: `worker/tests/test_checks_flow.py` line 159 asserts `llm-fake-prompt-1` (becomes `llm-fake-prompt-2`). Nothing else pinned changes: the 9 check names stay the same (tips are checked apart, below).
- Credentials: on 2026-12-14 the user's Mac had no `ANTHROPIC_API_KEY` and no `ant` CLI. Phase 3 needs one of them.

### The package (dry run, 2026-12-14)

`worker/.venv/bin/pip install --dry-run --only-binary=:all: anthropic` on Python 3.14.4 (arm64) resolves, from wheels only, to `anthropic 2.21.0` plus 15 more: `anyio 4.16.0`, `docstring_parser 0.18.0`, `httpx2 2.18.1`, `httpcore2 2.18.1`, `jiter 0.19.0`, `opentelemetry-api 1.46.1`, `pydantic 2.14.4`, `pydantic_core 2.50.5`, `sniffio 1.3.1`, `typing_extensions 4.16.0`, `annotated-types 0.8.0`, `h11 0.16.0`, `idna 3.22`, `truststore 0.10.5`, `typing-inspection 0.4.5`. All of them are pinned in `worker/requirements.txt`, under a comment naming this plan's L3. If the build session's dry run gives other versions, it pins what it gets and records it in `handoff.md`.

This is SDK **2.x**. Before calling any API, the build session reads the installed source under `worker/.venv/lib/python3.14/site-packages/anthropic/` (`AGENTS.md`, "Libraries"). Names in this plan (`client.beta.messages.create`, `output_config`, `fallbacks`, `betas`, the error classes) are what the build must check there, not copy blindly.

## Scope

In:

- `anthropic` and its dependencies in `worker/requirements.txt`.
- Settings `PLANNER` and `PLANNER_MODEL`.
- `ClaudePlanner` (new module `claude_planner.py`).
- Tips: a new optional part of the plan, its checks (`tips.py`, pure), and how `make_plan` keeps or drops them.
- `prompt-2`: the task and answer shape gain tips.
- `__main__.py` picks the planner from `PLANNER`.
- `README.md`, `.env.example`, `BACKLOG.md`.

Out (to `BACKLOG.md` by the build session):

- **Per-person consent** to send data to a model. v1 has one switch for the whole worker (Assumption A1).
- **The offline eval suite** (50 to 100 cases, a pass rate). Now possible, still its own plan.
- **Tips in the rule plan.** A rule plan carries only tips a model gave and that passed (below); with no model, `tips` is `[]`.
- **Prompt caching.** One call per person per evening; a 5-minute cache would never be hit.
- **Re-planning** an evening that already has a plan.
- **A frontend** to show tips.
- Editing `AGENTS.md` (Stack: worker dependencies and settings). The build session asks the user (`AGENTS.md`, "Never write to `AGENTS.md`").

## Design

### Settings (`config.py`)

| Variable | Values | Default |
| --- | --- | --- |
| `PLANNER` | `none`, `claude` | `none`. Unset or empty is `none`. Anything else → the worker exits at start with a message naming `PLANNER`. |
| `PLANNER_MODEL` | a model id | `claude-sonnet-5-5` |

`PLANNER=none` keeps today's behaviour exactly: `NoModel`, nothing leaves the machine. **`claude` is opt-in.**

Credentials are **not** a setting of ours. The SDK's default client finds them by itself: `ANTHROPIC_API_KEY`, or a profile from `ant auth login`. The worker never reads, logs or stores a key.

`__main__.py`: `PLANNER=claude` → build a `ClaudePlanner` once at start. If building it raises (for example, the SDK finds no credentials), log one ERROR line `planner off: claude not configured` with the error's class name only, and use `NoModel`. This mirrors today's `plan step off: research or rules not loaded`.

### `ClaudePlanner` (`claude_planner.py`)

```python
class ClaudePlanner(planner.Planner):
    def __init__(self, model: str, client=None): ...   # client=None → the SDK's default client; tests pass a fake
    name                  # = model, so engine_version is "llm-claude-sonnet-5-5-prompt-2"
    last_call             # None, or {"served_model", "input_tokens", "output_tokens"} after a call
    def propose(self, prompt_text: str) -> str: ...
```

One request per call, non-streaming:

- `model` = the setting; `max_tokens` 16000.
- `thinking` `{"type": "adaptive"}`; `output_config` `{"effort": "high", "format": {"type": "json_schema", "schema": SCHEMA}}`.
- Server-side fallback when the model declines: `betas=["server-side-fallback-2026-07-01"]`, `fallbacks="default"`. This needs the beta messages endpoint.
- `messages` = one user message whose content is `prompt_text`, unchanged. No system prompt: the task is already in the prompt.
- Client `timeout` 180 s, `max_retries` 2 (the SDK retries by itself; no loop of ours).

The answer:

- `stop_reason` `end_turn` and a `text` block → return that block's text. Set `last_call` from `response.model` and `response.usage`.
- Anything else (`refusal`, `max_tokens`, no text block) → raise `ModelAnswerUnusable` with the stop reason. `make_plan` already turns it into `model_error`.
- An SDK error (`APIConnectionError`, `RateLimitError`, `APIStatusError`, ...) is not caught here. It reaches `make_plan` → `model_error`.

`SCHEMA` is the proposal's JSON Schema: every key in `checks.REQUIRED` plus `tips`, `additionalProperties: false`, and each reason as an `anyOf` of the three `REASON_KEYS` shapes. It is a guide for the model only. **The checks still run on every answer.** If the API rejects a schema feature, the build drops that feature and records it in `handoff.md`; the checks cover it.

### Tips

A tip in the plan object:

```json
{
  "finding_id": "F038",
  "text": "Keep your bedtime close to the same time each night.",
  "evidence": [
    {"day": "2026-12-09", "column": "bedtime_minutes_after_6pm", "value": 412.0},
    {"day": "2026-12-12", "column": "bedtime_minutes_after_6pm", "value": 291.0}
  ]
}
```

The proposal gains one key, `tips`: a list of 0 to 3 tips. **The 9 checks do not see it.** `make_plan` takes `tips` out of the proposal before `checks.run_checks`, and checks each tip with `tips.check_tip(tip, tctx)` (pure). `tctx` holds the research table and the flattened nights the prompt showed.

`check_tip` returns `{"finding_id", "result": "passed" | "failed", "failed": [names]}`. A tip passes when all of these hold:

| Name | Fails when |
| --- | --- |
| `tip_shape` | not an object with exactly `finding_id` (string), `text` (string), `evidence` (a list of 1 to 5 objects, each with exactly `day`, `column`, `value`) |
| `tip_finding` | `finding_id` not in the findings, or its `recommendation` is blank, or its `factor` is in `TIP_BLOCKED_FACTORS` = `referral`, `wearable_accuracy`, `shift_work`, `jet_lag` (a tip is a habit to try, not a referral or a note about the ring) |
| `tip_evidence` | an evidence `day` is not one of the prompt's nights; or `column` is not one of its CSV columns; or the cell is empty; or `value` ≠ the cell (numbers compared as floats, anything else as text) |
| `tip_numbers` | `text` holds a clock time (`\b\d{1,2}:\d{2}\b`), or a number that is not an evidence `value` and not the cited finding's `param_low` / `param_high` |
| `tip_wording` | a `banned_words` entry is in `text` (whole word, any case), as the `wording` check |

The list as a whole:

- More than `MAX_TIPS` = 3 tips → every tip dropped, `tips_dropped_reason` `too_many`.
- Two tips citing the same `finding_id` → the later one fails with `tip_duplicate`.
- `tips` missing, not a list, or the proposal not an object → `tips` `[]`, `tips_dropped_reason` `not_a_list`.

Kept tips are the ones that passed, in the model's order. **Tips do not depend on the times** (no clock times allowed in them). So they are kept even when the times fail and the rule plan is stored. With no model or a model error, `tips` is `[]`.

`TIP_BLOCKED_FACTORS` and `MAX_TIPS` are constants in `tips.py`, not rules-file knobs, so `rules-1` and its `rules_version` stay as they are.

### `make_plan`, changed

New keyword: `nights_flat` (the list of flat night dicts the prompt showed; default `[]`). New helper `prompt.recent_flat(nights_rows, night)` returns it, and `build_prompt` uses the same helper, so both see the same rows.

Flow:

1. `raw = pl.propose(prompt_text)` as today. Parse it.
2. If the parsed value is an object: pop `tips` (missing → `None`). Check the tips. Run the 9 checks on what is left.
3. All 9 pass → the LLM plan, with the kept tips.
4. Otherwise → the rule plan, as today, with the kept tips (empty when no model answered).

The stored plan always has a `tips` key. `engine` gains:

- `tip_checks`: the list of `check_tip` results, or `null` when no model answered.
- `tips_dropped_reason`: `too_many`, `not_a_list`, or `null`.
- `model_call`: `pl.last_call` when the planner has one, else `null`. It holds the served model and the token counts, never text.

`PROMPT_VERSION` becomes `prompt-2`.

### `prompt-2` (`prompt.py`)

Two changes, nothing else:

1. `TASK` adds: "Also give up to 3 tips: things the person could do differently, based on patterns in their own nights. Each tip cites one research finding and 1 to 5 cells from the nights table as evidence (its `day`, column name and exact value). A tip has no clock times. Skip a tip rather than guess. Do not give tips about referral, the ring's accuracy, shift work or jet lag."
2. `OUTPUT_SHAPE` adds the `tips` line: "`tips`: a list of 0 to 3 objects, each with `finding_id`, `text` (one plain sentence, no clock times) and `evidence` (a list of 1 to 5 objects with `day`, `column`, `value`)."

What the prompt may hold does not change (S5, gate P8).

### Logs

The `plan attempt` line gains `planner` (`none` or `claude`), `tips_kept` (a count), and, on `model_error`, `model_error_class` (the exception's class name, nothing else). **Never logged:** the prompt, the model's answer, an exception's message (it can quote the request), the API key, token text.

## Invariants

1. With `PLANNER` unset or `none`, no network call is made, and plans are exactly as today, except that each stored plan has `tips: []` and the three new `engine` keys.
2. What is sent to the model is `prompt_text` and the fixed request fields above. Nothing else: no user id, row id, name, token or heart-rate value (S5).
3. Every stored plan passes the 9 checks. Every stored tip passed all of its tip checks.
4. Any model failure (no credentials, network, rate limit, refusal, bad JSON, a failed check) gives the rule plan with a named `fallback_reason`. The worker does not stop.
5. The model's raw answer is never stored, never logged.
6. The API key is never in the repo, the database, a log line or a plan.
7. Tests never call the network: `ClaudePlanner` gets a fake client in every test.
8. Plans are never overwritten; a new evening adds a row (`AGENTS.md`).

## Gates (for the "Write the gates" session)

`pytest` in `worker/tests/`, using the existing fixtures (`plan_fixtures.py`, `worker/tests/fixtures/research/`) and the fixed example of `plans/sleep-plan.md` (Toronto, night `2026-12-15`, plan time 15:00 local). The research fixture gains three real rows, with their sources, copied from `data/research/`: `F038` (regularity), `F100` (referral) and `F003` (a finding with a blank `recommendation`). A **fake client** is an object with `.beta.messages.create(**kwargs)` that records `kwargs` and returns a canned response object (`stop_reason`, `content` blocks with `.type` / `.text`, `model`, `usage.input_tokens`, `usage.output_tokens`), or raises.

| # | Gate | Asserts | Inv. |
| --- | --- | --- | --- |
| L1 | Package | `import anthropic` works in `worker/.venv`; `anthropic.__version__` equals the pin in `worker/requirements.txt`. | — |
| L2 | Settings | `PLANNER` unset or `""` → `none`; `claude` → `claude`; `Claude` or `openai` → `SystemExit` whose message names `PLANNER`. `PLANNER_MODEL` unset → `claude-sonnet-5-5`. | 1 |
| L3 | Request | `ClaudePlanner("claude-sonnet-5-5", client=fake).propose("PROMPT-TEXT")` → one call. Its kwargs: `model` `claude-sonnet-5-5`, `max_tokens` 16000, `thinking` `{"type": "adaptive"}`, `output_config.effort` `high`, `output_config.format.type` `json_schema`, `betas` `["server-side-fallback-2026-07-01"]`, `fallbacks` `"default"`, `messages` exactly `[{"role": "user", "content": "PROMPT-TEXT"}]`, no `system`. No kwarg value contains `sk-`. | 2, 6 |
| L4 | Answer | Fake `end_turn` with blocks `[thinking, text "ABC"]` → returns `"ABC"`; `last_call` = `{"served_model": <response.model>, "input_tokens": 1200, "output_tokens": 300}` from the fake. `refusal`, `max_tokens`, and `end_turn` with no text block → each raises `ModelAnswerUnusable`. Through `make_plan`, each of those and a fake raising `anthropic.APIConnectionError` → rule plan, `fallback_reason` `model_error`, `llm_checks` null, `tips` `[]`. | 4 |
| L5 | Schema matches checks | `SCHEMA["required"]` as a set equals the keys of `checks.REQUIRED` plus `tips`; `additionalProperties` false; the reason `anyOf` key sets == `checks.REASON_KEYS` values. | 3 |
| L6 | Tip checks | A base tip (`F038`, a sentence with no numbers, two evidence cells copied from the fixture's flat nights) passes. One change each, the named check fails: (a) `finding_id` `F999` → `tip_finding`; (b) `F003` (blank `recommendation`) → `tip_finding`; (c) `F100` (`referral`) → `tip_finding`; (d) evidence `day` `2026-12-20` → `tip_evidence`; (e) `column` `refs` → `tip_evidence`; (f) `value` one more than the cell → `tip_evidence`; (g) a cell that is empty → `tip_evidence`; (h) `evidence` `[]` → `tip_shape`; (i) an extra key `why` → `tip_shape`; (j) "around 22:30" in `text` → `tip_numbers`; (k) "for 45 minutes" with no such value → `tip_numbers`; (l) "insomnia" → `tip_wording`. Passing: the cited finding's `param_low` in the text; an evidence value in the text. | 3 |
| L7 | Tip list | 4 valid tips → `tips` `[]`, `tips_dropped_reason` `too_many`. Two tips with the same `finding_id` → the second fails `tip_duplicate`, the first is kept. `tips` `"x"` → `[]`, `not_a_list`. | 3 |
| L8 | Flow with tips | Fake planner answering the P3 proposal plus 2 valid tips and 1 bad tip → `engine.kind` `llm`, `plan["tips"]` = the 2 valid tips in order, `engine.tip_checks` has 3 entries with the bad one `failed`. Same tips, but caffeine at `2026-12-14T23:00` → rule plan, `fallback_reason` `check_failed`, the same 2 tips kept. `NoModel` → `tips` `[]`, `tip_checks` null, `model_call` null. `engine_version` of the LLM plan is `llm-fake-prompt-2`. | 3, 4 |
| L9 | `prompt-2` | `PROMPT_VERSION` == `prompt-2`. The built prompt holds the tips line of the task and of the answer shape. `prompt.recent_flat` returns the same rows (same `day`s, same order) as the prompt's CSV. Gate P8 still passes unchanged. | 2 |
| L10 | Logs and secrets | `ANTHROPIC_API_KEY` set to `sk-test-SENTINEL-KEY`. Through `plan_due` with a `ClaudePlanner` on a fake client: (a) answer text containing `SENTINEL-ANSWER` (a bad plan); (b) a raise of `anthropic.APIConnectionError` with message `SENTINEL-ERROR`. Captured log lines, parsed as JSON: none holds `SENTINEL-ANSWER`, `SENTINEL-ERROR`, `sk-test-SENTINEL-KEY` or the prompt's first line. Case (b) has `model_error_class` `APIConnectionError`. Every line has `planner` `claude`. The stored plans hold none of the three sentinels. | 5, 6 |
| L11 | Off means off | `PLANNER` unset: `__main__` builds `NoModel`, and the `anthropic` client class is never built (monkeypatch it to raise). P10 still passes, and its stored plan has `tips` `[]` and `engine.tip_checks` null. | 1, 7 |
| L12 | No credentials | `PLANNER=claude` with the client class monkeypatched to raise at build → one ERROR line `planner off: claude not configured`, the worker goes on with `NoModel`, and a plan is still stored with `no_model_configured`. | 4 |

Changed on purpose, not relaxed: `test_checks_flow.py` line 159, `llm-fake-prompt-1` → `llm-fake-prompt-2` (`PROMPT_VERSION` changes, L9).

## Phases (build one at a time, stop at each boundary)

1. **Claude behind the slot.** The package, settings, `ClaudePlanner`, `__main__` wiring, logs. `README.md` and `.env.example`: `PLANNER`, `PLANNER_MODEL`, and how to get credentials (`ant auth login`, or `ANTHROPIC_API_KEY`). Gates L1 to L5, L10 to L12.
2. **Tips.** `tips.py`, `prompt-2`, `make_plan` changes, `recent_flat`. `BACKLOG.md`: the "Out" items. Gates L6 to L9.
3. **Real run (needs a human).** The user signs in (`ant auth login`, or sets `ANTHROPIC_API_KEY` in `.env`) and sets `PLANNER=claude`. The worker runs past `PLAN_AT_LOCAL` on a day with no plan yet for tomorrow. In `psql`: the new `recommendations` row has `engine.kind` `llm`, or a `fallback_reason` with `engine.llm_checks` naming the failed check; `engine.model_call` shows the tokens. The build session reports the token counts and the cost they imply. The user reads the times, reasons and tips and says whether they make sense.

## Assumptions (stated, building goes on)

- **A1. One switch for everyone.** `PLANNER=claude` sends the prompt of every person in the database. Today that is only the user. Per-person consent is in "Out".
- **A2. Cost.** About 25,000 input tokens (138 findings, 28 nights, the legend) and a few thousand output tokens with thinking, at Sonnet 5.5's $2 / $10 per million tokens: roughly 5 to 10 cents per person per evening. Phase 3 measures it.
- **A3. Effort `high`.** It is Sonnet 5.5's own default, so the request states it only to pin it. One call a day. The eval suite (Out) is where a lower level would be tested.
- **A4. The call stays inside the plan transaction.** A call can take a minute or more. That keeps one Postgres connection idle in a transaction, and the plan lock held, while it waits. This is fine for one worker and one person, and it keeps the "still due?" check and the insert atomic. Moving the call outside is a Review question, not done here.
- **A5. Server-side fallback on.** When Claude Sonnet 5.5 declines, the API retries on another Claude model inside the same call (`fallbacks: "default"`, the form suggested for Sonnet 5.5). `engine.model_call.served_model` records which model answered. The same prompt goes to Anthropic either way.
- **A6. Anthropic keeps request data** under its own retention terms. The user accepted that by choosing L2.

