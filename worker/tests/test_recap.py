"""Gates G1 and G2 (plans/recap-advice.md): the recap, and prompt-6 that sends it in place of the nights table."""

import datetime as dt

import day_fixtures as dx
import plan_fixtures as fx
import recap_fixtures as rx
from sleepworker import planner, prompt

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
                   "citable": False}
    assert " 0 " not in got["text"] and not got["text"].endswith(" 0")

    naps = rx.text_of(rx.lines(night_rows=rx.rows(nap_count=None)), "naps")
    assert naps["citable"] is False and "0" not in naps["text"], naps

    empty = rx.lines(rating_rows=[], intake_rows=[], busy=[])
    for key, text in (("rested", "rested: not logged"), ("caffeine", "caffeine: not logged"),
                      ("alcohol", "alcohol: not logged"), ("busy_today", "busy_today: none")):
        assert rx.text_of(empty, key) == {"key": key, "text": text, "citable": False}, key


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
    assert planner.PROMPT_VERSION == "prompt-6"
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
