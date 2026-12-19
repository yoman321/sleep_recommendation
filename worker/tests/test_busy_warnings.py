"""Gates G1, G1b, G2, G3 and G11 (plans/short-night-warning.md): the code-made calendar warnings.

The plan is web/tests/fixtures/day-plan.json: Toronto (UTC-5), evening 2026-12-15, wind-down 22:35,
bed 23:35, wake 2026-12-16T07:45. B is dx.blocks() (first commitment 08:30).
"""

import copy
import datetime as dt
import json
import pathlib

import day_fixtures as dx
import plan_fixtures as fx
from sleepworker import busy_warnings

FIXTURE = pathlib.Path(__file__).resolve().parents[2] / "web" / "tests" / "fixtures" / "day-plan.json"
TZ, EVENING, NIGHT = dx.TZ, dx.EVENING, dx.NIGHT
AFTER = NIGHT + dt.timedelta(days=1)
B = dx.blocks()
KEYS = ("late_busy", "early_start")


def plan(**times):
    p = json.loads(FIXTURE.read_text())
    for k in KEYS:
        p.pop(k, None)  # a plan as the planner makes it, before add_warnings
    return p | times


def rules():
    return fx.load()[1]


def late(warning, start, end):
    return {"warning": warning, "start_utc": f"2026-12-16T{start}:00Z", "end_utc": f"2026-12-16T{end}:00Z"}


INTO, PAST = "busy_into_wind_down", "busy_past_bedtime"


def test_g1_late_busy():
    r, p = rules(), plan()
    extras = [
        [],
        [dx.block(EVENING, "21:00", "22:35")],
        [dx.block(EVENING, "22:00", "23:00")],
        [dx.block(EVENING, "22:00", "23:35")],
        [dx.block(EVENING, "23:00", "00:30", NIGHT)],
        [dx.block(EVENING, "21:30", "22:00"), dx.block(EVENING, "23:00", "23:50")],
        [dx.block(NIGHT, "01:00", "02:00")],
        [dx.block(NIGHT, "04:00", "05:00")],
        [dx.block(EVENING, "00:00", "00:00", NIGHT)],
        [dx.block(NIGHT, "00:00", "00:00", AFTER)],
        [dx.block(EVENING, "22:00", "06:00", NIGHT)],
        [dx.block(EVENING, "03:00", "23:00")],
    ]
    got = [busy_warnings.late_busy(p, B + e, TZ, r) for e in extras]
    assert got == [
        None,
        None,
        late(INTO, "03:00", "04:00"),
        late(INTO, "03:00", "04:35"),
        late(PAST, "04:00", "05:30"),
        late(PAST, "04:00", "04:50"),
        late(PAST, "06:00", "07:00"),
        None,
        None,
        None,
        None,
        None,
    ]


def test_g1b_wake_before_4am():
    r = rules()
    p = plan(wake_time_local="2026-12-16T03:30", bedtime_target_local="2026-12-15T20:15",
             wind_down_start_local="2026-12-15T19:15")
    extras = [
        [dx.block(NIGHT, "03:00", "03:45")],
        [dx.block(NIGHT, "03:30", "03:50")],
        [dx.block(NIGHT, "02:00", "03:00")],
        [dx.block(NIGHT, "02:00", "03:00"), dx.block(NIGHT, "03:30", "03:50")],
    ]
    got = [busy_warnings.late_busy(p, B + e, TZ, r) for e in extras]
    assert got == [
        late(PAST, "08:00", "08:45"),
        None,
        late(PAST, "07:00", "08:00"),
        late(PAST, "07:00", "08:00"),
    ]


def test_g2_the_plans_own_times_count():
    r = rules()
    busy = B + [dx.block(EVENING, "22:30", "23:20")]
    moved = plan(bedtime_target_local="2026-12-15T23:05", wind_down_start_local="2026-12-15T22:05")
    got = [busy_warnings.late_busy(plan(), busy, TZ, r), busy_warnings.late_busy(moved, busy, TZ, r)]
    assert got == [late(INTO, "03:30", "04:20"), late(PAST, "03:30", "04:20")]


def test_g11_early_start():
    r, p = rules(), plan()
    cases = [
        (B, 45),
        (B, 46),
        (B + [dx.block(NIGHT, "07:30", "08:00")], 45),
        (B + [dx.block(NIGHT, "03:30", "03:50")], 45),
        ([dx.block(EVENING, "09:30", "10:00"), dx.block(NIGHT, "12:00", "13:00")], 45),
        ([], 45),
    ]
    got = [busy_warnings.early_start(p, busy, TZ, r, prep) for busy, prep in cases]
    assert got == [
        None,
        {"start_utc": "2026-12-16T13:30:00Z", "prep_minutes": 46},
        {"start_utc": "2026-12-16T12:30:00Z", "prep_minutes": 45},
        None,
        None,
        None,
    ]


def test_g3_only_start_and_end_are_read():
    r, p = rules(), plan()
    busy = [b | {"title": "SENTINEL"} for b in B + [dx.block(EVENING, "23:00", "00:30", NIGHT)]]
    lb = busy_warnings.late_busy(p, busy, TZ, r)
    es = busy_warnings.early_start(p, busy, TZ, r, 46)
    assert set(lb or {}) == {"warning", "start_utc", "end_utc"}, lb
    assert set(es or {}) == {"start_utc", "prep_minutes"}, es
    assert "SENTINEL" not in json.dumps(lb) and "SENTINEL" not in json.dumps(es)

    q = copy.deepcopy(p)
    busy_warnings.add_warnings(q, busy, TZ, r, 46)
    assert {k: q.get(k, "missing") for k in KEYS} == {
        "late_busy": late(PAST, "04:00", "05:30"),
        "early_start": {"start_utc": "2026-12-16T13:30:00Z", "prep_minutes": 46},
    }
    assert {k: v for k, v in q.items() if k not in KEYS} == p
    assert q["warnings"] == p["warnings"] and q["explanation"] == p["explanation"]
