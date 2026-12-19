"""Gates G1-G5 (plans/advice-numbers.md): an advice number is one written in a line or a Suggested action it
cites, a caffeine item names no second stop time, and prompt-8 says exactly that.

The person is test_advice.ctx()'s (Toronto, evening 2026-12-15, plan 05:00, wake 07:45, caffeine cutoff 14:35,
bed 23:35, busy 09:30-10:00). G1, G2 and G5 use the real research list (data/research, 138 rows): the 17-row
fixture has no F055.
"""

import dataclasses
import json
import re
from pathlib import Path

import day_fixtures as dx
import llm_fakes as lf
import plan_fixtures as fx
import recap_fixtures as rx
import test_advice as ta
import test_recap as tr
from sleepworker import advice, planner, research, rules

REAL_DIR = Path(__file__).resolve().parents[2] / "data" / "research"
REAL = research.load_research(REAL_DIR)
E = ta.E
S = {"source": "recap", "line": "sleep"}


def f(fid):
    return {"source": "research", "finding_id": fid}


def it(category, hhmm, text, *why):
    return {"category": category, "at_local": f"{E}T{hhmm}", "text": text, "why": list(why)}


def real_ctx():
    return dataclasses.replace(ta.ctx(), research=REAL)


def failed(item, c):
    out = advice.check_item(item, c)
    assert out["result"] in ("passed", "failed"), out
    return out["failed"]


# G1 ---------------------------------------------------------------------------

G1A = it("nap", "13:00", "After your short night, take a 10 to 20 minute nap and keep it under 30 minutes.",
         S, f("F055"))

G1 = [
    (G1A, []),
    (it("nap", "13:00", "Take a 15 minute nap after lunch.", S, f("F055")), ["advice_numbers"]),
    (it("nap", "13:00", "You slept 70 minutes less than usual, so take a short nap after lunch.", S, f("F055")),
     ["advice_numbers"]),
    (it("light", "07:45", "Get 15 to 30 minutes of outdoor light soon after waking.", S, f("F116")),
     ["advice_numbers"]),
    (it("caffeine", "07:45", "Have your coffee early; your last should be about 9 hours before bed.", S, f("F005")),
     []),
    (it("caffeine", "14:35", "Make today's last coffee by 14:35, about 107 mg.", f("F005")), []),
    (it("nap", "13:00", "Take a 20 minute nap after lunch to make up for the short night.", S, f("F055")), []),
    (it("caffeine", "07:45", "Have your coffee early and keep any nap under 30 minutes.", f("F005")),
     ["advice_numbers"]),
    (it("caffeine", "07:45", "Take any pre-workout caffeine at least 13.2 hours before bed.", f("F006")),
     ["advice_numbers"]),
    (it("light", "07:45", "Get outside into daylight soon after you wake.", S, f("F118")), []),
]


def test_g1_numbers_from_the_suggested_action():
    c = real_ctx()
    got = [failed(item, c) for item, _ in G1]
    assert got == [want for _, want in G1], got
    assert sum(x == [] for x in got) == 5


# G2 ---------------------------------------------------------------------------


def citable():
    rows = REAL[REAL["recommendation"].notna() & ~REAL["factor"].isin(advice.BLOCKED_FACTORS)]
    return [r for r in rows.itertuples() if str(r.recommendation).strip()]


def test_g2_every_citable_suggested_action_passes_numbers():
    rows = citable()
    assert len(rows) == 76  # else: a plan defect, re-grade (plans/advice-numbers.md G2)
    c = real_ctx()
    got = [failed(it("light", "07:45", r.recommendation, f(r.finding_id)), c) for r in rows]
    assert sum("advice_numbers" in x for x in got) == 0, [
        (r.finding_id, x) for r, x in zip(rows, got) if "advice_numbers" in x]
    assert sum("advice_shape" in x or "advice_cites" in x for x in got) == 0

    padded = [failed(it("light", "07:45", r.recommendation + " Do it 997 times.", f(r.finding_id)), c) for r in rows]
    assert sum("advice_numbers" in x for x in padded) == 76


# G3 ---------------------------------------------------------------------------

G3A = it("caffeine", "13:30", "Have your last coffee at 13:30.", f("F005"))

G3 = [
    (G3A, ["advice_caffeine_time"]),
    (it("caffeine", "14:35", "Last coffee by 14:35.", f("F005")), []),
    (ta.GOOD_2, []),
    (it("caffeine", "09:00", "Have a coffee at 09:00, before your 09:30 meeting.",
        {"source": "recap", "line": "busy_today"}, f("F005")), ["advice_caffeine_time"]),
    (it("light", "07:45", "Step outside at 07:45.", S), []),
    (it("caffeine", "08:00", "Make today's last coffee by 14:35.", f("F005")), ["advice_deadline"]),
]


def test_g3_one_caffeine_time():
    c = ta.ctx()  # fixture research
    got = [failed(item, c) for item, _ in G3]
    assert got == [want for _, want in G3], got


# G4 ---------------------------------------------------------------------------

# A literal copy, as test_recap.DEADLINE_RULE: the gate never imports the new name.
CAFFEINE_TIME_RULE = "- A `caffeine` item's `text` names its own `at_local` time only if that time is `caffeine_cutoff_local`."


def rules_part(text):
    return text.split("## Rules for the answer", 1)[1]


def test_g4_prompt_8():
    assert planner.PROMPT_VERSION == "prompt-9"
    calm = rx.lines(night_rows=rx.rows(**tr.CALM), rating_rows=[fx.rating(rx.EVENING, 4)])
    full = tr.build()[0]
    for text in (full, tr.build_with(calm), tr.build_with([])):
        assert text.count(CAFFEINE_TIME_RULE) == 1
        assert tr.DEADLINE_RULE + "\n" + CAFFEINE_TIME_RULE in text
        assert text.count("a finding's own numbers") == 0
        assert text.count("Suggested action\" line of a finding it cites") == 1
    assert sum(line.startswith("- ") for line in rules_part(full).splitlines()) == 15  # prompt-8: 14; prompt-9 adds BUSY_CUTOFF_RULE (plans/advice-time-fixes.md)


# G5 ---------------------------------------------------------------------------

_CLOCK = re.compile(r"\b\d{1,2}:\d{2}\b")
_NUM = re.compile(r"\d+(?:\.\d+)?")


def numbers(text):
    return {float(x) for x in _NUM.findall(_CLOCK.sub(" ", text))}


def test_g5_flow_keeps_the_worst_line_answer():
    r = rules.load_rules(fx.RULES_2, REAL)
    answer = json.dumps(dict(rx.code_plan(), advice=[G1A, ta.GOOD_2, G3A]))
    out = planner.make_plan(lf.FakePlanner(answer), prompt_text="(prompt)", night=rx.NIGHT, tz=rx.TZ,
                            plan_time=dx.plan_time(), facts=rx.make_facts(), rules=r, research=REAL,
                            recap=rx.lines(), busy=rx.blocks())
    e = out["plan"]["engine"]
    # Precondition, true before the work: the plan itself is the LLM's under the real list.
    assert e["kind"] == "llm" and e["fallback_reason"] is None, e

    assert [x["failed"] for x in e["advice_checks"]] == [[], [], ["advice_caffeine_time"]], e["advice_checks"]
    kept = out["plan"]["advice"]
    assert [a["category"] for a in kept] == ["nap", "caffeine"]
    assert e["advice_answered_worst"] is True
    assert e["prompt_version"] == "prompt-9"
    assert out["engine_version"] == "llm-fake-prompt-9"

    nap = kept[0]
    f055 = REAL.set_index("finding_id")["recommendation"]["F055"]
    assert [w["text"] for w in nap["why"]] == [rx.text_of(rx.lines(), "sleep")["text"], f055]
    assert numbers(nap["text"]) == {10.0, 20.0, 30.0}
    assert numbers(nap["text"]) <= set().union(*(numbers(w["text"]) for w in nap["why"]))
    assert set(out["log"]) == {"model_stop_reason", "reasons_dropped", "advice_answered_worst"}
