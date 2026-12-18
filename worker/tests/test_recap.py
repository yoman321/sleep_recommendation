"""Gates G1 and G2 (plans/recap-advice.md): the recap, and the prompt that sends it in place of the nights table.
advice-fixes G1 and G2 (plans/advice-fixes.md): the lines far from usual, and prompt-7 that names them."""

import datetime as dt
import re

import pytest

import day_fixtures as dx
import plan_fixtures as fx
import recap_fixtures as rx
from sleepworker import planner, prompt, recap

# G1 ---------------------------------------------------------------------------


def test_g1_sixteen_lines():
    got = rx.lines()
    assert [x["key"] for x in got] == rx.KEYS
    assert len(got) == 16
    assert [x["text"] for x in got] == rx.TEXTS
    assert all(x["citable"] is True for x in got), [x["key"] for x in got if not x["citable"]]
    joined = "\n".join(x["text"] for x in got)
    assert "running" not in joined and rx.REF_ID not in joined and "08:30–" not in joined


def test_g1_block_over_midnight():
    extra = dx.block(rx.EVENING, "22:00", "01:00", end_day=rx.NIGHT)
    got = rx.text_of(rx.lines(busy=rx.blocks(extra)), "busy_today")
    assert got["text"] == "busy_today: 09:30–10:00, 14:00–16:00, 22:00–24:00"


def test_g1_missing_stays_missing():
    got = rx.text_of(rx.lines(night_rows=rx.rows(total_sleep_minutes=None)), "sleep")
    assert got == {"key": "sleep", "text": "sleep: last night not recorded; usual 440 min (7 h 20 min)",
                   "citable": False, "off": False}
    assert " 0 " not in got["text"] and not got["text"].endswith(" 0")

    naps = rx.text_of(rx.lines(night_rows=rx.rows(nap_count=None)), "naps")
    assert naps["citable"] is False and "0" not in naps["text"], naps

    empty = rx.lines(rating_rows=[], intake_rows=[], busy=[])
    for key, text in (("rested", "rested: not logged"), ("caffeine", "caffeine: not logged"),
                      ("alcohol", "alcohol: not logged"), ("busy_today", "busy_today: none")):
        assert rx.text_of(empty, key) == {"key": key, "text": text, "citable": False, "off": False}, key


def test_g1_caffeine_without_amount():
    rows = rx.intake() + [rx.log("caffeine", rx.YESTERDAY, "12:00", None)]
    got = rx.text_of(rx.lines(intake_rows=rows), "caffeine")
    assert got["text"] == "caffeine: yesterday 3, last at 15:10", got


# G2 ---------------------------------------------------------------------------


def build():
    df, r = fx.load()
    night_rows = rx.rows()
    night_rows[0]["labels"]["average_hrv_ms"] = 4321.5  # an older night's value: never in the prompt
    f = rx.make_facts(night_rows)
    return prompt.build_prompt(night=rx.NIGHT, tz=rx.TZ, plan_time=dx.plan_time(), facts=f,
                               recap=rx.lines(night_rows=night_rows), research=df, rules=r), df


def test_g2_prompt_6():
    assert planner.PROMPT_VERSION == "prompt-8"
    text, df = build()
    assert text.count("## Yesterday and last night") == 1
    for line in rx.TEXTS:
        assert line in text, line
    for gone in ("## Your recent nights", "## What each column means", "`tips`"):
        assert gone not in text, gone
    for i in range(18):
        day = (rx.EVENING - dt.timedelta(days=1 + i)).isoformat()
        assert day not in text, day
    assert text.count("4321.5") == 0
    assert text.count("Finding F") == len(df)


# advice-fixes G1 (plans/advice-fixes.md): the lines far from usual, worst first ----------------

WORST = ["sleep", "rested", "efficiency", "fall_asleep", "hrv", "resting_hr"]


def worst_with(**change):
    return recap.worst(rx.lines(night_rows=rx.rows(**change)))


def readiness_rows(last):
    rows = rx.rows(oura_readiness_score=last)
    for r in rows[:-1]:
        r["labels"]["oura_readiness_score"] = 76.0
    return rows


def test_af_g1_worst_lines():
    got = rx.lines()
    assert recap.worst(got) == WORST
    for x in got:
        if x["key"] not in recap.WORST_ORDER:
            assert x.get("off") is False, x
    assert recap.WORST_ORDER == ["sleep", "rested", "readiness", "efficiency", "fall_asleep", "hrv", "resting_hr"]


@pytest.mark.parametrize("key,inside,outside", [
    ("sleep", {"total_sleep_minutes": 410.0}, {"total_sleep_minutes": 411.0}),
    ("efficiency", {"sleep_efficiency_percent": 85.0}, {"sleep_efficiency_percent": 86.0}),
    ("fall_asleep", {"minutes_to_fall_asleep": 20.0}, {"minutes_to_fall_asleep": 19.0}),
    ("hrv", {"average_hrv_ms": 38.0}, {"average_hrv_ms": 39.0}),
    ("resting_hr", {"lowest_heart_rate_bpm": 57.0}, {"lowest_heart_rate_bpm": 56.0}),
])
def test_af_g1_edges(key, inside, outside):
    assert key in worst_with(**inside)
    assert key not in worst_with(**outside)
    assert [k for k in worst_with(**outside)] == [k for k in WORST if k != key]


def test_af_g1_rested_and_readiness_edges():
    assert "rested" not in recap.worst(rx.lines(rating_rows=[fx.rating(rx.EVENING, 3)]))
    assert "rested" in recap.worst(rx.lines(rating_rows=[fx.rating(rx.EVENING, 2)]))
    assert "readiness" not in WORST  # no usual in the example
    assert recap.worst(rx.lines(night_rows=readiness_rows(66.0)))[:3] == ["sleep", "rested", "readiness"]
    assert "readiness" not in recap.worst(rx.lines(night_rows=readiness_rows(67.0)))


def test_af_g1_missing_is_never_off():
    assert "sleep" not in worst_with(total_sleep_minutes=None)
    assert "rested" not in recap.worst(rx.lines(rating_rows=[]))
    assert worst_with(total_sleep_minutes=None) == WORST[1:]


# advice-fixes G2: prompt-7 names them, and asks for the deadline -------------------------------

WORST_FIRST = ("Biggest changes from usual, worst first: `sleep`, `rested`, `efficiency`, `fall_asleep`, `hrv`, "
               "`resting_hr`.")
NONE_LINE = "Biggest changes from usual: none."
WORST_RULE = ("- One advice item answers `sleep`, the biggest change: it cites that line in its `why` and says what "
              "to do today about it, such as daylight soon after waking or a short nap early in the afternoon.")
DEADLINE_RULE = ("- If an advice item's `text` names the time of `caffeine_cutoff_local` or `workout_cutoff_local`, "
                 "its `at_local` is that time.")
CALM = dict(total_sleep_minutes=440.0, minutes_to_fall_asleep=10.0, sleep_efficiency_percent=90.0,
            average_hrv_ms=45.0, lowest_heart_rate_bpm=54.0)


def build_with(recap_lines):
    df, r = fx.load()
    return prompt.build_prompt(night=rx.NIGHT, tz=rx.TZ, plan_time=dx.plan_time(), facts=rx.make_facts(),
                               recap=recap_lines, research=df, rules=r)


def test_af_g2_prompt_7_worst_lines():
    assert planner.PROMPT_VERSION == "prompt-8"
    text, _ = build()
    assert text.count(WORST_FIRST) == 1
    assert text.count(WORST_RULE) == 1
    assert text.count(NONE_LINE) == 0
    # The worst line sits right after the recap lines.
    assert "- " + rx.TEXTS[-1] + "\n\n" + WORST_FIRST in text


def test_af_g2_none_off_and_empty_recap():
    calm = rx.lines(night_rows=rx.rows(**CALM), rating_rows=[fx.rating(rx.EVENING, 4)])
    assert recap.worst(calm) == []
    for text in (build_with(calm), build_with([])):
        assert text.count(NONE_LINE) == 1
        assert text.count("Biggest changes from usual, worst first") == 0
        assert sum(line.startswith("- One advice item answers") for line in text.splitlines()) == 0


def test_af_g2_deadline_rule():
    texts = [build()[0], build_with(rx.lines(night_rows=rx.rows(**CALM), rating_rows=[fx.rating(rx.EVENING, 4)])),
             build_with([])]
    for text in texts:
        assert text.count(DEADLINE_RULE) == 1
    assert not re.search(r"\b(by|last)\b", DEADLINE_RULE)
