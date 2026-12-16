"""Tonight's personal facts, from the person's nights and rested ratings. Pure.

For target night N (the wake date): usable nights in [N − 28, N − 1], the
usual wake and time to fall asleep (medians), and a personal sleep need from
nights rated rested (plans/sleep-plan.md, "Personal facts"). Every fact is
rounded to 1 decimal, half away from zero.
"""

import datetime as dt
import statistics

from . import zones
from .rounding import round1

WINDOW_DAYS = 28


def compute_facts(nights_rows, ratings, night: dt.date, rules, *, busy=(), prep_minutes=None, tz=None) -> dict:
    # busy, prep_minutes, tz: stub for the day-plan-2 gates
    """nights_rows: dicts with `day`, `labels`, `flags`. ratings: rested_rating
    logs as dicts with `occurred_at` (UTC), `tz` (the log's own) and `value`."""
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

    return {
        "usable_nights_last_28_days": len(recent),
        "usual_wake_minutes_after_6pm": _median(recent, "wake_minutes_after_6pm"),
        "usual_minutes_to_fall_asleep": _median(recent, "minutes_to_fall_asleep"),
        "rested_nights_count": len(rested),
        "personal_sleep_need_hours": need,
    }


def no_plan_reason(facts: dict, rules) -> str | None:
    if (facts["usable_nights_last_28_days"] < rules.value("min_usable_nights")
            or facts["usual_wake_minutes_after_6pm"] is None
            or facts["usual_minutes_to_fall_asleep"] is None):
        return "not_enough_nights"
    return None


def _median(rows, key):
    vals = [n["labels"][key] for n in rows if n["labels"].get(key) is not None]
    return round1(statistics.median(vals)) if vals else None
