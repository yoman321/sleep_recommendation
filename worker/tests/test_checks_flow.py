"""Gates P6, P7, P8 (plans/sleep-plan.md): the checks, the flow, the prompt."""

import copy
import datetime as dt
import json
import uuid

import pandas as pd
import pytest
from psycopg.types.json import Jsonb

import plan_fixtures as fx
from sleepworker import checks, db, facts, nights, planner, prompt, recap, rule_plan, runner

NAMES = ["shape", "night_matches", "times_valid", "times_in_order", "times_in_bounds", "reasons_cited",
         "explanation_matches", "wording", "times_within_rules"]


def setup():
    df, r = fx.load()
    f = facts.compute_facts(fx.nights_rows(), [], fx.NIGHT, r)
    p = rule_plan.make_rule_plan(f, r, df, tz=fx.TZ, night=fx.NIGHT, plan_time=fx.plan_time())["proposal"]
    ctx = checks.Context(night=fx.NIGHT, tz=fx.TZ, plan_time=fx.plan_time(), facts=f, rules=r, research=df)
    return p, ctx


def results(p, ctx):
    out = checks.run_checks(p, ctx)
    assert [x["name"] for x in out] == NAMES
    return {x["name"]: x["result"] for x in out}


def move(p, key, new_local):
    """Move one time, and the explanation's clock time with it."""
    old = p[key][11:16]
    p[key] = new_local
    p["explanation"] = p["explanation"].replace(old, new_local[11:16])


# P6 ---------------------------------------------------------------------------


def test_p6_valid_passes_all():
    p, ctx = setup()
    assert results(p, ctx) == {n: "passed" for n in NAMES}


def shift_day(p):
    for k in ("wake_time_local", "bedtime_target_local", "wind_down_start_local", "caffeine_cutoff_local",
              "workout_cutoff_local"):
        d = dt.datetime.strptime(p[k], "%Y-%m-%dT%H:%M") + dt.timedelta(days=1)
        p[k] = d.strftime("%Y-%m-%dT%H:%M")
    p["night"], p["evening_of"] = "2026-12-16", "2026-12-15"


def set_reason(p, about, **kv):
    for x in p["reasons"]:
        if x["about"] == about:
            for k in ("finding_id", "fact", "value", "rule"):
                x.pop(k, None)
            x.update(kv)
            return
    raise AssertionError(about)


CASES = {
    "a_no_warnings": ("shape", lambda p: p.pop("warnings")),
    "b_bad_source": ("shape", lambda p: p["reasons"][0].update(source="made_up")),
    "c_night": ("night_matches", shift_day),
    "d_25h": ("times_valid", lambda p: p.update(bedtime_target_local="2026-12-15T25:00",
                                                explanation=p["explanation"].replace("00:30", "25:00"))),
    "e_caffeine_after_bed": ("times_in_order", lambda p: move(p, "caffeine_cutoff_local", "2026-12-15T01:00")),
    "f_bed_too_late": ("times_in_bounds", lambda p: move(p, "bedtime_target_local", "2026-12-15T04:30")),
    "g_f999": ("reasons_cited", lambda p: set_reason(p, "caffeine_cutoff_local", source="research", finding_id="F999")),
    "h_value": ("reasons_cited", lambda p: set_reason(p, "wake_time_local", source="your_nights",
                                                      fact="usual_wake_minutes_after_6pm", value=881.0)),
    "i_rule_not_user_choice": ("reasons_cited", lambda p: set_reason(p, "wind_down_start_local", source="rule",
                                                                     rule="sleep_need_default_hours")),
    "j_clock": ("explanation_matches", lambda p: p.update(explanation=p["explanation"] + " Or by 21:00.")),
    "k_word": ("wording", lambda p: p.update(explanation=p["explanation"] + " This helps insomnia.")),
    "l_caffeine_late": ("times_within_rules", lambda p: move(p, "caffeine_cutoff_local", "2026-12-14T23:00")),
    "m_wake_shift": ("times_within_rules", lambda p: (move(p, "wake_time_local", "2026-12-15T10:00"),
                                                      move(p, "bedtime_target_local", "2026-12-15T01:50"))),
    "n_zone": ("times_within_rules", lambda p: p.update(timezone="UTC")),
    "o_warnings": ("times_within_rules", lambda p: p.update(warnings=["caffeine_cutoff_already_passed"])),
}


@pytest.mark.parametrize("case", sorted(CASES))
def test_p6_one_change_one_failure(case):
    name, change = CASES[case]
    p, ctx = setup()
    p = copy.deepcopy(p)
    change(p)
    got = results(p, ctx)
    assert got[name] == "failed", got
    others = {n: r for n, r in got.items() if n != name}
    assert all(r in ("passed", "not_run") for r in others.values()), got
    if name != "shape":
        assert got["shape"] == "passed"


@pytest.mark.parametrize("change", [
    lambda p: p.update(explanation=p["explanation"].replace("about 8.0 hours", "about 8 hours")),
    lambda p: p.update(explanation=p["explanation"] + " Adults need 7 to 9 hours."),
    lambda p: p.update(explanation=p["explanation"].replace("08:40", "8:40")),
])
def test_p6_passing_cases(change):
    p, ctx = setup()
    p = copy.deepcopy(p)
    change(p)
    assert results(p, ctx) == {n: "passed" for n in NAMES}


def test_p6_not_run_rules():
    p, ctx = setup()
    p = copy.deepcopy(p)
    p.pop("warnings")
    got = results(p, ctx)
    assert all(got[n] == "not_run" for n in NAMES if n != "shape")
    p, _ = setup()
    p = copy.deepcopy(p)
    p["bedtime_target_local"] = "2026-12-15T25:00"
    got = results(p, ctx)
    assert (got["times_in_order"], got["times_in_bounds"], got["times_within_rules"]) == ("not_run",) * 3


# P7 ---------------------------------------------------------------------------


class Fake(planner.Planner):
    name = "fake"

    def __init__(self, answer=None, error=None):
        self.answer, self.error = answer, error

    def propose(self, prompt_text: str) -> str:
        if self.error:
            raise self.error
        return self.answer


def flow(pl):
    df, r = fx.load()
    f = facts.compute_facts(fx.nights_rows(), [], fx.NIGHT, r)
    return planner.make_plan(pl, prompt_text="(prompt)", night=fx.NIGHT, tz=fx.TZ, plan_time=fx.plan_time(),
                             facts=f, rules=r, research=df)


def test_p7_llm_plan_kept():
    p, _ = setup()
    out = flow(Fake(json.dumps(p)))
    s = out["plan"]
    assert s["engine"]["kind"] == "llm"
    assert s["engine"]["fallback_reason"] is None
    assert out["explanation_source"] == "llm"
    assert out["engine_version"] == "llm-fake-prompt-9"
    assert s["bedtime_target_utc"] == "2026-12-15T05:30:00Z"
    assert all(x["result"] == "passed" for x in s["engine"]["checks"])


def test_p7_bad_answer_falls_back():
    p, _ = setup()
    bad = copy.deepcopy(p)
    bad["explanation"] += " This helps insomnia."
    out = flow(Fake(json.dumps(bad)))
    s = out["plan"]
    assert s["engine"]["kind"] == "rules"
    assert s["engine"]["fallback_reason"] == "check_failed"
    assert {x["name"]: x["result"] for x in s["engine"]["llm_checks"]}["wording"] == "failed"
    assert all(x["result"] == "passed" for x in s["engine"]["checks"])
    assert out["explanation_source"] == "template"
    assert out["engine_version"] == "rules-2"


def test_p7_model_error_and_no_model():
    out = flow(Fake(error=RuntimeError("boom")))
    assert out["plan"]["engine"]["fallback_reason"] == "model_error"
    assert out["plan"]["engine"]["llm_checks"] is None
    out = flow(planner.NoModel())
    e = out["plan"]["engine"]
    assert (e["kind"], e["fallback_reason"], e["llm_checks"], e["rules_version"]) == \
        ("rules", "no_model_configured", None, "rules-2")
    assert out["plan"]["wake_time_utc"] == "2026-12-15T13:40:00Z"
    assert out["confidence"] == "low"


# P8, moved to G3 (plans/recap-advice.md) ------------------------------------------


def test_p8_prompt(admin, make_user, db_url):
    """G3: the prompt is built from the recap; nothing that names the person, and no older night's date."""
    uid = make_user(display_name="Zebulon Quartz")
    sid = admin.execute(
        "INSERT INTO sleep_sessions (user_id, source, source_id, day, start_at, end_at, tz, sleep_type, "
        "total_sleep_seconds) VALUES (%s, 'oura', 'p8', '2026-12-14', '2026-12-13T23:00-05:00', "
        "'2026-12-14T07:00-05:00', '-05:00', 'long_sleep', 26000) RETURNING id", (uid,)).fetchone()[0]
    ref = str(uuid.uuid4())
    for i in range(30):
        day = fx.NIGHT - dt.timedelta(days=1 + i)
        empty = nights.Inputs(*(pd.DataFrame(columns=c) for c in (  # an empty night, all keys present
            nights.SESSION_COLUMNS, nights.WORKOUT_COLUMNS, nights.SCORE_COLUMNS,
            nights.HR_DOC_COLUMNS, nights.BATTERY_COLUMNS)))
        base = nights.build_nights(empty, day, day, first_day=day, last_day=day)[0]
        labels = dict(base["labels"], wake_minutes_after_6pm=880.0, minutes_to_fall_asleep=10.0,
                      total_sleep_minutes=450.0 + i, refs=dict(base["labels"]["refs"], nap_sleep_ids=[ref]))
        flags = dict(base["flags"], usable_for_baseline=True, unusable_reasons=[], no_main_sleep=False)
        admin.execute("INSERT INTO nights (user_id, day, main_sleep_id, label_version, labels, flags) "
                      "VALUES (%s, %s, %s, 'v1', %s, %s)", (uid, day, sid, Jsonb(labels), Jsonb(flags)))
    # Yesterday (the evening's day before): one caffeine log with a note that must never be read.
    admin.execute("INSERT INTO manual_logs (user_id, source, source_id, kind, occurred_at, tz, value, note) "
                  "VALUES (%s, 'api', 'g3', 'caffeine', '2026-12-13T09:00-05:00', 'America/Toronto', 95, "
                  "'SENTINEL-NOTE')", (uid,))
    df, r = fx.load()
    conn = db.connect(db_url)
    try:
        rows, ratings, _tz = runner.read_plan_inputs(conn, uid, fx.NIGHT)
        intake = runner.read_intake(conn, uid, fx.NIGHT)
        inp = runner.read_day_inputs(conn, uid, fx.NIGHT, r)
    finally:
        conn.close()
    f = facts.compute_facts(rows, ratings, fx.NIGHT, r, busy=inp.busy, prep_minutes=inp.prep_minutes, tz=inp.tz)
    code = rule_plan.make_rule_plan(f, r, df, tz=fx.TZ, night=fx.NIGHT, plan_time=fx.plan_time())["proposal"]
    lines = recap.build_recap(rows, ratings, intake, inp.busy, inp.tz, fx.NIGHT, f, code, rules=r)
    text = prompt.build_prompt(night=fx.NIGHT, tz=fx.TZ, plan_time=fx.plan_time(), facts=f, recap=lines,
                               research=df, rules=r)
    assert "caffeine: yesterday 1, 95 mg in all, last at 09:00" in text
    for fid in df["finding_id"]:
        assert f"Finding {fid}" in text
    for bad in (str(uid), str(sid), "Zebulon Quartz", "SENTINEL-NOTE", "refs", ref):
        assert bad not in text, bad
    for i in range(30):
        day = (fx.EVENING - dt.timedelta(days=1 + i)).isoformat()
        assert day not in text, day
