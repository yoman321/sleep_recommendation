"""The fixed example of plans/day-plan.md "Gates", as test data (test helper).

Zone America/Toronto, evening 2026-12-15, night 2026-12-16. Usual wake 08:40
(880), 10 min to fall asleep, need 8.0 (default), prep_minutes 45. Last
night (day 2026-12-15) woke at 07:45 (825) after 435 minutes of sleep.
Blocks 2026-12-15 09:30–10:00 and 14:00–16:00, 2026-12-16 08:30–09:00 local.
"""

import datetime as dt
from zoneinfo import ZoneInfo

import plan_fixtures as fx
from sleepworker import facts

TZ = fx.TZ
EVENING = dt.date(2026, 12, 15)
NIGHT = dt.date(2026, 12, 16)
PREP = 45
ZONE = ZoneInfo(TZ)


def at(day, hhmm):
    """A local wall time on `day` (a date or YYYY-MM-DD), as an aware UTC datetime."""
    if isinstance(day, str):
        day = dt.date.fromisoformat(day)
    h, m = map(int, hhmm.split(":"))
    return dt.datetime.combine(day, dt.time(h, m), ZONE).astimezone(dt.UTC)


def block(day, start, end, end_day=None):
    return {"start_at": at(day, start), "end_at": at(end_day or day, end)}


def blocks(*extra):
    """The fixed example's three blocks, plus any extra."""
    return [block(EVENING, "09:30", "10:00"), block(EVENING, "14:00", "16:00"), block(NIGHT, "08:30", "09:00"),
            *extra]


def rows(last_night=True, last_wake=825.0, last_total=435.0, n=18):
    """n usable nights with wake 880 before the evening, plus last night (day EVENING) when asked."""
    out = [fx.night_row(EVENING - dt.timedelta(days=1 + i)) for i in range(n)]
    if last_night:
        out.append(fx.night_row(EVENING, wake=last_wake, total=last_total))
    return out


def make_facts(busy=None, prep=PREP, night_rows=None):
    _, r = fx.load()
    return facts.compute_facts(rows() if night_rows is None else night_rows, [], NIGHT, r,
                               busy=blocks() if busy is None else busy, prep_minutes=prep, tz=TZ)


def plan_time(hhmm="05:00"):
    return dt.datetime.combine(EVENING, dt.time(*map(int, hhmm.split(":"))), ZONE)


def utc(d):
    return d.astimezone(dt.UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
