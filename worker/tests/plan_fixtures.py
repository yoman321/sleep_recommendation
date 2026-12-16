"""The fixed example of plans/sleep-plan.md "Gates", as test data (test helper).

Zone America/Toronto, evening 2026-12-14, night 2026-12-15, plan time 15:00
local. 18 usable nights in [2026-11-17, 2026-12-14], median wake 880.0
(08:40), median time to fall asleep 10.0, no rested ratings.
"""

import datetime as dt
from pathlib import Path
from zoneinfo import ZoneInfo

from sleepworker import research, rules

TZ = "America/Toronto"
NIGHT = dt.date(2026, 12, 15)
EVENING = dt.date(2026, 12, 14)
FIXTURE = Path(__file__).parent / "fixtures" / "research"
RULES_1 = Path(__file__).resolve().parents[1] / "rules" / "rules-1.toml"
# The worker's default from plans/day-plan.md phase 2: every rules-1 knob plus the day knobs.
RULES_2 = Path(__file__).resolve().parents[1] / "rules" / "rules-2.toml"


def plan_time(hhmm="15:00", day=EVENING):
    h, m = map(int, hhmm.split(":"))
    return dt.datetime.combine(day, dt.time(h, m), ZoneInfo(TZ))


def load():
    df = research.load_research(FIXTURE)
    return df, rules.load_rules(RULES_2, df)


def night_row(day, wake=880.0, latency=10.0, total=450.0, usable=True):
    return {
        "day": day,
        "labels": {"wake_minutes_after_6pm": wake, "minutes_to_fall_asleep": latency, "total_sleep_minutes": total},
        "flags": {"usable_for_baseline": usable, "unusable_reasons": [] if usable else ["no_main_sleep"]},
    }


def nights_rows(n_usable=18, latency=10.0, wake=880.0, totals=None):
    """n usable nights on the days just before NIGHT, newest first, plus one unusable night."""
    rows = []
    for i in range(n_usable):
        total = totals[i] if totals and i < len(totals) else 450.0
        rows.append(night_row(NIGHT - dt.timedelta(days=1 + i), wake=wake, latency=latency, total=total))
    rows.append(night_row(NIGHT - dt.timedelta(days=1 + n_usable), wake=999.0, latency=99.0, usable=False))
    return rows


def rating(day, value, tz="-05:00", hhmm="08:00"):
    """A rested_rating logged on the morning of `day`, in its own tz."""
    local = dt.datetime.fromisoformat(f"{day.isoformat()}T{hhmm}:00{tz}")
    return {"occurred_at": local.astimezone(dt.UTC), "tz": tz, "value": value}
