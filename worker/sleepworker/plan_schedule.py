"""When a person's plan for tonight is due (plans/sleep-plan.md, "When a plan is made";
plans/day-plan.md, Design 2 "When"). Pure.

Only night N = (today, local) + 1 is ever considered, from PLAN_AT_LOCAL on.
So an evening the worker missed gets no plan, and nothing is made late.
A caller whose person's last night is not in yet passes ready=False: the first
plan then waits until LATEST (plans/oura-fetch-times.md, Design 4).
After the first plan, a change in its inputs (their hash: busy blocks and last
night, plans/worker-scale.md) makes a re-plan: 30 minutes apart at least, at
most 2 plans a night, never after bedtime. A caller that must not re-plan (a
model already answered for the night, plans/one-plan-a-day.md, before
EVENING_REPLAN) passes replans=False. A night stops after MAX_FAILED failed runs.
All clock times are wall-clock in the person's zone.
"""

import datetime as dt

from . import zones

RETRY_AFTER = dt.timedelta(hours=1)
REPLAN_AFTER = dt.timedelta(minutes=30)
MAX_PLANS = 2  # ok plus skipped runs for one night (plans/worker-scale.md, Design 2)
MAX_FAILED = 3  # failed runs for one night: an error after a paid call never pays every hour (plans/one-plan-a-day.md)
BATCH_WINDOW = dt.timedelta(hours=1)  # first plans sent in a batch until this long after the latest first plan
LATEST = dt.time(12, 30)  # the latest a first plan waits for last night (plans/oura-fetch-times.md, Answers Q1)
EVENING_REPLAN = dt.time(18, 30)  # from then a night a model answered may get one rule re-plan (Answers Q3)


def parse_plan_at(value: str | None) -> dt.time:
    """PLAN_AT_LOCAL, HH:MM; default 05:00, so the morning has a plan (plans/day-plan.md, Q7)."""
    if not value:
        return dt.time(5, 0)
    h, m = value.strip().split(":")
    return dt.time(int(h), int(m))


def due_night(tz: str, now: dt.datetime, plan_at: dt.time, runs, current_hash: str | None = None,
              bedtime: dt.datetime | None = None, replans: bool = True,
              ready: bool = True) -> dt.date | None:
    """runs: this person's plan_runs for the candidate night, as (outcome, started_at, replan_hash).
    current_hash: the replan hash of the inputs now. bedtime: the newest plan's bedtime_target_utc, if any.
    replans: False when no re-plan may be made, only a first plan.
    ready: False while last night is not in; the first plan then waits until max(plan_at, LATEST)."""
    local_now = now.astimezone(zones.zone(tz))
    if local_now.time() < plan_at:
        return None
    night = local_now.date() + dt.timedelta(days=1)
    failed = [started for outcome, started, _ in runs if outcome == "failed"]
    if len(failed) >= MAX_FAILED:
        return None
    if failed and now - max(failed) < RETRY_AFTER:
        return None
    done = sorted((r for r in runs if r[0] in ("ok", "skipped")), key=lambda r: r[1])
    if not done:
        if not ready and local_now.time() < max(plan_at, LATEST):
            return None
        return night
    if not replans:
        return None
    # A re-plan. A null hash is from before 0010: counted as unchanged, so a deploy never re-plans (A6).
    newest_hash = done[-1][2]
    if newest_hash is None or newest_hash == current_hash:
        return None
    if now - max(started for _, started, _ in runs) < REPLAN_AFTER:
        return None
    if len(done) >= MAX_PLANS:
        return None
    if bedtime is not None and now >= bedtime:
        return None
    return night


def evening_open(tz: str, now: dt.datetime) -> bool:
    """Local time at or after EVENING_REPLAN: a night a model answered may get a rule re-plan."""
    return now.astimezone(zones.zone(tz)).time() >= EVENING_REPLAN


def candidate_night(tz: str, now: dt.datetime) -> dt.date:
    return zones.today(tz, now) + dt.timedelta(days=1)


def in_batch_window(tz: str, now: dt.datetime, plan_at: dt.time) -> bool:
    """Local time in [plan_at, max(plan_at, LATEST) + BATCH_WINDOW): a first plan made now, maybe after
    waiting for last night, may wait for a batch (plans/oura-fetch-times.md, Design 6)."""
    z = zones.zone(tz)
    local_now = now.astimezone(z)
    start = dt.datetime.combine(local_now.date(), plan_at, z)
    end = dt.datetime.combine(local_now.date(), max(plan_at, LATEST), z) + BATCH_WINDOW
    return start <= local_now < end
