"""W5 (plans/web-app.md), a guard: the web app's plan fixtures have the shape the
worker writes, so the page's tests read a real plan, not a made-up one.

Moved for plans/day-plan.md phase 3: a stored plan is make_plan's keys plus
`day`, which the runner adds (day_plan.add_day). Each fixture's day is what
the worker makes for it.

Moved again for plans/recap-advice.md (G10): a stored plan has `advice`, and
advice-plan.json's advice is what make_plan keeps for its answer.
"""
import json
import pathlib

import day_fixtures as dx
import llm_fakes as lf
import plan_fixtures as fx
import recap_fixtures as rx
from sleepworker import day_plan, facts, planner, rule_plan, template

FIXTURES = pathlib.Path(__file__).resolve().parents[2] / "web" / "tests" / "fixtures"
FIXTURE = FIXTURES / "plan.json"
DAY_FIXTURE = FIXTURES / "day-plan.json"  # the fixed example of plans/day-plan.md "Gates"
ADVICE_FIXTURE = FIXTURES / "advice-plan.json"  # recap_fixtures' example, with 3 advice items


def load(path=FIXTURE):
    return json.loads(path.read_text())


def test_top_keys_match_a_worker_plan():
    real = lf.make_plan(planner.NoModel())["plan"]
    assert "advice" in real
    for path in (FIXTURE, DAY_FIXTURE, ADVICE_FIXTURE):
        assert set(load(path)) == set(real) | {"day"}, path.name


def test_each_fixture_day_is_the_workers():
    df, r = fx.load()
    p = load()
    f = facts.compute_facts(fx.nights_rows(), [], fx.NIGHT, r, busy=[], prep_minutes=60, tz=fx.TZ)
    assert p["day"] == day_plan.make_day(p, f, r, [], fx.TZ, df)

    d = load(DAY_FIXTURE)
    assert d["day"] == day_plan.make_day(d, dx.make_facts(), r, dx.blocks(), dx.TZ, df)
    assert [i["at_local"][11:] for i in d["day"]["items"]] == ["07:45", "09:00", "13:30"]
    assert {k: d[k][11:] for k in ("wind_down_start_local", "bedtime_target_local", "caffeine_cutoff_local")} == {
        "wind_down_start_local": "22:35", "bedtime_target_local": "23:35", "caffeine_cutoff_local": "14:35"}


def test_advice_fixture_is_what_make_plan_keeps():
    df, r = fx.load()
    a = load(ADVICE_FIXTURE)
    asked = [{k: x[k] for k in ("category", "at_local", "text")} | {"why": [
        {k: v for k, v in w.items() if k != "text"} for w in x["why"]]} for x in a["advice"]]
    answer = {k: a[k] for k in rx.code_plan()} | {"advice": asked}
    out = planner.make_plan(lf.FakePlanner(json.dumps(answer)), prompt_text="(prompt)", night=rx.NIGHT, tz=rx.TZ,
                            plan_time=dx.plan_time(), facts=rx.make_facts(), rules=r, research=df,
                            recap=rx.lines(), busy=rx.blocks())
    assert out["explanation_source"] == "llm"
    assert [x["category"] for x in a["advice"]] == ["light", "caffeine", "screens"]
    assert a["advice"] == out["plan"]["advice"]
    assert a["day"] == day_plan.make_day(a, rx.make_facts(), r, rx.blocks(), rx.TZ, df)
    # advice-fixes G6 (plans/advice-fixes.md): remade with prompt-7, then prompt-8 (plans/advice-numbers.md), then prompt-9 (plans/advice-time-fixes.md), and its worst-line fields are make_plan's.
    e = out["plan"]["engine"]
    assert a["engine"]["prompt_version"] == "prompt-9"
    assert a["engine"].get("advice_worst", "missing") == e.get("advice_worst")
    assert e.get("advice_worst") == ["sleep", "rested", "efficiency", "fall_asleep", "hrv", "resting_hr"]
    assert a["engine"].get("advice_answered_worst", "missing") is False
    assert e.get("advice_answered_worst") is False


def test_tips_and_reasons():
    p = load()
    assert len(p["tips"]) >= 1  # an old row's tips: the page still shows them
    for t in p["tips"]:
        assert set(t) == {"finding_id", "text", "evidence"}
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
