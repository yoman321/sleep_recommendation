"""Gates R1 to R8 (plans/reason-text-check.md): numbers in a reason's text.

A `rule` or `your_nights` reason whose text holds a number or clock time
outside its allowed set is dropped from a kept LLM plan; the 9 checks do not
change. The real case is the first real Claude plan (2026-12-15).
"""

import copy
import datetime as dt
import json
import re

import llm_fakes as lf
import plan_fixtures as fx
from sleepworker import checks, facts, planner, prompt, rule_plan
from test_llm_prompt3 import RULE_LEAD, after_lead, case, rested

NAMES = ["shape", "night_matches", "times_valid", "times_in_order", "times_in_bounds", "reasons_cited",
         "explanation_matches", "wording", "times_within_rules"]
REAL_TEXT = "Wind-down starts three hours before the target bedtime, as the rule sets"
REASON_LINE = ("- In a `rule` or `your_nights` reason's `text`, numbers count whether written as digits or words "
               "(\"three\"). A `rule` reason's only number is its rule's value, in its own unit or turned into hours "
               "or minutes (\"an hour\" for 60 minutes). A `your_nights` reason's numbers are values under "
               "\"Tonight's facts\", `sleep_need_hours`, or the 28 days the facts look back. A clock time is one of the "
               "plan's five times, and in a `your_nights` reason may also be the usual wake time, the target wake time or "
               "the first commitment's start.")


def ctx(ratings=(), rows=None):
    df, r = fx.load()
    rows = fx.nights_rows() if rows is None else rows
    f = facts.compute_facts(rows, list(ratings), fx.NIGHT, r)
    return checks.Context(night=fx.NIGHT, tz=fx.TZ, plan_time=fx.plan_time(), facts=f, rules=r, research=df)


def real_case():
    """The P3 proposal with the real plan's wind-down (3 h before bed) and its rule reason text."""
    p = lf.proposal()
    lf.move(p, "wind_down_start_local", "2026-12-14T21:30")
    rule = [x for x in p["reasons"] if x["source"] == "rule"]
    assert len(rule) == 1
    rule[0]["text"] = REAL_TEXT
    return p


def one(p, c, reason):
    return checks.check_reason(reason, p, c)


def rule_reason(name, text):
    return {"about": "wind_down_start_local", "source": "rule", "rule": name, "text": text}


# R1 ---------------------------------------------------------------------------


def test_r1_real_case_reason_dropped():
    p = real_case()
    out = lf.make_plan(lf.FakePlanner(answer=json.dumps(p)))
    s = out["plan"]
    e = s["engine"]
    assert e["kind"] == "llm", e["fallback_reason"]
    assert [x["name"] for x in e["checks"]] == NAMES
    assert all(x["result"] == "passed" for x in e["checks"]), e["checks"]
    rc = e["reason_checks"]
    assert len(rc) == len(p["reasons"])
    assert [(x["about"], x["source"]) for x in rc] == [(x["about"], x["source"]) for x in p["reasons"]]
    failed = [x for x in rc if x["result"] == "failed"]
    assert failed == [{"about": "wind_down_start_local", "source": "rule", "cites": "wind_down_minutes_before_bedtime",
                       "result": "failed"}], rc
    assert s["reasons"] == [x for x, c in zip(p["reasons"], rc) if c["result"] != "failed"]
    assert len(s["reasons"]) == len(p["reasons"]) - 1
    assert not [x for x in s["reasons"] if x["source"] == "rule"]
    assert [x for x in s["reasons"] if x.get("finding_id") == "F028"]


# R2 ---------------------------------------------------------------------------


def test_r2_rule_plan_reasons_pass():
    for ratings, rows in (((), None), (rested(10), None), ((), fx.nights_rows(latency=7.5))):
        c = ctx(ratings, rows)
        p = rule_plan.make_rule_plan(c.facts, c.rules, c.research, tz=fx.TZ, night=fx.NIGHT,
                                     plan_time=fx.plan_time())["proposal"]
        got = [(x["source"], one(p, c, x)) for x in p["reasons"]]
        assert all(r == ("not_checked" if s == "research" else "passed") for s, r in got), got
        assert {s for s, _ in got} == {"rule", "your_nights", "research"}, got
    asleep = [x for x in p["reasons"] if x.get("fact") == "usual_minutes_to_fall_asleep"][0]
    assert c.facts["usual_minutes_to_fall_asleep"] == 7.5 and "about 8 minutes" in asleep["text"], asleep


# R3 ---------------------------------------------------------------------------


def test_r3_rule_texts():
    c = ctx()
    p = lf.proposal()
    wd = "wind_down_minutes_before_bedtime"
    for text in ("Start winding down an hour before bed.", "60 minutes before bed", "1 hour before bed",
                 "Start at 23:30."):
        assert one(p, c, rule_reason(wd, text)) == "passed", text
    for text in ("two hours before bed", "90 minutes before bed", "Start at 21:00.", "THREE hours", REAL_TEXT):
        assert one(p, c, rule_reason(wd, text)) == "failed", text
    for text, want in (("at least 7 nights", "passed"), ("at least seven nights", "passed"),
                       ("at least ten nights", "failed")):
        assert one(p, c, rule_reason("min_usable_nights", text)) == want, text
    assert one(p, c, rule_reason("banned_words", "no words")) == "passed"
    assert one(p, c, rule_reason("banned_words", "13 words")) == "failed"
    assert one(p, c, rule_reason(wd, "As F028 says, an hour before bed.")) == "passed"
    for text in ("seventy minutes before bed", "eighty minutes before bed"):
        assert one(p, c, rule_reason(wd, text)) == "failed", text


# R4 ---------------------------------------------------------------------------


def wake_reason(text):
    return {"about": "wake_time_local", "source": "your_nights", "fact": "usual_wake_minutes_after_6pm",
            "value": 880.0, "text": text}


def test_r4_your_nights_texts():
    c = ctx()
    p = lf.proposal()
    wake = [x for x in p["reasons"] if x.get("fact") == "usual_wake_minutes_after_6pm"][0]
    assert one(p, c, wake) == "passed", wake["text"]

    moved = copy.deepcopy(p)
    lf.move(moved, "wake_time_local", "2026-12-15T09:30")
    assert all(x["result"] == "passed" for x in checks.run_checks(moved, c))
    assert one(moved, c, wake_reason("Your usual wake time is 08:40.")) == "passed"
    assert one(moved, c, wake_reason("Your usual wake time is 09:00.")) == "failed"
    both = {"about": "bedtime_target_local", "source": "your_nights", "fact": "usual_minutes_to_fall_asleep",
            "value": 10.0, "text": "You wake around 08:40 and take about 10 minutes to fall asleep."}
    assert one(moved, c, both) == "passed"
    assert one(moved, c, rule_reason("wind_down_minutes_before_bedtime", "Wake at 08:40.")) == "failed"

    def asleep(text):
        return {"about": "bedtime_target_local", "source": "your_nights", "fact": "usual_minutes_to_fall_asleep",
                "value": 10.0, "text": text}

    assert one(p, c, asleep("You take about 10 minutes to fall asleep.")) == "passed"
    assert one(p, c, asleep("You take about twenty minutes to fall asleep.")) == "failed"
    assert one(p, c, asleep("You take about 25 minutes to fall asleep.")) == "failed"


# R5 ---------------------------------------------------------------------------


def test_r5_research_never_checked():
    c = ctx()
    p = lf.proposal()
    r = [x for x in p["reasons"] if x.get("finding_id") == "F028"][0]
    r["text"] = "Dim the lights seventeen hours, 99 mg, at 03:00."
    assert one(p, c, r) == "not_checked"
    out = lf.make_plan(lf.FakePlanner(answer=json.dumps(p)))
    assert out["plan"]["engine"]["kind"] == "llm"
    assert r in out["plan"]["reasons"]
    assert out["plan"]["reasons"] == p["reasons"]


# R6 ---------------------------------------------------------------------------


def test_r6_reason_checks_null_on_rule_plans():
    """Read by index, so the missing key fails before the build; the null rule itself is a guard (Review RT5)."""
    assert lf.make_plan(planner.NoModel())["plan"]["engine"]["reason_checks"] is None
    out = lf.make_plan(lf.FakePlanner(error=lf.APIConnectionError("x")))
    assert out["plan"]["engine"]["reason_checks"] is None
    p = real_case()
    lf.move(p, "caffeine_cutoff_local", "2026-12-14T23:00")
    out = lf.make_plan(lf.FakePlanner(answer=json.dumps(p)))
    s = out["plan"]
    assert (s["engine"]["kind"], s["engine"]["fallback_reason"]) == ("rules", "check_failed")
    assert s["engine"]["reason_checks"] is None
    assert s["reasons"] == lf.proposal()["reasons"]


# R7 ---------------------------------------------------------------------------


def test_r7_prompt4():
    assert planner.PROMPT_VERSION == "prompt-9"  # moved for plans/recap-advice.md, then plans/advice-fixes.md , plans/advice-numbers.md and plans/advice-time-fixes.md; the rule lines are unchanged
    text, _, r, _ = case()
    names = [k for k in r.knobs if r.is_user_choice(k) and k != "banned_words"]
    assert len(names) == 12  # rules-2: 4 from rules-1 plus the 8 day knobs
    want = " " + ", ".join(f"`{k}` ({r.value(k)})" for k in names) + "."
    assert after_lead(text, RULE_LEAD) == want
    lines = text.split(prompt.RULES_HEADER, 1)[1].splitlines()
    i = [n for n, line in enumerate(lines) if line.startswith(RULE_LEAD)][0]
    assert lines[i + 1] == REASON_LINE

    # What the prompt shows is what the check accepts (Review RT9).
    c, p = ctx(), lf.proposal()
    shown = re.findall(r"`(\w+)` \(([^)]+)\)", after_lead(text, RULE_LEAD))
    assert [k for k, _ in shown] == names
    for k, v in shown:
        assert one(p, c, rule_reason(k, f"{v}")) == "passed", (k, v)
        if "_minutes" in k:
            assert one(p, c, rule_reason(k, f"{float(v) / 60:g} hour")) == "passed", (k, v)


# R8 ---------------------------------------------------------------------------


def test_r8_log():
    out = lf.make_plan(lf.FakePlanner(answer=json.dumps(real_case())))
    assert out["log"]["reasons_dropped"] == 1
    blob = json.dumps(out["log"]) + json.dumps(out["plan"]["engine"]["reason_checks"])
    assert "three" not in blob and REAL_TEXT not in blob
    assert lf.make_plan(lf.FakePlanner(answer=lf.answer()))["log"]["reasons_dropped"] == 0
    assert "reasons_dropped" not in lf.make_plan(planner.NoModel())["log"]


# R9 ---------------------------------------------------------------------------


def test_r9_time_left_with_no_reason():
    p = real_case()
    p["reasons"] = [x for x in p["reasons"] if x.get("finding_id") != "F028"]
    assert [x["source"] for x in p["reasons"] if x["about"] == "wind_down_start_local"] == ["rule"]
    out = lf.make_plan(lf.FakePlanner(answer=json.dumps(p)))
    s = out["plan"]
    assert s["engine"]["kind"] == "llm", s["engine"]["fallback_reason"]
    assert not [x for x in s["reasons"] if x["about"] == "wind_down_start_local"]
    assert s["reasons"] == [x for x in p["reasons"] if x["about"] != "wind_down_start_local"]
