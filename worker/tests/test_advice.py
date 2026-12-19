"""Gates G5 and G6 (plans/recap-advice.md): the advice checks, and the flow that keeps advice on an LLM plan.
advice-fixes G3 and G4 (plans/advice-fixes.md): the deadline check, and whether the worst line was answered.

The example is recap_fixtures' (Toronto, evening 2026-12-15, plan 05:00, wake 07:45, bed 23:35, caffeine
cutoff 14:35, workout cutoff 19:35). G5's busy time is 09:30–10:00 only. Moved here from test_llm_tips.py:
each tip case has its advice case (one change, one failure; too many; a repeat; not a list; the flow).
"""

import copy
import json

import pytest

import day_fixtures as dx
import llm_fakes as lf
import plan_fixtures as fx
import recap_fixtures as rx
from sleepworker import advice, day_plan, planner

E = "2026-12-15"
BASE_TEXT = "Get outside into daylight soon after you wake."


def ctx(plan_hhmm="05:00", recap_lines=None):
    df, r = fx.load()
    f = rx.make_facts()
    return advice.AdviceContext(plan=rx.code_plan(f), facts=f, recap=rx.lines() if recap_lines is None else recap_lines,
                                busy=[dx.block(rx.EVENING, "09:30", "10:00")], tz=rx.TZ,
                                plan_time=dx.plan_time(plan_hhmm), research=df, rules=r)


def item(**change):
    base = {"category": "light", "at_local": f"{E}T07:45", "text": BASE_TEXT,
            "why": [{"source": "recap", "line": "wake"}, {"source": "research", "finding_id": "F116"}]}
    base.update(change)
    return base


def failed(it, c=None):
    out = advice.check_item(it, c or ctx())
    assert out["result"] in ("passed", "failed"), out
    return out["failed"]


# G5 ---------------------------------------------------------------------------


def test_g5_menu_and_wake():
    assert advice.CATEGORIES == ["caffeine", "exercise", "nap", "light", "meal", "alcohol", "screens", "wind_down"]
    assert advice.MAX_ADVICE == 5
    assert advice.BLOCKED_FACTORS == {"referral", "wearable_accuracy", "shift_work", "jet_lag"}
    assert day_plan.wake_today(rx.make_facts(), rx.EVENING).strftime("%Y-%m-%dT%H:%M") == f"{E}T07:45"


def test_g5_base_passes():
    assert advice.check_item(item(), ctx()) == {"result": "passed", "failed": []}


R = [{"source": "research", "finding_id": "F116"}]

CASES = [
    ("category", item(category="supplements"), "advice_category"),
    ("other day", item(at_local="2026-12-16T08:00"), "advice_time"),
    ("after bed", item(at_local=f"{E}T23:40"), "advice_time"),
    ("before wake", item(at_local=f"{E}T06:30"), "advice_time"),
    ("not a time", item(at_local=f"{E}T25:00"), "advice_time"),
    ("caffeine late", item(category="caffeine", at_local=f"{E}T14:36", text="Have your last coffee now.",
                           why=[{"source": "research", "finding_id": "F005"}]), "advice_cutoffs"),
    ("exercise late", item(category="exercise", at_local=f"{E}T19:36", text="Finish your workout now.",
                           why=[{"source": "research", "finding_id": "F021"}]), "advice_cutoffs"),
    ("in a block", item(at_local=f"{E}T09:45"), "advice_free"),
    ("unknown line", item(why=[{"source": "recap", "line": "weather"}]), "advice_cites"),
    ("no such finding", item(why=[{"source": "research", "finding_id": "F999"}]), "advice_cites"),
    ("blocked factor", item(why=[{"source": "research", "finding_id": "F100"}]), "advice_cites"),
    ("no suggested action", item(why=[{"source": "research", "finding_id": "F003"}]), "advice_cites"),
    ("hours not in the line", item(text="You slept 5 h, so get daylight early.",
                                   why=[{"source": "recap", "line": "sleep"}]), "advice_numbers"),
    ("a number from another line", item(text="Your HRV 38 is low, so get daylight early.",
                                        why=[{"source": "recap", "line": "sleep"}]), "advice_numbers"),
    ("a number word", item(text="Take three slow breaths outside.", why=[{"source": "recap", "line": "sleep"}]),
     "advice_numbers"),
    ("a clock not allowed", item(text="Be outside by 09:00.", why=[{"source": "recap", "line": "sleep"}]),
     "advice_numbers"),
    ("a banned word", item(text="This helps with insomnia."), "advice_wording"),
    ("no why", item(why=[]), "advice_shape"),
    ("four whys", item(why=R * 4), "advice_shape"),
    ("an extra key", dict(item(), extra=1), "advice_shape"),
    # Build review 1: a source that is not a string fails the item; it never raises.
    ("a list as source", item(why=[{"source": ["recap"], "line": "wake"}]), "advice_shape"),
    ("an object as source", item(why=[{"source": {"x": 1}, "finding_id": "F116"}]), "advice_shape"),
]


@pytest.mark.parametrize("name,it,want", CASES, ids=[c[0] for c in CASES])
def test_g5_one_change_one_failure(name, it, want):
    assert failed(it) == [want]


def test_g5_plan_time():
    assert failed(item(at_local=f"{E}T13:00"), ctx("15:00")) == ["advice_time"]
    assert failed(item(at_local=f"{E}T13:00")) == []


def test_g5_unlogged_line():
    unlogged = rx.lines(rating_rows=[])
    assert failed(item(why=[{"source": "recap", "line": "rested"}]), ctx(recap_lines=unlogged)) == ["advice_cites"]
    assert failed(item(why=[{"source": "recap", "line": "rested"}])) == []


PASSING = [
    ("caffeine at the cutoff", item(category="caffeine", at_local=f"{E}T14:35", text="Have your last coffee now.",
                                    why=[{"source": "research", "finding_id": "F005"}])),
    ("at a block's end", item(at_local=f"{E}T10:00")),
    ("hours from the cited line", item(text="You slept 6 h 10 min, so get daylight early.",
                                       why=[{"source": "recap", "line": "sleep"}])),
    ("its own time", item(text="Step outside at 07:45.", why=[{"source": "recap", "line": "sleep"}])),
    ("a clock from busy_today", item(at_local=f"{E}T09:00", text="Take a short walk before 09:30.",
                                     why=[{"source": "recap", "line": "busy_today"}])),
]


@pytest.mark.parametrize("name,it", PASSING, ids=[c[0] for c in PASSING])
def test_g5_passing(name, it):
    assert failed(it) == []


def times(n):
    return [item(at_local=f"{E}T{8 + i:02d}:00") if i != 1 else item(at_local=f"{E}T10:30") for i in range(n)]


def test_g5_list():
    out = advice.check_advice(times(6), ctx())
    assert out["kept"] == [] and out["advice_dropped_reason"] == "too_many", out

    out = advice.check_advice([item(), item()], ctx())
    assert [c["failed"] for c in out["advice_checks"]] == [[], ["advice_duplicate"]]
    assert len(out["kept"]) == 1

    out = advice.check_advice("x", ctx())
    assert out["kept"] == [] and out["advice_dropped_reason"] == "not_a_list", out

    out = advice.check_advice(times(5), ctx())
    assert len(out["kept"]) == 5 and out["advice_dropped_reason"] is None, out


# G6 ---------------------------------------------------------------------------

GOOD_2 = {"category": "caffeine", "at_local": f"{E}T09:00",
          "text": "Have your coffee before your 09:30 meeting, and keep it to one cup.",
          "why": [{"source": "recap", "line": "busy_today"}, {"source": "research", "finding_id": "F005"}]}
BAD = {"category": "screens", "at_local": f"{E}T23:50", "text": "Put screens away.",
       "why": [{"source": "recap", "line": "fall_asleep"}]}


def flow(pl):
    df, r = fx.load()
    f = rx.make_facts()
    return planner.make_plan(pl, prompt_text="(prompt)", night=rx.NIGHT, tz=rx.TZ, plan_time=dx.plan_time(),
                             facts=f, rules=r, research=df, recap=rx.lines(), busy=rx.blocks())


def answer(p=None, items=None):
    p = rx.code_plan() if p is None else p
    return json.dumps(dict(p, advice=[item(), BAD, GOOD_2] if items is None else items))


def rec(fid):
    df, _ = fx.load()
    return df.set_index("finding_id")["recommendation"][fid]


def test_g6_llm_plan_keeps_good_advice():
    out = flow(lf.FakePlanner(answer()))
    plan = out["plan"]
    assert out["explanation_source"] == "llm" and out["engine_version"] == "llm-fake-prompt-9"
    assert plan["tips"] == []
    assert [c["result"] for c in plan["engine"]["advice_checks"]] == ["passed", "failed", "passed"]
    assert plan["advice"] == [
        {"category": "light", "at_local": f"{E}T07:45", "at_utc": "2026-12-15T12:45:00Z", "text": BASE_TEXT,
         "why": [{"source": "recap", "line": "wake", "text": "wake: last night 07:45; usual 08:40"},
                 {"source": "research", "finding_id": "F116", "text": rec("F116")}]},
        {"category": "caffeine", "at_local": f"{E}T09:00", "at_utc": "2026-12-15T14:00:00Z", "text": GOOD_2["text"],
         "why": [{"source": "recap", "line": "busy_today", "text": "busy_today: 09:30–10:00, 14:00–16:00"},
                 {"source": "research", "finding_id": "F005", "text": rec("F005")}]},
    ]


def test_g6_failed_times_drop_advice():
    p = rx.code_plan()
    lf.move(p, "caffeine_cutoff_local", f"{E}T19:40")
    out = flow(lf.FakePlanner(answer(p)))
    plan = out["plan"]
    assert plan["engine"]["kind"] == "rules" and plan["engine"]["fallback_reason"] == "check_failed"
    assert plan["advice"] == [] and plan["engine"]["advice_checks"] is None


def test_g6_no_model_and_model_error():
    for pl in (planner.NoModel(), lf.FakePlanner(error=RuntimeError("boom"))):
        plan = flow(pl)["plan"]
        assert plan["engine"]["kind"] == "rules", plan["engine"]
        assert plan["advice"] == [] and plan["engine"]["advice_checks"] is None
        assert copy.deepcopy(plan["tips"]) == []


def test_g6_bad_source_drops_the_item_not_the_plan():
    # Build review 1: the plan is kept, and only the bad item goes.
    bad = item(why=[{"source": ["recap"], "line": "wake"}])
    plan = flow(lf.FakePlanner(answer(items=[bad, GOOD_2])))["plan"]
    assert plan["engine"]["kind"] == "llm", plan["engine"]["fallback_reason"]
    assert [c["result"] for c in plan["engine"]["advice_checks"]] == ["failed", "passed"]
    assert [a["category"] for a in plan["advice"]] == ["caffeine"]


# advice-fixes G3 (plans/advice-fixes.md): a deadline sits at its deadline -----------------------

F005 = [{"source": "research", "finding_id": "F005"}]
F021 = [{"source": "research", "finding_id": "F021"}]

DEADLINE_FAILS = [
    ("coffee by the cutoff, early", item(category="caffeine", at_local=f"{E}T08:00",
                                         text="Make today's last coffee by 14:35.", why=F005)),
    ("training by the cutoff, early", item(category="exercise", at_local=f"{E}T17:30",
                                           text="Finish hard training by 19:35.", why=F021)),
    ("a cutoff named in another item", item(text="Get daylight now, and keep coffee before 14:35.")),
]

DEADLINE_PASSES = [
    ("at the cutoff", item(category="caffeine", at_local=f"{E}T14:35", text="Last coffee by 14:35.", why=F005)),
    ("another time", GOOD_2),
    ("bed named as context", item(category="wind_down", at_local=f"{E}T22:35",
                                  text="Start winding down at 22:35 so you are in bed at 23:35.",
                                  why=[{"source": "research", "finding_id": "F028"}])),
]


@pytest.mark.parametrize("name,it", DEADLINE_FAILS, ids=[c[0] for c in DEADLINE_FAILS])
def test_af_g3_deadline_fails(name, it):
    assert failed(it) == ["advice_deadline"]


@pytest.mark.parametrize("name,it", DEADLINE_PASSES, ids=[c[0] for c in DEADLINE_PASSES])
def test_af_g3_deadline_passes(name, it):
    assert failed(it) == []


# advice-fixes G4: was the worst line answered? Measured, nothing dropped -------------------------

WORST = ["sleep", "rested", "efficiency", "fall_asleep", "hrv", "resting_hr"]
ANSWERS_SLEEP = item(why=[{"source": "recap", "line": "sleep"}, {"source": "research", "finding_id": "F116"}])
CALM = dict(total_sleep_minutes=440.0, minutes_to_fall_asleep=10.0, sleep_efficiency_percent=90.0,
            average_hrv_ms=45.0, lowest_heart_rate_bpm=54.0)


def flow_with(pl, recap_lines=None):
    df, r = fx.load()
    return planner.make_plan(pl, prompt_text="(prompt)", night=rx.NIGHT, tz=rx.TZ, plan_time=dx.plan_time(),
                             facts=rx.make_facts(), rules=r, research=df,
                             recap=rx.lines() if recap_lines is None else recap_lines, busy=rx.blocks())


def test_af_g4_answered():
    out = flow_with(lf.FakePlanner(answer(items=[ANSWERS_SLEEP, GOOD_2])))
    e = out["plan"]["engine"]
    assert e.get("advice_worst") == WORST
    assert e.get("advice_answered_worst") is True
    assert len(out["plan"]["advice"]) == 2
    log = out["log"]
    assert log.get("advice_answered_worst") is True
    assert set(log) == {"model_stop_reason", "reasons_dropped", "advice_answered_worst"}, log
    assert not any(isinstance(v, (list, dict)) for v in log.values()), log
    dumped = json.dumps(log)
    for k in ("sleep", "rested", "readiness", "efficiency", "fall_asleep", "hrv", "resting_hr"):
        assert f'"{k}"' not in dumped, dumped


def test_af_g4_missed():
    out = flow_with(lf.FakePlanner(answer(items=[GOOD_2])))
    assert out["plan"]["engine"].get("advice_answered_worst") is False
    assert len(out["plan"]["advice"]) == 1
    assert out["log"].get("advice_answered_worst") is False

    # Only kept items count: the item that cites `sleep` fails advice_time.
    late = dict(ANSWERS_SLEEP, at_local=f"{E}T23:50")
    out = flow_with(lf.FakePlanner(answer(items=[late, GOOD_2])))
    assert out["plan"]["engine"].get("advice_answered_worst") is False
    assert [a["category"] for a in out["plan"]["advice"]] == ["caffeine"]


def test_af_g4_none_off_and_rule_plan():
    calm = rx.lines(night_rows=rx.rows(**CALM), rating_rows=[fx.rating(rx.EVENING, 4)])
    e = flow_with(lf.FakePlanner(answer(items=[GOOD_2])), calm)["plan"]["engine"]
    assert e.get("advice_worst", "missing") == [] and e.get("advice_answered_worst", "missing") is None, e

    e = flow_with(planner.NoModel())["plan"]["engine"]
    assert e["kind"] == "rules"
    assert e.get("advice_worst", "missing") is None and e.get("advice_answered_worst", "missing") is None, e
