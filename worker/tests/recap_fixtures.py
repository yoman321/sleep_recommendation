"""The fixed example of plans/recap-advice.md "Gates", as test data (test helper).

plans/day-plan.md's example: Toronto, evening 2026-12-15, night 2026-12-16,
plan 05:00, bed 23:35, wake 07:45, caffeine 14:35, workout 19:35. 18 older
nights, last night's labels and baselines as the plan's table, rating 2,
the three blocks, caffeine and alcohol logs on 2026-12-14, and two caffeine
logs (2026-12-13 23:00, 2026-12-15 07:00) that must not count.
"""

import copy
import datetime as dt

import day_fixtures as dx
import plan_fixtures as fx
from sleepworker import facts, recap, rule_plan

TZ, EVENING, NIGHT = dx.TZ, dx.EVENING, dx.NIGHT
YESTERDAY = EVENING - dt.timedelta(days=1)

BASELINE = {
    "total_sleep_minutes": 440.0, "bedtime_minutes_after_6pm": 390.0, "wake_minutes_after_6pm": 880.0,
    "sleep_midpoint_minutes_after_6pm": 635.0, "minutes_to_fall_asleep": 10.0, "sleep_efficiency_percent": 90.0,
    "average_hrv_ms": 45.0, "lowest_heart_rate_bpm": 54.0,
}
REF_ID = "7d2f0c1e-4b6a-4f3e-9a51-2c8d9e0f1a2b"  # an id in labels.refs: never in a prompt

TEXTS = [
    "sleep: last night 370 min (6 h 10 min); usual 440 min (7 h 20 min)",
    "fall_asleep: last night 22 min; usual 10 min",
    "bedtime: last night 00:20; usual 00:30",
    "wake: last night 07:45; usual 08:40",
    "efficiency: last night 83%; usual 90%",
    "hrv: last night 38 ms; usual 45 ms",
    "resting_hr: last night 58 bpm; usual 54 bpm",
    "readiness: last night 62; usual not recorded",
    "workouts: yesterday 1, 55 min in all; last one hard, ended 1.5 h before bed",
    "naps: 0",
    "rested: 2 of 5 this morning",
    "caffeine: yesterday 2, 190 mg in all, last at 15:10",
    "alcohol: yesterday 2, 3 units in all, last at 21:40",
    "busy_today: 09:30–10:00, 14:00–16:00",
    "first_commitment: tomorrow 08:30",
    "code_plan: in bed 23:35, wake 07:45",
]
KEYS = [t.split(":", 1)[0] for t in TEXTS]


def last_night_labels(**change):
    labels = {
        "main_sleep_start_local_time": "00:20", "main_sleep_end_local_time": "07:45",
        "bedtime_minutes_after_6pm": 380.0, "wake_minutes_after_6pm": 825.0, "total_sleep_minutes": 370.0,
        "minutes_to_fall_asleep": 22.0, "sleep_efficiency_percent": 83.0, "average_hrv_ms": 38.0,
        "lowest_heart_rate_bpm": 58.0, "oura_readiness_score": 62.0,
        "workouts_day_before_count": 1, "workout_minutes_day_before": 55.0, "last_workout_sport": "running",
        "last_workout_intensity": "hard", "last_workout_end_local_time": "22:50",
        "hours_from_last_workout_end_to_bedtime": 1.5, "nap_count": 0, "nap_sleep_minutes": None,
        "baseline_28_days": {m: {"median": v, "nights_used": 18} for m, v in BASELINE.items()},
        "refs": {"nap_sleep_ids": [], "fragment_sleep_ids": [REF_ID]},
    }
    labels.update(change)
    return labels


def rows(last=True, **change):
    """18 older nights (wake 880, 10 min to fall asleep, 450 min), then last night (day EVENING)."""
    out = [fx.night_row(EVENING - dt.timedelta(days=1 + i)) for i in range(18)]
    if last:
        out.append({"day": EVENING, "labels": last_night_labels(**change),
                    "flags": {"usable_for_baseline": True, "unusable_reasons": []}})
    return out


def ratings():
    return [fx.rating(EVENING, 2)]


def log(kind, day, hhmm, value):
    return {"kind": kind, "occurred_at": dx.at(day, hhmm), "tz": TZ, "value": value}


def intake():
    return [
        log("caffeine", YESTERDAY, "08:10", 90.0), log("caffeine", YESTERDAY, "15:10", 100.0),
        log("alcohol", YESTERDAY, "19:00", 1.0), log("alcohol", YESTERDAY, "21:40", 2.0),
        log("caffeine", YESTERDAY - dt.timedelta(days=1), "23:00", 50.0), log("caffeine", EVENING, "07:00", 80.0),
    ]


def blocks(*extra):
    return dx.blocks(*extra)


def make_facts(night_rows=None, rating_rows=None, busy=None):
    _, r = fx.load()
    return facts.compute_facts(rows() if night_rows is None else night_rows,
                               ratings() if rating_rows is None else rating_rows, NIGHT, r,
                               busy=blocks() if busy is None else busy, prep_minutes=dx.PREP, tz=TZ)


def code_plan(f=None):
    df, r = fx.load()
    f = make_facts() if f is None else f
    return copy.deepcopy(rule_plan.make_rule_plan(f, r, df, tz=TZ, night=NIGHT,
                                                  plan_time=dx.plan_time())["proposal"])


def lines(night_rows=None, rating_rows=None, intake_rows=None, busy=None):
    """build_recap on the example; any part can be swapped."""
    _, r = fx.load()
    night_rows = rows() if night_rows is None else night_rows
    rating_rows = ratings() if rating_rows is None else rating_rows
    busy = blocks() if busy is None else busy
    f = make_facts(night_rows, rating_rows, busy)
    return recap.build_recap(night_rows, rating_rows, intake() if intake_rows is None else intake_rows, busy, TZ,
                             NIGHT, f, code_plan(f), rules=r)


def text_of(recap_lines, key):
    found = [x for x in recap_lines if x["key"] == key]
    assert len(found) == 1, (key, recap_lines)
    return found[0]
