"""Who is due for a night build, and which build (plans/oura-nights.md, "Who is due"). Pure.

A build runs at most every EVERY, and also FETCH_GAP after the last build when a kept
Oura fetch finished after the last ok build, so a plan that waits for last night does
not wait an hour more (plans/oura-fetch-times.md, Design 4)."""

import datetime as dt
from dataclasses import dataclass
from typing import NamedTuple

from . import zones

RECENT_DAYS = 14
EVERY = dt.timedelta(hours=1)
FETCH_GAP = dt.timedelta(minutes=5)


@dataclass(frozen=True)
class State:
    tz: str
    first_day: dt.date  # earliest Oura sleep day
    last_day: dt.date  # latest Oura sleep day
    earliest_night_day: dt.date | None  # oldest existing nights.day
    last_started: dt.datetime | None  # newest label_runs row, any outcome
    has_ok_current: bool  # an ok row of this LABEL_VERSION exists
    last_full_ok_started: dt.datetime | None
    last_full_ok_from_day: dt.date | None
    last_import_started: dt.datetime | None  # newest kept Oura import
    last_fetch_finished: dt.datetime | None = None  # newest kept Oura run's finished_at, any kind
    last_ok_started: dt.datetime | None = None  # newest ok label_runs row


class Run(NamedTuple):
    kind: str  # full or recent
    from_day: dt.date
    to_day: dt.date


def next_run(state: State, now: dt.datetime) -> Run | None:
    if state.last_started is not None and now - state.last_started < EVERY and not _fetched_since(state, now):
        return None
    today = zones.today(state.tz, now)
    to_day = max(today, state.last_day)
    if _needs_full(state):
        from_day = state.first_day
        if state.earliest_night_day is not None:
            from_day = min(from_day, state.earliest_night_day)
        return Run("full", from_day, to_day)
    return Run("recent", today - dt.timedelta(days=RECENT_DAYS - 1), to_day)


def _fetched_since(s: State, now: dt.datetime) -> bool:
    """A kept fetch finished after the newest ok build, and no build, of any outcome, in the last FETCH_GAP."""
    if s.last_fetch_finished is None or now - s.last_started < FETCH_GAP:
        return False
    return s.last_ok_started is None or s.last_fetch_finished > s.last_ok_started


def _needs_full(s: State) -> bool:
    if not s.has_ok_current:
        return True
    # A reconnect imports up to 180 days again, maybe older than the recent window.
    if s.last_import_started is not None and (
        s.last_full_ok_started is None or s.last_import_started > s.last_full_ok_started
    ):
        return True
    # The earliest sleep was deleted, or an older one arrived.
    return s.first_day != s.last_full_ok_from_day
