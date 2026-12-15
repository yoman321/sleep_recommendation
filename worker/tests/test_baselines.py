"""Gate W5 (plans/oura-nights.md): rolling 28-day baselines, pure."""

import datetime as dt

from sleepworker import baselines

D = dt.date(2026, 12, 14)


def hist(day, value, usable=True):
    return {"day": dt.date.fromisoformat(day), "usable_for_baseline": usable, "total_sleep_minutes": value}


def eight():
    days = ["2026-11-16", "2026-11-20", "2026-11-24", "2026-11-28", "2026-12-02", "2026-12-06", "2026-12-10", "2026-12-13"]
    return [hist(d, 300 + 10 * i) for i, d in enumerate(days)]


def test_w5_median_and_difference():
    h = eight() + [hist("2026-12-01", 900, usable=False), hist("2026-11-15", 999)]
    base, diff = baselines.for_night(D, {"total_sleep_minutes": 400}, h)
    assert base["total_sleep_minutes"] == {"median": 335.0, "nights_used": 8}
    assert diff["total_sleep_minutes"] == 65.0


def test_w5_below_seven():
    base, diff = baselines.for_night(D, {"total_sleep_minutes": 400}, eight()[:6])
    assert base["total_sleep_minutes"] == {"median": None, "nights_used": 6}
    assert diff["total_sleep_minutes"] is None


def test_w5_odd_count():
    base, _ = baselines.for_night(D, {"total_sleep_minutes": 400}, eight()[:7])
    assert base["total_sleep_minutes"] == {"median": 330.0, "nights_used": 7}


def test_w5_night_itself_excluded_and_null_left_out():
    h = eight() + [hist("2026-12-14", 1)] + [{"day": dt.date(2026, 12, 12), "usable_for_baseline": True,
                                              "total_sleep_minutes": None}]
    base, _ = baselines.for_night(D, {"total_sleep_minutes": 400}, h)
    assert base["total_sleep_minutes"] == {"median": 335.0, "nights_used": 8}
    assert sorted(base) == sorted(baselines.METRICS)
