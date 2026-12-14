"""Gates P3, P4, P5, P9 (plans/sleep-plan.md): facts, the rule plan, the template. Pure."""

import datetime as dt

import plan_fixtures as fx
from sleepworker import facts, rule_plan, template


def make(rows=None, ratings=(), at="15:00"):
    df, r = fx.load()
    f = facts.compute_facts(rows if rows is not None else fx.nights_rows(), list(ratings), fx.NIGHT, r)
    out = rule_plan.make_rule_plan(f, r, df, tz=fx.TZ, night=fx.NIGHT, plan_time=fx.plan_time(at))
    return f, out


def checks_pass(proposal, f):
    from sleepworker import checks  # phase 3

    df, r = fx.load()
    ctx = checks.Context(night=fx.NIGHT, tz=fx.TZ, plan_time=fx.plan_time(), facts=f, rules=r, research=df)
    results = checks.run_checks(proposal, ctx)
    assert len(results) == 9
    assert [x["result"] for x in results] == ["passed"] * 9, results


# P3 ---------------------------------------------------------------------------


def test_p3_rule_plan_numbers():
    f, out = make()
    p = out["proposal"]
    assert p["night"] == "2026-12-15" and p["evening_of"] == "2026-12-14" and p["timezone"] == fx.TZ
    assert p["wake_time_local"] == "2026-12-15T08:40"
    assert p["bedtime_target_local"] == "2026-12-15T00:30"
    assert p["wind_down_start_local"] == "2026-12-14T23:30"
    assert p["caffeine_cutoff_local"] == "2026-12-14T15:30"
    assert p["workout_cutoff_local"] == "2026-12-14T20:30"
    assert p["sleep_need_hours"] == 8.0
    assert p["warnings"] == []
    assert out["confidence"] == "low"
    utc = rule_plan.utc_times(p)
    assert utc == {
        "wake_time_utc": "2026-12-15T13:40:00Z",
        "bedtime_target_utc": "2026-12-15T05:30:00Z",
        "wind_down_start_utc": "2026-12-15T04:30:00Z",
        "caffeine_cutoff_utc": "2026-12-14T20:30:00Z",
        "workout_cutoff_utc": "2026-12-15T01:30:00Z",
    }


def test_p3_reasons():
    df, _ = fx.load()
    rec = df.set_index("finding_id")["recommendation"]
    _, out = make()
    reasons = out["proposal"]["reasons"]
    research = [x for x in reasons if x["source"] == "research"]
    assert [x["finding_id"] for x in research] == ["F042", "F028", "F005", "F021"]
    for x in research:
        assert x["text"] == rec[x["finding_id"]]
    mine = {x["fact"]: x["value"] for x in reasons if x["source"] == "your_nights"}
    assert mine == {"usual_wake_minutes_after_6pm": 880.0, "usual_minutes_to_fall_asleep": 10.0}
    rule = [x for x in reasons if x["source"] == "rule"]
    assert [x["rule"] for x in rule] == ["wind_down_minutes_before_bedtime"]
    assert [x["about"] for x in reasons][0] == "wake_time_local"


def test_p3_latency_12_rounds_down():
    _, out = make(rows=fx.nights_rows(latency=12.0))
    p = out["proposal"]
    assert p["bedtime_target_local"] == "2026-12-15T00:25"
    assert p["caffeine_cutoff_local"] == "2026-12-14T15:25"


def test_p3_warning_when_passed():
    _, out = make(at="16:00")
    assert out["proposal"]["warnings"] == ["caffeine_cutoff_already_passed"]


def test_p3_pure():
    assert make()[1] == make()[1]


# P4 ---------------------------------------------------------------------------

TOTALS = [420.0 + 10 * i for i in range(10)]  # 420..510, median 465


def rested(n, value=5):
    return [fx.rating(fx.NIGHT - dt.timedelta(days=1 + i), value) for i in range(n)]


def test_p4_personal_sleep_need():
    f, out = make(rows=fx.nights_rows(totals=TOTALS), ratings=rested(10))
    p = out["proposal"]
    assert f["personal_sleep_need_hours"] == 7.8
    assert p["sleep_need_hours"] == 7.8
    need = [x for x in p["reasons"] if x["about"] == "sleep_need_hours"]
    assert [(x["source"], x.get("fact")) for x in need] == [("your_nights", "personal_sleep_need_hours")]
    assert p["bedtime_target_local"] == "2026-12-15T00:40"
    assert out["confidence"] == "moderate"


def test_p4_confidence_needs_14_usable():
    _, out = make(rows=fx.nights_rows(n_usable=13, totals=TOTALS), ratings=rested(10))
    assert out["confidence"] == "low"


def test_p4_nine_rested_is_default():
    f, out = make(rows=fx.nights_rows(totals=TOTALS), ratings=rested(9))
    assert f["personal_sleep_need_hours"] is None
    assert out["proposal"]["sleep_need_hours"] == 8.0
    need = [x for x in out["proposal"]["reasons"] if x["about"] == "sleep_need_hours"]
    assert [x.get("finding_id") for x in need] == ["F042"]


def test_p4_rating_3_does_not_count():
    f, _ = make(rows=fx.nights_rows(totals=TOTALS), ratings=rested(9) + [fx.rating(fx.NIGHT - dt.timedelta(days=10), 3)])
    assert f["rested_nights_count"] == 9


def test_p4_rating_date_uses_its_own_tz():
    # 23:30 at -05:00 on 2026-12-13 is 04:30 UTC on 2026-12-14: it belongs to night 2026-12-13.
    late = fx.rating(dt.date(2026, 12, 13), 5, hhmm="23:30")
    f, _ = make(rows=fx.nights_rows(totals=TOTALS), ratings=rested(9)[1:] + [late])
    # rested(9)[1:] rates 12-13 .. 12-06 (8 nights); the late log rates 12-13 again, not 12-14.
    assert f["rested_nights_count"] == 8


def test_p4_template_passes_checks():
    f, out = make(rows=fx.nights_rows(totals=TOTALS), ratings=rested(10))
    assert "about 7.8 hours" in out["proposal"]["explanation"]
    checks_pass(out["proposal"], f)


# P5 ---------------------------------------------------------------------------


def test_p5_not_enough_nights():
    df, r = fx.load()
    f6 = facts.compute_facts(fx.nights_rows(n_usable=6), [], fx.NIGHT, r)
    assert facts.no_plan_reason(f6, r) == "not_enough_nights"
    f7 = facts.compute_facts(fx.nights_rows(n_usable=7), [], fx.NIGHT, r)
    assert facts.no_plan_reason(f7, r) is None
    assert f7["usable_nights_last_28_days"] == 7


# P9 ---------------------------------------------------------------------------

SENTENCE = ("Aim to be in bed by 00:30 to wake around 08:40 with about 8.0 hours of sleep. "
            "Start winding down at 23:30. Have your last caffeine by 15:30 and finish hard workouts by 20:30.")


def test_p9_template_sentence():
    f, out = make()
    assert template.explain(out["proposal"]) == SENTENCE
    assert out["proposal"]["explanation"] == SENTENCE


def test_p9_warning_sentence():
    _, out = make(at="16:00")
    assert out["proposal"]["explanation"] == SENTENCE + " Your caffeine cutoff (15:30) has already passed today."


def test_p9_passes_checks():
    f, out = make()
    checks_pass(out["proposal"], f)
