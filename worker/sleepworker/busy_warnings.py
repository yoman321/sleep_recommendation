"""Code-made calendar warnings on a plan: a late block tonight, and too little
time to get ready before tomorrow's first block (plans/short-night-warning.md). Pure.

Added to the final plan, whoever proposed it, as `late_busy` and `early_start`,
not in `warnings`: the model writes those, and the checks hold them to the
plan's own times. Only a block's start and end are read (busy_blocks invariant).
Plan times never move; these only say what the calendar costs.
"""

import datetime as dt

from . import rule_plan, zones


def late_busy(plan, busy, tz, rules) -> dict | None:
    """The last block tonight, when it ends after the plan's wind-down or bedtime."""
    z = zones.zone(tz)
    knob = "calendar_morning_start_minutes_after_midnight"
    # The day runs 04:00 to 04:00, as read_day_inputs reads it, cut at the wake:
    # an all-day or all-night block is not a late meeting, and one from the wake on is the morning.
    lo = _at(dt.date.fromisoformat(plan["evening_of"]), rules.value(knob), z)
    hi = _at(dt.date.fromisoformat(plan["night"]), rules.value(knob), z)
    wake = rule_plan.instant(plan["wake_time_local"], tz)
    tonight = [b for b in busy if b["start_at"] >= lo and b["end_at"] <= hi and b["start_at"] < wake]
    if not tonight:
        return None
    last = max(tonight, key=lambda b: (b["end_at"], b["start_at"]))
    # The plan's own times count, rule or LLM, so the warning agrees with what the person sees.
    if last["end_at"] > rule_plan.instant(plan["bedtime_target_local"], tz):
        warning = "busy_past_bedtime"
    elif last["end_at"] > rule_plan.instant(plan["wind_down_start_local"], tz):
        warning = "busy_into_wind_down"
    else:
        return None
    return {"warning": warning, "start_utc": _utc(last["start_at"]), "end_utc": _utc(last["end_at"])}


def early_start(plan, busy, tz, rules, prep_minutes) -> dict | None:
    """Tomorrow's first block, when the plan's wake leaves less than prep_minutes before it.
    The wake moves at most calendar_max_wake_earlier_minutes, so this names the clamp."""
    z = zones.zone(tz)
    # The same window as facts.first_commitment, in wall-clock time on the night.
    midnight = dt.datetime.combine(dt.date.fromisoformat(plan["night"]), dt.time(0, 0))
    lo = midnight + dt.timedelta(minutes=rules.value("calendar_morning_start_minutes_after_midnight"))
    hi = midnight + dt.timedelta(minutes=rules.value("calendar_morning_end_minutes_after_midnight"))
    starts = [b["start_at"] for b in busy if lo <= b["start_at"].astimezone(z).replace(tzinfo=None) < hi]
    if not starts:
        return None
    first = min(starts)
    if first - rule_plan.instant(plan["wake_time_local"], tz) >= dt.timedelta(minutes=prep_minutes):
        return None
    return {"start_utc": _utc(first), "prep_minutes": prep_minutes}


def add_warnings(plan, busy, tz, rules, prep_minutes):
    """Set `late_busy` and `early_start` on a plan about to be stored. No other key changes."""
    plan["late_busy"] = late_busy(plan, busy, tz, rules)
    plan["early_start"] = early_start(plan, busy, tz, rules, prep_minutes)
    return plan


def _at(day: dt.date, minutes, z) -> dt.datetime:
    return (dt.datetime.combine(day, dt.time(0, 0)) + dt.timedelta(minutes=minutes)).replace(tzinfo=z)


def _utc(t: dt.datetime) -> str:
    return t.astimezone(dt.UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
