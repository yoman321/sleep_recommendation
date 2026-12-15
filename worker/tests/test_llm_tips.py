"""Gates L6 to L9 (plans/llm-planner.md): tip checks, the tip list, the flow with tips, prompt-2.

Tips are checked through planner.make_plan (with `nights_flat`), and their
results read from `engine.tip_checks`: {"finding_id", "result", "failed"}.
"""

import copy
import csv
import io
from pathlib import Path

import pytest

import llm_fakes as lf
import plan_fixtures as fx
from sleepworker import facts, planner, prompt

SPEC = Path(__file__).resolve().parents[2] / "docs" / "label-spec.md"


def flow(tips=None, p=None, pl=None):
    pl = pl or lf.FakePlanner(lf.answer(tips, p))
    return lf.make_plan(pl, nights_flat=lf.flat_nights())


def one_tip(t):
    """Check one tip on a plan whose times pass; return its tip_checks entry and the plan."""
    out = flow([t])
    plan = out["plan"]
    assert plan["engine"]["kind"] == "llm", plan["engine"]
    checks = plan["engine"]["tip_checks"]
    assert len(checks) == 1, checks
    assert checks[0]["finding_id"] == t.get("finding_id")
    return checks[0], plan


# L6 ---------------------------------------------------------------------------


def evidence(**change):
    ev = lf.tip()["evidence"]
    ev[0] = dict(ev[0], **change)
    return ev


def test_l6_base_tip_passes():
    base = lf.tip()
    assert [e["value"] for e in base["evidence"]] == [880.0, 450.0]  # copied from the flat nights
    # The cells the cases below lean on are what the cases say they are.
    assert lf.cell("2026-12-14", "average_hrv_ms") is None
    assert lf.cell("2026-12-14", "usable_for_baseline") is True
    assert "refs" not in lf.flat_nights()[0]
    assert "2026-12-20" not in [r["day"] for r in lf.flat_nights()]
    got, plan = one_tip(base)
    assert got["result"] == "passed" and got["failed"] == [], got
    assert plan["tips"] == [base]


TIP_CASES = {
    "a_unknown_finding": ("tip_finding", lambda t: t.update(finding_id="F999")),
    "b_blank_recommendation": ("tip_finding", lambda t: t.update(finding_id="F003")),
    "c_referral": ("tip_finding", lambda t: t.update(finding_id="F100")),
    "d_day_not_shown": ("tip_evidence", lambda t: t.update(evidence=evidence(day="2026-12-20"))),
    "e_column_not_shown": ("tip_evidence", lambda t: t.update(evidence=evidence(column="refs"))),
    "f_value_off_by_one": ("tip_evidence", lambda t: t.update(evidence=evidence(value=881.0))),
    "g_empty_cell": ("tip_evidence", lambda t: t.update(evidence=evidence(column="average_hrv_ms", value=0.0))),
    "h_no_evidence": ("tip_shape", lambda t: t.update(evidence=[])),
    "i_extra_key": ("tip_shape", lambda t: t.update(why="because")),
    "j_clock_time": ("tip_numbers", lambda t: t.update(text="Be in bed around 22:30 each night.")),
    "k_number_not_shown": ("tip_numbers", lambda t: t.update(text="Wind down for 45 minutes before bed.")),
    "l_banned_word": ("tip_wording", lambda t: t.update(text="A steady schedule helps insomnia.")),
    "m_bool_cell_as_number": ("tip_evidence", lambda t: t.update(
        evidence=evidence(column="usable_for_baseline", value=1))),
}


@pytest.mark.parametrize("case", sorted(TIP_CASES))
def test_l6_one_change_one_failure(case):
    name, change = TIP_CASES[case]
    t = lf.tip()
    change(t)
    got, plan = one_tip(t)
    assert got["result"] == "failed", got
    assert name in got["failed"], got
    assert plan["tips"] == []


PASSING = {
    "param_low_in_text": lambda: lf.tip(finding_id="F007", text="Stop caffeine at least 4 hours before bed."),
    "evidence_value_in_text": lambda: lf.tip(text="On your steady nights you slept 450 minutes."),
    "bool_cell_as_bool": lambda: lf.tip(evidence=evidence(column="usable_for_baseline", value=True)),
}


@pytest.mark.parametrize("case", sorted(PASSING))
def test_l6_passing_cases(case):
    t = PASSING[case]()
    got, plan = one_tip(t)
    assert got["result"] == "passed" and got["failed"] == [], got
    assert plan["tips"] == [t]


# L7 ---------------------------------------------------------------------------


FOUR = [
    lf.tip(),
    lf.tip(finding_id="F007", text="Have your last coffee earlier in the day."),
    lf.tip(finding_id="F014", text="Finish hard workouts well before bed."),
    lf.tip(finding_id="F042", text="Give yourself enough time in bed."),
]


def test_l7_too_many():
    for t in FOUR:  # each one alone is a valid tip
        assert one_tip(t)[0]["result"] == "passed", t
    plan = flow(FOUR)["plan"]
    assert plan["engine"]["kind"] == "llm"
    assert plan["tips"] == []
    assert plan["engine"]["tips_dropped_reason"] == "too_many"


def test_l7_duplicate_finding():
    first = lf.tip()
    second = lf.tip(text="Get up at the same time every morning.")
    plan = flow([first, second])["plan"]
    assert plan["tips"] == [first]
    tc = plan["engine"]["tip_checks"]
    assert [x["result"] for x in tc] == ["passed", "failed"], tc
    assert "tip_duplicate" in tc[1]["failed"], tc


@pytest.mark.parametrize("tips", ["x", None], ids=["not_a_list", "missing"])
def test_l7_not_a_list(tips):
    plan = flow(tips)["plan"]
    assert plan["engine"]["kind"] == "llm"
    assert plan["tips"] == []
    assert plan["engine"]["tips_dropped_reason"] == "not_a_list"


# L8 ---------------------------------------------------------------------------


GOOD_1 = lf.tip()
BAD = lf.tip(finding_id="F999", text="Try a new routine.")
GOOD_2 = lf.tip(finding_id="F042", text="Give yourself enough time in bed.")


def test_l8_llm_plan_keeps_passing_tips():
    out = flow([GOOD_1, BAD, GOOD_2])
    plan = out["plan"]
    e = plan["engine"]
    assert e["kind"] == "llm"
    assert plan["tips"] == [GOOD_1, GOOD_2]
    assert [x["result"] for x in e["tip_checks"]] == ["passed", "failed", "passed"], e["tip_checks"]
    assert [x["finding_id"] for x in e["tip_checks"]] == ["F038", "F999", "F042"]
    assert e["tips_dropped_reason"] is None
    assert out["engine_version"] == "llm-fake-prompt-3"


def test_l8_failed_times_drop_tips():
    p = lf.proposal()
    lf.move(p, "caffeine_cutoff_local", "2026-12-14T23:00")
    out = flow([GOOD_1, BAD, GOOD_2], p=p)
    plan = out["plan"]
    e = plan["engine"]
    assert (e["kind"], e["fallback_reason"]) == ("rules", "check_failed")
    assert out["engine_version"] == "rules-1"
    assert plan["tips"] == []
    assert len(e["tip_checks"]) == 3, e["tip_checks"]


def test_l8_model_error_and_no_model():
    out = flow(pl=lf.FakePlanner(error=lf.APIConnectionError("down")))
    e = out["plan"]["engine"]
    assert e["fallback_reason"] == "model_error"
    assert out["plan"]["tips"] == []
    assert "tip_checks" in e and e["tip_checks"] is None

    out = flow(pl=planner.NoModel())
    e = out["plan"]["engine"]
    assert e["fallback_reason"] == "no_model_configured"
    assert out["plan"]["tips"] == []
    assert "tip_checks" in e and e["tip_checks"] is None
    assert "model_call" in e and e["model_call"] is None


# L9 ---------------------------------------------------------------------------

TASK_TIPS = ("Also give up to 3 tips: things the person could do differently, based on patterns in their own "
             "nights. Each tip cites one research finding and 1 to 5 cells from the nights table as evidence "
             "(its `day`, column name and exact value). A tip has no clock times. Skip a tip rather than guess. "
             "Do not give tips about referral, the ring's accuracy, shift work or jet lag.")
SHAPE_TIPS = ("`tips`: a list of 0 to 3 objects, each with `finding_id`, `text` (one plain sentence, no clock "
              "times) and `evidence` (a list of 1 to 5 objects with `day`, `column`, `value`).")


def squash(s):
    return " ".join(s.split())


def build(rows):
    df, r = fx.load()
    f = facts.compute_facts(rows, [], fx.NIGHT, r)
    return prompt.build_prompt(night=fx.NIGHT, tz=fx.TZ, plan_time=fx.plan_time(), facts=f, nights_rows=rows,
                               research=df, legend=prompt.load_legend(SPEC), rules=r)


def test_l9_prompt_version():
    assert planner.PROMPT_VERSION == "prompt-3"


def test_l9_tips_lines():
    text = build(fx.nights_rows())
    task, rest = text.split("## Tonight's facts", 1)
    shape = rest.split("## Answer shape", 1)[1]
    assert squash(TASK_TIPS) in squash(task)
    assert squash(SHAPE_TIPS) in squash(shape)


def test_l9_recent_flat_matches_prompt_csv():
    rows = fx.nights_rows(n_usable=30)  # more than the prompt's 28, newest first
    text = build(copy.deepcopy(rows))
    csv_part = text.split(prompt.NIGHTS_HEADER, 1)[1].split(prompt.LEGEND_HEADER, 1)[0].strip()
    table = list(csv.reader(io.StringIO(csv_part)))
    header, body = table[0], table[1:]
    flat = prompt.recent_flat(rows, fx.NIGHT)
    assert len(body) == 28
    assert [str(r["day"]) for r in flat] == [line[0] for line in body]
    assert all(list(r) == header for r in flat)
