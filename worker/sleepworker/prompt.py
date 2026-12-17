"""The prompt for an LLM planner: plain text built with pandas (plans/sleep-plan.md, "Prompt").

Never in it: user id, row ids, name, tokens, raw documents, sample values.
"""

import datetime as dt
import re
from pathlib import Path

import pandas as pd

from . import nights, rule_plan, tips

NIGHTS_HEADER = "## Your recent nights (CSV, newest last)"
LEGEND_HEADER = "## What each column means"
MAX_NIGHTS = 28

TASK = """# Task

Propose tonight's sleep plan for one person: when to be in bed, when to start winding down, the last time for
caffeine and the last time to finish a hard workout, with a short explanation. This is for wellness, not
medicine: no diagnosis, no medical advice. Give a reason for every time, and cite a research finding id or one
of the person's facts below for every reason. Answer with JSON in the shape at the end, and nothing else.

Also give up to 3 tips: things the person could do differently, based on patterns in their own nights. Each tip
cites one research finding and 1 to 5 cells from the nights table as evidence (its `day`, column name and exact
value). A tip has no clock times. Skip a tip rather than guess. Do not give tips about referral, the ring's
accuracy, shift work or jet lag."""

OUTPUT_SHAPE = """## Answer shape (JSON object, these keys only)

- `night`: the night's date (the wake date), `YYYY-MM-DD`.
- `evening_of`: the evening before, `YYYY-MM-DD`.
- `timezone`: the person's time zone, as given above.
- `wake_time_local`, `bedtime_target_local`, `wind_down_start_local`, `caffeine_cutoff_local`, `workout_cutoff_local`: local times, `YYYY-MM-DDTHH:MM`.
- `sleep_need_hours`: hours of sleep the plan aims for, a number.
- `reasons`: a list of objects, each with `about` (one of the keys above), `source` (`research`, `your_nights` or `rule`), `text` (one plain sentence), and `finding_id` (research), `fact` and `value` (your_nights, the exact value given), or `rule` (rule).
- `warnings`: a list, any of `caffeine_cutoff_already_passed`, `workout_cutoff_already_passed`, `wind_down_already_passed`, `bedtime_already_passed`.
- `explanation`: two to four plain sentences. Every clock time and number in it must appear in the plan.
- `tips`: a list of 0 to 3 objects, each with `finding_id`, `text` (one plain sentence, no clock times) and `evidence` (a list of 1 to 5 objects with `day`, `column`, `value`)."""

RULES_HEADER = "## Rules for the answer"
RULES_OPENING = "These rules add to the answer shape above."
REASON_TEXT_RULE = ("- In a `rule` or `your_nights` reason's `text`, numbers count whether written as digits or "
                    "words (\"three\"). A `rule` reason's only number is its rule's value, in its own unit or turned "
                    "into hours or minutes (\"an hour\" for 60 minutes). A `your_nights` reason's numbers are values "
                    "under \"Tonight's facts\", `sleep_need_hours`, or the 28 days the facts look back. A clock time "
                    "is one of the plan's five times, and in a `your_nights` reason may also be the usual wake time, "
                    "the target wake time or the first commitment's start.")
RESEARCH_RULE = ("- A `research` reason's `finding_id` is an id exactly as written under \"Research findings\", "
                 "such as `F005`.")
EXPLANATION_RULE = ("- In `explanation`, write each clock time as one of the plan's five times, `HH:MM` on a 24-hour "
                    "clock (`22:30`, not `10:30 pm`). The only other numbers allowed are `sleep_need_hours` and the "
                    "`value` of one of your `your_nights` reasons. No dates. Write \"an hour\", not \"60 minutes\". "
                    "No finding ids in `explanation` (`F005` holds a number), and no other number, such as the 28 "
                    "days the facts look back.")


def load_legend(spec_path) -> dict:
    """Column → sentence, from the `## Flat columns` table of docs/label-spec.md."""
    out, on = {}, False
    for line in Path(spec_path).read_text().splitlines():
        if line.startswith("## "):
            on = line.strip() == "## Flat columns"
            continue
        m = re.match(r"^\|\s*`([^`]+)`\s*\|\s*(.*?)\s*\|$", line)
        if on and m:
            out[m.group(1)] = m.group(2)
    return out


def build_prompt(*, night: dt.date, tz: str, plan_time: dt.datetime, facts: dict, nights_rows=(), research,
                 legend: dict | None = None, rules, recap=()) -> str:  # recap: stub for the recap-advice gates
    legend = legend or {}
    evening = night - dt.timedelta(days=1)
    local_now = plan_time.astimezone(rule_plan.zones.zone(tz)).strftime("%Y-%m-%dT%H:%M")
    fact_lines = [f"- evening_of: {evening.isoformat()}", f"- night: {night.isoformat()}",
                  f"- timezone: {tz}", f"- plan made at (local): {local_now}"]
    fact_lines += [f"- {k}: {'null' if v is None else v}" for k, v in facts.items()]

    flat = pd.DataFrame(recent_flat(nights_rows, night))
    csv_text = flat.to_csv(index=False).strip() if len(flat) else "(no nights)"
    legend_lines = [f"- `{c}`: {legend.get(c, '')}" for c in flat.columns]

    findings = "\n\n".join(_finding_text(r) for r in research.itertuples())
    return "\n\n".join([
        TASK,
        "## Tonight's facts\n\n" + "\n".join(fact_lines),
        NIGHTS_HEADER + "\n\n" + csv_text,
        LEGEND_HEADER + "\n\n" + "\n".join(legend_lines),
        "## Research findings\n\n" + findings,
        OUTPUT_SHAPE,
        answer_rules(facts, rules),
    ]) + "\n"


def answer_rules(facts: dict, rules) -> str:
    """The last section: exactly what the checks accept (plans/llm-prompt-3.md; rule values and the
    reason-text line from plans/reason-text-check.md, prompt-4)."""
    fact_names = [k for k, v in facts.items() if v is not None]
    rule_names = [k for k in rules.knobs if rules.is_user_choice(k) and k != "banned_words"]
    blocked = [f"`{x}`" for x in sorted(tips.TIP_BLOCKED_FACTORS)]
    lines = [
        f"- A `your_nights` reason's `fact` is one of: {_ticked(fact_names)}. Its `value` is that fact's number "
        "exactly as given under \"Tonight's facts\". Nothing else is a fact: not a column of the nights table, "
        "and not `evening_of`, `night`, `timezone` or `plan made at`.",
        "- A `rule` reason's `rule` is one of: "
        + ", ".join(f"`{k}` ({rules.value(k)})" for k in rule_names) + ".",
        REASON_TEXT_RULE,
        RESEARCH_RULE,
        EXPLANATION_RULE,
        *_wake_rule(facts, rules),
        "- Never use these words in `explanation`, in a reason's `text` or in a tip's `text`, even where a "
        f"research finding uses them: {_ticked(rules.value('banned_words'))}.",
        "- A tip cites only a finding that has a \"Suggested action\" line and whose factor is not "
        f"{', '.join(blocked[:-1])} or {blocked[-1]}. Its `text` has no number except a `value` from its own "
        "evidence. Evidence cells are never empty, and a `True` or `False` cell is cited as JSON `true` or `false`.",
    ]
    return RULES_HEADER + "\n\n" + RULES_OPENING + "\n\n" + "\n".join(lines)


def _wake_rule(facts: dict, rules) -> list[str]:
    """What checks._times_within_rules accepts for the wake (plans/day-plan.md, Q6; build review 1)."""
    if facts.get("target_wake_minutes_after_6pm") is None:
        return []
    return [f"- `wake_time_local` is at most {rules.value('llm_max_wake_shift_minutes')} minutes from the target "
            "wake, `target_wake_minutes_after_6pm` minutes after 18:00 on `evening_of`. When the target wake is "
            "earlier than `usual_wake_minutes_after_6pm`, `wake_time_local` is no later than the target wake."]


def _ticked(names) -> str:
    return ", ".join(f"`{n}`" for n in names)


def recent_flat(nights_rows, night: dt.date) -> list[dict]:
    """The nights the prompt shows, flat: before `night`, oldest first, the last 28. Tips are checked against these."""
    past = sorted((n for n in nights_rows if n["day"] < night), key=lambda n: n["day"])[-MAX_NIGHTS:]
    return [nights.flatten_night(n["day"], n["labels"], n["flags"]) for n in past]


def _finding_text(r) -> str:
    """The research README's row-to-text form."""
    lines = [
        f"Finding {r.finding_id} ({r.factor}, evidence {r.evidence_level}): {r.summary}",
        f"What was done: {r.exposure}",
        f"What was measured: {r.outcome} Direction: {r.direction}.",
    ]
    if pd.notna(r.effect_size):
        ci = f" (95% interval {r.ci_low} to {r.ci_high})" if pd.notna(r.ci_low) else ""
        lines.append(f"Effect: {r.effect_size} {r.effect_unit}{ci}.")
    if pd.notna(r.recommendation):
        lines.append(f"Suggested action: {r.recommendation}")
    lines.append(f"Limits: {r.caveats}")
    lines.append(f"Source: {r.first_author} ({r.year}), {r.title}. {r.journal}. {r.study_type}.")
    return "\n".join(lines)
