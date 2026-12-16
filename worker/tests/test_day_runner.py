"""Gates D6 and D7's log part (plans/day-plan.md, phase 2): the morning plan and re-plans, against the database.

Users get seeded `nights` rows and `busy_blocks` directly. The plan time is
the default PLAN_AT_LOCAL (05:00). Evening 2026-12-15, night 2026-12-16.
"""

import datetime as dt
import threading

from psycopg.types.json import Jsonb

import day_fixtures as dx
import plan_fixtures as fx
from sleepworker import db, plan_schedule, planner, prompt, runner
from test_plan_runner import SPEC, Logs, check_logs

NIGHT = dx.NIGHT


def setup():
    df, r = fx.load()
    return runner.PlanSetup(research=df, rules=r, legend=prompt.load_legend(SPEC),
                            plan_at=plan_schedule.parse_plan_at(None))


def due(db_url, hhmm, day=dx.EVENING, hook=None):
    conn = db.connect(db_url)
    try:
        runner.plan_due(conn, dx.at(day, hhmm), planner.NoModel(), setup=setup(), after_due_check=hook)
    finally:
        conn.close()


def seed(admin, uid, n=18, prep=dx.PREP):
    for i in range(n):
        night_row(admin, uid, dx.EVENING - dt.timedelta(days=1 + i), wake=880.0, total=450.0)
    admin.execute("UPDATE users SET prep_minutes = %s WHERE id = %s", (prep, uid))


def night_row(admin, uid, day, wake=825.0, total=435.0):
    labels = {"wake_minutes_after_6pm": wake, "minutes_to_fall_asleep": 10.0, "total_sleep_minutes": total}
    flags = {"usable_for_baseline": True, "unusable_reasons": []}
    admin.execute("INSERT INTO nights (user_id, day, label_version, labels, flags) VALUES (%s, %s, 'v1', %s, %s)",
                  (uid, day, Jsonb(labels), Jsonb(flags)))


def add_block(admin, uid, day, start, end):
    b = dx.block(day, start, end)
    admin.execute("INSERT INTO busy_blocks (user_id, source, source_id, start_at, end_at, tz) "
                  "VALUES (%s, 'manual', %s, %s, %s, %s)",
                  (uid, f"{dx.utc(b['start_at'])}/{dx.utc(b['end_at'])}", b["start_at"], b["end_at"], dx.TZ))


def recs(admin, uid):
    return admin.execute("SELECT night, plan, created_at, updated_at FROM recommendations WHERE user_id = %s "
                         "ORDER BY created_at, id", (uid,)).fetchall()


def runs(admin, uid):
    return admin.execute("SELECT outcome, reason, inputs_hash FROM plan_runs WHERE user_id = %s ORDER BY id",
                         (uid,)).fetchall()


def attempts(lines):
    return [x for x in lines if x.get("msg") == "plan attempt" and "outcome" in x]


def test_d6_morning_plan_and_replans(db_url, admin, make_user):
    a = make_user()
    seed(admin, a)
    add_block(admin, a, dx.EVENING, "09:30", "10:00")
    add_block(admin, a, dx.EVENING, "14:00", "16:00")
    with Logs() as logs:
        due(db_url, "04:59")
        assert recs(admin, a) == [] and runs(admin, a) == [], "D6 nothing before 05:00"

        due(db_url, "05:00")
        r = recs(admin, a)
        assert len(r) == 1 and r[0][0] == NIGHT
        first = r[0]
        assert first[1]["day"] is not None and len(first[1]["day"]["items"]) == 3, first[1].get("day")
        assert first[1]["wake_time_local"] == "2026-12-16T08:40"
        (out, reason, h), = runs(admin, a)
        assert out == "ok" and reason is None and len(h) == 64, h

        due(db_url, "05:40")
        assert len(recs(admin, a)) == 1, "D6 same inputs: no re-plan"

        add_block(admin, a, NIGHT, "08:30", "09:00")
        due(db_url, "05:40")
        r = recs(admin, a)
        assert len(r) == 2, "D6 a block added: a 2nd row"
        assert r[1][1]["wake_time_local"] == "2026-12-16T07:45"

        add_block(admin, a, dx.EVENING, "12:00", "12:30")
        due(db_url, "05:50")
        assert len(recs(admin, a)) == 2, "D6 within 30 min of the last attempt"

        night_row(admin, a, dx.EVENING)
        due(db_url, "06:20")
        assert len(recs(admin, a)) == 3, "D6 last night's row: a 3rd row"

        admin.execute("UPDATE users SET prep_minutes = 30 WHERE id = %s", (a,))
        due(db_url, "06:50")
        assert len(recs(admin, a)) == 4, "D6 prep_minutes changed: a new row"

        add_block(admin, a, dx.EVENING, "17:00", "17:30")
        due(db_url, "07:20")
        add_block(admin, a, dx.EVENING, "18:00", "18:30")
        due(db_url, "07:50")
        assert len(recs(admin, a)) == 6
        add_block(admin, a, dx.EVENING, "19:00", "19:30")
        due(db_url, "08:20")
        assert len(recs(admin, a)) == 6, "D6 no 7th row"
        assert [x[0] for x in runs(admin, a)] == ["ok"] * 6

        now = recs(admin, a)
        assert now[0] == first, "D6 the first row's plan and updated_at never change"
        assert len({x[2] for x in runs(admin, a)}) == 6, "each row has its own inputs hash"
    lines = logs.lines()
    assert [x["replan"] for x in attempts(lines)] == [False, True, True, True, True, True]
    check_logs(lines, [a], attempts=6)


def test_d6_cap_counts_skipped(db_url, admin, make_user):
    b = make_user()
    seed(admin, b, n=6)
    with Logs() as logs:
        due(db_url, "05:00")
        add_block(admin, b, dx.EVENING, "09:30", "10:00")
        due(db_url, "05:30")
        assert [x[:2] for x in runs(admin, b)] == [("skipped", "not_enough_nights")] * 2
        night_row(admin, b, dx.EVENING)
        due(db_url, "06:00")
        for i, hhmm in enumerate(("06:30", "07:00", "07:30", "08:00")):
            add_block(admin, b, dx.EVENING, f"1{i}:00", f"1{i}:15")
            due(db_url, hhmm)
        assert [x[0] for x in runs(admin, b)] == ["skipped", "skipped", "ok", "ok", "ok", "ok"]
        assert len(recs(admin, b)) == 4
    check_logs(logs.lines(), [b], attempts=6)


def test_d6_bedtime_and_null_hash(db_url, admin, make_user):
    c = make_user()
    seed(admin, c)
    add_block(admin, c, NIGHT, "08:30", "09:00")
    due(db_url, "05:00")
    (_, plan, _, _), = recs(admin, c)
    assert plan["bedtime_target_local"] == "2026-12-15T23:35"
    add_block(admin, c, dx.EVENING, "15:00", "15:30")
    due(db_url, "23:40")
    assert len(recs(admin, c)) == 1, "D6 after bedtime: no re-plan"
    due(db_url, "23:30")
    assert len(recs(admin, c)) == 2, "D6 before bedtime the same change re-plans"

    d = make_user()
    seed(admin, d)
    admin.execute("INSERT INTO plan_runs (user_id, night, outcome, engine_version, started_at, finished_at) "
                  "VALUES (%s, %s, 'ok', 'rules-1', %s, %s)", (d, NIGHT, dx.at(dx.EVENING, "05:00"),
                                                              dx.at(dx.EVENING, "05:00")))
    add_block(admin, d, NIGHT, "08:30", "09:00")
    due(db_url, "06:00")
    assert len(runs(admin, d)) == 1 and recs(admin, d) == [], "D6 a null hash counts as unchanged"


def test_d6_two_workers(db_url, admin, make_user):
    e = make_user()
    seed(admin, e)
    due(db_url, "05:00")
    add_block(admin, e, NIGHT, "08:30", "09:00")
    barrier = threading.Barrier(2)

    def hook():
        try:
            barrier.wait(timeout=2)
        except threading.BrokenBarrierError:
            pass  # the other worker waits on the lock: expected

    errors = []

    def worker():
        try:
            due(db_url, "05:40", hook=hook)
        except Exception as err:  # noqa: BLE001 - reported below
            errors.append(err)

    threads = [threading.Thread(target=worker) for _ in range(2)]
    for t in threads:
        t.start()
    for t in threads:
        t.join(30)
    assert not errors, errors
    assert len(recs(admin, e)) == 2, "D6 one row per change"
    assert len(runs(admin, e)) == 2


def test_d6_cascade(db_url, admin, make_user):
    u = make_user()
    seed(admin, u)
    add_block(admin, u, NIGHT, "08:30", "09:00")
    due(db_url, "05:00")
    assert len(recs(admin, u)) == 1
    admin.execute("DELETE FROM users WHERE id = %s", (u,))
    for t in ("plan_runs", "recommendations", "busy_blocks", "nights"):
        assert admin.execute(f"SELECT count(*) FROM {t} WHERE user_id = %s", (u,)).fetchone()[0] == 0, t
