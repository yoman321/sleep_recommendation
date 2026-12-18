"""The day items: daylight at wake, coffee by, lunch by (plans/day-plan.md, Design 2). Pure.

Made by code from the final night plan, whoever proposed it (Q11), so every
item passes the same checks (day_checks.py). Times are wall-clock local times
in users.timezone on the plan's `evening_of`, the day the person is living.
"""

import datetime as dt

from . import day_checks, rule_plan, zones

DAYLIGHT_FINDING = "F116"  # morning light


def make_day(plan, facts, rules, busy, tz, research) -> dict:
    """{"date": evening_of, "items": [...]}; each item {key, at_local, at_utc, why}.

    busy: blocks as dicts with aware `start_at` and `end_at`."""
    evening = dt.date.fromisoformat(plan["evening_of"])
    v = rules.value
    wake_fact = _wake_fact(facts)
    wake = wake_today(facts, evening)
    z = zones.zone(tz)
    blocks = sorted(((b["start_at"].astimezone(z).replace(tzinfo=None), b["end_at"].astimezone(z).replace(tzinfo=None),
                      b) for b in busy), key=lambda x: x[:2])

    text = research.set_index("finding_id")["recommendation"].get(DAYLIGHT_FINDING)
    daylight_why = [_fact(facts, wake_fact), {"source": "research", "finding_id": DAYLIGHT_FINDING,
                                              "text": text if isinstance(text, str) else None}]

    # Coffee: the earliest of wake + 75 min, 30 min before the first block after wake, the caffeine cutoff;
    # never before wake.
    by_wake = wake + dt.timedelta(minutes=v("coffee_by_minutes_after_wake"))
    first = next((b for b in blocks if b[0] >= wake), None)
    by_busy = first[0] - dt.timedelta(minutes=v("coffee_before_busy_minutes")) if first else None
    cutoff = _wall(plan["caffeine_cutoff_local"])
    coffee = max(wake, min(t for t in (by_wake, by_busy, cutoff) if t is not None))
    coffee_why = []
    if facts.get("last_night_total_sleep_minutes") is not None:
        coffee_why.append(_fact(facts, "last_night_total_sleep_minutes"))
    if by_busy is not None and coffee == by_busy:
        coffee_why.append(_calendar(first[2]))

    # Lunch: the latest 5-minute start in the lunch range whose lunch is free of blocks.
    midnight = dt.datetime.combine(evening, dt.time(0, 0))
    earliest = midnight + dt.timedelta(minutes=v("lunch_earliest_minutes_after_midnight"))
    latest = midnight + dt.timedelta(minutes=v("lunch_latest_minutes_after_midnight"))
    length = dt.timedelta(minutes=v("lunch_minutes"))
    lunch, lunch_why = latest, []
    t = latest
    while t >= earliest:
        if not any(s < t + length and e > t for s, e, _ in blocks):
            lunch = t
            lunch_why = [_calendar(b) for s, _, b in blocks if s == t + length][:1]
            break
        t -= dt.timedelta(minutes=5)

    items = [("wake_daylight", wake, daylight_why), ("coffee_by", coffee, coffee_why), ("lunch_by", lunch, lunch_why)]
    out = []
    for key, at, why in items:
        local = at.strftime("%Y-%m-%dT%H:%M")
        out.append({"key": key, "at_local": local, "at_utc": _utc(rule_plan.instant(local, tz)), "why": why})
    return {"date": evening.isoformat(), "items": out}


def _wake_fact(facts) -> str:
    """Last night's wake label when there is one, else the usual wake."""
    return ("wake_today_minutes_after_6pm" if facts.get("wake_today_minutes_after_6pm") is not None
            else "usual_wake_minutes_after_6pm")


def wake_today(facts, evening: dt.date) -> dt.datetime:
    """Today's wake, a local wall time: the wake fact counted from 6 pm the evening before.
    The day items and the advice checks (plans/recap-advice.md) both start here."""
    return _wall(rule_plan.local_time(evening - dt.timedelta(days=1), facts[_wake_fact(facts)]))


def add_day(plan, facts, rules, busy, tz, research):
    """Put the day items on a plan about to be stored, with their check results in
    `engine.day_checks`. A day that fails a check is null; the night plan is kept."""
    day = make_day(plan, facts, rules, busy, tz, research)
    results = day_checks.check_day(day, plan, facts, research, busy, tz)
    plan["day"] = day if day_checks.all_passed(results) else None
    plan["engine"]["day_checks"] = results
    return plan


def _wall(local: str) -> dt.datetime:
    return dt.datetime.strptime(local, "%Y-%m-%dT%H:%M")


def _utc(t: dt.datetime) -> str:
    return t.astimezone(dt.UTC).strftime("%Y-%m-%dT%H:%M:%SZ")


def _fact(facts, key) -> dict:
    return {"source": "your_nights", "fact": key, "value": facts[key]}


def _calendar(block) -> dict:
    """Start and end only: a block holds nothing else (the busy_blocks invariant)."""
    return {"source": "calendar", "start_utc": _utc(block["start_at"]), "end_utc": _utc(block["end_at"])}
