"""Rolling 28-day baselines: how a night compares to the person's own recent nights. Pure.

Only usable nights in [D − 28, D − 1] count; night D is never in its own
baseline. A median needs at least 7 values, else it is null.
"""

import datetime as dt
import statistics

from .rounding import round1

METRICS = [
    "total_sleep_minutes",
    "bedtime_minutes_after_6pm",
    "wake_minutes_after_6pm",
    "sleep_midpoint_minutes_after_6pm",
    "minutes_to_fall_asleep",
    "sleep_efficiency_percent",
    "average_hrv_ms",
    "lowest_heart_rate_bpm",
]
WINDOW_DAYS = 28
MIN_NIGHTS = 7


def for_night(day: dt.date, values: dict, history) -> tuple[dict, dict]:
    """values: night D's unrounded metric values. history: rows (dicts) with
    `day`, `usable_for_baseline` and unrounded metric values.

    Returns (baseline_28_days, difference_from_baseline), rounded."""
    lo = day - dt.timedelta(days=WINDOW_DAYS)
    window = [h for h in history if lo <= h["day"] < day and h.get("usable_for_baseline")]
    base, diff = {}, {}
    for m in METRICS:
        vals = [h[m] for h in window if h.get(m) is not None]
        med = statistics.median(vals) if len(vals) >= MIN_NIGHTS else None
        base[m] = {"median": round1(med), "nights_used": len(vals)}
        v = values.get(m)
        diff[m] = round1(v - med) if v is not None and med is not None else None
    return base, diff
