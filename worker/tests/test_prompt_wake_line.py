"""Not a gate (plans/day-plan.md phase 2, build review 1): the prompt states the wake rule the checks apply."""

import day_fixtures as dx
import plan_fixtures as fx
from sleepworker import checks, prompt, rule_plan

LINE = ("- `wake_time_local` is at most 60 minutes from the target wake, `target_wake_minutes_after_6pm` minutes "
        "after 18:00 on `evening_of`. When the target wake is earlier than `usual_wake_minutes_after_6pm`, "
        "`wake_time_local` is no later than the target wake.")


def test_wake_line():
    _, r = fx.load()
    f = dx.make_facts()
    assert f["target_wake_minutes_after_6pm"] == 825
    rules_text = prompt.answer_rules(f, r)
    assert rules_text.splitlines().count(LINE) == 1
    empty = dict(f, usual_wake_minutes_after_6pm=None, target_wake_minutes_after_6pm=None)
    assert LINE not in prompt.answer_rules(empty, r)


def test_wake_line_matches_the_check():
    df, r = fx.load()
    f = dx.make_facts()
    p = rule_plan.make_rule_plan(f, r, df, tz=dx.TZ, night=dx.NIGHT, plan_time=dx.plan_time())["proposal"]
    ctx = checks.Context(night=dx.NIGHT, tz=dx.TZ, plan_time=dx.plan_time(), facts=f, rules=r, research=df)
    # Target 07:45: 60 minutes before it and the target itself pass; a minute either way out fails.
    for wake, want in (("06:45", "passed"), ("07:45", "passed"), ("06:44", "failed"), ("07:46", "failed")):
        q = dict(p, wake_time_local=f"2026-12-16T{wake}")
        got = {x["name"]: x["result"] for x in checks.run_checks(q, ctx)}["times_within_rules"]
        assert got == want, (wake, got)
