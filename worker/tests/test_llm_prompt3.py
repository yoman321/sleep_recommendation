"""Gates Q1 to Q6 and Q9 (plans/llm-prompt-3.md): prompt-3's "## Rules for the answer".

The names on each line are read from the built prompt and compared with what
the checks accept (checks._reasons_cited, rules.value("banned_words"),
tips.TIP_BLOCKED_FACTORS). Q7, Q8 and guard G-timeout are in test_llm_claude.py.
"""

import copy
import datetime as dt
import re
from pathlib import Path

import plan_fixtures as fx
from sleepworker import checks, facts, planner, prompt, rule_plan, tips
from test_llm_tips import SHAPE_TIPS, TASK_TIPS, squash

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
WORDS_LEAD = ("- Never use these words in `explanation`, in a reason's `text` or in a tip's `text`, even where a "
              "research finding uses them:")
TIP_LEAD = "- A tip cites only a finding that has a \"Suggested action\" line and whose factor is not"
TIP_AFTER = ("Its `text` has no number except a `value` from its own evidence. Evidence cells are never empty, "
             "and a `True` or `False` cell is cited as JSON `true` or `false`.")


def rested(n):
    """n nights rated rested (5), on the n nights just before the night."""
    return [fx.rating(fx.NIGHT - dt.timedelta(days=1 + i), 5) for i in range(n)]


def case(ratings=()):
    """The fixed example's prompt, with its facts, rules and research."""
    df, r = fx.load()
    rows = fx.nights_rows()
    f = facts.compute_facts(rows, list(ratings), fx.NIGHT, r)
    text = prompt.build_prompt(night=fx.NIGHT, tz=fx.TZ, plan_time=fx.plan_time(), facts=f, nights_rows=rows,
                               research=df, legend=prompt.load_legend(SPEC), rules=r)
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
    assert planner.PROMPT_VERSION == "prompt-5"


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
    tip_rest = after_lead(text, TIP_LEAD)
    assert list_part(tip_rest) + ". " + TIP_AFTER == tip_rest

    assert squash(TASK_TIPS) in squash(text.split("## Tonight's facts", 1)[0])
    assert squash(SHAPE_TIPS) in squash(text.split("## Answer shape", 1)[1])
    assert prompt.TASK in text
    assert prompt.OUTPUT_SHAPE in text


# Q9 ---------------------------------------------------------------------------


def test_q9_tip_line():
    text, _, _, _ = case()
    rest = after_lead(text, TIP_LEAD)
    names = ticked(list_part(rest))
    assert set(names) == tips.TIP_BLOCKED_FACTORS, names
    assert rest.split(".", 1)[1].strip() == TIP_AFTER
