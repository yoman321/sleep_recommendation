"""Gates Q1 to Q6 and Q9 (plans/llm-prompt-3.md): prompt-3's "## Rules for the answer".

The names on each line are read from the built prompt and compared with what
the checks accept (checks._reasons_cited, rules.value("banned_words"),
advice.BLOCKED_FACTORS). Q7, Q8 and guard G-timeout are in test_llm_claude.py.

Moved for plans/recap-advice.md: prompt-6 sends a recap, not the nights table, and
its last line is about advice items, not tips (Q6, Q9).
"""

import copy
import datetime as dt
import re
from pathlib import Path

import plan_fixtures as fx
from sleepworker import advice, checks, facts, planner, prompt, rule_plan

SPEC = Path(__file__).resolve().parents[2] / "docs" / "label-spec.md"

HEADER = "## Rules for the answer"
OPENING = "These rules add to the answer shape above."
FACTS_LEAD = "- A `your_nights` reason's `fact` is one of:"
FACTS_AFTER = ("Its `value` is that fact's number exactly as given under \"Tonight's facts\". Nothing else is a fact: "
               "not a column of the nights table, and not `evening_of`, `night`, `timezone` or `plan made at`.")
RULE_LEAD = "- A `rule` reason's `rule` is one of:"
RESEARCH_LINE = ("- A `research` reason's `finding_id` is an id exactly as written under \"Research findings\", "
                 "such as `F005`.")
EXPLANATION_LINE = ("- In `explanation`, write each clock time as one of the plan's five times, `HH:MM` on a 24-hour "
                    "clock (`22:30`, not `10:30 pm`). The only other numbers allowed are `sleep_need_hours` and the "
                    "`value` of one of your `your_nights` reasons. No dates. Write \"an hour\", not \"60 minutes\". "
                    "No finding ids in `explanation` (`F005` holds a number), and no other number, such as the 28 "
                    "days the facts look back.")
WORDS_LEAD = ("- Never use these words in `explanation`, in a reason's `text` or in an advice item's `text`, even "
              "where a research finding uses them:")
ADVICE_LEAD = ("- An advice item cites only a finding that has a \"Suggested action\" line and whose factor is "
               "not")
ADVICE_AFTER = ("It cites only a recap line that says what happened, not `not recorded`, `not logged` or `none`. "
                "Its `text` has no clock time but its own, one of the plan's five times, or one in a line it cites. "
                "Every other number in its `text`, in digits or words (\"two\"), is written in a recap line it cites "
                "or in the \"Suggested action\" line of a finding it cites: copy it as written there, and never work "
                "one out (a difference, a sum, a rounded value) or pick one between two numbers given there.")


def rested(n):
    """n nights rated rested (5), on the n nights just before the night."""
    return [fx.rating(fx.NIGHT - dt.timedelta(days=1 + i), 5) for i in range(n)]


def case(ratings=()):
    """The fixed example's prompt, with its facts, rules and research."""
    df, r = fx.load()
    rows = fx.nights_rows()
    f = facts.compute_facts(rows, list(ratings), fx.NIGHT, r)
    text = prompt.build_prompt(night=fx.NIGHT, tz=fx.TZ, plan_time=fx.plan_time(), facts=f, recap=[],
                               research=df, rules=r)
    return text, f, r, df


def section(text):
    assert text.count(HEADER) == 1, text.count(HEADER)
    return text.split(HEADER, 1)[1]


def after_lead(text, lead):
    """The rest of the one line in the rules section that starts with `lead`."""
    lines = [line for line in section(text).splitlines() if line.startswith(lead)]
    assert len(lines) == 1, lines
    return lines[0][len(lead):]


def ticked(s):
    return re.findall(r"`([^`]+)`", s)


def list_part(rest):
    """The list after a lead-in: up to the first `.`."""
    return rest.split(".", 1)[0]


def fact_names(text):
    return ticked(list_part(after_lead(text, FACTS_LEAD)))


def rule_names(text):
    return ticked(after_lead(text, RULE_LEAD))


def cited(p, f, r, df):
    ctx = checks.Context(night=fx.NIGHT, tz=fx.TZ, plan_time=fx.plan_time(), facts=f, rules=r, research=df)
    res = {x["name"]: x["result"] for x in checks.run_checks(p, ctx)}
    assert res["shape"] == "passed", res
    return res["reasons_cited"]


def base(f, r, df):
    return copy.deepcopy(rule_plan.make_rule_plan(f, r, df, tz=fx.TZ, night=fx.NIGHT,
                                                  plan_time=fx.plan_time())["proposal"])


# Q1 ---------------------------------------------------------------------------


def test_q1_version():
    assert planner.PROMPT_VERSION == "prompt-8"


# Q2 ---------------------------------------------------------------------------


def test_q2_facts_line():
    text, f, _, _ = case()
    assert f["personal_sleep_need_hours"] is None
    names = fact_names(text)
    want = {k for k, v in f.items() if v is not None}
    assert set(names) == want, names
    # The day-plan facts (plans/day-plan.md): target wake, today's wake, last night's sleep; no calendar here.
    assert len(want) == 7, want
    assert "first_commitment_minutes_after_6pm" not in names
    for bad in ("total_sleep_minutes", "personal_sleep_need_hours", "evening_of"):
        assert bad not in names, bad

    text, f, _, _ = case(rested(10))
    assert f["personal_sleep_need_hours"] is not None
    names = fact_names(text)
    want = {k for k, v in f.items() if v is not None}
    assert set(names) == want, names
    assert len(want) == 8 and "personal_sleep_need_hours" in want, want


# Q3 ---------------------------------------------------------------------------


def test_q3_rule_line():
    text, _, r, _ = case()
    names = rule_names(text)
    want = {k for k in r.knobs if r.is_user_choice(k)} - {"banned_words"}
    assert set(names) == want, names
    assert len(want) == 12, want  # rules-2: 4 from rules-1 plus the 8 day knobs


# Q4 ---------------------------------------------------------------------------


def test_q4_words_line():
    text, _, r, _ = case()
    words = ticked(after_lead(text, WORDS_LEAD))
    assert words == list(r.value("banned_words")), words
    assert len(words) == 13, words


# Q5 ---------------------------------------------------------------------------


def test_q5_offered_names_pass_reasons_cited():
    for ratings in ((), rested(10)):
        text, f, r, df = case(ratings)
        p0 = base(f, r, df)
        assert cited(p0, f, r, df) == "passed"

        names = fact_names(text)
        assert names
        for name in names:
            p = dict(p0, reasons=[{"about": "wake_time_local", "source": "your_nights", "text": "A fact.",
                                   "fact": name, "value": f[name]}])
            assert cited(p, f, r, df) == "passed", name

        rnames = rule_names(text)
        assert rnames
        for name in rnames:
            p = dict(p0, reasons=[{"about": "wind_down_start_local", "source": "rule", "text": "A rule.",
                                   "rule": name}])
            assert cited(p, f, r, df) == "passed", name

        # The second real call's reason: a nights-table column, not a fact.
        p = dict(p0, reasons=[{"about": "sleep_need_hours", "source": "your_nights", "text": "A column.",
                               "fact": "total_sleep_minutes", "value": 450}])
        assert cited(p, f, r, df) == "failed"
        assert "total_sleep_minutes" not in names


# Q6 ---------------------------------------------------------------------------


def test_q6_fixed_lines_and_old_text():
    text, _, _, _ = case()
    headers = [line for line in text.splitlines() if line.startswith("## ")]
    assert headers[-1] == HEADER, headers
    shape = [i for i, h in enumerate(headers) if h.startswith("## Answer shape")]
    assert len(shape) == 1 and shape[0] < len(headers) - 1, headers

    lines = [line for line in section(text).splitlines() if line.strip()]
    assert lines[0] == OPENING, lines[:2]
    assert RESEARCH_LINE in lines
    assert EXPLANATION_LINE in lines
    assert after_lead(text, FACTS_LEAD).endswith(" " + FACTS_AFTER)
    advice_rest = after_lead(text, ADVICE_LEAD)
    assert list_part(advice_rest) + ". " + ADVICE_AFTER == advice_rest
    for gone in ("`tips`", "A tip ", "a tip's"):
        assert gone not in text, gone
    assert prompt.TASK in text
    assert prompt.OUTPUT_SHAPE in text


# Q9 ---------------------------------------------------------------------------


def test_q9_advice_line():
    text, _, _, _ = case()
    rest = after_lead(text, ADVICE_LEAD)
    names = ticked(list_part(rest))
    assert set(names) == advice.BLOCKED_FACTORS and len(names) == 4, names
    assert rest.split(".", 1)[1].strip() == ADVICE_AFTER
