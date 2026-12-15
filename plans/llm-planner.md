# Plan: a real AI planner (Claude picks tonight's times and gives tips)

_Status: **frozen 2026-12-15 by the user** ("Yes, freeze it"). Written 2026-12-14 by a Plan session, graded the same day ("Review", LR1 to LR16). On 2026-12-15 the user answered the review ("fix the issues", see "Arbitration" at the end). The body below carries every finding's smallest fix, marked "(Review LRn)". Changed once after freezing (user, 2026-12-15, "Yes, change it"): the key goes only in `Authorization: Bearer <key>`, not `x-api-key` (L9; invariant 6 and gate L3b). The plan stays frozen with this change. Next: a "Write the gates" session changes L3b, then phase 1 is built. Builds on `plans/sleep-plan.md` (frozen, built): it fills the `Planner` slot that plan left empty (its S4) and adds tips._

## Goal

Today every stored plan is a rule plan, with `fallback_reason` `no_model_configured`. This plan adds a **real `Planner` that calls Claude**. Claude reads the same prompt the worker already builds (tonight's facts, the last 28 nights, the research findings) and proposes tonight's four times with reasons. It also gives **up to 3 tips**: short actions tied to the person's own nights and to a research finding.

Code still checks everything the model says. The 9 existing checks decide whether the times are used. New tip checks decide which tips are kept. Anything that fails, or any model error, falls back to the rule plan, as today, with no tips.

**Done when** the worker, with `PLANNER=claude` and working credentials, writes a plan for the user's real night with `engine.kind` `llm` (or a named `fallback_reason`); every stored tip passed its checks; and every gate below passes.

## Decisions (the user)

Asked by this session. L1 to L5 on 2026-12-14. L6 to L8 on 2026-12-15: the session proposed these answers to the review's questions, and the user replied "fix the issues". L9 on 2026-12-15, after the plan froze: a Build session found the key header wrong.

| # | Question | Answer |
| --- | --- | --- |
| L1 | Plan only, or plan and build now? | **Plan only.** The normal flow in `AGENTS.md`: grade, freeze, gates, build. |
| L2 | Which model, and where? (`sleep-plan.md` S4) | **The Claude API.** The prompt (S5: night summaries, tonight's facts, research; no heart-rate series, ids or name) goes to Anthropic once per person per evening. Default model: see L5. |
| L3 | New package? | **Yes: the official `anthropic` Python SDK.** Approved for this feature, with what it pulls in (list below). |
| L4 | What should the AI recommend? | **The four times plus 1 to 3 tips.** Each tip is picked from the person's data, cites a research finding, and is checked by code. |
| L5 | Which Claude model? | **Sonnet, not Opus**: "there is simple data, it will only need something like sonnet". Default `claude-sonnet-5-5`. First chosen `claude-opus-5-5`, changed the same day. |
| L6 | Tips when the times fail? (Review LR6) | **Drop them.** A rule plan always has `tips` `[]`. The tip checks are still stored in `engine.tip_checks`. |
| L7 | Server-side fallback? (Review LR10) | **Drop it.** Plain `client.messages.create`, no `betas`, no `fallbacks`. A refusal is a `model_error` rule plan. |
| L8 | Nightly heart-rate summaries to Anthropic? (Review LR7) | **Yes.** Each night's `lowest_heart_rate_bpm`, `average_heart_rate_bpm` and `average_hrv_ms` are sent, as S5 allows. Heart-rate series are not. |
| L9 | Which header carries the API key? (Build session, phase 1, 2026-12-15) | **Only `Authorization`, as `Bearer <key>`**: "Yes, change it". The plan said `x-api-key`, but `anthropic` 2.21.0 sends the key only as `Authorization: Bearer <key>` (`anthropic/_client.py` lines 337 to 342, `_api_key_auth`) and never sets `x-api-key` for this client. Changes invariant 6 and gate L3b. |

Carried over from `plans/sleep-plan.md`, unchanged: S2 (the LLM picks, code checks, rule plan on failure), S5 (what the model may see), S11 (UTC copies), S12 (hard limits on an LLM plan).

## What exists today (read before building)

- `worker/sleepworker/planner.py`: `Planner` with `name` and `propose(prompt_text) -> str`; `NoModel` raises `NoModelConfigured`; `make_plan(pl, *, prompt_text, night, tz, plan_time, facts, rules, research)` parses the answer, runs the 9 checks, and falls back. Any exception from `propose` other than `NoModelConfigured` is `model_error`. `PROMPT_VERSION = "prompt-1"`. An LLM plan's `engine_version` is `llm-<pl.name>-<PROMPT_VERSION>`.
- `prompt.py`: `build_prompt(...)` makes one plain-text prompt: task, tonight's facts, the last 28 nights as CSV (`nights.flatten_night`, with a `day` column), the column legend, all research findings, the answer shape.
- `checks.py`: the 9 checks. `shape` demands that the proposal's keys equal `REQUIRED` exactly.
- `runner._plan_person`: takes the session advisory plan lock, opens a transaction, re-checks that the plan is due, calls `after_due_check`, then `_make_and_store` (inputs, facts, prompt, `make_plan`, the inserts). Today the planner call would run inside that transaction. This plan moves it out (Review LR5, "The runner" below).
- `__main__.py` line 43: `runner.plan_due(conn, now, planner.NoModel(), setup=setup)`. The planner is fixed to `NoModel`.
- `data/research/findings.csv`: 138 findings in 18 factors. Rows with a `recommendation` are the ones a tip can cite.
- Tests that pin today's behaviour and that this plan changes on purpose: `worker/tests/test_checks_flow.py` line 159 asserts `llm-fake-prompt-1` (becomes `llm-fake-prompt-2`). Nothing else pinned changes: the 9 check names stay the same (tips are checked apart, below).
- Credentials: on 2026-12-14 the user's Mac had no `ANTHROPIC_API_KEY` and no `ant` CLI. Phase 3 needs one of them.

### The package (dry run, 2026-12-14)

`worker/.venv/bin/pip install --dry-run --only-binary=:all: anthropic` on Python 3.14.4 (arm64) resolves, from wheels only, to `anthropic 2.21.0` plus 15 more: `anyio 4.16.0`, `docstring_parser 0.18.0`, `httpx2 2.18.1`, `httpcore2 2.18.1`, `jiter 0.19.0`, `opentelemetry-api 1.46.1`, `pydantic 2.14.4`, `pydantic_core 2.50.5`, `sniffio 1.3.1`, `typing_extensions 4.16.0`, `annotated-types 0.8.0`, `h11 0.16.0`, `idna 3.22`, `truststore 0.10.5`, `typing-inspection 0.4.5`. All of them are pinned in `worker/requirements.txt`, under a comment naming this plan's L3. If the build session's dry run gives other versions, it pins what it gets and records it in `handoff.md`.

This is SDK **2.x**. Before calling any API, the build session reads the installed source under `worker/.venv/lib/python3.14/site-packages/anthropic/` (`AGENTS.md`, "Libraries"). Names in this plan (`client.messages.create`, `output_config`, `api_key`, `auth_token`, `credentials`, the `ANTHROPIC_*` environment variables, `httpx2.MockTransport`, the error classes) are what the build must check there, not copy blindly. The review checked them against the SDK's `main` source at `2.21.0` ("Review", preamble).

## Scope

In:

- `anthropic` and its dependencies in `worker/requirements.txt`.
- Settings `PLANNER` and `PLANNER_MODEL`.
- `ClaudePlanner` (new module `claude_planner.py`).
- `__main__.build_planner()`, which picks the planner from `PLANNER`.
- The runner: the planner call moves out of the plan transaction (Review LR5).
- Tips: a new optional part of the plan, its checks (`tips.py`, pure), and how `make_plan` keeps or drops them.
- `prompt-2`: the task and answer shape gain tips.
- `README.md`, `.env.example`, `BACKLOG.md`.

Out (to `BACKLOG.md` by the build session):

- **Per-person consent** to send data to a model. v1 has one switch for the whole worker (Assumption A1).
- **The offline eval suite** (50 to 100 cases, a pass rate). Now possible, still its own plan.
- **Tips in the rule plan.** A rule plan has `tips` `[]`, always (L6).
- **Prompt caching.** One call per person per evening; a 5-minute cache would never be hit.
- **Re-planning** an evening that already has a plan.
- **A frontend** to show tips.
- Editing `AGENTS.md` (Stack: worker dependencies and settings). The build session asks the user (`AGENTS.md`, "Never write to `AGENTS.md`").

## Design

### Settings (`config.py`)

Two new functions, in the file's one-function-per-setting style (Review LR15):

| Function | Variable | Values | Default |
| --- | --- | --- | --- |
| `config.planner() -> str` | `PLANNER` | `none`, `claude` | `none`. Unset or empty is `none`. Anything else (`Claude` too) → `SystemExit` with a message naming `PLANNER`. |
| `config.planner_model() -> str` | `PLANNER_MODEL` | a model id | `claude-sonnet-5-5` |

`PLANNER=none` keeps today's behaviour: `NoModel`, nothing leaves the machine. **`claude` is opt-in.**

Credentials are **not** a setting of ours. The SDK's default client finds them by itself: `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, or a profile from `ant auth login`. The worker never reads, logs or stores a key.

### Picking the planner (`__main__.build_planner() -> Planner`)

New function, called once at start (Review LR14):

- `config.planner()` is `none` → return `NoModel()`. Do not import or build anything from `anthropic`.
- `claude` → `ClaudePlanner(config.planner_model())`. If that raises `ClaudeNotConfigured`, log one ERROR line `planner off: claude not configured` (no other field but `error`, the class name) and return `NoModel()`. This mirrors today's `plan step off: research or rules not loaded`.
- After building a `ClaudePlanner`, set the `anthropic`, `httpx2` and `httpcore2` loggers to `WARNING`. `ANTHROPIC_LOG=debug` (the Makefile exports all of `.env`) would otherwise make the SDK log every request body, which is the prompt, and tracebacks (Review LR9).

`main` passes `build_planner()` to `plan_due` in place of `planner.NoModel()`.

### `ClaudePlanner` (`claude_planner.py`)

```python
class ClaudeNotConfigured(Exception): ...
class ModelAnswerUnusable(Exception): ...          # carries the stop reason

class ClaudePlanner(planner.Planner):
    def __init__(self, model: str, client=None): ...   # client=None → anthropic.Anthropic(timeout=600, max_retries=1); tests pass their own
    name                  # = model, so engine_version is "llm-claude-sonnet-5-5-prompt-2"
    last_call             # None, or {"served_model", "stop_reason", "input_tokens", "output_tokens"}
    def propose(self, prompt_text: str) -> str: ...
```

**Credentials check (Review LR2).** In SDK 2.21.0, `anthropic.Anthropic()` with no credentials does not raise. It fails later, on each call, with a `TypeError`. So `__init__`, right after building (or receiving) the client, raises `ClaudeNotConfigured` when `client.api_key`, `client.auth_token` and `client.credentials` are all `None`. The build checks these attribute names in the installed `_client.py`.

One request per call, non-streaming, on the plain endpoint (L7):

- `client.messages.create(...)` with `model` = the setting and `max_tokens` 16000.
- `thinking` `{"type": "adaptive"}`; `output_config` `{"effort": "high", "format": {"type": "json_schema", "schema": SCHEMA}}`.
- `messages` = one user message whose content is `prompt_text`, unchanged. No system prompt: the task is already in the prompt.
- No `betas`, no `fallbacks`.
- Client `timeout` 600 s (the SDK default) and `max_retries` 1 (Review LR12). The SDK retries by itself; no loop of ours. With the call outside the transaction (below), a long wait holds no database locks.

The answer:

- At the start of `propose`, `last_call = None` (Review LR8).
- Any response, before looking at `stop_reason`: set `last_call` from `response.model`, `response.stop_reason` and `response.usage` (`input_tokens`, `output_tokens`). Refusals and `max_tokens` stops cost tokens too.
- `stop_reason` `end_turn` and a `text` block → return that block's text.
- Anything else (`refusal`, `max_tokens`, no text block) → raise `ModelAnswerUnusable` with the stop reason. `make_plan` already turns it into `model_error`.
- An SDK error (`APIConnectionError`, `RateLimitError`, `APIStatusError`, ...) is not caught here. It reaches `make_plan` → `model_error`. `last_call` stays `None`.

**`SCHEMA`** is the proposal's JSON Schema: every key in `checks.REQUIRED` plus `tips`, and each reason as an `anyOf` of the three `REASON_KEYS` shapes. It is a guide for the model only. **The checks still run on every answer.** Structured outputs answers a 400 to several schema features, and the request sends the dict as is, so `SCHEMA` keeps to this subset (Review LR3):

- Every object node has `additionalProperties` `false` and a `required` list equal to its `properties` keys.
- No count or size limits: no `maxItems`, `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf`, `minLength`, `maxLength`. `minItems` only 0 or 1. The tip checks enforce "at most 3 tips" and "1 to 5 evidence cells".
- No `oneOf`, no `not`. An `anyOf` node holds nothing else (no `type`, no `properties` beside it).
- At most 16 union nodes (`anyOf`, or a `type` list).

### The runner: the call moves out of the transaction (Review LR5)

What keeps "still due?" and the insert safe is the session advisory lock, not the transaction (the connection is READ COMMITTED). So `_plan_person` becomes, all under the lock as today:

1. Re-check due (no transaction). Not due → `_NotDue`, as today. Then `after_due_check`.
2. Outside any transaction: `read_plan_inputs`, the facts, `no_plan_reason`, `build_prompt`, `make_plan` (the model call).
3. In `with conn.transaction()`: re-check due once more, then insert `recommendations` and the `ok` (or `skipped`) `plan_runs` row.

Failure handling, the `failed` row and the unlock stay as today. P10 to P12 cover this unchanged: P12's barrier sits right after the first re-check, and the lock still lets only one worker through. A user deleted during the call makes step 3 fail on the foreign key; that is a `failed` / `error` row, as for any insert error.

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
| `tip_evidence` | an evidence `day` is not one of the prompt's nights; or `column` is not one of its CSV columns; or the cell is empty; or `value` ≠ the cell. Compared this way (Review LR16): a bool cell matches only a JSON bool, never a number (`1` ≠ `True`); a number cell (not bool) matches only a number, compared as floats; any other cell matches only the same text. Empty means `None`, `""` or NaN. |
| `tip_numbers` | `text` holds a clock time (`\b\d{1,2}:\d{2}\b`), or a number that is not an evidence `value` and not the cited finding's `param_low` / `param_high` |
| `tip_wording` | a `banned_words` entry is in `text` (whole word, any case), as the `wording` check |

The list as a whole:

- More than `MAX_TIPS` = 3 tips → every tip dropped, `tips_dropped_reason` `too_many`.
- Two tips citing the same `finding_id` → the later one fails with `tip_duplicate`.
- `tips` missing, not a list, or the proposal not an object → `tips` `[]`, `tips_dropped_reason` `not_a_list`.

Kept tips are the ones that passed, in the model's order, **and only on an LLM plan** (L6, Review LR6). When the times fail and the rule plan is stored, `tips` is `[]`; the tip results stay in `engine.tip_checks` for debugging. So a row whose `engine_version` is `rules-1` never holds model text. With no model or a model error, `tips` is `[]`.

`TIP_BLOCKED_FACTORS` and `MAX_TIPS` are constants in `tips.py`, not rules-file knobs, so `rules-1` and its `rules_version` stay as they are.

### `make_plan`, changed

New keyword: `nights_flat` (the list of flat night dicts the prompt showed; default `[]`). New helper `prompt.recent_flat(nights_rows, night)` returns it, and `build_prompt` uses the same helper, so both see the same rows.

Flow:

1. `raw = pl.propose(prompt_text)` as today. Parse it.
2. If the parsed value is an object: pop `tips` (missing → `None`). Check the tips. Run the 9 checks on what is left.
3. All 9 pass → the LLM plan, with the kept tips.
4. Otherwise → the rule plan, as today, with `tips` `[]`.

The stored plan always has a `tips` key. `engine` gains:

- `model_call`: `pl.last_call` when the planner has the attribute, else `null`. It holds the served model, the stop reason and the token counts, never text (Review LR8, LR11). Phase 1.
- `tip_checks`: the list of `check_tip` results, or `null` when no model answered. Phase 2.
- `tips_dropped_reason`: `too_many`, `not_a_list`, or `null`. Phase 2.

`PROMPT_VERSION` becomes `prompt-2` (phase 2).

### `prompt-2` (`prompt.py`)

Two changes, nothing else:

1. `TASK` adds: "Also give up to 3 tips: things the person could do differently, based on patterns in their own nights. Each tip cites one research finding and 1 to 5 cells from the nights table as evidence (its `day`, column name and exact value). A tip has no clock times. Skip a tip rather than guess. Do not give tips about referral, the ring's accuracy, shift work or jet lag."
2. `OUTPUT_SHAPE` adds the `tips` line: "`tips`: a list of 0 to 3 objects, each with `finding_id`, `text` (one plain sentence, no clock times) and `evidence` (a list of 1 to 5 objects with `day`, `column`, `value`)."

What the prompt may hold does not change (S5, L8, gate P8).

### Logs

The `plan attempt` line gains `planner` (`none` or `claude`) and, when a model was asked, `model_stop_reason` (the API's stop reason, or null) (Review LR11). On `model_error` it also has `model_error_class` (the exception's class name, nothing else). Phase 2 adds `tips_kept` (a count). **Never logged:** the prompt, the model's answer, an exception's message (it can quote the request), the API key, token text. The SDK's own loggers stay at `WARNING` (Review LR9).

## Invariants

1. With `PLANNER` unset or `none`, no network call is made and nothing from `anthropic` is built, and plans are exactly as today, except that each stored plan has `tips: []` and the new `engine` keys.
2. What is sent to the model is `prompt_text` and the fixed request fields above. Nothing else: no user id, row id, name, token or heart-rate **series**. Per-night summaries (`lowest_heart_rate_bpm`, `average_heart_rate_bpm`, `average_hrv_ms`) are sent, as S5 and L8 allow (Review LR7).
3. Every stored plan passes the 9 checks. Every stored tip passed all of its tip checks, and only an LLM plan has tips.
4. Any model failure (no credentials, network, rate limit, refusal, bad JSON, a failed check) gives the rule plan with a named `fallback_reason`. The worker does not stop.
5. The model's raw answer and the prompt are never stored or logged, by our code or by the SDK's loggers.
6. The API key is never in the repo, the database, a log line, a plan or a request body. It goes only in the `Authorization` header, as `Bearer <key>` (L9).
7. Tests never call the network: `ClaudePlanner` gets a fake client, or a real client on a local transport (Review LR4).
8. Plans are never overwritten; a new evening adds a row (`AGENTS.md`).
9. The model call never runs inside a database transaction (Review LR5).

## Gates (for the "Write the gates" session)

`pytest` in `worker/tests/`, using the existing fixtures (`plan_fixtures.py`, `worker/tests/fixtures/research/`) and the fixed example of `plans/sleep-plan.md` (Toronto, night `2026-12-15`, plan time 15:00 local). The research fixture gains three real rows, with their sources, copied from `data/research/`: `F038` (regularity), `F100` (referral) and `F003` (a finding with a blank `recommendation`).

A **fake client** is an object with `.messages.create(**kwargs)` that records `kwargs` and returns a canned response object (`stop_reason`, `content` blocks with `.type` / `.text`, `model`, `usage.input_tokens`, `usage.output_tokens`), or raises. It also has `api_key` `"x"`, `auth_token` `None`, `credentials` `None`, so the credentials check passes.

**No gate imports `anthropic` except L1, L3b and L12** (Review LR13). Where a gate needs an SDK-style error, it raises a local test class named `APIConnectionError(Exception)`: only the class name is logged and asserted. So before the build, every other gate fails on missing behaviour, not on a missing package. L3b and L12 fail before phase 1 on the missing package, which is the missing behaviour they test.

| # | Gate | Asserts | Inv. |
| --- | --- | --- | --- |
| L1 | Package | `import anthropic` works in `worker/.venv`; `anthropic.__version__` equals the pin in `worker/requirements.txt`. | — |
| L2 | Settings | `config.planner()`: `PLANNER` unset or `""` → `none`; `claude` → `claude`; `Claude` or `openai` → `SystemExit` whose message names `PLANNER`. `config.planner_model()`: `PLANNER_MODEL` unset → `claude-sonnet-5-5`; set → that value. | 1 |
| L3 | Request | `ClaudePlanner("claude-sonnet-5-5", client=fake).propose("PROMPT-TEXT")` → one call. Its kwargs: `model` `claude-sonnet-5-5`, `max_tokens` 16000, `thinking` `{"type": "adaptive"}`, `output_config.effort` `high`, `output_config.format.type` `json_schema`, `messages` exactly `[{"role": "user", "content": "PROMPT-TEXT"}]`; no `system`, no `betas`, no `fallbacks`. | 2 |
| L3b | Request on the real SDK (Review LR4) | A real `anthropic.Anthropic(api_key="sk-test-SENTINEL-KEY", http_client=...)` whose transport answers locally (the build checks `httpx2`'s source for `MockTransport`) with a canned `end_turn` message. `ClaudePlanner("claude-sonnet-5-5", client=that).propose("PROMPT-TEXT")` returns the canned text. The captured request: method `POST`, path `/v1/messages`; JSON body keys and values as L3 lists them; no `anthropic-beta` header; `sk-test-SENTINEL-KEY` only in the `Authorization` header (value `Bearer sk-test-SENTINEL-KEY`), not in the body or any other header; and no `x-api-key` header (L9). | 2, 6, 7 |
| L4 | Answer | Fake `end_turn` with blocks `[thinking, text "ABC"]` → returns `"ABC"`; `last_call` = `{"served_model": <response.model>, "stop_reason": "end_turn", "input_tokens": 1200, "output_tokens": 300}` from the fake. `refusal`, `max_tokens`, and `end_turn` with no text block → each raises `ModelAnswerUnusable`. A good call (1200 / 300), then a `refusal` (900 / 40) → `last_call` holds `refusal`, 900, 40 (Review LR8). A fake raising the local `APIConnectionError` after a good call → `last_call` `None`. Through `make_plan`, each failing case → rule plan, `fallback_reason` `model_error`, `llm_checks` null, `engine.model_call.stop_reason` `refusal` / `max_tokens` / `end_turn` for the three answer cases and `model_call` null for the raise (Review LR11). | 4 |
| L5 | Schema (Review LR3) | `SCHEMA["required"]` as a set equals the keys of `checks.REQUIRED` plus `tips`; the reason `anyOf` key sets equal the `checks.REASON_KEYS` values. A walk over every node: each object node has `additionalProperties` `false` and `required` equal to its `properties` keys; no node has `maxItems`, `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf`, `minLength`, `maxLength`, `oneOf` or `not`; `minItems` is absent, 0 or 1; no node holds `anyOf` beside `type` or `properties`; union nodes (`anyOf`, or a `type` list) number 16 or fewer. | 3 |
| L6 | Tip checks | A base tip (`F038`, a sentence with no numbers, two evidence cells copied from the fixture's flat nights) passes. One change each, the named check fails: (a) `finding_id` `F999` → `tip_finding`; (b) `F003` (blank `recommendation`) → `tip_finding`; (c) `F100` (`referral`) → `tip_finding`; (d) evidence `day` `2026-12-20` → `tip_evidence`; (e) `column` `refs` → `tip_evidence`; (f) `value` one more than the cell → `tip_evidence`; (g) a cell that is empty → `tip_evidence`; (h) `evidence` `[]` → `tip_shape`; (i) an extra key `why` → `tip_shape`; (j) "around 22:30" in `text` → `tip_numbers`; (k) "for 45 minutes" with no such value → `tip_numbers`; (l) "insomnia" → `tip_wording`; (m) a bool cell (`usable_for_baseline` `True`) cited with value `1` → `tip_evidence` (Review LR16). Passing: the cited finding's `param_low` in the text; an evidence value in the text; the same bool cell cited with `true`. | 3 |
| L7 | Tip list | 4 valid tips → `tips` `[]`, `tips_dropped_reason` `too_many`. Two tips with the same `finding_id` → the second fails `tip_duplicate`, the first is kept. `tips` `"x"` → `[]`, `not_a_list`. | 3 |
| L8 | Flow with tips | Fake planner answering the P3 proposal plus 2 valid tips and 1 bad tip → `engine.kind` `llm`, `plan["tips"]` = the 2 valid tips in order, `engine.tip_checks` has 3 entries with the bad one `failed`, `engine_version` `llm-fake-prompt-2`. Same tips, but caffeine at `2026-12-14T23:00` → rule plan, `fallback_reason` `check_failed`, `tips` `[]`, `engine.tip_checks` still 3 entries (L6, Review LR6). A planner raising the local `APIConnectionError` → `tips` `[]`, `tip_checks` null. `NoModel` → `tips` `[]`, `tip_checks` null, `model_call` null. Through `plan_due` with `NoModel` (P10's setup): the stored plan has `tips` `[]` and `engine.tip_checks` null (moved here from L4 and L11, Review LR1). | 1, 3, 4 |
| L9 | `prompt-2` | `PROMPT_VERSION` == `prompt-2`. The built prompt holds the tips line of the task and of the answer shape. `prompt.recent_flat` returns the same rows (same `day`s, same order) as the prompt's CSV. Gate P8 still passes unchanged. | 2 |
| L10 | Logs and secrets | The research fixture row `F038`'s `summary` gains the word `SENTINEL-PROMPT`, so it is in every prompt (Review LR9). `ANTHROPIC_API_KEY` set to `sk-test-SENTINEL-KEY`. Through `plan_due` with `build_planner()`'s result, its client swapped for a fake: (a) answer text containing `SENTINEL-ANSWER` (a bad plan); (b) a raise of the local `APIConnectionError` with message `SENTINEL-ERROR`. Captured `sleepworker` log lines, parsed as JSON, and everything written to stderr (`capfd`): none holds `SENTINEL-ANSWER`, `SENTINEL-ERROR`, `SENTINEL-PROMPT` or `sk-test-SENTINEL-KEY`. Case (b) has `model_error_class` `APIConnectionError`. Every `plan attempt` line has `planner` `claude`. Run once more with `ANTHROPIC_LOG=debug`: same result, and the `anthropic` logger's level is `WARNING`. The stored plans hold none of the four sentinels. | 5, 6 |
| L11 | Off means off (Review LR14) | `PLANNER` unset: `__main__.build_planner()` returns a `NoModel`, and `anthropic.Anthropic` is never built (monkeypatch it to raise). Fails before the build: `build_planner` does not exist. | 1, 7 |
| L12 | No credentials (Review LR2) | `PLANNER=claude`; `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN` and `ANTHROPIC_PROFILE` unset and `ANTHROPIC_CONFIG_DIR` set to an empty `tmp_path` (the gate clears them itself: `make test-full` exports `.env`; the build checks these names in the installed source). A **real** `anthropic.Anthropic()`, no monkeypatch. `build_planner()` → one ERROR line `planner off: claude not configured`, and it returns a `NoModel`. Then `plan_due` with it stores a plan with `no_model_configured`. | 4 |
| L13 | Call outside the transaction (Review LR5) | A fake planner whose `propose` records `conn.info.transaction_status` of the worker's connection (psycopg; the build checks the name) → `IDLE`, not `INTRANS`, during the call. A second connection, during the call, runs `SELECT count(*) FROM pg_locks WHERE locktype = 'relation' AND pid = <worker pid>` → 0. | 9 |

Regression guards, kept as they are: P10, P11, P12 (the runner change must not break them). Changed on purpose, not relaxed: `test_checks_flow.py` line 159, `llm-fake-prompt-1` → `llm-fake-prompt-2` (`PROMPT_VERSION` changes, L9).

## Phases (build one at a time, stop at each boundary)

1. **Claude behind the slot.** The package, `config.planner()`, `config.planner_model()`, `ClaudePlanner`, `build_planner` and the `main` wiring, the runner change, `engine.model_call`, logs. `README.md` and `.env.example`: `PLANNER`, `PLANNER_MODEL`, and how to get credentials (`ant auth login`, or `ANTHROPIC_API_KEY`). Gates L1 to L5, L10 to L13.
2. **Tips.** `tips.py`, `prompt-2`, the tip parts of `make_plan`, `recent_flat`, `tips_kept` in the log. `BACKLOG.md`: the "Out" items. Gates L6 to L9.
3. **Real run (needs a human).** The user signs in (`ant auth login`, or sets `ANTHROPIC_API_KEY` in `.env`) and sets `PLANNER=claude`. The worker runs past `PLAN_AT_LOCAL` on a day with no plan yet for tomorrow. In `psql`: the new `recommendations` row has `engine.kind` `llm`, or a `fallback_reason` with `engine.llm_checks` naming the failed check, or `engine.model_call.stop_reason` saying why the model gave nothing usable. `engine.model_call` shows the tokens. The first real call is also the first time the API sees `SCHEMA`: a 400 there is a `model_error` with `model_error_class` `BadRequestError` in the log. The build session reports the token counts and the cost they imply. The user reads the times, reasons and tips and says whether they make sense.

## Assumptions (stated, building goes on)

- **A1. One switch for everyone.** `PLANNER=claude` sends the prompt of every person in the database. Today that is only the user. Per-person consent is in "Out".
- **A2. Cost.** About 25,000 input tokens (138 findings, 28 nights, the legend) and a few thousand output tokens with thinking, at Sonnet 5.5's $2 / $10 per million tokens: roughly 5 to 10 cents per person per evening. Phase 3 measures it.
- **A3. Effort `high`.** It is Sonnet 5.5's own default, so the request states it only to pin it. One call a day. The eval suite (Out) is where a lower level would be tested.
- **A4. The call runs under the plan lock, outside any transaction** (Review LR5). The lock keeps one worker per person and night. The insert and the last "still due?" check share one short transaction. A slow call holds the lock and one idle connection, but no table locks, so a gateway migration is not blocked.
- **A5. No server-side fallback** (L7, Review LR10). On Sonnet 5.5 it would only cover `cyber` and `frontier_llm` refusals. A refusal is a `model_error` rule plan, and `engine.model_call.stop_reason` says `refusal`.
- **A6. Anthropic keeps request data** under its own retention terms. The user accepted that by choosing L2.

## Review

_Grade the plan session, 2026-12-14. I did not write this plan. Findings only. The user decides each one; nothing here changes the plan body._

What I checked the SDK against: the `anthropic-sdk-python` source on `main` (its `_version.py` says `2.21.0`, the version the dry run resolved): `_client.py`, `_exceptions.py`, `_base_client.py`, `_utils/_logs.py`, `resources/beta/messages/messages.py`. And the live docs page `build-with-claude/structured-outputs.md`. The package is still not installed in `worker/.venv`, so the build session must still read the installed copy (`AGENTS.md`, "Libraries").

Confirmed, no finding: `client.beta.messages.create` takes `output_config`, `fallbacks`, `betas`, `thinking` and `timeout`, and its docstring says `fallbacks` accepts the string `"default"`. Sonnet 5.5 is on the structured-outputs model list. `anyOf` and `additionalProperties: false` are supported. Adaptive thinking and effort `high` are valid on Sonnet 5.5 (`high` is its default, as A3 says). `APIConnectionError`, `RateLimitError` and `APIStatusError` exist under those names. The prompt itself stays inside S5: prompt-2 adds two fixed text lines and nothing from the database.

### LR1. Blocker: phase 1 cannot go green. Two phase-1 gates need phase-2 code.

- **Where:** Gates L4 and L11; "Phases", item 1.
- **Why it breaks:** Phase 1 lists L1 to L5 and L10 to L12. But L4 asserts `tips` `[]` on the stored plan. L11 asserts `tips` `[]` and `engine.tip_checks` null. Both keys come from the `make_plan` change in phase 2. So phase 1 cannot pass its own gates. A build session must stop at the boundary (`AGENTS.md`, "Build one phase at a time"; "Plan is wrong → stop").
- **Smallest fix:** Move the `tips` / `tip_checks` asserts from L4 and L11 into L8, which is in phase 2. Or move L4 and L11 into phase 2 whole.

### LR2. Major: L12 tests a path the real SDK never takes. With no credentials, `ClaudePlanner` is built, and every evening's call fails.

- **Where:** Design, "Settings", the `__main__.py` paragraph ("If building it raises (for example, the SDK finds no credentials)"); gate L12.
- **Why it breaks:** In SDK `2.21.0`, `Anthropic()` with no key, no token and no profile does **not** raise. `_client.py`: `default_credentials(...)` returns `None`, and `credentials` stays `None`. The error comes later, at request time: a `TypeError` "Could not resolve authentication method" from `_validate_headers`. So on a machine with no credentials (the user's Mac today), no `planner off` line is logged at start. Each evening the worker makes the call, gets a `TypeError`, and stores a rule plan with `model_error`. L12 hides this: it monkeypatches the client class to raise at build, so it passes against the wrong design.
- **Smallest fix:** After building the client, `ClaudePlanner.__init__` raises its own `ClaudeNotConfigured` when `client.api_key is None and client.auth_token is None and client.credentials is None`. Those are the attribute names in `_client.py`; the build checks them in the installed source. L12 builds a **real** `anthropic.Anthropic()` with `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN` and `ANTHROPIC_PROFILE` unset and `ANTHROPIC_CONFIG_DIR` set to an empty `tmp_path`, and no monkeypatch of the class. The `make test-full` environment exports `.env`, so the gate must clear these itself.

### LR3. Major: the schema can make every real call fail with a 400, and no gate would see it.

- **Where:** Design, "`SCHEMA`" paragraph ("If the API rejects a schema feature, the build drops that feature"); gate L5.
- **Why it breaks:** The docs list what structured outputs rejects with a 400. Among them: array constraints beyond `minItems` 0 or 1 (so no `maxItems`, no `minItems: 5`), `minimum` / `maximum`, `minLength` / `maxLength`, `oneOf`, `not`, and `anyOf` in the same object as `type` or `properties`. They also cap a request at 24 optional parameters and 16 parameters with union types (`anyOf` or a type array). The natural way to write "0 to 3 tips" and "1 to 5 evidence cells" is `maxItems: 3` and `minItems: 1, maxItems: 5`. `maxItems` is a 400. A raw dict passed to `create` is sent as-is; only `messages.parse()` and `transform_schema()` strip these. Every test uses a fake client, so no build-time step ever meets the API. "The build drops that feature" can never trigger. The first 400 shows up in phase 3. If missed there, every evening is a quiet `model_error`.
- **Smallest fix:** Say in the plan that `SCHEMA` carries no count limits: no `maxItems`, `minItems` only 0 or 1. The tip checks already enforce 3 and 1 to 5. Add to L5 a walk over `SCHEMA` that asserts four things. Every object node has `additionalProperties` `false` and a `required` list equal to its `properties` keys. No node has any of `maxItems`, `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf`, `minLength`, `maxLength`, `oneOf` or `not`. `minItems` is absent, 0 or 1. No node holds `anyOf` together with `type` or `properties`. Also assert that union nodes number 16 or fewer.

### LR4. Major: the fake client accepts any keyword, so the gates never prove the SDK accepts the request.

- **Where:** Gates, "A **fake client** is an object with `.beta.messages.create(**kwargs)`"; L3; L10.
- **Why it breaks:** A typo, or a keyword this SDK version does not take (for example `output_format`), passes L3 and fails only in phase 3. L3's "No kwarg value contains `sk-`" is always true: the key is never a kwarg, it is a header the client adds. L10 sets `ANTHROPIC_API_KEY`, but with a fake client nothing ever reads it. So invariant 6 is not really tested for the key.
- **Smallest fix:** Add one case to L3 that uses a real `anthropic.Anthropic(api_key="sk-test-SENTINEL-KEY", http_client=...)` whose transport answers locally. First check `httpx2`'s source for `MockTransport`. Assert on the captured request: the JSON body's keys and values as L3 lists them; the `anthropic-beta` header holds `server-side-fallback-2026-07-01`; the key appears only in `x-api-key`, never in the body; the URL path is `/v1/messages`. No network: the transport is local (invariant 7).

### LR5. Major: A4's reason for keeping the call inside the transaction is wrong, and the cost is real.

- **Where:** Assumption A4; `runner._plan_person`, `_make_and_store`.
- **Why it breaks:** What makes "still due?" and the insert safe is the **session advisory lock**. `_plan_person` takes it before `conn.transaction()` and lets it go after. The transaction itself gives no snapshot: the connection is READ COMMITTED (the night build sets `REPEATABLE_READ`, then resets it to `None`). So the call can move out of the transaction, under the same lock, and nothing about atomicity changes. Keeping it inside costs a lot. With `timeout` 180 s and `max_retries` 2, a call can hold the session "idle in transaction" for about 9 minutes, plus back-off. A timeout is retried. During that time the transaction holds `AccessShareLock` on `users`, `nights`, `plan_runs` and the ratings table. A gateway `migrate` that alters one of them (`MIGRATE_ON_START`) waits behind it, and every later query on that table queues behind the migration. A user delete that lands during the call makes the late insert fail on the foreign key. The paid answer is thrown away.
- **Smallest fix:** Under the lock, and outside any transaction: re-check due, run `after_due_check`, then `read_plan_inputs`, the facts, `build_prompt` and `make_plan`. Then in `with conn.transaction()`: re-check due once more, and insert `recommendations` and `plan_runs`. P12 stays valid as written: the barrier sits right after the first re-check, and the lock still serializes. Replace A4's text with this. No new gate is needed; P12 and P10 cover it.

### LR6. Major (user decision): tips kept on a rule plan put model text in a row that says no model wrote it.

- **Where:** Design, "Tips" ("So they are kept even when the times fail and the rule plan is stored"); "`make_plan`, changed", step 4; gate L8, second case.
- **Why it breaks:** `plans/sleep-plan.md` (frozen, line 185) defines the row: `explanation_source` `template` and `engine_version` `rules-1` mean a rule plan. With this plan, such a row can carry model-written tip text. Anyone who filters "model text" by `engine_version` or `explanation_source` misses it. The tips also come from an answer that just failed a check. That could be a `wording` fail (a banned word in its explanation), a wrong night, or a broken shape. S2 says "on a failed check: a rule plan". This keeps part of the failed answer. The user's L4 asked for tips, but did not say tips should survive a failed answer.
- **Smallest fix:** The user picks one. (a) Drop the tips when the times fail: `tips` `[]`, and `tip_checks` still stored, so nothing is lost for debugging. L8's second case then asserts `tips` `[]`. (b) Keep them as written, and add `engine.tips_source` `"llm"` plus one line in the plan saying `explanation_source` and `engine_version` describe the times and explanation only.

### LR7. Minor: invariant 2 says no heart-rate value is sent, but the prompt sends nightly heart-rate summaries.

- **Where:** Invariants, item 2 ("no user id, row id, name, token or heart-rate value (S5)").
- **Why it breaks:** S5 forbids heart-rate **series**. The prompt (prompt-1, unchanged) sends each night's `lowest_heart_rate_bpm`, `average_heart_rate_bpm` and `average_hrv_ms` (`nights.LABEL_KEYS`). A gates session that writes invariant 2 as worded would assert something false. The user's L2 consent is described as "no heart-rate series", which is right. Invariant 2 should match it, so the user knows nightly heart rate and HRV go to Anthropic.
- **Smallest fix:** Reword to: "no user id, row id, name, token or heart-rate **series**; per-night summaries (`lowest_heart_rate_bpm`, `average_heart_rate_bpm`, `average_hrv_ms`) are sent, as S5 allows."

### LR8. Minor: `last_call` can hold the previous person's call.

- **Where:** Design, "`ClaudePlanner`" (`last_call` is set only on the `end_turn` path); "`make_plan`, changed" (`model_call` = `pl.last_call`).
- **Why it breaks:** One `ClaudePlanner` serves every person in a pass. If person B's call refuses, hits `max_tokens` or raises, `last_call` still holds person A's model and token counts. B's stored `engine.model_call` then shows A's numbers. Refusals and `max_tokens` stops also cost tokens, and those are not recorded. Also, per the fallback docs, top-level `usage` covers only the attempt that produced the message; `usage.iterations` has every attempt. So with a fallback, the counts are low.
- **Smallest fix:** Set `last_call = None` at the start of `propose`. Fill it from any response, before checking `stop_reason`. L4 adds one case: a good call, then a refusal; `last_call` holds the refusal's counts, not the first call's. Optionally sum `usage.iterations` when present; the build checks the field in the installed source.

### LR9. Minor: `ANTHROPIC_LOG=debug` makes the SDK log the whole prompt.

- **Where:** Design, "Logs" ("**Never logged:** the prompt..."); invariant 5; gate L10.
- **Why it breaks:** `_utils/_logs.py` reads `ANTHROPIC_LOG`. With `debug`, it calls `logging.basicConfig` and logs "Request options" at DEBUG, with the full JSON body, which is the prompt. It also logs `exc_info=True` tracebacks. Headers are masked, so the key is safe, but the prompt is not. The Makefile exports all of `.env`, so one line there turns it on. L10 captures only the `sleepworker` logger, so it would not see this.
- **Smallest fix:** In `__main__`, when `PLANNER=claude`, set the `anthropic` and `httpx2` loggers to WARNING after building the client, or exit at start if `ANTHROPIC_LOG` is set. L10 runs once with `ANTHROPIC_LOG=debug` and checks `capfd` stderr for the sentinels too. Also put a sentinel inside the prompt (for example in a research fixture row's `summary`), not "the prompt's first line": that line is `# Task`, too common to prove anything.

### LR10. Minor: A5 promises more than server-side fallback does on Sonnet 5.5.

- **Where:** Assumption A5 ("When Claude Sonnet 5.5 declines, the API retries on another Claude model").
- **Why it breaks:** For Sonnet 5.5, `fallbacks: "default"` retries only `cyber` and `frontier_llm` declines, and only on `claude-sonnet-5`. It does **not** retry `bio`, `general_harms` or `reasoning_extraction`. The likely false positives for a health prompt are `bio` and `general_harms`. They still come back as `refusal`, which is a `model_error` rule plan. Harmless, but the plan should not promise it. The beta header buys little here.
- **Smallest fix:** Reword A5 to the real coverage. The user may also choose to drop `betas` / `fallbacks` and use the plain `client.messages.create`. L3 changes to match.

### LR11. Minor: a `model_error` does not say why.

- **Where:** Design, "The answer" (`ModelAnswerUnusable` "with the stop reason"); "Logs" (`model_error_class` only); phase 3.
- **Why it breaks:** `refusal`, `max_tokens` and "no text block" all log `ModelAnswerUnusable` and store `fallback_reason` `model_error`. Phase 3 asks the human to read why a plan fell back, but the row cannot say. A stop reason is not secret text.
- **Smallest fix:** Store `engine.model_stop_reason` (the API's `stop_reason`, or null) and log it on the `plan attempt` line. L4 asserts it for the three cases.

### LR12. Minor: the 180 s timeout may cut off a normal answer, and a timeout is retried and billed again.

- **Where:** Design, "`ClaudePlanner`" (`max_tokens` 16000, `timeout` 180 s, `max_retries` 2).
- **Why it breaks:** At effort `high` with adaptive thinking, the output (thinking included) can run to many thousands of tokens. A non-streaming call that needs more than 180 s times out on the client. The SDK retries timeouts. Each try is billed by the server, and the result can still be a `model_error`.
- **Smallest fix:** Use the SDK default timeout (600 s) for this call, or stream and use `get_final_message()`. Set `max_retries` to 1. With LR5 done, a long call no longer holds a transaction open, so a longer timeout costs nothing.

### LR13. Minor: the gates import `anthropic` before any session installs it.

- **Where:** Gates L4 and L10 (`anthropic.APIConnectionError`); phase 1 installs the package.
- **Why it breaks:** The gates session runs before the build, with no `anthropic` in `worker/.venv`. L4 and L10 then fail at import time, not on the missing behaviour. `AGENTS.md` ("Tests first") says that is not a valid failure. Building a real `APIConnectionError` also needs an `httpx2.Request` (`_exceptions.py`: `__init__(self, *, message=..., request)`).
- **Smallest fix:** L4 and L10 raise a local test class named `APIConnectionError(Exception)`. Only the class name is logged and asserted, so the gate keeps its meaning. L1 stays the one gate that fails on the missing package.

### LR14. Minor: L11's "never built" part and its "P10 still passes" pass before the build.

- **Where:** Gate L11.
- **Why it breaks:** Today `__main__` always builds `NoModel` and never touches `anthropic`, so "the client class is never built" passes before any work. P10 calls `plan_due` with `NoModel()` directly and never reads `PLANNER`, so "P10 still passes" says nothing about the setting. `AGENTS.md` says a gate that passes before the work exists is not a gate.
- **Smallest fix:** The plan names a new function, for example `__main__.build_planner() -> Planner`. L11 asserts that with `PLANNER` unset it returns a `NoModel` and does not build the client. It fails before the build, because the function does not exist. Call the P10 line a regression guard, not part of the gate.

### LR15. Minor: L2's API is not named.

- **Where:** Design, "Settings (`config.py`)"; gate L2.
- **Why it breaks:** `config.py` has one function per setting (`plan_at_local()`, `rules_file()`). The plan does not name the new ones, so the gates session must invent the API. The build then has to match a guess.
- **Smallest fix:** Name them: `config.planner() -> str` (exits on a bad value) and `config.planner_model() -> str`.

### LR16. Minor: `tip_evidence` does not say how booleans and empty cells compare.

- **Where:** Design, "Tips", `tip_evidence` ("numbers compared as floats, anything else as text"; "the cell is empty").
- **Why it breaks:** Flat cells include booleans (`ring_in_charger_during_sleep`, `usable_for_baseline`, ...). In Python, `bool` is an `int`. A model that writes `1` for `True`, or `true` for `1.0`, passes or fails depending on the order of the type tests. "Empty" could mean `None`, `""` or a NaN after pandas. Two builds could disagree, and L6 does not pin it.
- **Smallest fix:** State the rule. Bools are compared as bools only, and never match a number. Empty means `None`, `""` or NaN. Add one L6 case: a bool cell with value `1` fails `tip_evidence`.

## What the user must decide

1. LR6: when the times fail, drop the tips (a), or keep them with a marker (b)?
2. LR10: keep server-side fallback (beta endpoint, covers few refusal kinds here), or drop it?
3. LR7: nightly heart rate and HRV summaries go to Anthropic. Confirm that this is what L2 allowed.
4. Every other finding: apply its smallest fix, or not?

### Arbitration (the user, 2026-12-15)

The Plan session proposed: LR6 (a) drop the tips; LR10 drop the fallback; LR7 yes, nightly averages may go; every other finding gets its smallest fix. The user replied "fix the issues". Recorded as L6 to L8. Every finding's smallest fix is in the body, marked "(Review LRn)". LR4 also added gate L3b, LR5 added invariant 9 and gate L13. Frozen by the user on 2026-12-15 ("Yes, freeze it").

Later on 2026-12-15, a Build session stopped on phase 1: `anthropic` 2.21.0 sends the key as `Authorization: Bearer <key>`, never `x-api-key`. The user replied "Yes, change it". Recorded as L9; invariant 6 and gate L3b now name the `Authorization` header. The plan stays frozen with this change (user, 2026-12-15).
