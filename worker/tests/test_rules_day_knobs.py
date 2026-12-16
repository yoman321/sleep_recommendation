"""Not a gate (plans/day-plan.md phase 2): a RULES_FILE without the day knobs turns the plan step off at start."""

import plan_fixtures as fx
from sleepworker import rules


def test_old_rules_file_turns_the_plan_step_off(monkeypatch, caplog):
    """A RULES_FILE still naming rules-1 stops the plan step at start, with one ERROR line."""
    from sleepworker import __main__ as main

    monkeypatch.setenv("RESEARCH_DIR", str(fx.FIXTURE))
    monkeypatch.setenv("RULES_FILE", str(fx.RULES_1))
    with caplog.at_level("ERROR", logger="sleepworker"):
        assert main.load_plan_setup() is None
    assert [r.detail for r in caplog.records] == [
        "rules rules-1 has no " + ", ".join(rules.DAY_KNOBS) + ": use rules-2 or later"]
    monkeypatch.setenv("RULES_FILE", str(fx.RULES_2))
    assert main.load_plan_setup().rules.version == "rules-2"
