"""Gates G4, G5 and G7 to G11 of plans/worker-scale.md, against the database where they say so.

Inactive people get no night build and no plan (G4); a wide catch-up Oura run
makes a full night build (G5); the night's first plan in the hour after
PLAN_AT_LOCAL goes through one Message Batch, read on a later pass (G7 to G10);
PLANNER_BATCH (G11). Evening 2026-12-15, night 2026-12-16, plan at 05:00.
The model is ClaudePlanner on batch_fakes.FakeBatchClient: no network.
"""

import dataclasses
import datetime as dt
import hashlib
import json
import re
import threading

import psycopg
import pytest

import batch_fakes as bf
import day_fixtures as dx
import llm_fakes as lf
from sleepworker import claude_planner, config, db, planner, runner
from test_advice_runner import answer
from test_day_runner import add_block, recs, seed, setup
from test_plan_runner import Logs
from test_runner import NOW as BUILD_NOW
from test_runner import add_session
from test_runner import seed as seed_sleep

HEX32 = re.compile(r"^[0-9a-f]{32}$")
UUID = re.compile(r"[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12}")
BLOCKS = (("09:30", "10:00"), ("14:00", "16:00"))  # the evening blocks every person() has


def person(admin, make_user, settings=None, token=True):
    uid = make_user(token=token)
    seed(admin, uid)
    for start, end in BLOCKS:
        add_block(admin, uid, dx.EVENING, start, end)
    if settings is not None:
        admin.execute("UPDATE users SET settings = %s::jsonb WHERE id = %s", (json.dumps(settings), uid))
    return uid


def go_inactive(admin, uid, ago="14 days 1 minute"):
    admin.execute("UPDATE api_tokens SET last_used_at = now() - %s::interval WHERE user_id = %s", (ago, uid))


def want_replan_hash(blocks=BLOCKS, last_night=None):
    """SHA-256 of the canonical {"busy", "last_night"}, worked out here (plan, Design 2)."""
    busy = sorted([dx.utc(b["start_at"]), dx.utc(b["end_at"])] for b in (dx.block(dx.EVENING, s, e) for s, e in blocks))
    canonical = json.dumps({"busy": busy, "last_night": last_night}, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(canonical.encode()).hexdigest()


def run(db_url, hhmm, pl, *, batch=True, poll=True, day=dx.EVENING, hook=None):
    """One worker pass: poll_batches (as one_pass does for a claude planner), then plan_due."""
    conn = db.connect(db_url)
    try:
        s = dataclasses.replace(setup(), batch=batch)
        now = dx.at(day, hhmm)
        if poll:
            runner.poll_batches(conn, now, pl, setup=s)
        runner.plan_due(conn, now, pl, setup=s, after_due_check=hook)
    finally:
        conn.close()


def batch_rows(admin, uid):
    return admin.execute("SELECT state, batch_id, custom_id, night FROM plan_batch_requests WHERE user_id = %s "
                         "ORDER BY id", (uid,)).fetchall()


def cid(admin, uid):
    (_, _, c, _), = batch_rows(admin, uid)
    return c


def plan_runs(admin, uid):
    return admin.execute("SELECT outcome, started_at, replan_hash FROM plan_runs WHERE user_id = %s ORDER BY id",
                         (uid,)).fetchall()


def claude(fake):
    return claude_planner.ClaudePlanner(lf.MODEL, client=fake)


def sync_reply():
    """Any text: the sync fallback's plan is stored either way (an LLM plan or the rule plan)."""
    return lf.response()


# G4 -----------------------------------------------------------------------------


def test_g4_inactive_people_get_no_plan(db_url, admin, make_user):
    act = person(admin, make_user)
    ina = person(admin, make_user)
    none = person(admin, make_user, token=False)
    go_inactive(admin, ina)
    fake = lf.FakeClient(lf.response(blocks=(("text", answer(db_url, act)),)))
    run(db_url, "05:00", claude(fake), batch=False)
    assert len(fake.calls) == 1, len(fake.calls)
    assert [len(recs(admin, u)) for u in (act, ina, none)] == [1, 0, 0]
    assert [len(plan_runs(admin, u)) for u in (act, ina, none)] == [1, 0, 0]


def test_g4_inactive_people_get_no_night_build(db_url, admin, make_user):
    act, ina = make_user(), make_user()
    for u in (act, ina):
        seed_sleep(admin, u)
    go_inactive(admin, ina)
    conn = db.connect(db_url)
    try:
        runner.run_due(conn, BUILD_NOW)
    finally:
        conn.close()
    n = [admin.execute("SELECT count(*) FROM label_runs WHERE user_id = %s", (u,)).fetchone()[0] for u in (act, ina)]
    assert n == [1, 0], n


# G5 -----------------------------------------------------------------------------


def test_g5_wide_catch_up_run_counts_as_import(db_url, admin, make_user):
    started = dt.datetime(2026, 12, 14, 15, 0, tzinfo=dt.UTC)
    got = []
    for from_day in ("2026-11-04", "2026-12-01"):  # 40 and 13 days before to_day
        uid = make_user()
        add_session(admin, uid, "2026-12-10", "2026-12-09T23:00:00-05:00", "2026-12-10T07:00:00-05:00", 25000)
        admin.execute("INSERT INTO sync_runs (user_id, provider, kind, from_day, to_day, outcome, started_at, finished_at) "
                      "VALUES (%s, 'oura', 'daily', %s, '2026-12-14', 'ok', %s, %s)", (uid, from_day, started, started))
        conn = db.connect(db_url)
        try:
            got.append(runner.read_state(conn, uid).last_import_started)
        finally:
            conn.close()
    assert got == [started, None], got


# G7 -----------------------------------------------------------------------------


def test_g7_batch_params_are_the_sync_params():
    fake = bf.FakeBatchClient(lf.response())
    pl = claude(fake)
    pl.propose("P")
    assert pl.params("P") == fake.calls[0], (pl.params("P"), fake.calls[0])
    pl.submit([("0" * 32, "P"), ("1" * 32, "Q")])
    reqs = fake.created[0]
    assert [r["custom_id"] for r in reqs] == ["0" * 32, "1" * 32]
    assert reqs[0]["params"] == pl.params("P") and reqs[1]["params"] == pl.params("Q")
    assert all("stream" not in r["params"] for r in reqs)


# G8 + G10 -----------------------------------------------------------------------


def check_batch_logs(lines, uids, custom_ids, batch_ids):
    for line in lines:
        line.pop("time", None)
        text = json.dumps(line)
        assert not UUID.search(text), f"a UUID in {line}"
        for s in [*map(str, uids), *custom_ids, *batch_ids, "SENTINEL", "msgbatch"]:
            assert s not in text, f"{s} in {line}"


def test_g8_batch_life_cycle(db_url, admin, make_user):
    p1, p2 = person(admin, make_user), person(admin, make_user)
    p3 = person(admin, make_user, {"ai_advice": False})
    fake = bf.FakeBatchClient()
    with Logs() as logs:
        run(db_url, "05:00", claude(fake))
        assert len(fake.created) == 1 and len(fake.created[0]) == 2, fake.created
        assert fake.calls == []
        (_, plan, _, _), = recs(admin, p3)
        assert (plan["engine"]["kind"], plan["engine"]["fallback_reason"]) == ("rules", "ai_off_for_person")
        assert recs(admin, p1) == [] and recs(admin, p2) == []
        assert [r[0] for r in batch_rows(admin, p1) + batch_rows(admin, p2)] == ["pending", "pending"]
        c1, c2 = cid(admin, p1), cid(admin, p2)
        for c, u in ((c1, p1), (c2, p2)):
            assert HEX32.match(c) and c != u.hex, c
        assert {r["custom_id"] for r in fake.created[0]} == {c1, c2}

        run(db_url, "05:01", claude(fake))
        assert len(fake.created) == 1 and fake.calls == [] and recs(admin, p1) == []

        (bid,) = fake.batch_ids()
        fake.end(bid, {c1: bf.succeeded(answer(db_url, p1)), c2: bf.errored()})
        fake.replies.append(sync_reply())
        run(db_url, "05:20", claude(fake))  # a new connection and a new ClaudePlanner
        (_, plan, _, _), = recs(admin, p1)
        assert plan["engine"]["kind"] == "llm" and plan["engine"]["model_call"]["batch"] is True, plan["engine"]
        (out, started, rh), = plan_runs(admin, p1)
        assert out == "ok" and started == dx.at(dx.EVENING, "05:00"), started
        assert rh == want_replan_hash(), rh
        assert len(recs(admin, p2)) == 1 and len(fake.calls) == 1
        assert [r[0] for r in batch_rows(admin, p1) + batch_rows(admin, p2)] == ["used", "failed"]

        with pytest.raises(psycopg.errors.UniqueViolation):
            admin.execute("INSERT INTO plan_batch_requests (user_id, night, custom_id, plan_time, inputs_hash, state) "
                          "VALUES (%s, %s, %s, now(), 'h', 'pending')", (p1, dx.NIGHT, "f" * 32))
        assert len(batch_rows(admin, p1)) == 1
        run(db_url, "05:21", claude(fake))
        assert len(fake.created) == 1
    lines = logs.lines()
    sent = [x for x in lines if x.get("msg") == "plan batch sent"]
    assert len(sent) == 1 and sent[0]["requests"] == 2, sent
    check_batch_logs(lines, [p1, p2, p3], [c1, c2], [bid])


# G9 -----------------------------------------------------------------------------


def submitted(db_url, admin, make_user, settings=None):
    """One AI-on person whose first plan was sent in a batch at 05:00."""
    uid = person(admin, make_user, settings)
    fake = bf.FakeBatchClient()
    run(db_url, "05:00", claude(fake))
    assert len(fake.created) == 1 and batch_rows(admin, uid)[0][0] == "pending"
    return uid, fake, fake.batch_ids()[0]


def engines(admin, uid):
    return [(p["engine"]["kind"], p["engine"]["fallback_reason"], (p["engine"]["model_call"] or {}).get("batch"))
            for _, p, _, _ in recs(admin, uid)]


def test_g9_inputs_changed_after_submit(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    add_block(admin, uid, dx.NIGHT, "08:30", "09:00")
    fake.replies.append(sync_reply())
    run(db_url, "05:20", claude(fake))
    assert [e[2] for e in engines(admin, uid)] != [True] and len(recs(admin, uid)) == 1, engines(admin, uid)
    assert len(fake.calls) == 1 and batch_rows(admin, uid)[0][0] == "superseded"


def test_g9_ai_off_after_submit(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    admin.execute("UPDATE users SET settings = '{\"ai_advice\": false}'::jsonb WHERE id = %s", (uid,))
    run(db_url, "05:20", claude(fake))
    assert fake.calls == [] and [e[:2] for e in engines(admin, uid)] == [("rules", "ai_off_for_person")]
    assert batch_rows(admin, uid)[0][0] == "superseded"


def test_g9_late_batch(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    fake.replies.append(sync_reply())
    run(db_url, "06:30", claude(fake))
    assert fake.cancelled == [bid] and batch_rows(admin, uid)[0][0] == "late"
    assert len(fake.calls) == 1 and len(recs(admin, uid)) == 1
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    run(db_url, "06:31", claude(fake))
    assert len(recs(admin, uid)) == 1


def test_g9_stale_night(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    fake.replies.extend([sync_reply()] * 3)
    run(db_url, "05:20", claude(fake), day=dx.NIGHT)  # the next morning: night 2026-12-16 has passed
    assert [r[0] for r in batch_rows(admin, uid) if r[3] == dx.NIGHT] == ["stale"]
    assert [r for r in recs(admin, uid) if r[0] == dx.NIGHT] == []


def test_g9_first_plan_outside_window_is_sync(db_url, admin, make_user):
    uid = person(admin, make_user)
    fake = bf.FakeBatchClient(sync_reply())
    run(db_url, "06:00", claude(fake))
    assert fake.created == [] and len(fake.calls) == 1 and len(recs(admin, uid)) == 1


def test_g9_replan_after_used_is_sync(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    run(db_url, "05:20", claude(fake))
    assert batch_rows(admin, uid)[0][0] == "used" and len(recs(admin, uid)) == 1
    add_block(admin, uid, dx.NIGHT, "08:30", "09:00")
    fake.replies.append(sync_reply())
    run(db_url, "05:35", claude(fake))
    assert len(fake.created) == 1 and len(fake.calls) == 1 and len(recs(admin, uid)) == 2


def test_g9_two_threads_apply_one_result(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    errors = []

    def worker():
        try:
            run(db_url, "05:20", claude(fake))
        except Exception as e:  # noqa: BLE001 - reported below
            errors.append(e)

    threads = [threading.Thread(target=worker) for _ in range(2)]
    for t in threads:
        t.start()
    for t in threads:
        t.join(30)
    assert not errors, errors
    assert len(recs(admin, uid)) == 1 and fake.calls == []


def test_g9_inactive_after_submit(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    go_inactive(admin, uid, "15 days")
    run(db_url, "05:20", claude(fake))
    assert recs(admin, uid) == [] and batch_rows(admin, uid)[0][0] == "superseded"


def test_g9_batching_off_still_reads_sent_rows(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    run(db_url, "05:20", claude(fake), batch=False)
    assert fake.calls == [] and [e[2] for e in engines(admin, uid)] == [True]
    assert batch_rows(admin, uid)[0][0] == "used"


def test_g9_planner_none_then_claude(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    run(db_url, "05:10", planner.NoModel(), batch=False, poll=False)  # PLANNER=none: nothing polls
    assert len(recs(admin, uid)) == 1
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    run(db_url, "05:20", claude(fake))
    assert len(recs(admin, uid)) == 1 and batch_rows(admin, uid)[0][0] == "superseded"


def test_g9_two_workers_sync_attempt_first(db_url, admin, make_user):
    uid = person(admin, make_user)
    reached, release = threading.Event(), threading.Event()
    sync_fake = bf.FakeBatchClient(sync_reply())
    errors = []

    def hook():
        reached.set()
        release.wait(10)

    def sync_worker():
        try:
            run(db_url, "05:00", claude(sync_fake), batch=False, hook=hook)
        except Exception as e:  # noqa: BLE001 - reported below
            errors.append(e)

    t = threading.Thread(target=sync_worker)
    t.start()
    assert reached.wait(10)
    # Made only now, so the sync worker (whose user list is read) holds uid, not other. Not locked:
    # batched in the same pass, so the pass did run (impl-review 1).
    other = person(admin, make_user)
    batch_fake = bf.FakeBatchClient()
    run(db_url, "05:00", claude(batch_fake))
    assert batch_rows(admin, uid) == [] and len(batch_rows(admin, other)) == 1
    assert [[r["custom_id"] for r in reqs] for reqs in batch_fake.created] == [[cid(admin, other)]]
    release.set()
    t.join(30)
    assert not errors, errors
    assert len(recs(admin, uid)) == 1 and len(sync_fake.calls) == 1
    run(db_url, "05:01", claude(batch_fake))
    assert len(batch_fake.created) == 1, "no second batch: the locked person now has a plan"


def test_g9_two_workers_claim_first(db_url, admin, make_user):
    uid, fake, bid = submitted(db_url, admin, make_user)
    sync_fake = bf.FakeBatchClient(sync_reply())
    run(db_url, "05:01", claude(sync_fake), batch=False)
    assert sync_fake.calls == [] and recs(admin, uid) == []
    fake.end(bid, {cid(admin, uid): bf.succeeded(answer(db_url, uid))})
    run(db_url, "05:20", claude(fake))
    assert len(recs(admin, uid)) == 1 and fake.calls == []


def test_review2_one_bad_person_does_not_stop_the_batch(db_url, admin, make_user, monkeypatch):
    """impl-review 2: an error while preparing one person's prompt gives them a failed run; the rest are sent."""
    bad, good = person(admin, make_user), person(admin, make_user)
    real = runner._prepare

    def prepare(conn, uid, *a, **kw):
        if uid == bad:
            raise ValueError("SENTINEL-ERROR")
        return real(conn, uid, *a, **kw)

    monkeypatch.setattr(runner, "_prepare", prepare)
    fake = bf.FakeBatchClient()
    run(db_url, "05:00", claude(fake))
    assert [[r["custom_id"] for r in reqs] for reqs in fake.created] == [[cid(admin, good)]]
    assert [r[0] for r in plan_runs(admin, bad)] == ["failed"] and batch_rows(admin, bad) == []


# G11 ----------------------------------------------------------------------------


def test_g11_planner_batch_setting(monkeypatch):
    monkeypatch.delenv("PLANNER_BATCH", raising=False)
    assert config.planner_batch() is True
    monkeypatch.setenv("PLANNER_BATCH", "off")
    assert config.planner_batch() is False
    monkeypatch.setenv("PLANNER_BATCH", "maybe")
    with pytest.raises(SystemExit):
        config.planner_batch()
