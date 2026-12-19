"""Gates G1 to G6 and guards K1, K2 of plans/one-plan-a-day.md, against the database where they say so.

With a model planner and AI on, a night's plans hold at most one model answer: no paid
re-plan (G1, G4), a batch answer whose inputs changed is checked and used, not paid
for again (G2, G3), and a night stops after 3 failed runs (G5, G6). Re-plans that call
no model keep today's rules (K1, K2). Evening 2026-12-15, night 2026-12-16, plan at 05:00.
The model is ClaudePlanner on llm_fakes.FakeClient or batch_fakes.FakeBatchClient: no network.
"""

import uuid

import batch_fakes as bf
import day_fixtures as dx
import llm_fakes as lf
from sleepworker import plan_schedule
from test_advice_runner import TEXT, answer
from test_day_runner import add_block, night_row, recs
from test_plan_runner import Logs
from test_worker_scale import (batch_rows, check_batch_logs, cid, claude, engines, person, plan_runs, run,
                               submitted, sync_reply, want_replan_hash)


def valid(db_url, uid):
    """A reply that passes every check: the rule plan plus one advice item."""
    return lf.response(blocks=(("text", answer(db_url, uid)),))


def set_ai(admin, uid, on):
    admin.execute("UPDATE users SET settings = %s::jsonb WHERE id = %s", ('{"ai_advice": %s}' % str(on).lower(), uid))


def outcomes(admin, uid):
    return [r[0] for r in plan_runs(admin, uid)]


# G1 -----------------------------------------------------------------------------


def test_g1_sync_no_paid_replan(db_url, admin, make_user):
    uid = person(admin, make_user)
    fake = lf.FakeClient(valid(db_url, uid), sync_reply(), sync_reply(), sync_reply())
    run(db_url, "05:00", claude(fake), batch=False)
    assert len(fake.calls) == 1 and len(recs(admin, uid)) == 1, (len(fake.calls), len(recs(admin, uid)))
    assert [e[0] for e in engines(admin, uid)] == ["llm"], engines(admin, uid)

    add_block(admin, uid, dx.NIGHT, "08:30", "09:00")
    run(db_url, "05:40", claude(fake), batch=False)
    assert (len(fake.calls), len(recs(admin, uid))) == (1, 1), (len(fake.calls), len(recs(admin, uid)))

    night_row(admin, uid, dx.EVENING)
    run(db_url, "06:20", claude(fake), batch=False)
    assert (len(fake.calls), len(recs(admin, uid))) == (1, 1), (len(fake.calls), len(recs(admin, uid)))
    assert outcomes(admin, uid) == ["ok"], outcomes(admin, uid)

    set_ai(admin, uid, False)
    run(db_url, "06:55", claude(fake), batch=False)
    assert (len(fake.calls), len(recs(admin, uid))) == (1, 2), (len(fake.calls), len(recs(admin, uid)))
    assert engines(admin, uid)[-1][:2] == ("rules", "ai_off_for_person"), engines(admin, uid)


# G2 (was test_g9_inputs_changed_after_submit in test_worker_scale.py) -----------


def test_g2_batch_answer_used_when_inputs_changed(db_url, admin, make_user):
    with Logs() as logs:
        uid, fake, bid = submitted(db_url, admin, make_user)
        c = cid(admin, uid)
        fake.end(bid, {c: bf.succeeded(answer(db_url, uid))})
        # No block on the night: prep time moves inputs_hash only, and the answer still passes every check.
        admin.execute("UPDATE users SET prep_minutes = 30 WHERE id = %s", (uid,))
        fake.replies.append(sync_reply())
        run(db_url, "05:20", claude(fake))
    assert len(fake.calls) == 0, len(fake.calls)
    assert engines(admin, uid) == [("llm", None, True)], engines(admin, uid)
    (_, plan, _, _), = recs(admin, uid)
    assert [a["text"] for a in plan["advice"]] == [TEXT], plan["advice"]
    assert batch_rows(admin, uid)[0][0] == "used", batch_rows(admin, uid)
    (_, _, rh), = plan_runs(admin, uid)
    assert rh == want_replan_hash(), rh
    lines = logs.lines()
    tried = [x for x in lines if x.get("msg") == "plan attempt" and x.get("batch") is True]
    assert [x.get("inputs_changed") for x in tried] == [True], tried
    check_batch_logs(lines, [uid], [c], [bid])


# G3 -----------------------------------------------------------------------------


def test_g3_changed_answer_that_fails_checks_is_the_days_call(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    add_block(admin, uid, dx.NIGHT, "08:30", "09:00")
    fake.replies.append(sync_reply())
    run(db_url, "05:20", claude(fake))
    assert len(fake.calls) == 0, len(fake.calls)
    assert engines(admin, uid) == [("rules", "check_failed", True)], engines(admin, uid)
    assert len(recs(admin, uid)) == 1 and batch_rows(admin, uid)[0][0] == "used", batch_rows(admin, uid)

    night_row(admin, uid, dx.EVENING)
    run(db_url, "05:35", claude(fake))
    assert (len(fake.calls), len(recs(admin, uid))) == (0, 1), (len(fake.calls), len(recs(admin, uid)))


# G4 (was test_g9_replan_after_used_is_sync in test_worker_scale.py) -------------


def test_g4_no_replan_after_used(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    run(db_url, "05:20", claude(fake))
    assert batch_rows(admin, uid)[0][0] == "used" and len(recs(admin, uid)) == 1
    add_block(admin, uid, dx.NIGHT, "08:30", "09:00")
    fake.replies.append(sync_reply())
    run(db_url, "05:35", claude(fake))
    run(db_url, "06:10", claude(fake))
    got = (len(fake.created), len(fake.calls), len(recs(admin, uid)))
    assert got == (1, 0, 1), got


# G5 -----------------------------------------------------------------------------


def test_g5_failed_runs_capped_at_three():
    at = plan_schedule.parse_plan_at(None)
    three = [("failed", dx.at(dx.EVENING, t), None) for t in ("05:00", "06:01", "07:02")]
    assert plan_schedule.due_night(dx.TZ, dx.at(dx.EVENING, "08:03"), at, three) is None
    assert plan_schedule.due_night(dx.TZ, dx.at(dx.EVENING, "08:03"), at, three[:2]) == dx.NIGHT


# G6 -----------------------------------------------------------------------------


def test_g6_failed_cap_with_claude(db_url, admin, make_user):
    uid = person(admin, make_user)
    fn = "opd_raise_" + uuid.uuid4().hex
    admin.execute(f"""
        CREATE FUNCTION {fn}() RETURNS trigger LANGUAGE plpgsql AS $$
        BEGIN
            IF NEW.user_id = '{uid}' THEN RAISE EXCEPTION 'one-plan-a-day forced failure'; END IF;
            RETURN NEW;
        END $$""")
    admin.execute(f"CREATE TRIGGER {fn} BEFORE INSERT ON recommendations FOR EACH ROW EXECUTE FUNCTION {fn}()")
    fake = lf.FakeClient(*[sync_reply() for _ in range(5)])
    try:
        for t in ("05:00", "06:01", "07:02", "08:03"):
            run(db_url, t, claude(fake), batch=False)
        assert (outcomes(admin, uid), len(fake.calls)) == (["failed"] * 3, 3), (outcomes(admin, uid), len(fake.calls))
    finally:
        admin.execute(f"DROP TRIGGER IF EXISTS {fn} ON recommendations")
        admin.execute(f"DROP FUNCTION IF EXISTS {fn}()")
    run(db_url, "09:04", claude(fake), batch=False)
    got = (len(plan_runs(admin, uid)), len(recs(admin, uid)), len(fake.calls))
    assert got == (3, 0, 3), got


# Guards: pass before and after; they pin the exceptions in Design 1 ------------


def test_k1_ai_turned_on_gets_its_first_call(db_url, admin, make_user):
    uid = person(admin, make_user, {"ai_advice": False})
    fake = lf.FakeClient(valid(db_url, uid), sync_reply())
    run(db_url, "05:00", claude(fake), batch=False)
    assert (len(fake.calls), len(recs(admin, uid))) == (0, 1), (len(fake.calls), len(recs(admin, uid)))
    set_ai(admin, uid, True)
    run(db_url, "05:40", claude(fake), batch=False)
    assert (len(fake.calls), len(recs(admin, uid))) == (1, 2), (len(fake.calls), len(recs(admin, uid)))
    assert engines(admin, uid)[-1][0] == "llm", engines(admin, uid)
    add_block(admin, uid, dx.NIGHT, "08:30", "09:00")
    run(db_url, "06:20", claude(fake), batch=False)
    assert (len(fake.calls), len(recs(admin, uid))) == (1, 2), (len(fake.calls), len(recs(admin, uid)))


def test_k2_a_call_that_never_answered_is_not_the_days_call(db_url, admin, make_user):
    uid = person(admin, make_user)
    fake = lf.FakeClient(RuntimeError("down"), sync_reply())
    run(db_url, "05:00", claude(fake), batch=False)
    assert (len(fake.calls), len(recs(admin, uid))) == (1, 1), (len(fake.calls), len(recs(admin, uid)))
    assert engines(admin, uid) == [("rules", "model_error", None)], engines(admin, uid)
    add_block(admin, uid, dx.NIGHT, "08:30", "09:00")
    run(db_url, "05:40", claude(fake), batch=False)
    assert (len(fake.calls), len(recs(admin, uid))) == (2, 2), (len(fake.calls), len(recs(admin, uid)))
