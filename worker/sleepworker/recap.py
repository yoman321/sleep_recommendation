"""A short recap of yesterday and last night, for the prompt (plans/recap-advice.md, Design 1). Pure.

The model reads these 16 lines in place of the nights table. Each line is the
person's real value next to their own usual (R2), so the model can compare
without the table. A missing value says `not recorded`, `not logged` or
`none`, never 0, and such a line cannot be cited. No name, id, date, block
title, log note or workout sport is ever in a line.
"""

import datetime as dt
import statistics

from . import rule_plan, zones

LINE_KEYS = ["sleep", "fall_asleep", "bedtime", "wake", "efficiency", "hrv", "resting_hr", "readiness",
             "workouts", "naps", "rested", "caffeine", "alcohol", "busy_today", "first_commitment", "code_plan"]
WINDOW_DAYS, MIN_NIGHTS = 28, 7  # readiness's usual: as baselines.py
NOT_RECORDED = "not recorded"
# A line far from usual is "off" (plans/advice-fixes.md, Design 1). A first choice, not research (A1).
# Outcome lines only, worst first: how long and how well they slept, and how they feel.
WORST_ORDER = ["sleep", "rested", "readiness", "efficiency", "fall_asleep", "hrv", "resting_hr"]
OFF = {
    "sleep": lambda last, usual: last <= usual - 30,
    "readiness": lambda last, usual: last <= usual - 10,
    "efficiency": lambda last, usual: last <= usual - 5,
    "fall_asleep": lambda last, usual: last >= usual + 10,
    "hrv": lambda last, usual: last <= 0.85 * usual,
    "resting_hr": lambda last, usual: last >= usual + 3,
}
RESTED_OFF_AT = 2  # a rating of this or lower, of 5


def worst(lines) -> list[str]:
    """The off lines' keys, in WORST_ORDER."""
    off = {x["key"] for x in lines if x.get("off")}
    return [k for k in WORST_ORDER if k in off]


def build_recap(nights_rows, ratings, intake, busy, tz, night, facts, code_plan, *, rules) -> list[dict]:
    """[{"key", "text", "citable", "off"}], one per LINE_KEYS, in that order.

    nights_rows: {"day", "labels", "flags"}. ratings: rested ratings, {"occurred_at", "tz", "value"}.
    intake: caffeine and alcohol logs, {"kind", "occurred_at", "tz", "value"}. busy: {"start_at", "end_at"}.
    code_plan: the rule plan's proposal."""
    evening = night - dt.timedelta(days=1)
    last = next((n for n in nights_rows if n["day"] == evening), None)
    lab = last["labels"] if last is not None else {}
    base = lab.get("baseline_28_days") or {}
    out = []

    def add(key, text, citable, off=False):
        out.append({"key": key, "text": f"{key}: {text}", "citable": citable, "off": off})

    def usual(metric):
        v = (base.get(metric) or {}).get("median")
        return None if v is None else v

    def pair(key, value, usual_value, fmt):
        last_text = NOT_RECORDED if value is None else fmt(value)
        usual_text = NOT_RECORDED if usual_value is None else fmt(round(usual_value))
        # Off is judged on the numbers the line shows; a missing value or usual is never off.
        rule = OFF.get(key)
        off = bool(rule and value is not None and usual_value is not None
                   and rule(round(float(value), 1), round(usual_value)))
        add(key, f"last night {last_text}; usual {usual_text}", value is not None, off)

    pair("sleep", lab.get("total_sleep_minutes"), usual("total_sleep_minutes"), lambda v: f"{_n(v)} min ({_hm(v)})")
    pair("fall_asleep", lab.get("minutes_to_fall_asleep"), usual("minutes_to_fall_asleep"), lambda v: f"{_n(v)} min")
    for key, label, metric in (("bedtime", "main_sleep_start_local_time", "bedtime_minutes_after_6pm"),
                               ("wake", "main_sleep_end_local_time", "wake_minutes_after_6pm")):
        value, u = lab.get(label), usual(metric)
        # A clock is floored to the minute, not rounded: as everywhere else.
        add(key, f"last night {value or NOT_RECORDED}; usual {NOT_RECORDED if u is None else _clock(u)}",
            value is not None)
    pair("efficiency", lab.get("sleep_efficiency_percent"), usual("sleep_efficiency_percent"), lambda v: f"{_n(v)}%")
    pair("hrv", lab.get("average_hrv_ms"), usual("average_hrv_ms"), lambda v: f"{_n(v)} ms")
    pair("resting_hr", lab.get("lowest_heart_rate_bpm"), usual("lowest_heart_rate_bpm"), lambda v: f"{_n(v)} bpm")
    pair("readiness", lab.get("oura_readiness_score"), _readiness_usual(nights_rows, evening), _n)
    add("workouts", *_workouts(lab))
    add("naps", *_naps(lab))
    add("rested", *_rested(ratings, evening))
    add("caffeine", *_intake(intake, "caffeine", "mg", evening))
    add("alcohol", *_intake(intake, "alcohol", "units", evening))
    add("busy_today", *_busy(busy, tz, evening, rules))
    first = facts.get("first_commitment_minutes_after_6pm")
    add("first_commitment", "none" if first is None else f"tomorrow {_clock(first)}", first is not None)
    add("code_plan", f"in bed {code_plan['bedtime_target_local'][11:16]}, wake {code_plan['wake_time_local'][11:16]}",
        True)
    return out


def _readiness_usual(nights_rows, evening):
    """The median readiness over usable nights in [evening − 28, evening − 1], at least 7 of them."""
    lo = evening - dt.timedelta(days=WINDOW_DAYS)
    vals = [n["labels"].get("oura_readiness_score") for n in nights_rows
            if lo <= n["day"] < evening and n["flags"].get("usable_for_baseline")]
    vals = [v for v in vals if v is not None]
    return statistics.median(vals) if len(vals) >= MIN_NIGHTS else None


def _workouts(lab):
    count = lab.get("workouts_day_before_count")
    if count is None:
        return NOT_RECORDED, False
    text = f"yesterday {count}"
    minutes = lab.get("workout_minutes_day_before")
    if count and minutes is not None:
        text += f", {_n(minutes)} min in all"
    intensity, hours = lab.get("last_workout_intensity"), lab.get("hours_from_last_workout_end_to_bedtime")
    last = []
    if count and intensity:
        last.append(f"last one {intensity}")
    if count and hours is not None:
        last.append(f"ended {_n(hours)} h before bed" if last else f"last one ended {_n(hours)} h before bed")
    if last:
        text += "; " + ", ".join(last)
    return text, True


def _naps(lab):
    count = lab.get("nap_count")
    if count is None:
        return NOT_RECORDED, False
    minutes = lab.get("nap_sleep_minutes")
    return (f"{count}, {_n(minutes)} min" if count and minutes is not None else f"{count}"), True


def _rested(ratings, evening):
    """The newest rating whose local date (in its own tz) is the evening: this morning's. (text, citable, off)"""
    today = [r for r in ratings if _local(r).date() == evening and r.get("value") is not None]
    if not today:
        return "not logged", False, False
    newest = max(today, key=lambda r: r["occurred_at"])
    return f"{_n(newest['value'])} of 5 this morning", True, newest["value"] <= RESTED_OFF_AT


def _intake(intake, kind, unit, evening):
    """Yesterday's logs of one kind: logged on evening − 1 in their own zone."""
    rows = [r for r in intake if r["kind"] == kind and _local(r).date() == evening - dt.timedelta(days=1)]
    if not rows:
        return "not logged", False
    parts = [f"yesterday {len(rows)}"]
    if all(r["value"] is not None for r in rows):
        parts.append(f"{_n(sum(r['value'] for r in rows))} {unit} in all")
    parts.append(f"last at {_local(max(rows, key=lambda r: r['occurred_at'])).strftime('%H:%M')}")
    return ", ".join(parts), True


def _busy(busy, tz, evening, rules):
    """Today's blocks from the calendar morning knob to midnight, clipped to it: start and end only."""
    z = zones.zone(tz)
    lo = dt.datetime.combine(evening, dt.time(0, 0)) + dt.timedelta(
        minutes=rules.value("calendar_morning_start_minutes_after_midnight"))
    hi = dt.datetime.combine(evening + dt.timedelta(days=1), dt.time(0, 0))
    spans = []
    for b in busy:
        s = b["start_at"].astimezone(z).replace(tzinfo=None)
        e = b["end_at"].astimezone(z).replace(tzinfo=None)
        if s < hi and e > lo:
            s, e = max(s, lo), min(e, hi)
            spans.append((s, e))
    if not spans:
        return "none", False
    text = ", ".join(f"{s:%H:%M}–{'24:00' if e == hi else f'{e:%H:%M}'}" for s, e in sorted(spans))
    return text, True


def _local(row) -> dt.datetime:
    return row["occurred_at"].astimezone(zones.zone(row["tz"]))


def _n(x) -> str:
    """370.0 → 370; 1.5 → 1.5."""
    x = round(float(x), 1)
    return str(int(x)) if x.is_integer() else str(x)


def _hm(minutes) -> str:
    m = int(minutes)
    return f"{m // 60} h {m % 60} min"


def _clock(minutes_after_6pm) -> str:
    return rule_plan.local_time(dt.date(2000, 1, 1), minutes_after_6pm)[11:16]
