"""Gates P10 to P14 (plans/sleep-plan.md): plans made by the worker, against the database.

Users get seeded `nights` rows directly and no sleep_sessions, and the gates
call plan_due, never the night build.
"""

import datetime as dt
import hashlib
import io
import json
import logging
import re
import threading
import uuid
from pathlib import Path
from zoneinfo import ZoneInfo

from psycopg.types.json import Jsonb

import plan_fixtures as fx
from sleepworker import db, jsonlog, planner, prompt, runner

TZ = ZoneInfo(fx.TZ)
SPEC = Path(__file__).resolve().parents[2] / "docs" / "label-spec.md"


def local(day, hhmm):
    h, m = map(int, hhmm.split(":"))
    return dt.datetime.combine(dt.date.fromisoformat(day), dt.time(h, m), TZ).astimezone(dt.UTC)


def setup():
    df, r = fx.load()
    return runner.PlanSetup(research=df, rules=r, legend=prompt.load_legend(SPEC), plan_at=dt.time(15, 0))


def seed_nights(admin, uid, n=18, wake=880.0, latency=10.0):
    for i in range(n):
        day = fx.NIGHT - dt.timedelta(days=1 + i)  # 2026-12-14 back
        labels = {"wake_minutes_after_6pm": wake, "minutes_to_fall_asleep": latency, "total_sleep_minutes": 450.0}
        flags = {"usable_for_baseline": True, "unusable_reasons": []}
        admin.execute("INSERT INTO nights (user_id, day, label_version, labels, flags) VALUES (%s, %s, 'v1', %s, %s)",
                      (uid, day, Jsonb(labels), Jsonb(flags)))


def due(db_url, when, pl=None, hook=None):
    conn = db.connect(db_url)
    try:
        runner.plan_due(conn, when, pl or planner.NoModel(), setup=setup(), after_due_check=hook)
    finally:
        conn.close()


def recs(admin, uid):
    return admin.execute(
        "SELECT night, engine_version, explanation_source, confidence, plan, created_at, updated_at "
        "FROM recommendations WHERE user_id = %s ORDER BY created_at, night", (uid,)).fetchall()


def runs(admin, uid):
    return admin.execute("SELECT night, outcome, reason, engine_version FROM plan_runs WHERE user_id = %s ORDER BY id",
                         (uid,)).fetchall()


class Logs:
    def __enter__(self):
        self.buf = io.StringIO()
        self.h = logging.StreamHandler(self.buf)
        self.h.setFormatter(jsonlog.JsonFormatter())
        log = logging.getLogger("sleepworker")
        log.addHandler(self.h)
        log.setLevel(logging.DEBUG)
        return self

    def __exit__(self, *exc):
        logging.getLogger("sleepworker").removeHandler(self.h)

    def lines(self):
        return [json.loads(x) for x in self.buf.getvalue().splitlines() if x.strip()]


def check_logs(lines, uids, attempts):
    """P13: one line per attempt with outcome; no user id, date, clock time or 880 outside `time`."""
    tried = [x for x in lines if "outcome" in x and x.get("msg") == "plan attempt"]
    assert len(tried) == attempts, tried
    for line in lines:
        line.pop("time", None)
        for k, v in line.items():
            if isinstance(v, str):
                assert not any(str(u) in v for u in uids), f"user id in {k}"
                assert not re.search(r"\d{4}-\d{2}-\d{2}", v), f"date in {k}: {v}"
                assert not re.search(r"\b\d{1,2}:\d{2}\b", v), f"clock time in {k}: {v}"
            if k != "duration_ms":
                assert v not in (880, 880.0), f"880 in {k}"


def snapshot(admin, uid):
    out = {t: admin.execute(f"SELECT count(*), max(updated_at) FROM {t} WHERE user_id = %s", (uid,)).fetchone()
           for t in ("nights", "sleep_sessions", "daily_scores", "manual_logs")}
    fixture_bytes = {p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in fx.FIXTURE.iterdir()}
    return out, fixture_bytes


# P10 + P13 + P14 ----------------------------------------------------------------


def test_p10_scheduler(db_url, admin, make_user):
    a = make_user()
    seed_nights(admin, a)
    before = snapshot(admin, a)
    with Logs() as logs:
        due(db_url, local("2026-12-14", "14:59"))
        assert recs(admin, a) == [] and runs(admin, a) == [], "P10 nothing at 14:59"

        due(db_url, local("2026-12-14", "15:00"))
        r = recs(admin, a)
        assert len(r) == 1
        night, version, source, confidence, plan, created, updated = r[0]
        assert (night, version, source, confidence) == (dt.date(2026, 12, 15), "rules-2", "template", "low")
        assert (plan["engine"]["kind"], plan["engine"]["fallback_reason"]) == ("rules", "no_model_configured")
        assert plan["bedtime_target_utc"] == "2026-12-15T05:30:00Z"
        assert plan["explanation"] == admin.execute(
            "SELECT explanation FROM recommendations WHERE user_id = %s", (a,)).fetchone()[0]
        assert runs(admin, a) == [(dt.date(2026, 12, 15), "ok", None, "rules-2")]

        due(db_url, local("2026-12-14", "16:00"))
        assert recs(admin, a) == r, "P10 nothing new at 16:00; first row unchanged"
        assert len(runs(admin, a)) == 1

        due(db_url, local("2026-12-15", "15:00"))
        r2 = recs(admin, a)
        assert [x[0] for x in r2] == [dt.date(2026, 12, 15), dt.date(2026, 12, 16)]
        assert r2[0] == r[0], "P10 the 12-15 row is never updated"
    check_logs(logs.lines(), [a], attempts=2)
    assert snapshot(admin, a) == before, "P14"


def test_p10_missed_evening(db_url, admin, make_user):
    b = make_user()
    seed_nights(admin, b)
    with Logs() as logs:
        due(db_url, local("2026-12-15", "00:10"))
    assert recs(admin, b) == [] and runs(admin, b) == [], "P10 a missed evening gets no plan"
    check_logs(logs.lines(), [b], attempts=0)


def test_p10_not_enough_nights(db_url, admin, make_user):
    c = make_user()
    seed_nights(admin, c, n=6)
    with Logs() as logs:
        due(db_url, local("2026-12-14", "15:00"))
        assert runs(admin, c) == [(dt.date(2026, 12, 15), "skipped", "not_enough_nights", None)]
        assert recs(admin, c) == []
        due(db_url, local("2026-12-14", "16:00"))
        assert len(runs(admin, c)) == 1, "P10 skipped is final for the evening"
    check_logs(logs.lines(), [c], attempts=1)


def test_p10_rule_plan_fails_checks(db_url, admin, make_user):
    d = make_user()
    seed_nights(admin, d, wake=1170.0)  # usual wake 13:30: bedtime 05:20, after 04:00
    with Logs() as logs:
        due(db_url, local("2026-12-14", "15:00"))
        assert runs(admin, d) == [(dt.date(2026, 12, 15), "skipped", "rule_plan_failed_checks", "rules-2")]
        assert recs(admin, d) == []
        due(db_url, local("2026-12-14", "16:00"))
        assert len(runs(admin, d)) == 1
    check_logs(logs.lines(), [d], attempts=1)


# P11 ---------------------------------------------------------------------------


def test_p11_failure(db_url, admin, make_user):
    u = make_user()
    seed_nights(admin, u)
    fn = "p11_raise_" + uuid.uuid4().hex
    admin.execute(f"""
        CREATE FUNCTION {fn}() RETURNS trigger LANGUAGE plpgsql AS $$
        BEGIN
            IF NEW.user_id = '{u}' THEN RAISE EXCEPTION 'p11 forced failure'; END IF;
            RETURN NEW;
        END $$""")
    admin.execute(f"CREATE TRIGGER {fn} BEFORE INSERT ON recommendations FOR EACH ROW EXECUTE FUNCTION {fn}()")
    with Logs() as logs:
        try:
            due(db_url, local("2026-12-14", "15:00"))
            assert runs(admin, u) == [(dt.date(2026, 12, 15), "failed", "error", None)]
            assert recs(admin, u) == []
            due(db_url, local("2026-12-14", "15:30"))
            assert len(runs(admin, u)) == 1, "P11 no retry within the hour"
        finally:
            admin.execute(f"DROP TRIGGER IF EXISTS {fn} ON recommendations")
            admin.execute(f"DROP FUNCTION IF EXISTS {fn}()")
        due(db_url, local("2026-12-14", "16:01"))
    assert [x[1] for x in runs(admin, u)] == ["failed", "ok"]
    assert len(recs(admin, u)) == 1
    check_logs(logs.lines(), [u], attempts=2)


# P12 ---------------------------------------------------------------------------


def test_p12_two_workers(db_url, admin, make_user):
    u = make_user()
    seed_nights(admin, u)
    barrier = threading.Barrier(2)

    def hook():
        try:
            barrier.wait(timeout=2)
        except threading.BrokenBarrierError:
            pass  # the other worker is waiting on the lock: expected

    errors = []

    def worker():
        try:
            due(db_url, local("2026-12-14", "15:00"), hook=hook)
        except Exception as e:  # noqa: BLE001 - reported below
            errors.append(e)

    with Logs() as logs:
        threads = [threading.Thread(target=worker) for _ in range(2)]
        for t in threads:
            t.start()
        for t in threads:
            t.join(30)
    assert not errors, errors
    assert len(recs(admin, u)) == 1, "P12 one recommendations row"
    assert runs(admin, u) == [(dt.date(2026, 12, 15), "ok", None, "rules-2")]
    check_logs(logs.lines(), [u], attempts=1)
