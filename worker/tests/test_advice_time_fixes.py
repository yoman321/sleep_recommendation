"""Gates G1-G4 (plans/advice-time-fixes.md): an item at the plan's own minute is not too early, and a caffeine
or exercise item at its own cutoff that names it may sit in a busy time; prompt-9 says exactly that.

The person is test_advice.ctx()'s (Toronto, evening 2026-12-15, wake 07:45, caffeine cutoff 14:35, workout
cutoff 19:35, bed 23:35), with fixture research. A plan time with seconds is P40 (08:30:40 local).
"""

import dataclasses
import datetime as dt
import json

import day_fixtures as dx
import llm_fakes as lf
import plan_fixtures as fx
import recap_fixtures as rx
import test_advice as ta
import test_advice_numbers as tan
import test_recap as tr
from sleepworker import advice, planner, prompt

E = ta.E
P40 = dx.plan_time("08:30") + dt.timedelta(seconds=40)
F005 = [{"source": "research", "finding_id": "F005"}]
F021 = [{"source": "research", "finding_id": "F021"}]


def failed(item, c):
    out = advice.check_item(item, c)
    assert out["result"] in ("passed", "failed"), out
    return out["failed"]


# G1 ---------------------------------------------------------------------------


def test_g1_plan_minute():
    c = dataclasses.replace(ta.ctx(), plan_time=P40)
    got = [failed(ta.item(at_local=f"{E}T{hhmm}"), c) for hhmm in ("08:29", "08:30", "08:31")]
    assert got == [["advice_time"], [], []], got

    late = dataclasses.replace(ta.ctx(), plan_time=dx.plan_time("08:30") + dt.timedelta(seconds=59, microseconds=999999))
    assert failed(ta.item(at_local=f"{E}T08:30"), late) == []

    # Guard: the prompt shows that minute (true before the work).
    df, r = fx.load()
    text = prompt.build_prompt(night=rx.NIGHT, tz=rx.TZ, plan_time=P40, facts=rx.make_facts(), recap=rx.lines(),
                               research=df, rules=r)
    assert text.count(f"plan made at (local): {E}T08:30") == 1


# G2 ---------------------------------------------------------------------------

G2 = [
    (ta.item(category="caffeine", at_local=f"{E}T14:35", text="Last coffee by 14:35.", why=F005), []),
    (ta.item(category="exercise", at_local=f"{E}T19:35", text="Finish hard training by 19:35.", why=F021), []),
    (ta.item(category="caffeine", at_local=f"{E}T14:35", text="Have your last coffee now.", why=F005), ["advice_free"]),
    (ta.item(category="caffeine", at_local=f"{E}T14:30", text="Have a small coffee now.", why=F005), ["advice_free"]),
    (ta.item(at_local=f"{E}T14:35", text="Get daylight now, and keep coffee before 14:35."), ["advice_free"]),
    (ta.item(category="exercise", at_local=f"{E}T14:35", text="Finish hard training by 14:35.", why=F021),
     ["advice_free"]),
    (ta.item(category="caffeine", at_local=f"{E}T14:35", text="Last coffee by 14:35, about 999 mg.", why=F005),
     ["advice_numbers"]),
]


def test_g2_cutoff_inside_a_block():
    busy = [dx.block(rx.EVENING, "09:30", "10:00"), dx.block(rx.EVENING, "14:00", "16:00"),
            dx.block(rx.EVENING, "19:00", "20:00")]
    c = dataclasses.replace(ta.ctx(), busy=busy)
    got = [failed(item, c) for item, _ in G2]
    assert got == [want for _, want in G2], got
    assert sum(x == [] for x in got) == 2


# G3 ---------------------------------------------------------------------------

# A literal copy: the gate never imports the new name.
BUSY_CUTOFF_RULE = ("- A `caffeine` item at `caffeine_cutoff_local` whose `text` names that time, or an `exercise` "
                    "item at `workout_cutoff_local` whose `text` names that time, may be inside a time on the "
                    "`busy_today` line.")


def test_g3_prompt_9():
    assert planner.PROMPT_VERSION == "prompt-9"
    calm = rx.lines(night_rows=rx.rows(**tr.CALM), rating_rows=[fx.rating(rx.EVENING, 4)])
    full = tr.build()[0]
    for text in (full, tr.build_with(calm), tr.build_with([])):
        assert text.count(BUSY_CUTOFF_RULE) == 1
        assert tan.CAFFEINE_TIME_RULE + "\n" + BUSY_CUTOFF_RULE in text
    assert sum(line.startswith("- ") for line in tan.rules_part(full).splitlines()) == 15


# G4 ---------------------------------------------------------------------------


def test_g4_flow_keeps_both():
    df, r = fx.load()
    light = dict(ta.ANSWERS_SLEEP, at_local=f"{E}T08:30")
    coffee = ta.item(category="caffeine", at_local=f"{E}T14:35", text="Last coffee by 14:35.", why=F005)
    answer = json.dumps(dict(rx.code_plan(), advice=[light, coffee, ta.GOOD_2]))
    out = planner.make_plan(lf.FakePlanner(answer), prompt_text="(prompt)", night=rx.NIGHT, tz=rx.TZ,
                            plan_time=P40, facts=rx.make_facts(), rules=r, research=df, recap=rx.lines(),
                            busy=rx.blocks())
    e = out["plan"]["engine"]
    # Precondition, true before the work: the plan itself is the LLM's at this plan time.
    assert e["kind"] == "llm" and e["fallback_reason"] is None, e

    assert [x["failed"] for x in e["advice_checks"]] == [[], [], []], e["advice_checks"]
    kept = out["plan"]["advice"]
    assert [a["category"] for a in kept] == ["light", "caffeine", "caffeine"]
    assert e["advice_answered_worst"] is True
    assert kept[1]["at_utc"] == out["plan"]["caffeine_cutoff_utc"]
    assert e["prompt_version"] == "prompt-9"
    assert out["engine_version"] == "llm-fake-prompt-9"
    assert set(out["log"]) == {"model_stop_reason", "reasons_dropped", "advice_answered_worst"}
