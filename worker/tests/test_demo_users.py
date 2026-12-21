"""Demo users from the snapshot (plans/demo-account.md)."""

import pathlib
import re

from psycopg.types.json import Jsonb

from sleepworker import db, runner
from test_runner import NOW, seed

TYPES_GO = pathlib.Path(__file__).resolve().parents[2] / "gateway" / "internal" / "demo" / "types.go"

# The typed rows each kept Oura type stands for in the worker's inputs.
SCORE_KIND = {"daily_sleep": "sleep", "daily_readiness": "readiness", "daily_activity": "activity"}


def kept_types():
    """The quoted names in demo.OuraTypes, read from the Go source."""
    m = re.search(r"OuraTypes\s*=\s*\[\]string\{([^}]*)\}", TYPES_GO.read_text())
    assert m, "OuraTypes not found in types.go"
    return re.findall(r'"([a-z_0-9]+)"', m.group(1))


def copy_as_snapshot(admin, src, dst, types, skip=()):
    """Give dst what a demo user gets from src's snapshot: the typed rows of
    the kept types, the ring battery samples, and the nights without refs."""
    types = [t for t in types if t not in skip]
    if "sleep" in types:
        admin.execute(
            "INSERT INTO sleep_sessions (user_id, source, source_id, day, start_at, end_at, tz, sleep_type, "
            "total_sleep_seconds, deep_seconds, rem_seconds, light_seconds, awake_seconds, latency_seconds, efficiency, "
            "avg_hrv_ms, lowest_heart_rate, avg_heart_rate) "
            "SELECT %s, source, source_id, day, start_at, end_at, tz, sleep_type, total_sleep_seconds, deep_seconds, "
            "rem_seconds, light_seconds, awake_seconds, latency_seconds, efficiency, avg_hrv_ms, lowest_heart_rate, "
            "avg_heart_rate FROM sleep_sessions WHERE user_id = %s", (dst, src))
        admin.execute(
            "INSERT INTO raw_payloads (user_id, provider, resource_type, external_id, body, content_hash) "
            "SELECT %s, provider, resource_type, external_id, body, content_hash FROM raw_payloads "
            "WHERE user_id = %s AND provider = 'oura' AND resource_type = 'sleep'", (dst, src))
    kinds = [SCORE_KIND[t] for t in types if t in SCORE_KIND]
    if kinds:
        admin.execute(
            "INSERT INTO daily_scores (user_id, source, source_id, day, kind, score, contributors) "
            "SELECT %s, source, source_id, day, kind, score, contributors FROM daily_scores "
            "WHERE user_id = %s AND kind = ANY(%s)", (dst, src, kinds))
    if "workout" in types:
        admin.execute(
            "INSERT INTO workouts (user_id, source, source_id, sport, start_at, end_at, tz, intensity, energy_kcal) "
            "SELECT %s, source, source_id, sport, start_at, end_at, tz, intensity, energy_kcal FROM workouts "
            "WHERE user_id = %s", (dst, src))
    admin.execute(
        "INSERT INTO time_series (user_id, source, metric, ts, value, attrs) "
        "SELECT %s, source, metric, ts, value, attrs FROM time_series WHERE user_id = %s AND metric = 'ring_battery'",
        (dst, src))
    for day, version, labels, flags, main_src in admin.execute(
            "SELECT n.day, n.label_version, n.labels, n.flags, s.source_id FROM nights n "
            "LEFT JOIN sleep_sessions s ON s.id = n.main_sleep_id WHERE n.user_id = %s", (src,)).fetchall():
        labels = {k: v for k, v in labels.items() if k != "refs"}
        admin.execute(
            "INSERT INTO nights (user_id, day, main_sleep_id, label_version, labels, flags) VALUES "
            "(%s, %s, (SELECT id FROM sleep_sessions WHERE user_id = %s AND source_id = %s), %s, %s, %s)",
            (dst, day, dst, main_src, version, Jsonb(labels), Jsonb(flags)))


def build(db_url):
    conn = db.connect(db_url)
    try:
        runner.run_due(conn, NOW)
    finally:
        conn.close()


def nights_of(admin, uid):
    return {d: (lab, fl) for d, lab, fl in admin.execute(
        "SELECT day, labels, flags FROM nights WHERE user_id = %s", (uid,)).fetchall()}


def no_refs(labels):
    return {k: v for k, v in labels.items() if k != "refs"}


def test_g18_rebuild_keeps_copied_nights(db_url, admin, make_user):
    """G18: the worker's rebuild of a demo user's nights equals the copied
    nights, but for refs (the rebuild writes the demo user's own ids)."""
    a = make_user()
    seed(admin, a)
    build(db_url)
    want = nights_of(admin, a)
    assert len(want) == 12, "A's nights"

    types = kept_types()
    b = make_user()
    copy_as_snapshot(admin, a, b, types)
    build(db_url)
    assert admin.execute("SELECT count(*) FROM label_runs WHERE user_id = %s AND outcome = 'ok'",
                         (b,)).fetchone()[0] == 1, "B's nights were rebuilt"
    got = nights_of(admin, b)
    assert sorted(got) == sorted(want), "B's night days"
    for d, (lab, fl) in want.items():
        assert no_refs(got[d][0]) == no_refs(lab), f"{d} labels"
        assert got[d][1] == fl, f"{d} flags"
    newest = max(got)
    score_id = got[newest][0]["refs"].get("oura_sleep_score_id")
    own = {str(r[0]) for r in admin.execute("SELECT id FROM daily_scores WHERE user_id = %s", (b,)).fetchall()}
    assert score_id is None or score_id in own, "refs point at B's own rows"

    # Pair: without the activity scores, the rebuild differs.
    c = make_user()
    copy_as_snapshot(admin, a, c, types, skip=("daily_activity",))
    build(db_url)
    day = [d for d, (lab, _) in want.items() if lab.get("oura_activity_score_day_before") is not None]
    assert day, "A has a night with an activity score"
    assert nights_of(admin, c)[day[0]][0]["oura_activity_score_day_before"] is None, "no activity scores, no label"
