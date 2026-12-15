"""Night rules v1: one row per night, with labels, flags and baselines. Pure.

No I/O and no clock: the runner reads rows into DataFrames and passes them in
(plans/oura-nights.md, "Night rules v1"). A night's date is Oura's `day` for
its sleep: the wake date. Every value that is missing stays None, never 0.
"""

import datetime as dt
from dataclasses import dataclass

import pandas as pd

from . import baselines, zones
from .rounding import round1, round3

LABEL_VERSION = "v1"

SESSION_COLUMNS = [
    "id", "source_id", "day", "sleep_type", "start_at", "end_at", "tz",
    "total_sleep_seconds", "deep_seconds", "rem_seconds", "light_seconds", "awake_seconds",
    "latency_seconds", "efficiency", "avg_hrv_ms", "lowest_heart_rate", "avg_heart_rate",
]
WORKOUT_COLUMNS = ["id", "sport", "start_at", "end_at", "tz", "intensity"]
SCORE_COLUMNS = ["id", "day", "kind", "score"]
HR_DOC_COLUMNS = ["source_id", "day", "items"]  # items: the sleep document's heart_rate.items
BATTERY_COLUMNS = ["ts", "in_charger"]

BASELINE_METRICS = baselines.METRICS

LABEL_KEYS = [
    "main_sleep_start_local_time", "main_sleep_end_local_time",
    "bedtime_minutes_after_6pm", "wake_minutes_after_6pm", "sleep_midpoint_minutes_after_6pm",
    "timezone_offset", "time_in_bed_minutes",
    "total_sleep_minutes", "deep_sleep_minutes", "rem_sleep_minutes", "light_sleep_minutes",
    "awake_in_bed_minutes", "minutes_to_fall_asleep",
    "sleep_efficiency_percent", "average_hrv_ms", "lowest_heart_rate_bpm", "average_heart_rate_bpm",
    "nap_count", "nap_sleep_minutes",
    "oura_sleep_score", "oura_readiness_score", "oura_activity_score_day_before",
    "workouts_day_before_count", "workout_minutes_day_before",
    "last_workout_sport", "last_workout_intensity", "last_workout_end_local_time",
    "hours_from_last_workout_end_to_bedtime",
    "baseline_28_days", "difference_from_baseline",
    "refs",
]
FLAG_KEYS = [
    "no_main_sleep", "fragment_count", "rest_session_count", "heart_rate_coverage_fraction",
    "ring_in_charger_during_sleep", "timezone_changed_since_previous_night", "missing_scores",
    "unusable_reasons", "usable_for_baseline",
]
SCORE_LABELS = [  # label, daily_scores kind, days before the night
    ("oura_sleep_score", "sleep", 0),
    ("oura_readiness_score", "readiness", 0),
    ("oura_activity_score_day_before", "activity", 1),
]

FRAGMENT_SECONDS = 900
MIN_HR_COVERAGE = 0.75
WORKOUT_WINDOW = dt.timedelta(hours=24)


@dataclass
class Inputs:
    sessions: pd.DataFrame
    workouts: pd.DataFrame
    scores: pd.DataFrame
    hr_docs: pd.DataFrame
    battery: pd.DataFrame


def input_range(window_from: dt.date, window_to: dt.date) -> dict:
    """What a build of [window_from, window_to] must read, per table.

    Baselines need the usable nights of the 28 days before window_from, and
    "previous night" needs one more. Day bounds are inclusive Oura days;
    instant bounds are a half-open UTC range, a day wider each side than any
    zone can shift them."""
    lo, hi = window_from - dt.timedelta(days=29), window_to
    t0 = dt.datetime.combine(window_from - dt.timedelta(days=31), dt.time(), dt.UTC)
    t1 = dt.datetime.combine(window_to + dt.timedelta(days=2), dt.time(), dt.UTC)
    return {
        "sessions_days": (lo, hi),
        "scores_days": (lo - dt.timedelta(days=1), hi),
        "documents_days": (lo, hi),
        "workouts_ts": (t0, t1),
        "battery_ts": (t0, t1),
    }


def build_nights(inp: Inputs, window_from: dt.date, window_to: dt.date,
                 first_day: dt.date | None = None, last_day: dt.date | None = None) -> list[dict]:
    """Night rows for every day of [first_day, last_day] inside the window.

    first_day and last_day default to the sessions given; a build that reads
    only part of the history passes the person's real ones. Each row is
    {"day", "main_sleep_id", "labels", "flags"}."""
    sessions = _records(inp.sessions)
    for s in sessions:
        s["day"] = _day(s["day"])
        s["start_at"], s["end_at"] = _ts(s["start_at"]), _ts(s["end_at"])
    if first_day is None or last_day is None:
        if not sessions:
            return []
        first_day = first_day or min(s["day"] for s in sessions)
        last_day = last_day or max(s["day"] for s in sessions)

    workouts = _records(inp.workouts)
    for w in workouts:
        w["start_at"], w["end_at"] = _ts(w["start_at"]), _ts(w["end_at"])
    scores = {}
    for r in sorted(_records(inp.scores), key=lambda r: str(r["id"])):
        scores.setdefault((_day(r["day"]), r["kind"]), r)
    hr = {r["source_id"]: r["items"] for r in _records(inp.hr_docs)}
    battery = [(_ts(b["ts"]), _none(b["in_charger"])) for b in _records(inp.battery)]

    by_day: dict[dt.date, list] = {}
    for s in sessions:
        by_day.setdefault(s["day"], []).append(s)

    calc_from = max(first_day, window_from - dt.timedelta(days=baselines.WINDOW_DAYS))
    calc_to = min(last_day, window_to)
    cores = {}
    d = calc_from
    while d <= calc_to:
        cores[d] = _core(d, by_day.get(d, []), hr, battery)
        d += dt.timedelta(days=1)
    history = [{"day": day, "usable_for_baseline": c["flags"]["usable_for_baseline"], **c["raw"]}
               for day, c in cores.items()]

    out = []
    for day, c in cores.items():
        if day < window_from:
            continue
        prev = cores.get(day - dt.timedelta(days=1))
        out.append(_finish(day, c, prev, workouts, scores, history))
    return out


def flatten_night(day, labels: dict, flags: dict) -> dict:
    """One night as flat columns for a CSV an LLM reads (no refs; lists `;`-joined)."""
    row = {"day": day.isoformat() if hasattr(day, "isoformat") else str(day)}
    for k in LABEL_KEYS:
        if k not in ("baseline_28_days", "difference_from_baseline", "refs"):
            row[k] = _flat(labels.get(k))
    for k in FLAG_KEYS:
        row[k] = _flat(flags.get(k))
    for m in BASELINE_METRICS:
        b = (labels.get("baseline_28_days") or {}).get(m) or {}
        row[f"baseline_28_days.{m}.median"] = b.get("median")
        row[f"baseline_28_days.{m}.nights_used"] = b.get("nights_used")
    for m in BASELINE_METRICS:
        row[f"difference_from_baseline.{m}"] = (labels.get("difference_from_baseline") or {}).get(m)
    return row


# ---------------------------------------------------------------------------


def _core(day, day_sessions, hr, battery) -> dict:
    """Sort one day's sessions and compute what does not need other nights."""
    rests, fragments, rest = [], [], []
    for s in sorted(day_sessions, key=lambda s: (s["start_at"], str(s["source_id"]))):
        total = _none(s["total_sleep_seconds"])
        if s["sleep_type"] == "rest":
            rests.append(s)
        elif total is None or total < FRAGMENT_SECONDS:
            fragments.append(s)
        else:
            rest.append(s)
    longs = [s for s in rest if s["sleep_type"] == "long_sleep"]
    main = None
    if longs:
        main = min(longs, key=lambda s: (-s["total_sleep_seconds"], s["start_at"], str(s["source_id"])))
    naps = [s for s in rest if s is not main]

    raw = {m: None for m in BASELINE_METRICS}
    coverage = charger = None
    if main is not None:
        z = zones.zone(main["tz"])
        anchor = dt.datetime.combine(day - dt.timedelta(days=1), dt.time(18, 0), z)
        bed = (main["start_at"] - anchor).total_seconds() / 60
        wake = (main["end_at"] - anchor).total_seconds() / 60
        raw.update({
            "total_sleep_minutes": _div(main["total_sleep_seconds"], 60),
            "bedtime_minutes_after_6pm": bed,
            "wake_minutes_after_6pm": wake,
            "sleep_midpoint_minutes_after_6pm": (bed + wake) / 2,
            "minutes_to_fall_asleep": _div(main["latency_seconds"], 60),
            "sleep_efficiency_percent": _float(main["efficiency"]),
            "average_hrv_ms": _float(main["avg_hrv_ms"]),
            "lowest_heart_rate_bpm": _float(main["lowest_heart_rate"]),
        })
        items = hr.get(main["source_id"])
        if items is not None and not _is_na(items) and len(items) > 0:
            coverage = sum(1 for x in items if not _is_na(x)) / len(items)
        inside = [v for t, v in battery if main["start_at"] <= t <= main["end_at"]]
        if any(v is True for v in inside):
            charger = True
        elif any(v is False for v in inside):
            charger = False

    reasons = []
    if main is None:
        reasons.append("no_main_sleep")
    if charger is True:
        reasons.append("ring_in_charger")
    if main is not None and coverage is None:
        reasons.append("no_heart_rate_data")
    if coverage is not None and coverage < MIN_HR_COVERAGE:
        reasons.append("low_heart_rate_coverage")
    flags = {
        "no_main_sleep": main is None,
        "fragment_count": len(fragments),
        "rest_session_count": len(rests),
        "heart_rate_coverage_fraction": round3(coverage),
        "ring_in_charger_during_sleep": charger,
        "timezone_changed_since_previous_night": None,
        "missing_scores": [],
        "unusable_reasons": reasons,
        "usable_for_baseline": not reasons,
    }
    return {"main": main, "naps": naps, "fragments": fragments, "raw": raw, "flags": flags}


def _finish(day, c, prev, workouts, scores, history) -> dict:
    main, naps = c["main"], c["naps"]
    flags = dict(c["flags"])
    if main is not None and prev is not None and prev["main"] is not None:
        flags["timezone_changed_since_previous_night"] = main["tz"] != prev["main"]["tz"]

    lab = {k: None for k in LABEL_KEYS}
    raw = c["raw"]
    if main is not None:
        z = zones.zone(main["tz"])
        lab.update({
            "main_sleep_start_local_time": _clock(main["start_at"], z),
            "main_sleep_end_local_time": _clock(main["end_at"], z),
            "bedtime_minutes_after_6pm": round1(raw["bedtime_minutes_after_6pm"]),
            "wake_minutes_after_6pm": round1(raw["wake_minutes_after_6pm"]),
            "sleep_midpoint_minutes_after_6pm": round1(raw["sleep_midpoint_minutes_after_6pm"]),
            "timezone_offset": main["tz"],
            "time_in_bed_minutes": round1((main["end_at"] - main["start_at"]).total_seconds() / 60),
            "total_sleep_minutes": round1(raw["total_sleep_minutes"]),
            "deep_sleep_minutes": round1(_div(main["deep_seconds"], 60)),
            "rem_sleep_minutes": round1(_div(main["rem_seconds"], 60)),
            "light_sleep_minutes": round1(_div(main["light_seconds"], 60)),
            "awake_in_bed_minutes": round1(_div(main["awake_seconds"], 60)),
            "minutes_to_fall_asleep": round1(raw["minutes_to_fall_asleep"]),
            "sleep_efficiency_percent": round1(raw["sleep_efficiency_percent"]),
            "average_hrv_ms": round1(raw["average_hrv_ms"]),
            "lowest_heart_rate_bpm": round1(raw["lowest_heart_rate_bpm"]),
            "average_heart_rate_bpm": round1(_float(main["avg_heart_rate"])),
        })
        lab.update(_workout_labels(main, workouts))

    lab["nap_count"] = len(naps)
    lab["nap_sleep_minutes"] = round1(sum(_none(n["total_sleep_seconds"]) for n in naps) / 60) if naps else None

    refs = {
        "nap_sleep_ids": [str(n["id"]) for n in naps],
        "fragment_sleep_ids": [str(f["id"]) for f in c["fragments"]],
    }
    missing = []
    for label, kind, back in SCORE_LABELS:
        row = scores.get((day - dt.timedelta(days=back), kind))
        value = _float(row["score"]) if row is not None else None
        lab[label] = round1(value)
        refs[label + "_id"] = str(row["id"]) if row is not None else None
        if value is None:
            missing.append(label)
    flags["missing_scores"] = missing

    base, diff = baselines.for_night(day, raw, history)
    lab["baseline_28_days"], lab["difference_from_baseline"] = base, diff
    lab["refs"] = refs
    return {
        "day": day,
        "main_sleep_id": str(main["id"]) if main is not None else None,
        "labels": lab,
        "flags": {k: flags[k] for k in FLAG_KEYS},
    }


def _workout_labels(main, workouts) -> dict:
    start = main["start_at"]
    before = [w for w in workouts if start - WORKOUT_WINDOW < w["end_at"] <= start]
    out = {
        "workouts_day_before_count": len(before),
        "workout_minutes_day_before": round1(sum((w["end_at"] - w["start_at"]).total_seconds() for w in before) / 60),
    }
    if before:
        last = max(before, key=lambda w: (w["end_at"], w["start_at"], str(w["id"])))
        out.update({
            "last_workout_sport": _none(last["sport"]),
            "last_workout_intensity": _none(last["intensity"]),
            "last_workout_end_local_time": _clock(last["end_at"], zones.zone(last["tz"])),
            "hours_from_last_workout_end_to_bedtime": round1((start - last["end_at"]).total_seconds() / 3600),
        })
    return out


def _records(df: pd.DataFrame) -> list[dict]:
    return df.to_dict("records") if df is not None and len(df) else []


def _is_na(x) -> bool:
    if isinstance(x, (list, tuple, dict)):
        return False
    try:
        return bool(pd.isna(x))
    except (TypeError, ValueError):
        return False


def _none(x):
    if _is_na(x):
        return None
    if hasattr(x, "item"):  # numpy scalar
        return x.item()
    return x


def _float(x):
    x = _none(x)
    return float(x) if x is not None else None


def _div(x, by):
    x = _none(x)
    return x / by if x is not None else None


def _day(x) -> dt.date:
    if isinstance(x, dt.datetime):
        return x.date()
    if isinstance(x, dt.date):
        return x
    return pd.Timestamp(x).date()


def _ts(x) -> dt.datetime:
    t = pd.Timestamp(x)
    if t.tzinfo is None:
        t = t.tz_localize("UTC")
    return t.tz_convert("UTC").to_pydatetime()


def _clock(t: dt.datetime, z) -> str:
    return t.astimezone(z).strftime("%H:%M")


def _flat(v):
    if isinstance(v, list):
        return ";".join(str(x) for x in v)
    return v
