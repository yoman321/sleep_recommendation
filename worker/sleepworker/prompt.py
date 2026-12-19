"""The prompt for an LLM planner: plain text (plans/sleep-plan.md, "Prompt"; prompt-6, plans/recap-advice.md).

Never in it: user id, row ids, name, tokens, raw documents, sample values, a
nights table, another night's date, a block title or a log note. What the
model learns about the person is tonight's facts and the recap's 16 lines.
"""

import datetime as dt
import re
from pathlib import Path

import pandas as pd

from . import advice, day_plan, rule_plan
from . import recap as recap_mod  # `recap` is a parameter name here

RECAP_HEADER = "## Yesterday and last night"
# The recap's lines far from usual, named after it (plans/advice-fixes.md, Design 1).
WORST_LEAD = "Biggest changes from usual, worst first: "
WORST_NONE = "Biggest changes from usual: none."
WORST_RULE = ("- One advice item answers `{first}`, the biggest change: it cites that line in its `why` and says what "
              "to do today about it, such as daylight soon after waking or a short nap early in the afternoon.")
# Exactly what advice._at_deadline checks, no wider (Design 3, A9).
DEADLINE_RULE = ("- If an advice item's `text` names the time of `caffeine_cutoff_local` or `workout_cutoff_local`, "
                 "its `at_local` is that time.")
# Exactly what advice._one_caffeine_time checks (plans/advice-numbers.md, Design 2).
CAFFEINE_TIME_RULE = ("- A `caffeine` item's `text` names its own `at_local` time only if that time is "
                      "`caffeine_cutoff_local`.")
# Exactly what advice._at_own_cutoff lets past advice_free (plans/advice-time-fixes.md, Design 2).
BUSY_CUTOFF_RULE = ("- A `caffeine` item at `caffeine_cutoff_local` whose `text` names that time, or an `exercise` "
                    "item at `workout_cutoff_local` whose `text` names that time, may be inside a time on the "
                    "`busy_today` line.")
RECAP_INTRO = ("What happened yesterday and last night, each next to this person's usual (the median of their "
               "last 28 days). Cite a line by its key, the word before the colon. A line that says `not recorded`, "
               "`not logged` or `none` has nothing to cite.")

TASK = """# Task

Propose tonight's sleep plan for one person: when to be in bed, when to start winding down, the last time for
caffeine and the last time to finish a hard workout, with a short explanation. This is for wellness, not
medicine: no diagnosis, no medical advice. Give a reason for every time, and cite a research finding id or one
of the person's facts below for every reason. Answer with JSON in the shape at the end, and nothing else.

Also give up to 5 things to do today, from now until bedtime, so the person sleeps better tonight. Base them on
what happened yesterday and last night. Each one picks a category, a local time today, one plain sentence, and 1
to 3 reasons: a line of "Yesterday and last night" by its key, or a research finding id. Skip an item rather than
guess. Do not advise about referral, the ring's accuracy, shift work or jet lag."""

OUTPUT_SHAPE = """## Answer shape (JSON object, these keys only)

- `night`: the night's date (the wake date), `YYYY-MM-DD`.
- `evening_of`: the evening before, `YYYY-MM-DD`.
- `timezone`: the person's time zone, as given above.
- `wake_time_local`, `bedtime_target_local`, `wind_down_start_local`, `caffeine_cutoff_local`, `workout_cutoff_local`: local times, `YYYY-MM-DDTHH:MM`.
- `sleep_need_hours`: hours of sleep the plan aims for, a number.
- `reasons`: a list of objects, each with `about` (one of the keys above), `source` (`research`, `your_nights` or `rule`), `text` (one plain sentence), and `finding_id` (research), `fact` and `value` (your_nights, the exact value given), or `rule` (rule).
- `warnings`: a list, any of `caffeine_cutoff_already_passed`, `workout_cutoff_already_passed`, `wind_down_already_passed`, `bedtime_already_passed`.
- `explanation`: two to four plain sentences. Every clock time and number in it must appear in the plan.
- `advice`: a list of 0 to 5 objects, each with `category` (one of `caffeine`, `exercise`, `nap`, `light`, `meal`, `alcohol`, `screens`, `wind_down`), `at_local` (a local time today, `YYYY-MM-DDTHH:MM`), `text` (one plain sentence) and `why` (a list of 1 to 3 objects: `{"source": "recap", "line": <a line key>}` or `{"source": "research", "finding_id": <an id>}`)."""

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


def build_prompt(*, night: dt.date, tz: str, plan_time: dt.datetime, facts: dict, recap, research, rules) -> str:
    """recap: recap.build_recap's lines, sent in place of the nights table (plans/recap-advice.md, Design 2)."""
    evening = night - dt.timedelta(days=1)
    local_now = plan_time.astimezone(rule_plan.zones.zone(tz)).strftime("%Y-%m-%dT%H:%M")
    fact_lines = [f"- evening_of: {evening.isoformat()}", f"- night: {night.isoformat()}",
                  f"- timezone: {tz}", f"- plan made at (local): {local_now}"]
    fact_lines += [f"- {k}: {'null' if v is None else v}" for k, v in facts.items()]
    recap_lines = "\n".join(f"- {x['text']}" for x in recap) or "(none)"
    worst = recap_mod.worst(recap)
    worst_line = WORST_LEAD + _ticked(worst) + "." if worst else WORST_NONE

    findings = "\n\n".join(_finding_text(r) for r in research.itertuples())
    return "\n\n".join([
        TASK,
        "## Tonight's facts\n\n" + "\n".join(fact_lines),
        RECAP_HEADER + "\n\n" + RECAP_INTRO + "\n\n" + recap_lines + "\n\n" + worst_line,
        "## Research findings\n\n" + findings,
        OUTPUT_SHAPE,
        answer_rules(facts, rules, recap, evening),
    ]) + "\n"


def answer_rules(facts: dict, rules, recap=(), evening: dt.date | None = None) -> str:
    """The last section: exactly what the checks accept (plans/llm-prompt-3.md; rule values and the
    reason-text line from plans/reason-text-check.md, prompt-4; the advice lines from plans/recap-advice.md)."""
    fact_names = [k for k, v in facts.items() if v is not None]
    rule_names = [k for k in rules.knobs if rules.is_user_choice(k) and k != "banned_words"]
    blocked = [f"`{x}`" for x in sorted(advice.BLOCKED_FACTORS)]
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
        "- Never use these words in `explanation`, in a reason's `text` or in an advice item's `text`, even "
        f"where a research finding uses them: {_ticked(rules.value('banned_words'))}.",
        *_advice_rules(facts, recap, evening),
        "- An advice item cites only a finding that has a \"Suggested action\" line and whose factor is not "
        f"{', '.join(blocked[:-1])} or {blocked[-1]}. It cites only a recap line that says what happened, not "
        "`not recorded`, `not logged` or `none`. Its `text` has no clock time but its own, one of the plan's five "
        "times, or one in a line it cites. Every other number in its `text`, in digits or words (\"two\"), is "
        "written in a recap line it cites or in the \"Suggested action\" line of a finding it cites: copy it as "
        "written there, and never work one out (a difference, a sum, a rounded value) or pick one between two "
        "numbers given there.",
    ]
    return RULES_HEADER + "\n\n" + RULES_OPENING + "\n\n" + "\n".join(lines)


def _wake_rule(facts: dict, rules) -> list[str]:
    """What checks._times_within_rules accepts for the wake (plans/day-plan.md, Q6; build review 1)."""
    if facts.get("target_wake_minutes_after_6pm") is None:
        return []
    return [f"- `wake_time_local` is at most {rules.value('llm_max_wake_shift_minutes')} minutes from the target "
            "wake, `target_wake_minutes_after_6pm` minutes after 18:00 on `evening_of`. When the target wake is "
            "earlier than `usual_wake_minutes_after_6pm`, `wake_time_local` is no later than the target wake."]


def _advice_rules(facts: dict, recap, evening) -> list[str]:
    """What advice.check_item accepts for an item's time and reasons (plans/recap-advice.md, Design 3;
    plans/advice-numbers.md for the caffeine line; plans/advice-time-fixes.md for the busy cutoff line)."""
    keys = [x["key"] for x in recap if x["citable"]]
    lines = [f"- An advice item's `category` is one of: {_ticked(advice.CATEGORIES)}. At most {advice.MAX_ADVICE} "
             "items, no two with the same `category` and `at_local`."]
    if evening is not None and facts.get("usual_wake_minutes_after_6pm") is not None:
        wake = day_plan.wake_today(facts, evening).strftime("%H:%M")
        lines.append(f"- An advice item's `at_local` is on `evening_of`, no earlier than today's wake ({wake}) or "
                     "the time the plan is made, and before `bedtime_target_local`; not inside a time on the "
                     "`busy_today` line. A `caffeine` item is no later than `caffeine_cutoff_local`, an `exercise` "
                     "item no later than `workout_cutoff_local`.")
    lines.append(f"- A recap line an advice item may cite is one of: {_ticked(keys) if keys else '(none)'}.")
    worst = recap_mod.worst(recap)
    if worst:
        lines.append(WORST_RULE.format(first=worst[0]))
    lines.append(DEADLINE_RULE)
    lines.append(CAFFEINE_TIME_RULE)
    lines.append(BUSY_CUTOFF_RULE)
    return lines


def _ticked(names) -> str:
    return ", ".join(f"`{n}`" for n in names)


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
