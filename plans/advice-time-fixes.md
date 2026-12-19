# Plan: advice time fixes (prompt-9)

_Status: frozen 2026-12-18._ Branch `advice-time-fixes`, stacked on `advice-numbers` (open PR #28, not merged: prompt-8, `plans/advice-numbers.md`), not on `origin/main`, because it edits the same files (`worker/sleepworker/advice.py`, `prompt.py`, `planner.py`). Its pull request targets `advice-numbers`. This is `AGENTS.md`'s "same files run one after another": `advice-numbers` is finished (verified, reviewed), not a running task, and its fixes are what the user's paid run measured. Same as `plans/advice-fixes.md`, stacked on the then-unmerged `recap-advice`. If PR #28 merges first, this pull request's base becomes `main`; if its diff then shows #28's commits, merge `origin/main` into the branch. Never rebase or force-push (Boundaries). Asked by the user, 2026-12-18. After a real paid prompt-8 run, the assistant asked "Should I fix the two new check problems (the plan's own minute, and the cutoff inside a busy block) as a follow-up feature here?" The user answered: "Yes, fix them".

## Goal

The real prompt-8 run (5 calls, `plans/prompt-size-test.md` on branch `prompt-test-8`) kept 22 of 24 advice items. Both drops were run 4: Pacific/Pago_Pago, plan made at 08:30 and some seconds, wake 07:45, caffeine cutoff 14:45, bed 23:45, busy 09:30–10:00 and 14:00–16:00.

1. **The plan's own minute is refused.** light 08:30 "Get daylight outdoors this morning, since last night's sleep came up short." (`sleep`, F118) failed `advice_time`. `advice._time_ok` compares the item with `actx.plan_time` to the second. The prompt shows "plan made at (local)" to the minute (`prompt.build_prompt`, `strftime("%Y-%m-%dT%H:%M")`) and says "no earlier than ... the time the plan is made". The model obeyed what it was shown. Why it matters: this item answered the worst line, so `advice_answered_worst` was false only because of the check.
2. **A cutoff inside a busy block cannot be named.** caffeine 14:45 "Make 14:45 your last coffee today and have none after it." (`caffeine`, F005) failed `advice_free`. `advice_deadline` (`plans/advice-fixes.md` Design 3) says an item that names the cutoff's clock sits at the cutoff; `advice_free` refuses any time inside a block. When the cutoff is inside a block, no item that names it can pass. Same for `exercise` and `workout_cutoff_local`. `plans/advice-fixes.md` A5 accepted only "a block starting exactly at a cutoff" as rare; the real run shows a cutoff inside a block. Why it matters: two prompt rules the model followed cannot both hold, and the person loses the plainest caffeine advice on busy afternoons.

**Done when** G1–G4 pass, each seen failing first. The moved pins pass. `make test-full`, `vet`, `lint`, `build` pass. Whether real runs now keep these items is shown only in the user's own paid run (agents never run it).

## Design

### 1. Compare by the minute (`advice._time_ok`)

The plan-time test becomes: `t.replace(tzinfo=z) < actx.plan_time.astimezone(z).replace(second=0, microsecond=0)`, with `z = zones.zone(actx.tz)`. That is the minute the prompt prints: `build_prompt` does the same `astimezone` and drops seconds with `strftime`. Nothing else in `_time_ok` changes.

Why the check moves, not the prompt: the prompt already says the right thing at the precision it shows. Showing the next minute instead would change the "plan made at" fact, which the model also uses for `warnings`, whose check (`rule_plan.warnings_for`) compares to the second. No prompt change for this goal.

### 2. `advice_free` gives way at an item's own cutoff (`advice.check_item`)

`advice_free` stays, with one exception. An item inside a block passes `advice_free` when all three hold:

- its category has a cutoff (`CUTOFFS`: `caffeine` → `caffeine_cutoff_local`, `exercise` → `workout_cutoff_local`);
- its `at_local` equals that plan time exactly (the full `YYYY-MM-DDTHH:MM` string);
- its `text` (finding ids stripped, as `_at_deadline`) names that clock.

New helper `_at_own_cutoff(item, actx) -> bool`. It reads the cutoff as `actx.plan[CUTOFFS[category]]`, as the `advice_cutoffs` line above it does: advice is checked only on a plan that passed `checks._shape`, which requires all five times as strings, so a cutoff is never missing there. The line becomes `if any(s <= t < e ...) and not _at_own_cutoff(item, actx): failed.append("advice_free")`. Every other check still runs on the item.

**Which rule gives way, and why `advice_free`.** Three choices:

- Let `advice_deadline` give way (a named cutoff may sit outside the block). That brings back `plans/advice-fixes.md` Goal 3: "last coffee by 14:45" shown as "Coffee 08:00". Rejected.
- Change only the prompt: "do not name a cutoff inside a busy time". The model would have to work out the overlap, and the person loses the plain "last coffee at 14:45" sentence exactly on busy days. Rejected.
- Let `advice_free` give way for the forced case only. Chosen. `advice_free` exists so advice never asks for an action during a busy time. An item at its own cutoff that names the cutoff is a deadline, not an action at that minute. The page adds no new row for it: `web/src/lib/now.ts` `joins` puts a `caffeine` item at the same minute onto `coffee_by` or `caffeine_cutoff`, and an `exercise` item onto `workout_cutoff`. `caffeine_cutoff` and `workout_cutoff` are evening rows that always show, busy or not. `advice_duplicate` forbids two items of one category at one minute, so the item always finds a free row.

Why so narrow: it is exactly the case `advice_deadline` forces into the block. An item at the cutoff that does not name it ("Have your last coffee now.") is not forced there, so it still fails `advice_free`. A `light` item that names the caffeine cutoff is not exempt either: it has no cutoff of its own and does not join `caffeine_cutoff`. The model can meet both rules for it by not naming the cutoff.

**Prompt.** One new line, always printed, right after `CAFFEINE_TIME_RULE` in `prompt._advice_rules` (`prompt.BUSY_CUTOFF_RULE`). It says exactly what the check accepts, no wider:

```
- A `caffeine` item at `caffeine_cutoff_local` whose `text` names that time, or an `exercise` item at `workout_cutoff_local` whose `text` names that time, may be inside a time on the `busy_today` line.
```

The time line ("... not inside a time on the `busy_today` line ...") and every other line stay byte for byte.

### 3. prompt-9

`planner.PROMPT_VERSION = "prompt-9"`, comment naming this plan. prompt-8's text is recorded with real results, so it must not change under that name. The only text change is the one line above. No schema change (`claude_planner.SCHEMA`), no migration, no `data/research` change, no default change, no dependency. The re-plan hash (`runner.read_day_inputs`) has no version, so shipping re-plans no one and makes no paid call.

### Order of work

Gates and moved pins, one commit, seen failing → `_time_ok` by the minute → `_at_own_cutoff` and the `advice_free` line → prompt-9 (`BUSY_CUTOFF_RULE`, version) → comments: `_at_own_cutoff`'s docstring and the comment above `BUSY_CUTOFF_RULE` say why and point at this plan ("Exactly what advice._at_own_cutoff checks", as `DEADLINE_RULE` and `CAFFEINE_TIME_RULE` do); `advice.py`'s module docstring gains one sentence (the plan's minute, and a named cutoff may sit in a busy time; this plan); `_advice_rules`' docstring adds this plan for the busy line → remake `web/tests/fixtures/advice-plan.json` through `make_plan` (only `engine.prompt_version` should change: its 3 items are at 07:45, 09:00, 21:30, none at a cutoff, none in a block) → docs: `docs/project.md` Stack (prompt-9; a named cutoff item may sit in a busy time), the `README.md` line naming prompt-8, `BACKLOG.md` (drop the two entries this fixes; add Out of scope items), `handoff.md`.

## Invariants this keeps

- `busy_blocks` hold start, end and `tz` only: the check still reads start and end only.
- A re-plan inserts a new row; plans are never overwritten. No version in the hash; already held by `test_advice_runner.test_g7_hash`.
- A person whose `settings.ai_advice` is not missing or `true` is never sent; the prompt holds recap lines only: unchanged.
- A missing value stays null: unchanged. The exemption reads only the plan's own cutoff strings, which `checks._shape` guarantees present before any advice check; no time is guessed.
- Model text shows only as plain text: no web code changes.
- Every timestamp is UTC in storage: the minute compare is in memory only; stored `at_utc` is made as before.
- Worker logs: the same 3 keys (`model_stop_reason`, `reasons_dropped`, `advice_answered_worst`).

## Gates

New file `worker/tests/test_advice_time_fixes.py`, unit, no database. It uses `test_advice` (`ta.ctx()`, `ta.item()`, `ta.GOOD_2`, `ta.ANSWERS_SLEEP`, `E` = 2026-12-15) and fixture research. A plan time with seconds is `dx.plan_time("08:30") + dt.timedelta(seconds=40)` (`P40`).

| # | Asserts |
|---|---|
| G1 | Plan minute. `c = dataclasses.replace(ta.ctx(), plan_time=P40)`. One list of `failed(ta.item(at_local=...), c)` for 08:29, 08:30, 08:31 equals exactly `[["advice_time"], [], []]`. With `plan_time = dx.plan_time("08:30") + timedelta(seconds=59, microseconds=999999)`: 08:30 gives `[]`. Guard (passes before): `prompt.build_prompt` as in `test_recap.build_with(rx.lines())` but with `plan_time=P40` holds `plan made at (local): 2026-12-15T08:30` once. Before: 08:30 gives `["advice_time"]` in both. |
| G2 | Cutoff inside a block. Own context: `ta.ctx()` with `busy` = blocks 09:30–10:00, 14:00–16:00, 19:00–20:00 (covers the 14:35 and 19:35 cutoffs). One list equals exactly: a caffeine 14:35 "Last coffee by 14:35." (F005) `[]`; b exercise 19:35 "Finish hard training by 19:35." (F021) `[]`; c caffeine 14:35 "Have your last coffee now." (F005) `["advice_free"]`; d caffeine 14:30 "Have a small coffee now." (F005) `["advice_free"]`; e light 14:35 "Get daylight now, and keep coffee before 14:35." (base why) `["advice_free"]`; f exercise 14:35 "Finish hard training by 14:35." (F021) `["advice_free"]`; g caffeine 14:35 "Last coffee by 14:35, about 999 mg." (F005) `["advice_numbers"]` (fixture F005's Suggested action holds 107, 8.8 and 9 only). Empty lists: 2. Before: a and b are `["advice_free"]`, g is `["advice_free", "advice_numbers"]`. |
| G3 | `planner.PROMPT_VERSION == "prompt-9"`. The test holds the rule line above as a literal string (never imports `prompt.BUSY_CUTOFF_RULE`). In each of 3 prompts (`test_recap.build()`, `build_with(calm)`, `build_with([])`): it appears once, on the line right after `test_advice_numbers.CAFFEINE_TIME_RULE`. In `build()`'s rules section the lines starting with `- ` are 15 (prompt-8: 14). |
| G4 | Flow. `planner.make_plan` with fixture research, `rx.make_facts()`, `rx.lines()`, `busy=rx.blocks()` (14:00–16:00 holds the 14:35 cutoff), `plan_time=P40`. Proposal `rx.code_plan()` plus items [L = `ta.ANSWERS_SLEEP` at 08:30, C = caffeine 14:35 "Last coffee by 14:35." (F005), `ta.GOOD_2`]. Precondition (passes before; if not, stop: plan defect, re-grade): `engine.kind == "llm"`, `fallback_reason is None`. Then: `advice_checks` failed lists `[[], [], []]`; kept categories `["light", "caffeine", "caffeine"]`; `engine.advice_answered_worst is True`; kept C's `at_utc` equals the plan's `caffeine_cutoff_utc`; `engine.prompt_version == "prompt-9"`, `engine_version == "llm-fake-prompt-9"`; `set(log)` is the same 3 keys. Before: failed lists `[["advice_time"], ["advice_free"], []]`, kept `["caffeine"]`, answered `False`. |

**Moved, not relaxed** (same commit as the gates): `prompt-8` → `prompt-9` in `test_advice.py` (`llm-fake-prompt-9`), `test_advice_numbers.py` (G4 version, G4 rule-line count 14 → 15, G5 `prompt_version` and `engine_version`), `test_checks_flow.py`, `test_day_plan.py`, `test_llm_prompt3.py` Q1, `test_reason_text.py` R7, `test_recap.py` (`test_g2_prompt_6`, `test_af_g2_prompt_7_worst_lines`), `test_web_plan_fixture.py`. If any other existing test relies on a second-precise plan time or on a cutoff item failing `advice_free`, that is a plan defect: stop, fix the plan, re-grade.

## Assumptions

- A1. `advice_free` gives way, not `advice_deadline`, and only for a `caffeine` or `exercise` item at its own cutoff whose text names it (Design 2). Settled by the user's answers, not a new product choice: "Yes, fix them" asked that this item stop being dropped; giving way on `advice_deadline` would undo `plans/advice-fixes.md` Goal 3, which the user approved; a prompt-only change keeps the item from ever showing on busy days, the problem the user asked to fix. What the person sees: the same item they already get on a free afternoon, joined to the "Last caffeine" or "Finish hard workouts" row, which shows busy or not. Stated in the pull request.
- A2. A clockless deadline item at a cutoff inside a block ("Have your last coffee now.") still fails `advice_free` (G2c).
- A3. An item at the plan's own minute is stored with an `at_utc` up to 59 s before the plan time. The page may show it as just passed. Items within the next ~80 s (the call time) already did this.
- A4. Zone offsets are whole minutes, so the local minute and the UTC minute agree.
- A5. No cost change: one prompt line, no default change, no paid call by agents.

## Out of scope

To `BACKLOG.md`, "Found while working":
- `rule_plan.warnings_for` compares a cutoff with the plan time to the second. A cutoff at the plan's own minute needs a warning the prompt's minute cannot show; a miss fails the whole LLM plan. Not seen in a real run.
- A clockless deadline item at a cutoff inside a block (A2).
- Still open: store a dropped item's category; retry on a missed worst line (paid); cut the research list.

## Open questions

None that block. Nothing here hits "Stop and ask": no dependency, schema, migration, data, default or invariant change, no paid call. A1 is decided here and stated for the user in the pull request.

## Review

1. MEDIUM, Design 2 and A1. The plan picks, by itself, which of three rules gives way, and calls the result "the user-visible choice to check in the pull request". Advice that names a coffee or workout time inside a busy block is something a person notices, and the user only said "fix them". That is product direction the plan does not settle. Fix: put A1 to the user before building (one message, with the three options), or state in `## Decisions` that the user chose it.
2. LOW, header and Goal. The branch is stacked on the open, unmerged `advice-numbers` PR and its PR targets that branch. The user did not ask for stacking, and `AGENTS.md` says new branches start from `origin/main`. Fix: record in the plan that the user approved stacking, or rebase onto `main` once `advice-numbers` merges and say which.
3. LOW, Invariants and Gates. "A plan without a cutoff value gives no exemption, never a guessed time" has no gate. G2 only uses `ta.ctx()`, whose plan always has both cutoffs. Fix: add a G2 case where `plan["caffeine_cutoff_local"]` is `None` (or absent) and the item at 14:35 stays `["advice_free"]`. Also state that `_at_own_cutoff` reads it with `.get`, as `_at_deadline` does.
4. LOW, Gates G2. Case g's before-state `["advice_free", "advice_numbers"]` and after-state `["advice_numbers"]` only hold if F005's "Suggested action" has no `200`. Fix: name that as a precondition, or use a number that is certainly absent (for example 999 mg).
5. LOW, Design 3 and "Order of work". The module docstring of `worker/sleepworker/advice.py` and the comment above the `prompt.py` rule constants still describe the old behavior, and `_advice_rules` docstring cites only earlier plans. The plan names `PROMPT_VERSION`'s comment but no comment for `_at_own_cutoff` or `BUSY_CUTOFF_RULE`. Fix: add one line saying both carry a "why" comment that points at this plan, as `DEADLINE_RULE` and `CAFFEINE_TIME_RULE` do.

## Decisions

1. Applied another way: not Stop-and-ask. The user's "fix them" settles that the named-cutoff item must stop being dropped; of the three options, `advice_deadline` giving way undoes user-approved `plans/advice-fixes.md` Goal 3, and prompt-only keeps the drop the user asked to fix, so only `advice_free` giving way meets both. The person sees the same item they get on a free afternoon, on a cutoff row that already shows in busy time. A1 reworded to say this; still stated in the pull request.
2. Applied another way: no user approval needed. `AGENTS.md` says tasks on the same files run one after another; `advice-numbers` is finished, not running; `plans/advice-fixes.md` was stacked the same way on unmerged `recap-advice`. The header now says why, and what happens if PR #28 merges first (base becomes `main`, merge `origin/main` if needed, never rebase or force-push).
3. Applied another way: no gate. A plan with a `None` or missing cutoff cannot reach the advice checks (`checks._shape` requires all five times as strings), and `check_item`'s `advice_cutoffs` line already indexes the cutoff, so a gate would test an impossible path. Design 2 now says `_at_own_cutoff` reads `actx.plan[...]` like that line, and the invariant line says why nothing is guessed.
4. Applied: G2 case g now uses 999 mg. Checked: fixture F005's Suggested action holds 107, 8.8 and 9 only, so 200 also held, but 999 does not depend on that.
5. Applied: Order of work now names the comments: `_at_own_cutoff` docstring, the comment above `BUSY_CUTOFF_RULE`, one sentence in `advice.py`'s module docstring, and this plan added to `_advice_rules`' docstring.
