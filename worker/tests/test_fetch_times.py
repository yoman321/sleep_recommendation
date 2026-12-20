"""Gates W1 to W7 of plans/oura-fetch-times.md, against the database where they say so.

A person with Oura connected gets the night's first plan once last night is in (a daily
sweep since PLAN_AT_LOCAL, then a night build), or at 12:30 local at the latest (W1 to W3).
With a model planner, a night that a model already answered may get one rule re-plan from
18:30, with no call (W4, W5). The waited first plan still goes in a batch (W6). A night
build follows a fetch within 5 minutes (W1, W7). Cases marked guard pass before the work too.
Evening 2026-12-15, night 2026-12-16, plan at 05:00, zone America/Toronto.
"""

import datetime as dt
import json

import batch_fakes as bf
import day_fixtures as dx
import llm_fakes as lf
from sleepworker import db, facts, nights, plan_schedule, rule_plan, runner, schedule
from test_day_runner import add_block, due, recs, setup
from test_runner import NOW as BUILD_NOW
from test_runner import seed as seed_sleep
from test_schedule import built
from test_worker_scale import claude, engines, person, plan_runs, run, sync_reply

AT = plan_schedule.parse_plan_at(None)


def ev(hhmm):
    return dx.at(dx.EVENING, hhmm)


def utc(s):
    return dt.datetime.fromisoformat(s.replace("Z", "+00:00"))


# W1 -----------------------------------------------------------------------------


def test_w1_due_night_waits_for_last_night():
    assert plan_schedule.due_night(dx.TZ, ev("05:00"), AT, [], ready=False) is None
    assert plan_schedule.due_night(dx.TZ, ev("12:29"), AT, [], ready=False) is None


def test_w1_due_night_guards():
    assert plan_schedule.due_night(dx.TZ, ev("12:30"), AT, [], ready=False) == dx.NIGHT
    assert plan_schedule.due_night(dx.TZ, ev("05:00"), AT, [], ready=True) == dx.NIGHT
    assert plan_schedule.due_night(dx.TZ, ev("13:00"), dt.time(13, 0), [], ready=False) == dx.NIGHT


def test_w1_due_night_fixed_offset():
    assert plan_schedule.due_night("-05:00", utc("2026-12-15T17:29:00Z"), AT, [], ready=False) is None
    assert plan_schedule.due_night("-05:00", utc("2026-12-15T17:30:00Z"), AT, [], ready=False) == dx.NIGHT


def test_w1_batch_window():
    assert plan_schedule.in_batch_window(dx.TZ, ev("13:29"), AT) is True
    # Guards.
    assert plan_schedule.in_batch_window(dx.TZ, ev("04:59"), AT) is False
    assert plan_schedule.in_batch_window(dx.TZ, ev("05:00"), AT) is True
    assert plan_schedule.in_batch_window(dx.TZ, ev("13:30"), AT) is False


def test_w1_batch_window_dst_day():
    # 2027-03-14 is UTC-4 from 02:00: 13:30 local is 17:30Z.
    assert plan_schedule.in_batch_window(dx.TZ, utc("2027-03-14T17:29:00Z"), AT) is True
    assert plan_schedule.in_batch_window(dx.TZ, utc("2027-03-14T17:30:00Z"), AT) is False


def test_w1_evening_open():
    assert plan_schedule.evening_open(dx.TZ, ev("18:30")) is True
    assert plan_schedule.evening_open("+10:00", utc("2026-12-15T08:30:00Z")) is True
    # Guards.
    assert plan_schedule.evening_open(dx.TZ, ev("18:29")) is False
    assert plan_schedule.evening_open("+10:00", utc("2026-12-15T08:29:00Z")) is False


def test_w1_build_follows_fetch():
    now = BUILD_NOW
    ago = lambda m: now - dt.timedelta(minutes=m)  # noqa: E731
    fresh = built(last_started=ago(10), last_ok_started=ago(10), last_fetch_finished=ago(5))
    assert schedule.next_run(fresh, now) == schedule.Run("recent", dt.date(2026, 12, 1), dt.date(2026, 12, 14))
    # Guard: the fetch came before the ok build.
    assert schedule.next_run(built(last_started=ago(10), last_ok_started=ago(10), last_fetch_finished=ago(15)),
                             now) is None


def test_w1_failed_build_retries_after_5_min():
    now = BUILD_NOW
    ago = lambda m: now - dt.timedelta(minutes=m)  # noqa: E731
    s = built(last_started=ago(2), last_ok_started=ago(40), last_fetch_finished=ago(5))
    assert schedule.next_run(s, now) is None  # guard: a build 2 min ago
    assert schedule.next_run(s, now + dt.timedelta(minutes=3)) == \
        schedule.Run("recent", dt.date(2026, 12, 1), dt.date(2026, 12, 14))


# Database helpers ---------------------------------------------------------------


def connect(admin, uid):
    """An active Oura connection holding a token, as the gateway stores it."""
    admin.execute("INSERT INTO connections (user_id, provider, status, access_token_enc, refresh_token_enc) "
                  "VALUES (%s, 'oura', 'active', '\\x00'::bytea, '\\x00'::bytea)", (uid,))


def connected(admin, make_user, settings=None):
    uid = person(admin, make_user, settings)
    connect(admin, uid)
    return uid


def sync_run(admin, uid, started, kind="daily", outcome="ok", minutes=1):
    """A sync_runs row for Oura that started at `started` and took `minutes`."""
    frm, to = ("2026-12-02", "2026-12-15") if kind == "daily" else ("2026-12-13", "2026-12-15")
    admin.execute("INSERT INTO sync_runs (user_id, provider, kind, from_day, to_day, outcome, started_at, finished_at) "
                  "VALUES (%s, 'oura', %s, %s, %s, %s, %s, %s)",
                  (uid, kind, frm, to, outcome, started, started + dt.timedelta(minutes=minutes)))


def label_run(admin, uid, started, outcome="ok"):
    admin.execute("INSERT INTO label_runs (user_id, kind, label_version, from_day, to_day, outcome, started_at, "
                  "finished_at) VALUES (%s, 'recent', %s, '2026-12-02', '2026-12-15', %s, %s, %s)",
                  (uid, nights.LABEL_VERSION, outcome, started, started + dt.timedelta(seconds=5)))


def ready(admin, uid, hhmm="09:30"):
    """A daily kept at hhmm, then an ok night build 2 minutes later."""
    sync_run(admin, uid, ev(hhmm))
    label_run(admin, uid, ev(hhmm) + dt.timedelta(minutes=2))


def valid_at(db_url, uid, hhmm):
    """A reply that passes every check when made at hhmm: the rule plan then, with no advice."""
    conn = db.connect(db_url)
    try:
        s = setup()
        rows, ratings, _ = runner.read_plan_inputs(conn, uid, dx.NIGHT)
        inp = runner.read_day_inputs(conn, uid, dx.NIGHT, s.rules)
    finally:
        conn.close()
    f = facts.compute_facts(rows, ratings, dx.NIGHT, s.rules, busy=inp.busy, prep_minutes=inp.prep_minutes, tz=inp.tz)
    p = rule_plan.make_rule_plan(f, s.rules, s.research, tz=dx.TZ, night=dx.NIGHT,
                                 plan_time=dx.plan_time(hhmm))["proposal"]
    return lf.response(blocks=(("text", json.dumps(dict(p, advice=[]))),))


# W2 -----------------------------------------------------------------------------


def test_w2_connected_waits_for_last_night(db_url, admin, make_user):
    uid = connected(admin, make_user)
    due(db_url, "05:00")
    due(db_url, "09:00")
    assert len(plan_runs(admin, uid)) == 0, plan_runs(admin, uid)


def test_w2_fetch_with_no_build_after_it(db_url, admin, make_user):
    uid = connected(admin, make_user)
    sync_run(admin, uid, ev("09:30"))
    label_run(admin, uid, ev("09:00"))
    due(db_url, "09:35")
    assert len(plan_runs(admin, uid)) == 0, plan_runs(admin, uid)


def test_w2_fetch_before_plan_at(db_url, admin, make_user):
    uid = connected(admin, make_user)
    sync_run(admin, uid, ev("02:00"))
    label_run(admin, uid, ev("02:30"))
    due(db_url, "09:00")
    assert len(plan_runs(admin, uid)) == 0, plan_runs(admin, uid)


def test_w2_guard_fetch_and_build(db_url, admin, make_user):
    uid = connected(admin, make_user)
    ready(admin, uid)
    due(db_url, "09:35")
    assert [r[0] for r in plan_runs(admin, uid)] == ["ok"], plan_runs(admin, uid)


# W3 -----------------------------------------------------------------------------


def test_w3_no_data_plans_at_12_30(db_url, admin, make_user):
    uid = connected(admin, make_user)
    due(db_url, "12:29")
    assert len(recs(admin, uid)) == 0, len(recs(admin, uid))
    due(db_url, "12:30")  # guard
    assert len(recs(admin, uid)) == 1, len(recs(admin, uid))


# W4 and W5 ----------------------------------------------------------------------


def morning_llm(db_url, admin, make_user):
    """A connected, AI-on person whose 09:35 plan came from the model (guard)."""
    uid = connected(admin, make_user)
    ready(admin, uid)
    fake = lf.FakeClient(valid_at(db_url, uid, "09:35"), sync_reply(), sync_reply(), sync_reply())
    run(db_url, "09:35", claude(fake), batch=False)
    assert len(fake.calls) == 1 and [e[0] for e in engines(admin, uid)] == ["llm"], (len(fake.calls), engines(admin, uid))
    return uid, fake


def test_w4_evening_rule_replan(db_url, admin, make_user):
    uid, fake = morning_llm(db_url, admin, make_user)
    add_block(admin, uid, dx.NIGHT, "08:30", "09:00")
    for t in ("14:30", "18:29"):  # guard: no re-plan before 18:30
        run(db_url, t, claude(fake), batch=False)
        assert (len(fake.calls), len(recs(admin, uid))) == (1, 1), (t, len(fake.calls), len(recs(admin, uid)))

    run(db_url, "18:30", claude(fake), batch=False)
    assert (len(fake.calls), len(recs(admin, uid))) == (1, 2), (len(fake.calls), len(recs(admin, uid)))
    assert engines(admin, uid)[-1][:2] == ("rules", "model_answered"), engines(admin, uid)
    assert recs(admin, uid)[-1][1]["advice"] == [], recs(admin, uid)[-1][1]["advice"]

    add_block(admin, uid, dx.NIGHT, "07:00", "07:30")  # guard: MAX_PLANS
    run(db_url, "19:30", claude(fake), batch=False)
    assert (len(fake.calls), len(recs(admin, uid))) == (1, 2), (len(fake.calls), len(recs(admin, uid)))


def test_w5_guard_no_change_no_evening_replan(db_url, admin, make_user):
    uid, fake = morning_llm(db_url, admin, make_user)
    for t in ("18:30", "21:00"):
        run(db_url, t, claude(fake), batch=False)
        assert (len(fake.calls), len(recs(admin, uid))) == (1, 1), (t, len(fake.calls), len(recs(admin, uid)))


# W6 -----------------------------------------------------------------------------


def test_w6_waited_first_plan_is_batched(db_url, admin, make_user):
    uid = connected(admin, make_user)
    ready(admin, uid)
    fake = bf.FakeBatchClient(sync_reply())
    run(db_url, "09:35", claude(fake))
    assert (len(fake.created), len(fake.calls)) == (1, 0), (len(fake.created), len(fake.calls))
    assert len(recs(admin, uid)) == 0


# W7 -----------------------------------------------------------------------------


def label_count(admin, uid):
    return admin.execute("SELECT count(*) FROM label_runs WHERE user_id = %s", (uid,)).fetchone()[0]


def build_pass(db_url):
    conn = db.connect(db_url)
    try:
        runner.run_due(conn, BUILD_NOW)
    finally:
        conn.close()


def test_w7_build_follows_a_fetch(db_url, admin, make_user):
    uid = make_user()
    seed_sleep(admin, uid)
    label_run(admin, uid, BUILD_NOW - dt.timedelta(minutes=10))
    sync_run(admin, uid, BUILD_NOW - dt.timedelta(minutes=6), kind="hourly")  # finished 5 min ago
    build_pass(db_url)
    assert label_count(admin, uid) == 2, label_count(admin, uid)


def test_w7_guard_no_fetch_no_build(db_url, admin, make_user):
    uid = make_user()
    seed_sleep(admin, uid)
    label_run(admin, uid, BUILD_NOW - dt.timedelta(minutes=10))
    build_pass(db_url)
    assert label_count(admin, uid) == 1, label_count(admin, uid)
