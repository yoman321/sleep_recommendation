"""The 9 checks every plan must pass before it is stored, LLM or rule plan. Pure.

They run in a fixed order. A check that needs a value an earlier check
rejected is `not_run`, not failed (plans/sleep-plan.md, "Checks"). Times are
wall-clock local times in users.timezone.
"""

import datetime as dt
import math
import re
from dataclasses import dataclass

from . import facts, rule_plan, zones

NAMES = ["shape", "night_matches", "times_valid", "times_in_order", "times_in_bounds", "reasons_cited",
         "explanation_matches", "wording", "times_within_rules"]
TIME_KEYS = [k for k, _ in rule_plan.TIME_KEYS]
REQUIRED = {
    "night": str, "evening_of": str, "timezone": str,
    **{k: str for k in TIME_KEYS},
    "sleep_need_hours": (int, float), "reasons": list, "warnings": list, "explanation": str,
}
REASON_KEYS = {
    "research": {"about", "source", "text", "finding_id"},
    "your_nights": {"about", "source", "text", "fact", "value"},
    "rule": {"about", "source", "text", "rule"},
}
_TIME = re.compile(r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$")
_CLOCK = re.compile(r"\b(\d{1,2}):(\d{2})\b")
_NUMBER = re.compile(r"\d+(?:\.\d+)?")
_FINDING_ID = re.compile(r"\bF\d+\b")
# Read in reason texts. Not "one": far more often a pronoun ("one of your nights").
NUMBER_WORDS = dict(zip(
    "two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen "
    "eighteen nineteen twenty thirty forty fifty sixty seventy eighty ninety".split(),
    [*range(2, 21), *range(30, 100, 10)]))
_NUMBER_WORD = re.compile(r"\b(" + "|".join(NUMBER_WORDS) + r")\b", re.IGNORECASE)


@dataclass(frozen=True)
class Context:
    night: dt.date  # the target night
    tz: str  # users.timezone
    plan_time: dt.datetime
    facts: dict
    rules: object
    research: object  # DataFrame of findings


def run_checks(p, ctx: Context) -> list[dict]:
    out = {}

    def run(name, fn, needs=()):
        if any(out[n] != "passed" for n in needs):
            out[name] = "not_run"
        else:
            out[name] = "passed" if fn(p, ctx) else "failed"

    run("shape", _shape)
    run("night_matches", _night_matches, ("shape",))
    run("times_valid", _times_valid, ("shape",))
    run("times_in_order", _times_in_order, ("shape", "times_valid"))
    run("times_in_bounds", _times_in_bounds, ("shape", "times_valid"))
    run("reasons_cited", _reasons_cited, ("shape",))
    run("explanation_matches", _explanation_matches, ("shape",))
    run("wording", _wording, ("shape",))
    run("times_within_rules", _times_within_rules,
        ("shape", "times_valid", "night_matches", "times_in_order", "times_in_bounds"))
    return [{"name": n, "result": out[n]} for n in NAMES]


def all_passed(results) -> bool:
    return all(r["result"] == "passed" for r in results)


def _shape(p, ctx) -> bool:
    if not isinstance(p, dict) or set(p) != set(REQUIRED):
        return False
    for k, typ in REQUIRED.items():
        if not isinstance(p[k], typ) or isinstance(p[k], bool):
            return False
    if not all(isinstance(w, str) for w in p["warnings"]):
        return False
    for r in p["reasons"]:
        if not isinstance(r, dict) or r.get("source") not in REASON_KEYS or set(r) != REASON_KEYS[r["source"]]:
            return False
        for k, v in r.items():
            ok = isinstance(v, (int, float)) and not isinstance(v, bool) if k == "value" else isinstance(v, str)
            if not ok:
                return False
    return True


def _date(s):
    try:
        return dt.date.fromisoformat(s)
    except ValueError:
        return None


def _wall(s) -> dt.datetime:
    return dt.datetime.strptime(s, "%Y-%m-%dT%H:%M")


def _night_matches(p, ctx) -> bool:
    night, evening = _date(p["night"]), _date(p["evening_of"])
    return night == ctx.night and evening is not None and evening == night - dt.timedelta(days=1)


def _times_valid(p, ctx) -> bool:
    z = zones.zone(ctx.tz)
    for k in TIME_KEYS:
        if not _TIME.match(p[k]):
            return False
        try:
            wall = _wall(p[k])
        except ValueError:
            return False
        # A time in a spring-forward gap does not survive the round trip.
        back = wall.replace(tzinfo=z).astimezone(dt.UTC).astimezone(z).replace(tzinfo=None)
        if back != wall:
            return False
    return True


def _times_in_order(p, ctx) -> bool:
    t = {k: _wall(p[k]) for k in TIME_KEYS}
    bed = t["bedtime_target_local"]
    return (t["caffeine_cutoff_local"] < bed and t["workout_cutoff_local"] < bed
            and t["wind_down_start_local"] < bed < t["wake_time_local"])


def _times_in_bounds(p, ctx) -> bool:
    night, evening = _date(p["night"]), _date(p["evening_of"])
    if night is None or evening is None:
        return False
    bed, wake = _wall(p["bedtime_target_local"]), _wall(p["wake_time_local"])
    if bed < dt.datetime.combine(evening, dt.time(19, 0)) or bed > dt.datetime.combine(night, dt.time(4, 0)):
        return False
    in_bed = wake - bed
    return dt.timedelta(hours=4) <= in_bed <= dt.timedelta(hours=12) and wake.date() == night


def _reasons_cited(p, ctx) -> bool:
    ids = set(ctx.research["finding_id"])
    for r in p["reasons"]:
        if r["source"] == "research" and r["finding_id"] not in ids:
            return False
        if r["source"] == "your_nights" and (r["fact"] not in ctx.facts or ctx.facts[r["fact"]] is None
                                             or float(r["value"]) != float(ctx.facts[r["fact"]])):
            return False
        if r["source"] == "rule" and (r["rule"] not in ctx.rules.knobs or not ctx.rules.is_user_choice(r["rule"])):
            return False
    return True


def _explanation_matches(p, ctx) -> bool:
    text = p["explanation"]
    plan_clocks = {p[k][11:16] for k in TIME_KEYS}
    for h, m in _CLOCK.findall(text):
        if f"{int(h):02d}:{m}" not in plan_clocks:
            return False
    rest = _CLOCK.sub(" ", text)
    allowed = {float(p["sleep_need_hours"])}
    by_id = ctx.research.set_index("finding_id")
    for r in p["reasons"]:
        if r["source"] == "your_nights":
            allowed.add(float(r["value"]))
        if r["source"] == "research" and r["finding_id"] in by_id.index:
            for c in ("param_low", "param_high"):
                v = by_id.loc[r["finding_id"], c]
                if v is not None and not (isinstance(v, float) and math.isnan(v)):
                    allowed.add(float(v))
    return all(float(n) in allowed for n in _NUMBER.findall(rest))


def check_reason(reason, p, ctx: Context) -> str:
    """Numbers in one reason's text (plans/reason-text-check.md). Not one of the 9 checks.

    Called only on a plan that passed all 9. `passed`, `failed`, or `not_checked`
    for a research reason (its text paraphrases free research text)."""
    source = reason["source"]
    if source not in ("rule", "your_nights"):
        return "not_checked"
    clocks = {p[k][11:16] for k in TIME_KEYS}
    if source == "rule":
        allowed = _rule_numbers(reason["rule"], ctx.rules)
    else:
        # The usual wake, and the calendar's first commitment and the wake it sets (plans/day-plan.md).
        for key in ("usual_wake_minutes_after_6pm", "first_commitment_minutes_after_6pm",
                    "target_wake_minutes_after_6pm"):
            if ctx.facts.get(key) is not None:
                clocks.add(rule_plan.local_time(ctx.night, ctx.facts[key])[11:16])
        v = float(reason["value"])
        allowed = {v, float(f"{v:.0f}"), float(p["sleep_need_hours"]), float(facts.WINDOW_DAYS)}
        allowed |= {float(x) for x in ctx.facts.values()
                    if isinstance(x, (int, float)) and not isinstance(x, bool)}  # a non-number fact allows nothing
    text = reason["text"]
    if any(f"{int(h):02d}:{m}" not in clocks for h, m in _CLOCK.findall(text)):
        return "failed"
    rest = _FINDING_ID.sub(" ", _CLOCK.sub(" ", text))
    found = [float(n) for n in _NUMBER.findall(rest)]
    found += [float(NUMBER_WORDS[w.lower()]) for w in _NUMBER_WORD.findall(rest)]
    return "passed" if all(n in allowed for n in found) else "failed"


def _rule_numbers(name, rules) -> set:
    v = rules.value(name)
    if isinstance(v, bool) or not isinstance(v, (int, float)):
        return set()  # banned_words: a list, so no number is its value
    out = {float(v)}
    if "_minutes" in name:
        out.add(v / 60)
    if "_hours" in name:
        out.add(v * 60.0)
    return out


def _wording(p, ctx) -> bool:
    texts = [p["explanation"]] + [r["text"] for r in p["reasons"]]
    for w in ctx.rules.value("banned_words"):
        pat = re.compile(r"\b" + re.escape(w) + r"\b", re.IGNORECASE)
        if any(pat.search(t) for t in texts):
            return False
    return True


def _times_within_rules(p, ctx) -> bool:
    r = ctx.rules
    t = {k: _wall(p[k]) for k in TIME_KEYS}
    bed, wake = t["bedtime_target_local"], t["wake_time_local"]
    if t["caffeine_cutoff_local"] > bed - dt.timedelta(hours=r.value("llm_min_caffeine_hours_before_bedtime")):
        return False
    if t["workout_cutoff_local"] > bed - dt.timedelta(hours=r.value("llm_min_workout_hours_before_bedtime")):
        return False
    if wake - bed < dt.timedelta(hours=r.value("llm_min_hours_bedtime_to_wake")):
        return False
    usual = ctx.facts.get("usual_wake_minutes_after_6pm")
    if usual is None:
        return False
    # The band is round the calendar's target wake; when the calendar moved it earlier,
    # the wake may not be after it, so no plan wakes you after get-ready time (plans/day-plan.md, Q6).
    target = ctx.facts.get("target_wake_minutes_after_6pm")
    target = usual if target is None else target
    target_wake = _wall(rule_plan.local_time(ctx.night - dt.timedelta(days=1), target))
    if abs(wake - target_wake) > dt.timedelta(minutes=r.value("llm_max_wake_shift_minutes")):
        return False
    if target < usual and wake > target_wake:
        return False
    if p["timezone"] != ctx.tz:
        return False
    return sorted(p["warnings"]) == sorted(rule_plan.warnings_for(p, ctx.tz, ctx.plan_time))
