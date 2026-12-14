"""When a person's plan for tonight is due (plans/sleep-plan.md, "When a plan is made"). Pure.

Only night N = (today, local) + 1 is ever considered, from PLAN_AT_LOCAL on.
So an evening the worker missed gets no plan, and nothing is made late.
"""

import datetime as dt

from . import zones

RETRY_AFTER = dt.timedelta(hours=1)


def parse_plan_at(value: str | None) -> dt.time:
    """PLAN_AT_LOCAL, HH:MM; default 15:00."""
    if not value:
        return dt.time(15, 0)
    h, m = value.strip().split(":")
    return dt.time(int(h), int(m))


def due_night(tz: str, now: dt.datetime, plan_at: dt.time, runs) -> dt.date | None:
    """runs: this person's plan_runs for the candidate night, as (outcome, started_at)."""
    local_now = now.astimezone(zones.zone(tz))
    if local_now.time() < plan_at:
        return None
    night = local_now.date() + dt.timedelta(days=1)
    if any(outcome in ("ok", "skipped") for outcome, _ in runs):
        return None
    failed = [started for outcome, started in runs if outcome == "failed"]
    if failed and now - max(failed) < RETRY_AFTER:
        return None
    return night


def candidate_night(tz: str, now: dt.datetime) -> dt.date:
    return zones.today(tz, now) + dt.timedelta(days=1)
