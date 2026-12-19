# one-plan-a-day

_Status: draft 2026-12-18._ Asked by the user, 2026-12-18: "make the llm calls done for all users at say 5am eastern time, so that it's ready for the day, and this llm call is based on the data of each user so it's personalized". Told that plans are already made at 05:00 in each person's own zone, from their own data, with up to one re-plan: "then we only need 1 llm call, for each user, once a day, so that their day is plannet out".

## Goal

1. **A re-plan can pay for a second model call.** After the first plan, a change in busy blocks or last night re-plans (`plan_schedule.due_night`, `MAX_PLANS = 2`), and with `PLANNER=claude` and AI on that is a full-price call. The user wants one call a day.
2. **A batch answer can be thrown away and paid again.** `runner._settle_state` marks a paid batch answer `superseded` when `inputs_hash` changed between send and apply; the night then takes a direct call: two calls for one plan.
3. **A failed attempt retries every hour, with no end.** A `failed` run (an error after `_due`, maybe after a paid call) is retried after `RETRY_AFTER` (1 h) until the night is gone: up to about 19 paid calls on a bug that strikes after the call.

**Done when**, with `PLANNER=claude` and AI on: the night's plans hold at most one model answer (no re-plan after a plan made from a model answer); a batch answer whose inputs changed is checked and stored, not paid for again; a night stops after 3 failed runs. Re-plans that call no model (AI turned off, `PLANNER=none`) work as today.

## Design

### 1. No paid re-plan

The rule: **a re-plan that would call a model is made only when no plan of this night came from a model answer.** Re-plans that call no model keep today's rules (hash change, 30 min apart, `MAX_PLANS = 2`, before bedtime).

- `plan_schedule.due_night` gets a keyword `replans: bool = True`. After the "no done run → night" branch: `if not replans: return None`. Default `True` keeps every other caller and test as is. Module docstring updated.
- `runner._due` passes `replans = not (claude and inp.ai_on) or not _model_planned(conn, uid, night)`. Short-circuit: the query runs only for a claude planner and AI on.
- New `runner._model_planned(conn, uid, night) -> bool`: `EXISTS (SELECT 1 FROM recommendations WHERE user_id = %s AND night = %s AND jsonb_typeof(plan->'engine'->'model_call') = 'object')`. Why `model_call`: `ClaudePlanner.propose` and `BatchAnswer.propose` set `last_call` only when a response came back, which is when a call is billed; `NoModel`, `PersonOff` and a connection error leave it null (`planner.make_plan` stores `model_call` on every plan, rule or LLM).

What this gives (claude, AI on):

| Night so far | A change comes | Result |
|---|---|---|
| LLM plan, or a rule plan after `check_failed` / refusal / `max_tokens` | busy block, last night | no re-plan, no call |
| any plan | AI turned off | rule re-plan (`PersonOff`), no call: model text leaves the page, as today (`test_g7_turned_off_replans`) |
| rule plan from AI off or `PLANNER=none`, or `skipped` | AI turned on, a block, last night | one re-plan with a call, the night's first answer (as today) |

Why not "no re-plan at all after the first plan": turning AI on mid-day, or a new person whose 05:00 run was `skipped` (`not_enough_nights`) and whose last night lands at 06:00, would wait a day while no call was made yet. Why not rule re-plans after an LLM plan (Q8 option b of `plans/day-plan.md`): it would replace the paid plan and its advice with a rule plan. With `PLANNER=none` nothing calls a model, so re-plans stay as today (the D6 gates keep passing unchanged).

### 2. A changed batch answer is used

- `runner._settle_state`: drop `inp.inputs_hash != inputs_hash` from the `superseded` test. Kept: not succeeded → `failed`; night passed → `stale`; inactive → `superseded`; a run already there → `superseded`; `not inp.ai_on` → `superseded` (no model text is stored when AI is off; the direct path then makes a `PersonOff` rule plan, no call).
- `_apply` already builds the plan from a fresh `read_day_inputs` and `_prepare` (fresh facts, busy blocks, recap, zone): the 9 plan checks and the advice checks run on today's inputs. A wake now after a new morning block fails Q6 → rule plan, `check_failed`. A zone change fails the zone check. An advice number no longer in its cited recap line is dropped. So "checks still run" holds and fails closed.
- `_apply` adds `inputs_changed: bool` (stored `inputs_hash` != fresh one) to its `plan attempt` log line. No id, no text. The `plan_batch_requests.inputs_hash` column stays and now feeds only this.

### 3. At most 3 failed runs a night

- `plan_schedule.MAX_FAILED = 3`. In `due_night`, before the retry wait: `if len(failed) >= MAX_FAILED: return None`.
- Why bound: a failed run stored no plan, so retrying is in the intent of "one plan a day"; but an error after the model call (`day_plan.add_day`, `_store`) pays each hour. Three tries over two hours cover a passing fault. A failed row needs a working database to be written, so a database outage writes none and does not use up the three.
- Batch `failed` / `late` rows still fall to one direct call (unchanged). Errored batch requests are not billed; a cancelled `late` batch may still bill (worker-scale A3, unchanged).

Worst case per night (claude, AI on): 1 call; with a late batch 2; with a bug after the call 1 + 3.

## Invariants this keeps

- **A re-plan inserts a new row; plans never overwritten**: the AI-off re-plan is an insert; nothing updates `recommendations`.
- **`settings.ai_advice` gate**: AI off at apply stays `superseded`; AI off re-plans use `PersonOff`.
- **Request logs / worker logs hold no IDs**: `inputs_changed` is a bool.
- **Missing stays null**, **UTC**, **tests never call the network** (`llm_fakes.FakeClient`, `batch_fakes.FakeBatchClient`).
- Data: no column dropped or changed; `replan_hash` and `plan_batch_requests.inputs_hash` stay. No migration. No dependency.

New invariant (the PR states it, `docs/project.md` gets it): with a model planner, a night's plans hold at most one model answer; a re-plan calls a model only when no plan of that night came from one.

## Gates

New file `worker/tests/test_one_plan_a_day.py`, database unless marked unit. Helpers come from `test_worker_scale` (`person`, `run`, `claude`, `sync_reply`, `submitted`, `cid`, `batch_rows`, `plan_runs`, `engines`), `test_day_runner` (`add_block`, `night_row`, `recs`), `test_advice_runner` (`answer`, `TEXT`). Each fails today on the number named.

- **G1** sync, AI on, `FakeClient(answer, sync_reply ×3)`, `batch=False`. 05:00 → `fake.calls` 1, 1 row, engine `llm`. Block on the night 08:30–09:00, pass 05:40 → calls 1, rows 1 (today 2, 2). Last night's row, pass 06:20 → calls 1, rows 1, `plan_runs` outcomes `["ok"]`. Then `ai_advice` false, pass 06:55 → calls 1, rows 2, newest engine `("rules", "ai_off_for_person")`.
- **G2** batch, inputs changed: `submitted`, end with `succeeded(answer)`, then `prep_minutes = 30`, one sync reply queued, pass 05:20 → `fake.calls` 0 (today 1), `engines == [("llm", None, True)]`, advice texts `[TEXT]`, state `used`; the `plan attempt` line with `batch` true has `inputs_changed` true; no line holds a UUID, the custom id or the batch id.
- **G3** batch, change that breaks the answer: end with `succeeded(answer)`, then a block on the night 08:30–09:00, pass 05:20 → `fake.calls` 0 (today 1), `engines == [("rules", "check_failed", True)]`, 1 row, state `used`.
- **G4** batch, no re-plan after `used`: used at 05:20, then a block on the night, one sync reply queued, passes 05:35 and 06:10 → `batches.create` 1, `fake.calls` 0, rows 1 (today 1 call, 2 rows).
- **G5** unit: `due_night` with runs `failed` at 05:00, 06:01, 07:02 local, now 08:03 → `None` (today the night); with only the first two → the night.
- **G6** failed cap, claude: a trigger raising on `recommendations` insert for this user (the `test_p11_failure` idiom), `FakeClient(sync_reply ×5)`, passes 05:00, 06:01, 07:02, 08:03 → `plan_runs` `["failed"] * 3`, `fake.calls` 3 (today 4 and 4). Trigger dropped, pass 09:04 → still 3 rows, 0 plans, calls 3.

Guard (passes before and after; pins the exception in Design 1, fails under a "never re-plan" build): **K1** claude, `ai_advice` false at 05:00 → 1 rule plan, calls 0. Turned on, pass 05:40 → calls 1, rows 2, newest engine `llm`. Block on the night, pass 06:20 → calls 1, rows 2.

Moved to the new spec, in the gates commit (`worker/tests/test_worker_scale.py`): `test_g9_inputs_changed_after_submit` becomes G2 (deleted there, not relaxed: its new spec is stricter, 0 calls); `test_g9_replan_after_used_is_sync` becomes G4. Unchanged and must still pass: `test_d6_*` (NoModel re-plans), `test_g7_turned_off_replans`, `test_g9_ai_off_after_submit`, `test_g9_late_batch`, `test_g9_planner_none_then_claude`, `test_g8_batch_life_cycle`, `test_p11_failure` (1 failed then ok).

## Assumptions

- A1 Clock: each person's own `PLAN_AT_LOCAL` (default 05:00) stays. For an Eastern person that is 05:00 Eastern. A fixed Eastern clock would plan Tokyo at 19:00, the evening before. "Say 5am eastern" is read as an example, not a change.
- A2 Consequence: with claude and AI on, sleep that syncs after 05:00 and calendar changes after the plan no longer change that day's plan (wake, day items, advice). This is what "1 llm call once a day" asks for. The page still has that plan.
- A3 A 05:00 `skipped` run, or a rule plan with no model answer, still allows one paid re-plan the same day (Design 1 table).
- A4 After 3 failed runs the person has no plan that night. Only a bug or a broken input does that.
- A5 A `check_failed` / refusal / `max_tokens` answer counts as the day's call: its rule fallback stands.

## Out of scope (to `BACKLOG.md`)

- Wait for last night before planning (plan when last night's `nights` row exists, with a latest time), so the one call sees it.
- The Google Calendar fetch every 15 min (`gateway/internal/providers/gcal/schedule.go`, `runEvery`) now mostly feeds no plan for AI-on people; fetch less.
- A late batch can still bill twice (worker-scale A3).

## Order of work

Gates G1–G6, K1 and the two moved tests, one commit; G5 fails on its return value, the rest on the counts above → `plan_schedule.py` (`replans`, `MAX_FAILED`, docstring) → `runner.py` (`_model_planned`, `_due`, `_settle_state`, `_apply` log) → docs: `README.md` (Re-plans bullet, Claude paragraph "at most 2 a night", AI switch, Batched paragraph "or the person's inputs changed", "Re-plans are always direct calls"), `.env.example` line 80, `docs/project.md` (Stack worker line, new invariant), `BACKLOG.md`.

Edits only `worker/sleepworker/plan_schedule.py`, `worker/sleepworker/runner.py`, `worker/tests/test_worker_scale.py`, new `worker/tests/test_one_plan_a_day.py`, and the docs above.

## Open questions

None. A1 and A2 go in the PR so the user can check them.
