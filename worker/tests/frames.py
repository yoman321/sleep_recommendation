"""Builders for the DataFrames the pure night rules take (test helper).

Column names follow the database (sleep_sessions, workouts, daily_scores),
plus `items` for a sleep document's heart_rate.items and `in_charger` for a
ring_battery sample. See nights.Inputs.
"""

import datetime as dt
import uuid

import pandas as pd

from sleepworker import nights


def ts(s):
    """An ISO time with an offset → a UTC pandas Timestamp."""
    return pd.Timestamp(dt.datetime.fromisoformat(s)).tz_convert("UTC")


def session(day, start, end, total, sleep_type="long_sleep", tz=None, **cols):
    start_ts = ts(start)
    row = {
        "id": cols.pop("id", str(uuid.uuid4())),
        "source_id": cols.pop("source_id", uuid.uuid4().hex),
        "day": dt.date.fromisoformat(day),
        "sleep_type": sleep_type,
        "start_at": start_ts,
        "end_at": ts(end),
        "tz": tz or start[-6:],
        "total_sleep_seconds": total,
        "deep_seconds": None,
        "rem_seconds": None,
        "light_seconds": None,
        "awake_seconds": None,
        "latency_seconds": None,
        "efficiency": None,
        "avg_hrv_ms": None,
        "lowest_heart_rate": None,
        "avg_heart_rate": None,
    }
    row.update(cols)
    return row


def workout(start, end, sport="walking", intensity="easy", tz=None):
    return {
        "id": str(uuid.uuid4()),
        "sport": sport,
        "start_at": ts(start),
        "end_at": ts(end),
        "tz": tz or start[-6:],
        "intensity": intensity,
    }


def score(day, kind, value):
    return {"id": str(uuid.uuid4()), "day": dt.date.fromisoformat(day), "kind": kind, "score": value}


def hr_doc(sess, items):
    return {"source_id": sess["source_id"], "day": sess["day"], "items": items}


def battery(at, in_charger):
    return {"ts": ts(at), "in_charger": in_charger}


def inputs(sessions=(), workouts=(), scores=(), hr_docs=(), battery_samples=()):
    return nights.Inputs(
        sessions=pd.DataFrame(list(sessions), columns=nights.SESSION_COLUMNS),
        workouts=pd.DataFrame(list(workouts), columns=nights.WORKOUT_COLUMNS),
        scores=pd.DataFrame(list(scores), columns=nights.SCORE_COLUMNS),
        hr_docs=pd.DataFrame(list(hr_docs), columns=nights.HR_DOC_COLUMNS),
        battery=pd.DataFrame(list(battery_samples), columns=nights.BATTERY_COLUMNS),
    )


def build(inp, window_from, window_to, first_day=None, last_day=None):
    """build_nights keyed by day string, for short asserts."""
    rows = nights.build_nights(
        inp,
        dt.date.fromisoformat(window_from),
        dt.date.fromisoformat(window_to),
        first_day=dt.date.fromisoformat(first_day) if first_day else None,
        last_day=dt.date.fromisoformat(last_day) if last_day else None,
    )
    return {r["day"].isoformat(): r for r in rows}
