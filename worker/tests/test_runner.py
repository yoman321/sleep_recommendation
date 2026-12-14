"""Gates W11 to W17 (plans/oura-nights.md): the worker's night builds against the database."""

import datetime as dt
import io
import json
import logging
import re
import threading
import time
import uuid

import psycopg
from psycopg.types.json import Jsonb

from sleepworker import db, jsonlog, runner

NOW = dt.datetime(2026, 12, 14, 15, 0, tzinfo=dt.UTC)
LABEL_LOCK = 7402218
SPAN = [dt.date(2026, 12, 1) + dt.timedelta(days=i) for i in range(12)]  # 12-01 .. 12-12


def at(minutes):
    return NOW + dt.timedelta(minutes=minutes)


def add_session(admin, uid, day, start, end, total, sleep_type="long_sleep", items=None):
    sid = uuid.uuid4().hex
    row = admin.execute(
        "INSERT INTO sleep_sessions (user_id, source, source_id, day, start_at, end_at, tz, sleep_type, "
        "total_sleep_seconds, latency_seconds, efficiency) VALUES (%s, 'oura', %s, %s, %s, %s, %s, %s, %s, 600, 88) "
        "RETURNING id",
        (uid, sid, day, start, end, start[-6:], sleep_type, total),
    ).fetchone()
    if items is not None:
        body = {"id": sid, "day": day, "type": sleep_type, "heart_rate": {"interval": 300, "items": items}}
        admin.execute(
            "INSERT INTO raw_payloads (user_id, provider, resource_type, external_id, body, content_hash) "
            "VALUES (%s, 'oura', 'sleep', %s, %s, %s)",
            (uid, sid, Jsonb(body), uuid.uuid4().hex),
        )
    return row[0]


def seed(admin, uid):
    """12 span days 2026-12-01..12: 12-05 only a fragment, 12-08 nothing, 12-07 the W2 night."""
    hr = [55] * 90 + [None] * 6
    for d in SPAN:
        if d == dt.date(2026, 12, 8):
            continue
        prev = d - dt.timedelta(days=1)
        if d == dt.date(2026, 12, 5):
            add_session(admin, uid, d.isoformat(), f"{d}T03:00:00-05:00", f"{d}T03:05:00-05:00", 90, "sleep")
        elif d == dt.date(2026, 12, 7):
            add_session(admin, uid, d.isoformat(), f"{prev}T23:59:00-05:00", f"{d}T08:30:30-05:00", 26070, items=hr)
        else:
            add_session(admin, uid, d.isoformat(), f"{prev}T23:00:00-05:00", f"{d}T07:00:00-05:00",
                        25000 + d.day * 60, items=hr)
    for kind, day, score in (("sleep", "2026-12-07", 81.25), ("readiness", "2026-12-07", 76.75),
                             ("activity", "2026-12-06", 66)):
        admin.execute(
            "INSERT INTO daily_scores (user_id, source, source_id, day, kind, score) VALUES (%s, 'oura', %s, %s, %s, %s)",
            (uid, uuid.uuid4().hex, day, kind, score),
        )
    admin.execute(
        "INSERT INTO workouts (user_id, source, source_id, sport, start_at, end_at, tz, intensity) "
        "VALUES (%s, 'oura', %s, 'walking', '2026-12-06T19:02:00-05:00', '2026-12-06T19:37:00-05:00', '-05:00', 'easy')",
        (uid, uuid.uuid4().hex),
    )
    admin.execute(
        "INSERT INTO time_series (user_id, source, metric, ts, value, attrs) "
        "VALUES (%s, 'oura', 'ring_battery', '2026-12-03T02:00:00-05:00', 80, '{\"in_charger\": false}')",
        (uid,),
    )


def runs(admin, uid):
    return admin.execute(
        "SELECT kind, label_version, from_day, to_day, outcome, nights_written FROM label_runs "
        "WHERE user_id = %s ORDER BY id", (uid,)).fetchall()


def night_rows(admin, uid):
    return {r[0]: r[1:] for r in admin.execute(
        "SELECT day, updated_at, computed_at, labels, flags, main_sleep_id FROM nights WHERE user_id = %s", (uid,))}


def source_snapshot(admin, uid):
    out = {}
    for t in ("sleep_sessions", "workouts", "daily_scores", "time_series", "connections"):
        out[t] = admin.execute(f"SELECT count(*), max(updated_at) FROM {t} WHERE user_id = %s", (uid,)).fetchone()
    out["users"] = admin.execute("SELECT updated_at FROM users WHERE id = %s", (uid,)).fetchone()
    out["raw_payloads"] = admin.execute("SELECT count(*), max(id) FROM raw_payloads WHERE user_id = %s", (uid,)).fetchone()
    out["sync_runs"] = admin.execute("SELECT count(*) FROM sync_runs WHERE user_id = %s", (uid,)).fetchone()
    return out


def run_due_at(db_url, minutes):
    conn = db.connect(db_url)
    try:
        runner.run_due(conn, at(minutes))
    finally:
        conn.close()


def capture_logs():
    buf = io.StringIO()
    h = logging.StreamHandler(buf)
    h.setFormatter(jsonlog.JsonFormatter())
    log = logging.getLogger("sleepworker")
    log.addHandler(h)
    log.setLevel(logging.DEBUG)
    return buf, h


def test_w11_to_w14_and_w17(db_url, admin, make_user):
    uid = make_user()
    seed(admin, uid)
    before = source_snapshot(admin, uid)
    buf, handler = capture_logs()
    try:
        # W11: full build.
        run_due_at(db_url, 0)
        assert runs(admin, uid) == [("full", "v1", dt.date(2026, 12, 1), dt.date(2026, 12, 14), "ok", 12)], "W11"
        rows = night_rows(admin, uid)
        assert sorted(rows) == SPAN, "W11 one night per span day"
        lab = rows[dt.date(2026, 12, 7)][2]
        assert (lab["total_sleep_minutes"], lab["bedtime_minutes_after_6pm"], lab["wake_minutes_after_6pm"]) == \
            (434.5, 359.0, 870.5), "W11 W2-shaped night"
        assert (lab["oura_sleep_score"], lab["oura_readiness_score"], lab["oura_activity_score_day_before"]) == \
            (81.3, 76.8, 66.0), "W11 scores"
        assert lab["workouts_day_before_count"] == 1
        assert rows[dt.date(2026, 12, 8)][3]["no_main_sleep"] is True
        assert rows[dt.date(2026, 12, 5)][3]["fragment_count"] == 1
        assert source_snapshot(admin, uid) == before, "W11 source tables unchanged"

        # W12: unchanged inputs change nothing.
        run_due_at(db_url, 61)
        assert runs(admin, uid)[1:] == [("recent", "v1", dt.date(2026, 12, 1), dt.date(2026, 12, 14), "ok", 0)], "W12"
        after = night_rows(admin, uid)
        assert {d: r[:2] for d, r in after.items()} == {d: r[:2] for d, r in rows.items()}, "W12 updated_at, computed_at"
        run_due_at(db_url, 62)
        assert len(runs(admin, uid)) == 2, "W12 no new row at +62 min"

        # W13: a change flows in.
        admin.execute("DELETE FROM sleep_sessions WHERE user_id = %s AND day = '2026-12-12'", (uid,))
        admin.execute("UPDATE sleep_sessions SET total_sleep_seconds = 27000 WHERE user_id = %s AND day = '2026-12-11'",
                      (uid,))
        run_due_at(db_url, 125)
        assert runs(admin, uid)[2] == ("recent", "v1", dt.date(2026, 12, 1), dt.date(2026, 12, 14), "ok", 2), "W13"
        w13 = night_rows(admin, uid)
        assert dt.date(2026, 12, 12) not in w13, "W13 out-of-span row deleted"
        assert w13[dt.date(2026, 12, 11)][2]["total_sleep_minutes"] == 450.0
        assert w13[dt.date(2026, 12, 11)][0] != after[dt.date(2026, 12, 11)][0], "W13 updated_at moved"
        for d in SPAN[:10]:
            assert w13[d][0] == after[d][0], f"W13 {d} unchanged"

        # W14: a failed build undoes everything.
        admin.execute("UPDATE sleep_sessions SET total_sleep_seconds = 24000 WHERE user_id = %s AND day = '2026-12-03'",
                      (uid,))
        fn = "w14_raise_" + uuid.uuid4().hex
        admin.execute(f"""
            CREATE FUNCTION {fn}() RETURNS trigger LANGUAGE plpgsql AS $$
            BEGIN
                IF NEW.user_id = '{uid}' AND NEW.day = '2026-12-03' THEN
                    RAISE EXCEPTION 'w14 forced failure';
                END IF;
                RETURN NEW;
            END $$""")
        admin.execute(f"CREATE TRIGGER {fn} BEFORE INSERT OR UPDATE ON nights FOR EACH ROW EXECUTE FUNCTION {fn}()")
        try:
            run_due_at(db_url, 190)
            assert runs(admin, uid)[3] == ("recent", "v1", dt.date(2026, 12, 1), dt.date(2026, 12, 14), "failed", 0), "W14"
            assert night_rows(admin, uid) == w13, "W14 nights exactly as before"
            run_due_at(db_url, 195)
            assert len(runs(admin, uid)) == 4, "W14 no new row 5 min later"
        finally:
            admin.execute(f"DROP TRIGGER IF EXISTS {fn} ON nights")
            admin.execute(f"DROP FUNCTION IF EXISTS {fn}()")
        run_due_at(db_url, 256)
        assert runs(admin, uid)[4][4] == "ok", "W14 ok after the trigger is dropped"
    finally:
        logging.getLogger("sleepworker").removeHandler(handler)

    # W17: logs hold no user id, date or fixture value.
    lines = [json.loads(line) for line in buf.getvalue().splitlines() if line.strip()]
    builds = [line for line in lines if "kind" in line]
    assert len(builds) == 5, "W17 one line per build"
    assert all("outcome" in line for line in builds)
    for line in lines:
        line.pop("time", None)
        for k, v in line.items():
            if isinstance(v, str):
                assert str(uid) not in v, f"W17 user id in {k}"
                assert not re.search(r"\d{4}-\d{2}-\d{2}", v), f"W17 date in {k}: {v}"
            if k != "duration_ms":
                assert v not in (434.5, 81.25, 76.75), f"W17 fixture value in {k}"


def test_w15_two_workers(db_url, admin, make_user):
    uid = make_user()
    seed(admin, uid)
    holder = psycopg.connect(db_url, autocommit=True)
    holder.execute("SELECT pg_advisory_lock(%s, hashtext(%s::text))", (LABEL_LOCK, str(uid)))
    errors = []

    def worker():
        try:
            run_due_at(db_url, 0)
        except Exception as e:  # noqa: BLE001 - reported below
            errors.append(e)

    threads = [threading.Thread(target=worker) for _ in range(2)]
    for t in threads:
        t.start()
    deadline = time.monotonic() + 10
    while time.monotonic() < deadline:
        waiting = admin.execute(
            "SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted AND classid = %s",
            (LABEL_LOCK,)).fetchone()[0]
        if waiting >= 2:
            break
        time.sleep(0.02)
    assert waiting >= 2, "both workers should be waiting on the label lock"
    holder.execute("SELECT pg_advisory_unlock(%s, hashtext(%s::text))", (LABEL_LOCK, str(uid)))
    holder.close()
    for t in threads:
        t.join(30)
    assert not errors, errors
    assert len(runs(admin, uid)) == 1, "W15 exactly one label_runs row"
    assert sorted(night_rows(admin, uid)) == SPAN


def test_w16_isolation(db_url, admin, make_user):
    a, b = make_user(), make_user()
    seed(admin, a)
    run_due_at(db_url, 0)
    assert len(runs(admin, a)) == 1
    assert runs(admin, b) == []
    assert night_rows(admin, b) == {}
