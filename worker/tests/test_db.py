"""Gates W10 and W18 (plans/oura-nights.md)."""

import datetime as dt

from sleepworker import db


def test_w10_connect_is_utc(db_url):
    conn = db.connect(db_url)
    try:
        assert conn.execute("SHOW TimeZone").fetchone()[0] == "UTC"
        got = conn.execute("SELECT '2026-12-14 10:00-05'::timestamptz").fetchone()[0]
        assert got.tzinfo is not None
        assert got.utcoffset() == dt.timedelta(0)
        assert (got.hour, got.minute) == (15, 0)
    finally:
        conn.close()


def test_w18_cascade(admin, make_user):
    uid = make_user()
    admin.execute(
        "INSERT INTO nights (user_id, day, label_version, labels, flags) "
        "VALUES (%s, '2026-12-01', 'v1', '{}', '{}')",
        (uid,),
    )
    admin.execute(
        "INSERT INTO label_runs (user_id, kind, label_version, from_day, to_day, outcome, "
        "nights_written, started_at, finished_at) VALUES "
        "(%s, 'full', 'v1', '2026-12-01', '2026-12-01', 'ok', 1, now(), now())",
        (uid,),
    )
    admin.execute("DELETE FROM users WHERE id = %s", (uid,))
    assert admin.execute("SELECT count(*) FROM nights WHERE user_id = %s", (uid,)).fetchone()[0] == 0
    assert admin.execute("SELECT count(*) FROM label_runs WHERE user_id = %s", (uid,)).fetchone()[0] == 0
