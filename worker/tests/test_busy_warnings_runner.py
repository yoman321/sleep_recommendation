"""Gates G5, G6, G7 and G10 (plans/short-night-warning.md): the worker stores the calendar
warnings on every plan it makes, rule, LLM or batch, against the database.

Evening 2026-12-15, night 2026-12-16, Toronto (UTC-5), plan at 05:00. Helpers from
test_day_runner, test_worker_scale and test_advice_runner.
"""

import batch_fakes as bf
import day_fixtures as dx
import llm_fakes as lf
from test_advice_runner import answer
from test_day_runner import add_block, due, recs, seed
from test_worker_scale import claude, cid, engines, person, run

PAST = {"warning": "busy_past_bedtime", "start_utc": "2026-12-16T04:00:00Z", "end_utc": "2026-12-16T05:45:00Z"}


def add_late_block(admin, uid):
    """23:00 on the evening to 00:45 on the wake date, as add_block does for a block within one day."""
    b = dx.block(dx.EVENING, "23:00", "00:45", dx.NIGHT)
    admin.execute("INSERT INTO busy_blocks (user_id, source, source_id, start_at, end_at, tz) "
                  "VALUES (%s, 'manual', %s, %s, %s, %s)",
                  (uid, f"{dx.utc(b['start_at'])}/{dx.utc(b['end_at'])}", b["start_at"], b["end_at"], dx.TZ))


def test_g5_rule_plan_and_replan(db_url, admin, make_user):
    a = make_user()
    seed(admin, a)
    add_block(admin, a, dx.EVENING, "09:30", "10:00")
    add_block(admin, a, dx.NIGHT, "08:30", "09:00")
    due(db_url, "05:00")
    (_, first, _, _), = recs(admin, a)
    assert first["wake_time_local"] == "2026-12-16T07:45"
    assert (first.get("late_busy", "missing"), first.get("early_start", "missing")) == (None, None)

    add_block(admin, a, dx.EVENING, "22:00", "23:00")
    due(db_url, "05:40")
    r = recs(admin, a)
    assert len(r) == 2, len(r)
    p = r[1][1]
    assert p.get("late_busy", "missing") == {"warning": "busy_into_wind_down", "start_utc": "2026-12-16T03:00:00Z",
                                             "end_utc": "2026-12-16T04:00:00Z"}
    assert p["bedtime_target_local"] == "2026-12-15T23:35" and p["warnings"] == []
    assert r[0][1] == first, "the first row never changes"


def test_g10_clamped_wake_warns(db_url, admin, make_user):
    a = make_user()
    seed(admin, a)
    add_block(admin, a, dx.EVENING, "09:30", "10:00")
    add_block(admin, a, dx.NIGHT, "07:00", "07:30")
    due(db_url, "05:00")
    (_, p, _, _), = recs(admin, a)
    assert p["wake_time_local"] == "2026-12-16T06:40"  # the clamp: 08:40 - 120
    assert p.get("early_start", "missing") == {"start_utc": "2026-12-16T12:00:00Z", "prep_minutes": 45}
    assert p.get("late_busy", "missing") is None


def test_g6_sync_llm_plan(db_url, admin, make_user):
    uid = person(admin, make_user)
    add_late_block(admin, uid)
    fake = lf.FakeClient(lf.response(blocks=(("text", answer(db_url, uid)),)))
    run(db_url, "05:00", claude(fake), batch=False)
    (_, p, _, _), = recs(admin, uid)
    assert p["engine"]["kind"] == "llm", p["engine"]
    assert (p["bedtime_target_local"], p["wind_down_start_local"]) == ("2026-12-16T00:30", "2026-12-15T23:30")
    assert p.get("late_busy", "missing") == PAST
    assert "early_start" in p


def test_g7_batch_llm_plan(db_url, admin, make_user):
    uid = person(admin, make_user)
    add_late_block(admin, uid)
    fake = bf.FakeBatchClient()
    run(db_url, "05:00", claude(fake))
    (bid,) = fake.batch_ids()
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    run(db_url, "05:20", claude(fake))
    assert engines(admin, uid) == [("llm", None, True)]
    (_, p, _, _), = recs(admin, uid)
    assert p.get("late_busy", "missing") == PAST
    assert "early_start" in p
