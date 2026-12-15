"""Gate W9 (plans/oura-nights.md): who is due, and today's date, pure."""

import datetime as dt

from sleepworker import schedule, zones
from sleepworker.schedule import Run, State

NOW = dt.datetime(2026, 12, 14, 15, 0, tzinfo=dt.UTC)
FIRST = dt.date(2026, 11, 25)


def state(**kw):
    base = dict(tz="America/Toronto", first_day=FIRST, last_day=dt.date(2026, 12, 13), earliest_night_day=None,
                last_started=None, has_ok_current=False, last_full_ok_started=None, last_full_ok_from_day=None,
                last_import_started=None)
    base.update(kw)
    return State(**base)


def built(**kw):
    """A person with a current full build 2 h ago."""
    base = dict(earliest_night_day=FIRST, last_started=NOW - dt.timedelta(hours=2), has_ok_current=True,
                last_full_ok_started=NOW - dt.timedelta(days=3), last_full_ok_from_day=FIRST)
    base.update(kw)
    return state(**base)


def test_w9_never_built():
    assert schedule.next_run(state(), NOW) == Run("full", FIRST, dt.date(2026, 12, 14))


def test_w9_hourly():
    assert schedule.next_run(built(last_started=NOW - dt.timedelta(minutes=59)), NOW) is None
    assert schedule.next_run(built(last_started=NOW - dt.timedelta(minutes=60)), NOW) == \
        Run("recent", dt.date(2026, 12, 1), dt.date(2026, 12, 14))


def test_w9_old_version_and_failed():
    old = built(has_ok_current=False, last_full_ok_started=None, last_full_ok_from_day=None)
    assert schedule.next_run(old, NOW).kind == "full"
    assert schedule.next_run(built(last_started=NOW - dt.timedelta(minutes=5)), NOW) is None


def test_w9_reimport_and_first_day_change():
    re = built(last_import_started=NOW - dt.timedelta(days=1))
    assert schedule.next_run(re, NOW).kind == "full"
    older = built(first_day=dt.date(2026, 11, 20))
    assert schedule.next_run(older, NOW).kind == "full"
    stale = built(first_day=dt.date(2026, 11, 27), last_full_ok_from_day=dt.date(2026, 11, 27),
                  earliest_night_day=dt.date(2026, 11, 25), has_ok_current=False)
    assert schedule.next_run(stale, NOW) == Run("full", dt.date(2026, 11, 25), dt.date(2026, 12, 14))


def test_w9_last_day_after_today():
    late = dt.date(2026, 12, 15)
    assert schedule.next_run(state(last_day=late), NOW).to_day == late
    assert schedule.next_run(built(last_day=late), NOW) == Run("recent", dt.date(2026, 12, 1), late)


def test_w9_today():
    at = dt.datetime(2026, 12, 14, 3, 0, tzinfo=dt.UTC)
    assert zones.today("America/Toronto", at) == dt.date(2026, 12, 13)
    assert zones.today("UTC", at) == dt.date(2026, 12, 14)
    assert zones.today("-05:00", at) == dt.date(2026, 12, 13)
    assert zones.today("Not/AZone", at) == dt.date(2026, 12, 14)
