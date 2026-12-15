"""Gates W1 to W4, W6 to W8 (plans/oura-nights.md): night rules v1, pure."""

import datetime as dt
import json
import math
import random
import re
from pathlib import Path

import pandas as pd

from sleepworker import nights
from frames import battery, build, hr_doc, inputs, score, session, workout

FULL_HR = [60] * 100  # coverage 1.0, so a night is usable unless a test says otherwise


def one_night(sessions, **kw):
    """Build night 2026-12-07 from these sessions (and any other inputs)."""
    docs = kw.pop("hr_docs", [hr_doc(s, FULL_HR) for s in sessions])
    got = build(inputs(sessions=sessions, hr_docs=docs, **kw), "2026-12-01", "2026-12-14")
    return got["2026-12-07"]


# W1 ---------------------------------------------------------------------------


def test_w1a_long_sleep_beats_late_nap():
    main = session("2026-12-07", "2026-12-06T23:00:00-05:00", "2026-12-07T07:00:00-05:00", 26040)
    nap = session("2026-12-07", "2026-12-07T14:00:00-05:00", "2026-12-07T16:00:00-05:00", 6300, "late_nap")
    n = one_night([main, nap])
    assert n["main_sleep_id"] == main["id"]
    assert n["labels"]["nap_count"] == 1
    assert n["labels"]["refs"]["nap_sleep_ids"] == [nap["id"]]


def test_w1b_only_a_fragment():
    frag = session("2026-12-07", "2026-12-07T03:00:00-05:00", "2026-12-07T03:20:00-05:00", 570, "sleep")
    n = one_night([frag])
    assert n["main_sleep_id"] is None
    assert n["flags"]["no_main_sleep"] is True
    assert n["flags"]["fragment_count"] == 1
    assert n["labels"]["nap_count"] == 0


def test_w1c_fragment_listed():
    frag = session("2026-12-07", "2026-12-06T21:00:00-05:00", "2026-12-06T21:05:00-05:00", 90, "sleep")
    main = session("2026-12-07", "2026-12-06T23:00:00-05:00", "2026-12-07T07:00:00-05:00", 26040)
    n = one_night([frag, main])
    assert n["main_sleep_id"] == main["id"]
    assert n["flags"]["fragment_count"] == 1
    assert n["labels"]["refs"]["fragment_sleep_ids"] == [frag["id"]]


def test_w1d_longer_long_sleep_wins():
    a = session("2026-12-07", "2026-12-06T22:00:00-05:00", "2026-12-07T04:00:00-05:00", 20000)
    b = session("2026-12-07", "2026-12-07T04:30:00-05:00", "2026-12-07T12:00:00-05:00", 25000)
    n = one_night([a, b])
    assert n["main_sleep_id"] == b["id"]
    assert n["labels"]["refs"]["nap_sleep_ids"] == [a["id"]]
    assert n["labels"]["nap_count"] == 1


def test_w1e_tie_earlier_start_wins():
    a = session("2026-12-07", "2026-12-07T04:30:00-05:00", "2026-12-07T12:00:00-05:00", 25000)
    b = session("2026-12-07", "2026-12-06T22:00:00-05:00", "2026-12-07T04:00:00-05:00", 25000)
    n = one_night([a, b])
    assert n["main_sleep_id"] == b["id"]


def test_w1f_null_total_is_fragment():
    a = session("2026-12-07", "2026-12-06T23:00:00-05:00", "2026-12-07T07:00:00-05:00", None)
    n = one_night([a])
    assert n["main_sleep_id"] is None
    assert n["flags"]["fragment_count"] == 1


def test_w1g_rest_is_counted_not_a_fragment():
    main = session("2026-12-07", "2026-12-06T23:00:00-05:00", "2026-12-07T07:00:00-05:00", 26040)
    rest = session("2026-12-07", "2026-12-07T13:00:00-05:00", "2026-12-07T13:20:00-05:00", 600, "rest")
    n = one_night([main, rest])
    assert n["flags"]["rest_session_count"] == 1
    assert n["flags"]["fragment_count"] == 0
    assert n["labels"]["nap_count"] == 0


def test_w1h_null_score_row():
    main = session("2026-12-07", "2026-12-06T23:00:00-05:00", "2026-12-07T07:00:00-05:00", 26040)
    sc = score("2026-12-07", "sleep", None)
    n = one_night([main], scores=[sc])
    assert n["labels"]["oura_sleep_score"] is None
    assert "oura_sleep_score" in n["flags"]["missing_scores"]
    assert n["labels"]["refs"]["oura_sleep_score_id"] == sc["id"]


# W2 ---------------------------------------------------------------------------

W2_START = "2026-12-06T23:59:00-05:00"
W2_END = "2026-12-07T08:30:30-05:00"


def test_w2_label_values():
    main = session("2026-12-07", W2_START, W2_END, 26070)
    scores = [
        score("2026-12-07", "sleep", 80),
        score("2026-12-07", "readiness", 77),
        score("2026-12-06", "activity", 66),
        score("2026-12-07", "activity", 99),
    ]
    lab = one_night([main], scores=scores)["labels"]
    assert lab["main_sleep_start_local_time"] == "23:59"
    assert lab["main_sleep_end_local_time"] == "08:30"
    assert lab["bedtime_minutes_after_6pm"] == 359.0
    assert lab["wake_minutes_after_6pm"] == 870.5
    assert lab["sleep_midpoint_minutes_after_6pm"] == 614.8
    assert lab["time_in_bed_minutes"] == 511.5
    assert lab["total_sleep_minutes"] == 434.5
    assert lab["timezone_offset"] == "-05:00"
    assert lab["average_hrv_ms"] is None
    assert (lab["oura_sleep_score"], lab["oura_readiness_score"], lab["oura_activity_score_day_before"]) == (80, 77, 66)


def test_w2_missing_readiness():
    main = session("2026-12-07", W2_START, W2_END, 26070)
    scores = [score("2026-12-07", "sleep", 80), score("2026-12-06", "activity", 66)]
    n = one_night([main], scores=scores)
    assert n["labels"]["oura_readiness_score"] is None
    assert n["flags"]["missing_scores"] == ["oura_readiness_score"]


def test_w2_half_away_from_zero():
    main = session("2026-12-07", W2_START, W2_END, 26055)  # 434.25 minutes
    assert one_night([main])["labels"]["total_sleep_minutes"] == 434.3


def test_w2_no_main_sleep_keeps_all_baseline_keys():
    frag = session("2026-12-07", "2026-12-07T03:00:00-05:00", "2026-12-07T03:05:00-05:00", 90, "sleep")
    lab = one_night([frag])["labels"]
    assert sorted(lab["baseline_28_days"]) == sorted(nights.BASELINE_METRICS)
    assert sorted(lab["difference_from_baseline"]) == sorted(nights.BASELINE_METRICS)
    assert all(v is None for v in lab["difference_from_baseline"].values())


# W3 ---------------------------------------------------------------------------


def test_w3_workout_labels():
    main = session("2026-12-07", W2_START, W2_END, 26070)
    ws = [
        workout("2026-12-06T19:02:00-05:00", "2026-12-06T19:37:00-05:00", "walking", "easy"),
        workout("2026-12-05T22:00:00-05:00", "2026-12-05T23:00:00-05:00", "running", "hard"),
        workout("2026-12-07T07:00:00-05:00", "2026-12-07T07:30:00-05:00", "cycling", "moderate"),
    ]
    lab = one_night([main], workouts=ws)["labels"]
    assert lab["workouts_day_before_count"] == 1
    assert lab["workout_minutes_day_before"] == 35.0
    assert lab["last_workout_sport"] == "walking"
    assert lab["last_workout_intensity"] == "easy"
    assert lab["last_workout_end_local_time"] == "19:37"
    assert lab["hours_from_last_workout_end_to_bedtime"] == 4.4


def test_w3_no_workouts():
    lab = one_night([session("2026-12-07", W2_START, W2_END, 26070)])["labels"]
    assert lab["workouts_day_before_count"] == 0
    assert lab["workout_minutes_day_before"] == 0.0
    for k in ("last_workout_sport", "last_workout_intensity", "last_workout_end_local_time",
              "hours_from_last_workout_end_to_bedtime"):
        assert lab[k] is None


def test_w3_no_main_sleep_all_null():
    frag = session("2026-12-07", "2026-12-07T03:00:00-05:00", "2026-12-07T03:05:00-05:00", 90, "sleep")
    ws = [workout("2026-12-06T19:02:00-05:00", "2026-12-06T19:37:00-05:00")]
    lab = one_night([frag], workouts=ws)["labels"]
    for k in ("workouts_day_before_count", "workout_minutes_day_before", "last_workout_sport",
              "last_workout_intensity", "last_workout_end_local_time", "hours_from_last_workout_end_to_bedtime"):
        assert lab[k] is None


def test_w3_window_ends():
    main = session("2026-12-07", W2_START, W2_END, 26070)
    ws = [
        workout("2026-12-05T23:00:00-05:00", "2026-12-05T23:59:00-05:00"),  # ends exactly 24 h before
        workout("2026-12-06T23:30:00-05:00", "2026-12-06T23:59:00-05:00"),  # ends exactly at the start
    ]
    lab = one_night([main], workouts=ws)["labels"]
    assert lab["workouts_day_before_count"] == 1
    assert lab["hours_from_last_workout_end_to_bedtime"] == 0.0


# W4 ---------------------------------------------------------------------------

MAIN = ("2026-12-07", "2026-12-06T23:00:00-05:00", "2026-12-07T07:00:00-05:00", 26040)


def flags_with(items=None, docs=True, battery_samples=(), extra_sessions=()):
    main = session(*MAIN)
    d = [hr_doc(main, items)] if docs else []
    return one_night([main, *extra_sessions], hr_docs=d, battery_samples=battery_samples)["flags"]


def test_w4_coverage():
    f = flags_with([60] * 91 + [None] * 8)
    assert f["heart_rate_coverage_fraction"] == 0.919
    assert f["usable_for_baseline"] is True
    f = flags_with([60] * 75 + [None] * 25)
    assert f["heart_rate_coverage_fraction"] == 0.75
    assert f["usable_for_baseline"] is True
    f = flags_with([60] * 74 + [None] * 26)
    assert f["heart_rate_coverage_fraction"] == 0.74
    assert f["unusable_reasons"] == ["low_heart_rate_coverage"]
    f = flags_with(docs=False)
    assert f["heart_rate_coverage_fraction"] is None
    assert f["unusable_reasons"] == ["no_heart_rate_data"]


def test_w4_charger():
    inside = "2026-12-07T02:00:00-05:00"
    f = flags_with(FULL_HR, battery_samples=[battery(inside, True)])
    assert f["ring_in_charger_during_sleep"] is True
    assert "ring_in_charger" in f["unusable_reasons"]
    f = flags_with(FULL_HR, battery_samples=[battery(inside, False), battery("2026-12-07T03:00:00-05:00", False)])
    assert f["ring_in_charger_during_sleep"] is False
    f = flags_with(FULL_HR, battery_samples=[battery("2026-12-07T12:00:00-05:00", True)])
    assert f["ring_in_charger_during_sleep"] is None
    f = flags_with(FULL_HR, battery_samples=[battery(inside, None)])
    assert f["ring_in_charger_during_sleep"] is None


def test_w4_timezone_change():
    prev = session("2026-12-06", "2026-12-05T23:00:00-05:00", "2026-12-06T07:00:00-05:00", 26040)
    this = session("2026-12-07", "2026-12-07T00:00:00+01:00", "2026-12-07T08:00:00+01:00", 26040)
    got = build(inputs(sessions=[prev, this], hr_docs=[hr_doc(prev, FULL_HR), hr_doc(this, FULL_HR)]),
                "2026-12-01", "2026-12-14")
    assert got["2026-12-07"]["flags"]["timezone_changed_since_previous_night"] is True
    # Previous night has only a fragment.
    prev_frag = session("2026-12-06", "2026-12-06T03:00:00-05:00", "2026-12-06T03:05:00-05:00", 90, "sleep")
    got = build(inputs(sessions=[prev_frag, this], hr_docs=[hr_doc(this, FULL_HR)]), "2026-12-01", "2026-12-14")
    assert got["2026-12-07"]["flags"]["timezone_changed_since_previous_night"] is None
    # This night has no main sleep.
    this_frag = session("2026-12-07", "2026-12-07T03:00:00-05:00", "2026-12-07T03:05:00-05:00", 90, "sleep")
    got = build(inputs(sessions=[prev, this_frag], hr_docs=[hr_doc(prev, FULL_HR)]), "2026-12-01", "2026-12-14")
    assert got["2026-12-07"]["flags"]["timezone_changed_since_previous_night"] is None


# W6 ---------------------------------------------------------------------------


def generated_history(seed=7, days=60):
    rnd = random.Random(seed)
    first = dt.date(2026, 10, 16)
    sessions, workouts, scores, docs, batt = [], [], [], [], []
    for i in range(days):
        day = first + dt.timedelta(days=i)
        tz = "-05:00" if i < 50 else "+01:00"  # a zone change inside the recent window
        if rnd.random() < 0.1 and i not in (49, 50):
            continue  # a gap
        bed = dt.datetime.combine(day - dt.timedelta(days=1), dt.time(22, 0)) + dt.timedelta(minutes=rnd.randint(0, 150))
        dur = rnd.randint(300, 540)
        start = bed.isoformat() + tz
        end = (bed + dt.timedelta(minutes=dur)).isoformat() + tz
        s = session(day.isoformat(), start, end, dur * 50 + rnd.randint(0, 600),
                    latency_seconds=rnd.choice([None, 300, 600, 900]), efficiency=rnd.randint(70, 95),
                    avg_hrv_ms=rnd.choice([None, 40.5, 55.25]), lowest_heart_rate=rnd.randint(45, 60))
        sessions.append(s)
        if rnd.random() < 0.85:
            docs.append(hr_doc(s, [60] * rnd.randint(60, 100) + [None] * rnd.randint(0, 30)))
        if rnd.random() < 0.15:
            fs = (bed - dt.timedelta(hours=2)).isoformat() + tz
            fe = (bed - dt.timedelta(hours=2) + dt.timedelta(seconds=90)).isoformat() + tz
            sessions.append(session(day.isoformat(), fs, fe, 90, "sleep"))
        if rnd.random() < 0.2:
            ns = dt.datetime.combine(day, dt.time(14, 0)).isoformat() + tz
            ne = dt.datetime.combine(day, dt.time(15, 30)).isoformat() + tz
            sessions.append(session(day.isoformat(), ns, ne, 4000, "late_nap"))
        if rnd.random() < 0.5:
            ws = dt.datetime.combine(day - dt.timedelta(days=1), dt.time(17, 0)) + dt.timedelta(minutes=rnd.randint(0, 200))
            workouts.append(workout(ws.isoformat() + tz, (ws + dt.timedelta(minutes=40)).isoformat() + tz,
                                    rnd.choice(["walking", "running"]), rnd.choice(["easy", "hard"])))
        for kind, d in (("sleep", day), ("readiness", day), ("activity", day - dt.timedelta(days=1))):
            if rnd.random() < 0.9:
                scores.append(score(d.isoformat(), kind, rnd.randint(50, 95)))
        if rnd.random() < 0.3:
            batt.append(battery((bed + dt.timedelta(hours=2)).isoformat() + tz, rnd.random() < 0.3))
    return inputs(sessions, workouts, scores, docs, batt)


def cut(inp, window_from, window_to):
    r = nights.input_range(window_from, window_to)
    def by_day(df, key):
        a, b = r[key]
        return df[(df["day"] >= a) & (df["day"] <= b)]
    def by_ts(df, col, key):
        a, b = r[key]
        return df[(df[col] >= a) & (df[col] < b)]
    return nights.Inputs(
        sessions=by_day(inp.sessions, "sessions_days"),
        workouts=by_ts(inp.workouts, "end_at", "workouts_ts"),
        scores=by_day(inp.scores, "scores_days"),
        hr_docs=by_day(inp.hr_docs, "documents_days"),
        battery=by_ts(inp.battery, "ts", "battery_ts"),
    )


def test_w6_recent_equals_full():
    inp = generated_history()
    first_day, last_day = inp.sessions["day"].min(), inp.sessions["day"].max()
    full = {r["day"]: r for r in nights.build_nights(inp, first_day, last_day)}
    w_from = last_day - dt.timedelta(days=13)
    recent = nights.build_nights(cut(inp, w_from, last_day), w_from, last_day, first_day=first_day, last_day=last_day)
    assert len(recent) == 14
    assert any(r["flags"]["timezone_changed_since_previous_night"] for r in recent)
    assert any(r["labels"]["baseline_28_days"]["total_sleep_minutes"]["median"] is not None for r in recent)
    for r in recent:
        f = full[r["day"]]
        assert r["main_sleep_id"] == f["main_sleep_id"], r["day"]
        assert r["labels"] == f["labels"], r["day"]
        assert r["flags"] == f["flags"], r["day"]


# W7 ---------------------------------------------------------------------------


def test_w7_span():
    s1 = session("2026-12-01", "2026-11-30T23:00:00-05:00", "2026-12-01T07:00:00-05:00", 26040)
    s3 = session("2026-12-03", "2026-12-02T23:00:00-05:00", "2026-12-03T07:00:00-05:00", 26040)
    s4 = session("2026-12-04", "2026-12-04T03:00:00-05:00", "2026-12-04T03:05:00-05:00", 90, "sleep")
    got = build(inputs(sessions=[s1, s3, s4]), "2026-12-01", "2026-12-14")
    assert sorted(got) == ["2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04"]
    assert got["2026-12-02"]["flags"]["no_main_sleep"] is True
    assert got["2026-12-04"]["flags"]["no_main_sleep"] is True
    assert got["2026-12-04"]["flags"]["fragment_count"] == 1


# W8 ---------------------------------------------------------------------------

SPEC = Path(__file__).resolve().parents[2] / "docs" / "label-spec.md"


def spec_tables():
    out, section = {}, None
    for line in SPEC.read_text().splitlines():
        if line.startswith("## "):
            section = line[3:].strip()
            out[section] = []
            continue
        m = re.match(r"^\|\s*`([^`]+)`\s*\|\s*(.*?)\s*\|$", line)
        if m and section:
            out[section].append((m.group(1), m.group(2)))
    return out


def no_nan(v):
    if isinstance(v, float):
        return not math.isnan(v)
    if isinstance(v, dict):
        return all(no_nan(x) for x in v.values())
    if isinstance(v, list):
        return all(no_nan(x) for x in v)
    return True


def test_w8_keys_and_spec():
    full = session(*MAIN, deep_seconds=3600, rem_seconds=5400, light_seconds=14000, awake_seconds=1800,
                   latency_seconds=600, efficiency=88, avg_hrv_ms=45.5, lowest_heart_rate=50, avg_heart_rate=56.5)
    rich = one_night([full], scores=[score("2026-12-07", "sleep", 80)],
                     workouts=[workout("2026-12-06T19:02:00-05:00", "2026-12-06T19:37:00-05:00")],
                     battery_samples=[battery("2026-12-07T02:00:00-05:00", False)])
    bare = build(inputs(sessions=[session("2026-12-09", "2026-12-09T03:00:00-05:00",
                                          "2026-12-09T03:05:00-05:00", 90, "sleep")]),
                 "2026-12-01", "2026-12-14", first_day="2026-12-07")["2026-12-08"]
    for n in (rich, bare):
        assert list(n["labels"]) == nights.LABEL_KEYS
        assert list(n["flags"]) == nights.FLAG_KEYS
        assert no_nan(n["labels"]) and no_nan(n["flags"])
        json.dumps(n["labels"], allow_nan=False)
        json.dumps(n["flags"], allow_nan=False)
    t = spec_tables()
    for section, keys in (("Labels", nights.LABEL_KEYS), ("Flags", nights.FLAG_KEYS),
                          ("Flat columns", list(nights.flatten_night(rich["day"], rich["labels"], rich["flags"])))):
        got = [k for k, _ in t.get(section, [])]
        assert sorted(got) == sorted(keys), section
        assert len(got) == len(set(got)), section
        assert all(sentence for _, sentence in t[section]), section
    flat = nights.flatten_night(rich["day"], rich["labels"], {**rich["flags"], "unusable_reasons": ["a", "b"]})
    assert flat["unusable_reasons"] == "a;b"
    assert "refs" not in flat
    assert flat["day"] == "2026-12-07"
