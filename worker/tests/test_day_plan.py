"""Gates D1 to D5 and D7's prompt part (plans/day-plan.md, phase 2): the calendar wake, the day items. Pure."""

import copy
import datetime as dt
import tomllib
from pathlib import Path

import day_fixtures as dx
import plan_fixtures as fx
from sleepworker import checks, config, day_plan, planner, prompt, research, rule_plan, rules

REPO = Path(__file__).resolve().parents[2]
SPEC = REPO / "docs" / "label-spec.md"


def rule(f, at="05:00"):
    df, r = fx.load()
    return rule_plan.make_rule_plan(f, r, df, tz=dx.TZ, night=dx.NIGHT, plan_time=dx.plan_time(at))["proposal"]


def ctx(f, at="05:00"):
    df, r = fx.load()
    return checks.Context(night=dx.NIGHT, tz=dx.TZ, plan_time=dx.plan_time(at), facts=f, rules=r, research=df)


def results(p, f):
    return {x["name"]: x["result"] for x in checks.run_checks(p, ctx(f))}


# D1 ---------------------------------------------------------------------------


def test_d1_rules_2(monkeypatch):
    one = tomllib.loads(fx.RULES_1.read_text())["knobs"]
    for where in (fx.FIXTURE, REPO / "data" / "research"):
        r2 = rules.load_rules(fx.RULES_2, research.load_research(where))
        assert r2.version == "rules-2"
        for k, knob in one.items():
            assert r2.knobs[k] == knob, k
        assert {k: r2.value(k) for k in r2.knobs if k not in one} == {
            "coffee_by_minutes_after_wake": 75, "coffee_before_busy_minutes": 30,
            "lunch_earliest_minutes_after_midnight": 690, "lunch_latest_minutes_after_midnight": 810,
            "lunch_minutes": 30, "calendar_morning_start_minutes_after_midnight": 240,
            "calendar_morning_end_minutes_after_midnight": 720, "calendar_max_wake_earlier_minutes": 120}
    monkeypatch.delenv("RULES_FILE", raising=False)
    assert config.rules_file() == fx.RULES_2


# D2 ---------------------------------------------------------------------------


def test_d2_facts_and_rule_plan():
    f = dx.make_facts()
    assert f["first_commitment_minutes_after_6pm"] == 870
    assert f["target_wake_minutes_after_6pm"] == 825
    assert f["wake_today_minutes_after_6pm"] == 825
    assert f["last_night_total_sleep_minutes"] == 435
    p = rule(f)
    assert {k: p[k] for k, _ in rule_plan.TIME_KEYS} == {
        "wake_time_local": "2026-12-16T07:45", "bedtime_target_local": "2026-12-15T23:35",
        "wind_down_start_local": "2026-12-15T22:35", "caffeine_cutoff_local": "2026-12-15T14:35",
        "workout_cutoff_local": "2026-12-15T19:35"}
    cal = [x for x in p["reasons"] if x.get("fact") == "first_commitment_minutes_after_6pm"]
    assert len(cal) == 1 and cal[0]["value"] == 870 and cal[0]["about"] == "wake_time_local", p["reasons"]
    assert set(results(p, f).values()) == {"passed"}, results(p, f)


def test_d2_other_blocks():
    cases = [
        (dx.block(dx.NIGHT, "10:00", "10:30"), "2026-12-16T08:40", 960),
        (dx.block(dx.NIGHT, "05:00", "06:00"), "2026-12-16T06:40", 660),
        (dx.block(dx.NIGHT, "13:00", "14:00"), "2026-12-16T08:40", None),
        (dx.block(dx.NIGHT, "00:00", "00:00", end_day=dx.NIGHT + dt.timedelta(days=1)), "2026-12-16T08:40", None),
    ]
    for b, wake, first in cases:
        f = dx.make_facts(busy=[b])
        assert f["first_commitment_minutes_after_6pm"] == first, b
        p = rule(f)
        assert p["wake_time_local"] == wake, (b, p["wake_time_local"])
        moved = [x for x in p["reasons"] if x.get("fact") == "first_commitment_minutes_after_6pm"]
        assert len(moved) == (1 if wake < "2026-12-16T08:40" else 0), p["reasons"]
        assert set(results(p, f).values()) == {"passed"}, (b, results(p, f))


# D3 ---------------------------------------------------------------------------


def within(p, f, wake):
    q = copy.deepcopy(p)
    q["wake_time_local"] = wake
    return results(q, f)["times_within_rules"]


def test_d3_wake_against_calendar():
    f = dx.make_facts()
    p = rule(f)
    assert within(p, f, "2026-12-16T07:45") == "passed"
    assert within(p, f, "2026-12-16T07:00") == "passed"
    assert within(p, f, "2026-12-16T08:40") == "failed"
    assert within(p, f, "2026-12-16T06:40") == "failed"

    f0 = dx.make_facts(busy=[])
    assert f0["target_wake_minutes_after_6pm"] == 880 and f0["first_commitment_minutes_after_6pm"] is None
    p0 = rule(f0)
    assert within(p0, f0, "2026-12-16T09:40") == "passed"
    assert within(p0, f0, "2026-12-16T09:41") == "failed"


def test_d3_reason_clocks():
    f = dx.make_facts()
    p = rule(f)

    def reason(text):
        return {"about": "wake_time_local", "source": "your_nights", "fact": "first_commitment_minutes_after_6pm",
                "value": 870, "text": text}

    assert checks.check_reason(reason("Your 08:30 meeting sets your 07:45 alarm"), p, ctx(f)) == "passed"
    assert checks.check_reason(reason("Your 09:30 meeting"), p, ctx(f)) == "failed"


# D4 ---------------------------------------------------------------------------


def day(busy=None, night_rows=None):
    f = dx.make_facts(busy=busy, night_rows=night_rows)
    df, r = fx.load()
    p = rule(f)
    return day_plan.make_day(p, f, r, dx.blocks() if busy is None else busy, dx.TZ, df), f


def items(d):
    return {x["key"]: x for x in d["items"]}


def test_d4_day_items():
    df, _ = fx.load()
    d, _ = day()
    assert d["date"] == "2026-12-15"
    assert [x["key"] for x in d["items"]] == ["wake_daylight", "coffee_by", "lunch_by"]
    for x in d["items"]:
        assert set(x) == {"key", "at_local", "at_utc", "why"}, x
    it = items(d)
    assert [(it[k]["at_local"], it[k]["at_utc"]) for k in ("wake_daylight", "coffee_by", "lunch_by")] == [
        ("2026-12-15T07:45", "2026-12-15T12:45:00Z"),
        ("2026-12-15T09:00", "2026-12-15T14:00:00Z"),
        ("2026-12-15T13:30", "2026-12-15T18:30:00Z")]
    f116 = df.set_index("finding_id")["recommendation"]["F116"]
    assert it["wake_daylight"]["why"] == [
        {"source": "your_nights", "fact": "wake_today_minutes_after_6pm", "value": 825.0},
        {"source": "research", "finding_id": "F116", "text": f116}]
    assert it["coffee_by"]["why"] == [
        {"source": "your_nights", "fact": "last_night_total_sleep_minutes", "value": 435.0},
        {"source": "calendar", "start_utc": "2026-12-15T14:30:00Z", "end_utc": "2026-12-15T15:00:00Z"}]
    assert it["lunch_by"]["why"] == [
        {"source": "calendar", "start_utc": "2026-12-15T19:00:00Z", "end_utc": "2026-12-15T21:00:00Z"}]


def test_d4_other_days():
    it = items(day(busy=[])[0])
    assert (it["coffee_by"]["at_local"], it["lunch_by"]["at_local"]) == ("2026-12-15T09:00", "2026-12-15T13:30")
    assert [w["source"] for w in it["coffee_by"]["why"]] == ["your_nights"]
    assert it["lunch_by"]["why"] == []

    it = items(day(busy=[dx.block(dx.EVENING, "12:00", "14:00")])[0])
    assert it["lunch_by"]["at_local"] == "2026-12-15T11:30"
    assert it["lunch_by"]["why"] == [
        {"source": "calendar", "start_utc": "2026-12-15T17:00:00Z", "end_utc": "2026-12-15T19:00:00Z"}]

    it = items(day(busy=[dx.block(dx.EVENING, "11:00", "14:30")])[0])
    assert it["lunch_by"]["at_local"] == "2026-12-15T13:30"
    assert it["lunch_by"]["why"] == []

    d, f = day(busy=[], night_rows=dx.rows(last_night=False))
    assert f["wake_today_minutes_after_6pm"] is None and f["last_night_total_sleep_minutes"] is None
    it = items(d)
    assert it["wake_daylight"]["at_local"] == "2026-12-15T08:40"
    assert it["wake_daylight"]["why"][0] == {"source": "your_nights", "fact": "usual_wake_minutes_after_6pm",
                                             "value": 880.0}
    assert it["coffee_by"]["at_local"] == "2026-12-15T09:55"
    facts_cited = [w.get("fact") for x in d["items"] for w in x["why"]]
    assert "last_night_total_sleep_minutes" not in facts_cited


# D5 ---------------------------------------------------------------------------


def test_d5_failed_day_keeps_the_plan():
    df, r = fx.load()
    # Woke at 15:00 today: coffee is never before wake, so it lands after the 14:35 cutoff.
    f = dx.make_facts(night_rows=dx.rows(last_wake=1260.0))
    out = planner.make_plan(planner.NoModel(), prompt_text="(prompt)", night=dx.NIGHT, tz=dx.TZ,
                            plan_time=dx.plan_time(), facts=f, rules=r, research=df)
    assert out["plan"] is not None
    plan = day_plan.add_day(out["plan"], f, r, dx.blocks(), dx.TZ, df)
    assert plan is out["plan"] and plan["wake_time_local"] == "2026-12-16T07:45"
    assert plan["day"] is None
    named = {x["name"]: x["result"] for x in plan["engine"]["day_checks"]}
    assert named["coffee_before_cutoff"] == "failed", named

    ok = planner.make_plan(planner.NoModel(), prompt_text="(prompt)", night=dx.NIGHT, tz=dx.TZ,
                           plan_time=dx.plan_time(), facts=dx.make_facts(), rules=r, research=df)["plan"]
    ok = day_plan.add_day(ok, dx.make_facts(), r, dx.blocks(), dx.TZ, df)
    assert ok["day"] is not None and len(ok["day"]["items"]) == 3
    assert {x["result"] for x in ok["engine"]["day_checks"]} == {"passed"}, ok["engine"]["day_checks"]


# D7 (prompt) --------------------------------------------------------------------


def test_d7_prompt():
    assert planner.PROMPT_VERSION == "prompt-5"
    df, r = fx.load()
    busy = dx.blocks()
    f = dx.make_facts(busy=busy)
    text = prompt.build_prompt(night=dx.NIGHT, tz=dx.TZ, plan_time=dx.plan_time(), facts=f, nights_rows=dx.rows(),
                               research=df, legend=prompt.load_legend(SPEC), rules=r)
    for line in ("- first_commitment_minutes_after_6pm: 870", "- target_wake_minutes_after_6pm: 825",
                 "- wake_today_minutes_after_6pm: 825", "- last_night_total_sleep_minutes: 435"):
        assert line in text, line
    for b in busy:
        for t in (b["start_at"], b["end_at"]):
            assert dx.utc(t) not in text
            assert f"{dx.utc(b['start_at'])}/{dx.utc(b['end_at'])}" not in text
            assert t.strftime("%Y-%m-%dT%H:%M") not in text
            assert t.astimezone(dx.ZONE).strftime("%Y-%m-%dT%H:%M") not in text
    # Only the first commitment (08:30 tomorrow) reaches the prompt; today's blocks do not.
    for clock in ("09:30", "10:00", "14:00", "16:00"):
        assert clock not in text.split("## Tonight's facts", 1)[1].split("## Your recent nights", 1)[0], clock


def test_old_rules_file_turns_the_plan_step_off(monkeypatch, caplog):
    """Not a gate: a RULES_FILE still naming rules-1 stops the plan step at start, with one ERROR line."""
    from sleepworker import __main__ as main

    monkeypatch.setenv("RESEARCH_DIR", str(fx.FIXTURE))
    monkeypatch.setenv("RULES_FILE", str(fx.RULES_1))
    with caplog.at_level("ERROR", logger="sleepworker"):
        assert main.load_plan_setup() is None
    assert [r.detail for r in caplog.records] == [
        "rules rules-1 has no " + ", ".join(rules.DAY_KNOBS) + ": use rules-2 or later"]
    monkeypatch.setenv("RULES_FILE", str(fx.RULES_2))
    assert main.load_plan_setup().rules.version == "rules-2"
