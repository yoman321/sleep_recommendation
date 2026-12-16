"""Tonight's personal facts, from the person's nights and rested ratings. Pure.

For target night N (the wake date): usable nights in [N − 28, N − 1], the
usual wake and time to fall asleep (medians), and a personal sleep need from
nights rated rested (plans/sleep-plan.md, "Personal facts"). Then the day
facts (plans/day-plan.md, Design 2): tomorrow's first morning commitment from
the busy blocks, the wake it sets, and last night's wake and sleep. Every fact
is rounded to 1 decimal, half away from zero. A missing value stays None.
"""

import datetime as dt
import statistics

from . import zones
from .rounding import round1

WINDOW_DAYS = 28


def compute_facts(nights_rows, ratings, night: dt.date, rules, *, busy=(), prep_minutes=None, tz=None) -> dict:
    """nights_rows: dicts with `day`, `labels`, `flags`. ratings: rested_rating
    logs as dicts with `occurred_at` (UTC), `tz` (the log's own) and `value`.
    busy: blocks as dicts with `start_at`, `end_at` (aware). tz: users.timezone,
    the zone the blocks are read in; without it no block is read."""
    lo, hi = night - dt.timedelta(days=WINDOW_DAYS), night - dt.timedelta(days=1)
    usable = [n for n in nights_rows if n["flags"].get("usable_for_baseline")]
    recent = [n for n in usable if lo <= n["day"] <= hi]

    # The newest rating whose local date (in its own tz) is the night's day.
    by_day = {}
    for r in sorted(ratings, key=lambda r: r["occurred_at"]):
        by_day[r["occurred_at"].astimezone(zones.zone(r["tz"])).date()] = r["value"]
    rested = [n for n in usable if by_day.get(n["day"]) in (4, 5)]
    rested_sleep = [n["labels"]["total_sleep_minutes"] for n in rested
                    if n["labels"].get("total_sleep_minutes") is not None]
    need = None
    if len(rested) >= rules.value("personal_sleep_need_min_rested_nights") and rested_sleep:
        need = round1(statistics.median(rested_sleep) / 60)

    usual = _median(recent, "wake_minutes_after_6pm")
    first = first_commitment(busy, night, tz, rules) if tz else None
    # Last night is the nights row for the evening's own day: it ended this morning.
    last = next((n for n in nights_rows if n["day"] == night - dt.timedelta(days=1)), None)
    return {
        "usable_nights_last_28_days": len(recent),
        "usual_wake_minutes_after_6pm": usual,
        "usual_minutes_to_fall_asleep": _median(recent, "minutes_to_fall_asleep"),
        "rested_nights_count": len(rested),
        "personal_sleep_need_hours": need,
        "first_commitment_minutes_after_6pm": first,
        "target_wake_minutes_after_6pm": _target_wake(usual, first, prep_minutes, rules),
        "wake_today_minutes_after_6pm": _label(last, "wake_minutes_after_6pm"),
        "last_night_total_sleep_minutes": _label(last, "total_sleep_minutes"),
    }


def first_commitment(busy, night: dt.date, tz: str, rules) -> float | None:
    """The start of the first block that starts on the night's morning, in the
    calendar_morning_* range, as wall-clock minutes after 6 pm on the evening."""
    z = zones.zone(tz)
    midnight = dt.datetime.combine(night, dt.time(0, 0))
    lo = midnight + dt.timedelta(minutes=rules.value("calendar_morning_start_minutes_after_midnight"))
    hi = midnight + dt.timedelta(minutes=rules.value("calendar_morning_end_minutes_after_midnight"))
    starts = [s for s in (b["start_at"].astimezone(z).replace(tzinfo=None) for b in busy) if lo <= s < hi]
    if not starts:
        return None
    six = dt.datetime.combine(night - dt.timedelta(days=1), dt.time(18, 0))
    return round1((min(starts) - six).total_seconds() / 60)


def _target_wake(usual, first, prep_minutes, rules):
    """The usual wake, or the commitment minus get-ready time when that is earlier:
    at most calendar_max_wake_earlier_minutes earlier, never later (F117: steady wake times)."""
    if usual is None or first is None or prep_minutes is None:
        return usual
    floor = usual - rules.value("calendar_max_wake_earlier_minutes")
    return round1(min(usual, max(first - prep_minutes, floor)))


def _label(row, key):
    return round1(row["labels"].get(key)) if row is not None else None


def no_plan_reason(facts: dict, rules) -> str | None:
    if (facts["usable_nights_last_28_days"] < rules.value("min_usable_nights")
            or facts["usual_wake_minutes_after_6pm"] is None
            or facts["usual_minutes_to_fall_asleep"] is None):
        return "not_enough_nights"
    return None


def _median(rows, key):
    vals = [n["labels"][key] for n in rows if n["labels"].get(key) is not None]
    return round1(statistics.median(vals)) if vals else None
