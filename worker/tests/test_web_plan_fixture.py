"""W5 (plans/web-app.md), a guard: the web app's plan fixture has the shape the
worker writes, so the page's tests read a real plan, not a made-up one."""
import json
import pathlib

import llm_fakes as lf
from sleepworker import planner, rule_plan, template, tips

FIXTURE = pathlib.Path(__file__).resolve().parents[2] / "web" / "tests" / "fixtures" / "plan.json"


def load():
    return json.loads(FIXTURE.read_text())


def test_top_keys_match_a_worker_plan():
    real = lf.make_plan(planner.NoModel())["plan"]
    assert set(load()) == set(real)


def test_tips_and_reasons():
    p = load()
    assert len(p["tips"]) >= 1
    for t in p["tips"]:
        assert set(t) == tips.TIP_KEYS
    assert len(p["reasons"]) >= 1
    for r in p["reasons"]:
        assert {"about", "source", "text"} <= set(r)


def test_warnings_are_known_codes():
    for w in load()["warnings"]:
        assert w in template.WARNING_TEXT


def test_utc_times_match_local_times():
    p = load()
    for local, utc in rule_plan.TIME_KEYS:
        assert local in p and utc in p
    assert {u: p[u] for _, u in rule_plan.TIME_KEYS} == rule_plan.utc_times(p)
