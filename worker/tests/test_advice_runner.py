"""Gate G7 (plans/recap-advice.md): the per-person switch, against the database.

`users.settings.ai_advice` missing or `true` → the person may be sent to the model; anything else → never.
The model is ClaudePlanner on llm_fakes.FakeClient. Evening 2026-12-15, plan 05:00.
"""

import hashlib
import json
import re

from psycopg.types.json import Jsonb

import day_fixtures as dx
import llm_fakes as lf
from sleepworker import claude_planner, db, facts, planner, prompt, rule_plan, runner
from test_day_runner import add_block, recs, seed, setup
from test_plan_runner import Logs

TEXT = "Get outside into daylight soon after you wake."


def person(admin, make_user, settings):
    uid = make_user()
    seed(admin, uid)
    add_block(admin, uid, dx.EVENING, "09:30", "10:00")
    add_block(admin, uid, dx.EVENING, "14:00", "16:00")
    admin.execute("UPDATE users SET settings = %s WHERE id = %s", (Jsonb(settings), uid))
    return uid


def answer(db_url, uid):
    """The rule plan this person gets at 05:00, plus one advice item: an answer that passes every check."""
    conn = db.connect(db_url)
    try:
        s = setup()
        rows, ratings, _ = runner.read_plan_inputs(conn, uid, dx.NIGHT)
        inp = runner.read_day_inputs(conn, uid, dx.NIGHT, s.rules)
    finally:
        conn.close()
    f = facts.compute_facts(rows, ratings, dx.NIGHT, s.rules, busy=inp.busy, prep_minutes=inp.prep_minutes, tz=inp.tz)
    p = rule_plan.make_rule_plan(f, s.rules, s.research, tz=dx.TZ, night=dx.NIGHT, plan_time=dx.plan_time())["proposal"]
    item = {"category": "light", "at_local": "2026-12-15T08:40", "text": TEXT,
            "why": [{"source": "research", "finding_id": "F116"}]}
    return json.dumps(dict(p, advice=[item]))


def due(db_url, hhmm, pl):
    conn = db.connect(db_url)
    try:
        runner.plan_due(conn, dx.at(dx.EVENING, hhmm), pl, setup=setup())
    finally:
        conn.close()


def day_hash(db_url, uid):
    conn = db.connect(db_url)
    try:
        return runner.read_day_inputs(conn, uid, dx.NIGHT, setup().rules).inputs_hash
    finally:
        conn.close()


def test_g7_switch(db_url, admin, make_user, monkeypatch):
    on = person(admin, make_user, {})
    offs = [person(admin, make_user, s) for s in ({"ai_advice": False}, {"ai_advice": "no"}, {"ai_advice": None})]
    fake = lf.FakeClient(lf.response(blocks=(("text", answer(db_url, on)),)))
    pl = claude_planner.ClaudePlanner(lf.MODEL, client=fake)

    built = []
    real = prompt.build_prompt
    monkeypatch.setattr(prompt, "build_prompt", lambda **kw: built.append(1) or real(**kw))
    with Logs() as logs:
        due(db_url, "05:00", pl)

    assert len(fake.calls) == 1 and len(built) == 1, (len(fake.calls), len(built))
    (_, plan, _, _), = recs(admin, on)
    assert plan["engine"]["kind"] == "llm" and [a["text"] for a in plan["advice"]] == [TEXT], plan["engine"]
    for uid in offs:
        (_, plan, _, _), = recs(admin, uid)
        e = plan["engine"]
        assert (e["kind"], e["fallback_reason"]) == ("rules", "ai_off_for_person"), e
        assert plan["advice"] == [] and len(plan["day"]["items"]) == 3

    tried = [x for x in logs.lines() if x.get("msg") == "plan attempt" and "outcome" in x]
    assert sorted(x["planner"] for x in tried) == ["claude", "person_off", "person_off", "person_off"], tried
    for x in tried:
        if x["planner"] == "person_off":
            assert "model_stop_reason" not in x, x
        else:
            assert x["advice_kept"] == 1 and "tips_kept" not in x, x
        x.pop("time", None)
        for v in x.values():
            assert not (isinstance(v, str) and (re.search(r"\b\d{1,2}:\d{2}\b", v) or TEXT in v)), x


def test_g7_hash(db_url, admin, make_user):
    empty, yes, no = (person(admin, make_user, s) for s in ({}, {"ai_advice": True}, {"ai_advice": False}))
    assert day_hash(db_url, no) != day_hash(db_url, empty)
    # Regression guards: on hashes as before, so turning the switch on or shipping this re-plans no one.
    assert day_hash(db_url, yes) == day_hash(db_url, empty)
    conn = db.connect(db_url)
    try:
        inp = runner.read_day_inputs(conn, empty, dx.NIGHT, setup().rules)
    finally:
        conn.close()
    canonical = json.dumps({
        "busy": [[runner._iso(b["start_at"]), runner._iso(b["end_at"])] for b in inp.busy],
        "last_night": None, "prep_minutes": dx.PREP, "timezone": dx.TZ,
    }, sort_keys=True, separators=(",", ":"))
    assert day_hash(db_url, empty) == hashlib.sha256(canonical.encode()).hexdigest()


def test_g7_turned_off_replans(db_url, admin, make_user):
    uid = person(admin, make_user, {})
    due(db_url, "05:00", planner.NoModel())
    admin.execute("UPDATE users SET settings = %s WHERE id = %s", (Jsonb({"ai_advice": False}), uid))
    due(db_url, "05:30", planner.NoModel())
    r = recs(admin, uid)
    assert len(r) == 2, len(r)
    assert r[1][1]["engine"]["fallback_reason"] == "ai_off_for_person"
