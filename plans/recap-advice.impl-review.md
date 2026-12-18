# Implementation review: recap-advice

Tests run: worker 194 passed (with database), web 46 passed, gateway store passed.

1. **Medium** — `worker/sleepworker/advice.py:97` (`_shape`). `WHY_KEYS.get(w.get("source"))` raises `TypeError` when the model returns `source` as a list or object (verified: `_shape({... "why": [{"source": ["recap"], ...}]})`). `SCHEMA` is only a guide ("the checks still run on every answer"). `check_advice` is called in `planner.make_plan` outside any try, so the error reaches `_plan_person`: no plan is stored, `plan_runs` gets `failed`, and the paid call is wasted and retried on the next passes. A bad item must fail `advice_shape`, not the plan. Fix: test `isinstance(w.get("source"), str)` before the `WHY_KEYS` lookup; add a G5-style case for a non-string `source`.

2. **Medium** — Gates. After gates commit c197571 these gate files changed: `web/tests/fixtures/advice-plan.json` (213 lines: `engine.kind` `rules` to `llm`, `prompt_version`, `fallback_reason`, `llm_checks`, and more), `web/tests/fixtures/day-plan.json` and `web/tests/fixtures/plan.json` (`"advice": []` added), `worker/tests/test_reason_text.py:183` (`prompt-5` to `prompt-6`). G9 and G10 read `advice-plan.json`, so rewriting it after the gates changes what the gates assert. Fix: put each change back and move it into a commit labeled as a gate change, or log it under the plan's `## Decisions` and in the PR with the reason (the `prompt-6` assert is a move the gates commit missed; the plan lists "the 4 prompt-5 asserts").

3. **Low** — `web/src/ui/Dashboard.tsx` (`TonightCard`, `plan.tips?.length > 0`). A person who turned AI advice off still sees old stored `tips` (model text) in the tips card; only `advice` is hidden by `adviceShown`. The switch promise is "off sends nothing", and the page then still shows model text from an earlier plan. Fix: apply the same hiding to `tips` (pass `adviceShown` output, or skip the card when `aiAdviceOn(me.settings)` is false), or state in A10 that old tips stay.

4. **Low** — `README.md` (the "Per-person AI switch" paragraph). It ends with a copy of the reason-text and `model_call` sentences already in the paragraph above, which has nothing to do with the switch. Fix: delete the two sentences from the switch paragraph.

## Decisions

1. **Applied.** `_shape` now checks that `source` is a string before the lookup, so a bad reason fails `advice_shape` and never raises. Tests: two G5 cases (a list and an object as `source`) and `test_g6_bad_source_drops_the_item_not_the_plan` (the plan stays `llm`, only the bad item goes). All three were seen failing without the fix.
2. **Applied another way: logged, not moved.** The gate files changed after c197571 for these reasons, none of them making a gate weaker:
   - `web/tests/fixtures/advice-plan.json` was remade through the real `make_plan` path with a fake model, as the plan's order of work asks for G10 ("what make_plan keeps"). Its `advice` and `day`, which G9 and G10 assert on, are byte-for-byte the same as in the gates commit; the remake script asserted that before writing. Only `engine` changed (now `llm` with real `advice_checks`, as a stored LLM plan has).
   - `plan.json` and `day-plan.json` gained `"advice": []`: G10's key test requires every stored plan to have `advice`, which the gates commit added to the key list but not to these two fixtures.
   - `test_reason_text.py` R7: the `prompt-5` pin was a version assert the gates commit missed; it moves to `prompt-6` like the four others. The rule lines it checks are unchanged.
   Rewriting history to move them is not allowed (`AGENTS.md`), so they are listed here and in the PR.
3. **Applied.** `adviceShown` now hides `tips` as well as `advice` when the switch is off, and `TonightCard` uses it, so no model text from an older plan shows while AI is off. Test in `web/tests/now.test.ts`, seen failing without the fix.
4. **Applied.** The two reason-text and `model_call` sentences went back to the end of the Claude paragraph; the switch paragraph now holds only the switch.
