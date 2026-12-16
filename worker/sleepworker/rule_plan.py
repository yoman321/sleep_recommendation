"""The rule plan: Layer 1 of the architecture doc, from personal facts and the rules file. Pure.

Positions are minutes after 6 pm local on the evening before the night,
wall clock in users.timezone (a daylight-saving night can be off by the jump;
plans/sleep-plan.md B9). Same facts, rules and plan time give the same plan.
"""

import datetime as dt
import math

from . import template, zones

TIME_KEYS = [  # local key, utc key
    ("wake_time_local", "wake_time_utc"),
    ("bedtime_target_local", "bedtime_target_utc"),
    ("wind_down_start_local", "wind_down_start_utc"),
    ("caffeine_cutoff_local", "caffeine_cutoff_utc"),
    ("workout_cutoff_local", "workout_cutoff_utc"),
]
WARNINGS = [  # warning, the time it is about (checked in this order)
    ("caffeine_cutoff_already_passed", "caffeine_cutoff_local"),
    ("workout_cutoff_already_passed", "workout_cutoff_local"),
    ("wind_down_already_passed", "wind_down_start_local"),
    ("bedtime_already_passed", "bedtime_target_local"),
]


def make_rule_plan(facts: dict, rules, research, *, tz: str, night: dt.date, plan_time: dt.datetime) -> dict:
    """Returns {"proposal": the plan object without engine and *_utc keys, "confidence"}."""
    evening = night - dt.timedelta(days=1)
    personal = facts["personal_sleep_need_hours"]
    need = personal if personal is not None else float(rules.value("sleep_need_default_hours"))
    # The calendar's wake when it set one (plans/day-plan.md, Design 2), else the usual wake.
    target = facts.get("target_wake_minutes_after_6pm")
    wake = target if target is not None else facts["usual_wake_minutes_after_6pm"]
    latency = facts["usual_minutes_to_fall_asleep"]
    bed = _floor5(wake - need * 60 - latency)
    pos = {
        "wake_time_local": wake,
        "bedtime_target_local": bed,
        "wind_down_start_local": bed - rules.value("wind_down_minutes_before_bedtime"),
        "caffeine_cutoff_local": bed - rules.value("caffeine_cutoff_hours_before_bedtime") * 60,
        "workout_cutoff_local": bed - rules.value("workout_cutoff_hours_before_bedtime") * 60,
    }
    plan = {"night": night.isoformat(), "evening_of": evening.isoformat(), "timezone": tz}
    for key, _ in TIME_KEYS:
        plan[key] = local_time(evening, pos[key])
    plan["sleep_need_hours"] = need
    plan["reasons"] = _reasons(facts, research, personal is not None)
    plan["warnings"] = warnings_for(plan, tz, plan_time)
    plan["explanation"] = template.explain(plan)
    confidence = "moderate" if personal is not None and facts["usable_nights_last_28_days"] >= 14 else "low"
    return {"proposal": plan, "confidence": confidence}


def local_time(evening: dt.date, minutes_after_6pm: float) -> str:
    """18:00 on the evening plus that many wall-clock minutes, floored to the minute."""
    t = dt.datetime.combine(evening, dt.time(18, 0)) + dt.timedelta(minutes=math.floor(round(minutes_after_6pm, 6)))
    return t.strftime("%Y-%m-%dT%H:%M")


def instant(local: str, tz: str) -> dt.datetime:
    return dt.datetime.strptime(local, "%Y-%m-%dT%H:%M").replace(tzinfo=zones.zone(tz))


def utc_times(plan: dict) -> dict:
    """The *_utc twin of each local time: the same instant, RFC 3339 with Z."""
    return {u: instant(plan[k], plan["timezone"]).astimezone(dt.UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
            for k, u in TIME_KEYS}


def warnings_for(plan: dict, tz: str, plan_time: dt.datetime) -> list[str]:
    return [w for w, key in WARNINGS if instant(plan[key], tz) < plan_time]


def _reasons(facts, research, personal_need: bool) -> list[dict]:
    rec = research.set_index("finding_id")["recommendation"]

    def found(about, fid):
        return {"about": about, "source": "research", "finding_id": fid, "text": rec[fid]}

    wake = facts["usual_wake_minutes_after_6pm"]
    clock = _clock(wake)
    out = [{
        "about": "wake_time_local", "source": "your_nights", "fact": "usual_wake_minutes_after_6pm", "value": wake,
        "text": f"Your usual wake time over {facts['usable_nights_last_28_days']} usable nights "
                f"in the last 28 days is {clock}.",
    }]
    first, target = facts.get("first_commitment_minutes_after_6pm"), facts.get("target_wake_minutes_after_6pm")
    if first is not None and target is not None and target < wake:
        out.append({
            "about": "wake_time_local", "source": "your_nights", "fact": "first_commitment_minutes_after_6pm",
            "value": first,
            "text": f"Your first commitment tomorrow starts at {_clock(first)}, so your wake time moves to "
                    f"{_clock(target)}.",
        })
    if personal_need:
        out.append({
            "about": "sleep_need_hours", "source": "your_nights", "fact": "personal_sleep_need_hours",
            "value": facts["personal_sleep_need_hours"],
            "text": f"On the {facts['rested_nights_count']} nights you rated rested, "
                    f"you slept a median of {facts['personal_sleep_need_hours']:.1f} hours.",
        })
    else:
        out.append(found("sleep_need_hours", "F042"))
    out.append({
        "about": "bedtime_target_local", "source": "your_nights", "fact": "usual_minutes_to_fall_asleep",
        "value": facts["usual_minutes_to_fall_asleep"],
        "text": f"You usually take about {facts['usual_minutes_to_fall_asleep']:.0f} minutes to fall asleep.",
    })
    out.append({"about": "wind_down_start_local", "source": "rule", "rule": "wind_down_minutes_before_bedtime",
                "text": "Start winding down an hour before bed."})
    out.append(found("wind_down_start_local", "F028"))
    out.append(found("caffeine_cutoff_local", "F005"))
    out.append(found("workout_cutoff_local", "F021"))
    return out


def _clock(minutes_after_6pm: float) -> str:
    return local_time(dt.date(2000, 1, 1), minutes_after_6pm)[11:16]


def _floor5(x: float) -> float:
    return float(math.floor(round(x, 6) / 5) * 5)
