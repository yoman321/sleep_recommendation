"""The worker's database side: who is due, and one person's night build.

Only this module and db touch the database (plans/oura-nights.md, "The
build"). One person is built in one transaction under a session-level
advisory lock taken before the transaction, so the re-check under the lock
sees any other worker's commit.
"""

import datetime as dt
import json
import logging
import time
from dataclasses import dataclass

import pandas as pd
import psycopg
from psycopg.types.json import Jsonb

from . import facts, nights, plan_schedule, planner, prompt, schedule

log = logging.getLogger("sleepworker")

LABEL_LOCK = 7402218  # labelLockClass, after the sync's 7402217


def run_due(conn: psycopg.Connection, now: dt.datetime) -> None:
    """Build every due person's nights, one at a time, oldest build first."""
    users = conn.execute(
        """
        SELECT u.id FROM users u
        WHERE EXISTS (SELECT 1 FROM sleep_sessions s WHERE s.user_id = u.id AND s.source = 'oura')
        ORDER BY (SELECT max(started_at) FROM label_runs r WHERE r.user_id = u.id) ASC NULLS FIRST, u.id
        """
    ).fetchall()
    for (uid,) in users:
        state = read_state(conn, uid)
        if state is None:
            continue
        run = schedule.next_run(state, now)
        if run is not None:
            build_person(conn, uid, run, now)


def read_state(conn: psycopg.Connection, uid) -> schedule.State | None:
    row = conn.execute(
        """
        SELECT u.timezone,
               (SELECT min(day) FROM sleep_sessions WHERE user_id = u.id AND source = 'oura'),
               (SELECT max(day) FROM sleep_sessions WHERE user_id = u.id AND source = 'oura'),
               (SELECT min(day) FROM nights WHERE user_id = u.id),
               (SELECT max(started_at) FROM label_runs WHERE user_id = u.id),
               EXISTS (SELECT 1 FROM label_runs WHERE user_id = u.id AND outcome = 'ok' AND label_version = %(v)s),
               f.started_at, f.from_day,
               (SELECT max(started_at) FROM sync_runs WHERE user_id = u.id AND provider = 'oura'
                  AND kind = 'import' AND outcome IN ('ok', 'partial'))
        FROM users u
        LEFT JOIN LATERAL (
            SELECT started_at, from_day FROM label_runs
            WHERE user_id = u.id AND outcome = 'ok' AND kind = 'full' AND label_version = %(v)s
            ORDER BY started_at DESC LIMIT 1) f ON true
        WHERE u.id = %(uid)s
        """,
        {"uid": uid, "v": nights.LABEL_VERSION},
    ).fetchone()
    if row is None or row[1] is None:
        return None
    return schedule.State(*row)


class _NotDue(Exception):
    """Another worker built this person while we waited for the lock."""


def build_person(conn: psycopg.Connection, uid, run: schedule.Run, now: dt.datetime) -> None:
    t0 = time.monotonic()
    conn.execute("SELECT pg_advisory_lock(%s, hashtext(%s::text))", (LABEL_LOCK, str(uid)))
    try:
        conn.isolation_level = psycopg.IsolationLevel.REPEATABLE_READ
        written = None
        try:
            with conn.transaction():
                state = read_state(conn, uid)
                if state is None or schedule.next_run(state, now) != run:
                    raise _NotDue
                written = _write(conn, uid, run, state)
                _log_run(conn, uid, run, "ok", written, now, t0)
        except _NotDue:
            log.debug("night build skipped: built by another worker")
            return
        except Exception as e:  # noqa: BLE001 - any failure undoes the build and is logged
            log.warning("night build could not finish", extra={
                "error": type(e).__name__, "sqlstate": getattr(e, "sqlstate", None)})
            _log_run(conn, uid, run, "failed", 0, now, t0)
            outcome, written = "failed", 0
        else:
            outcome = "ok"
        level = logging.INFO if outcome == "ok" else logging.WARNING
        log.log(level, "night build", extra={
            "kind": run.kind, "outcome": outcome, "duration_ms": _ms(t0), "nights_written": written})
    finally:
        conn.isolation_level = None
        try:
            conn.execute("SELECT pg_advisory_unlock(%s, hashtext(%s::text))", (LABEL_LOCK, str(uid)))
        except psycopg.Error:
            pass  # a broken connection drops its locks anyway


def _write(conn, uid, run: schedule.Run, state: schedule.State) -> int:
    inp = read_inputs(conn, uid, run.from_day, run.to_day)
    rows = nights.build_nights(inp, run.from_day, run.to_day, first_day=state.first_day, last_day=state.last_day)
    written = 0
    for r in rows:
        cur = conn.execute(
            """
            INSERT INTO nights (user_id, day, main_sleep_id, label_version, labels, flags)
            VALUES (%s, %s, %s, %s, %s, %s)
            ON CONFLICT (user_id, day) DO UPDATE
               SET main_sleep_id = EXCLUDED.main_sleep_id, label_version = EXCLUDED.label_version,
                   labels = EXCLUDED.labels, flags = EXCLUDED.flags, computed_at = now()
             WHERE (nights.main_sleep_id, nights.label_version, nights.labels, nights.flags)
                   IS DISTINCT FROM
                   (EXCLUDED.main_sleep_id, EXCLUDED.label_version, EXCLUDED.labels, EXCLUDED.flags)
            RETURNING 1
            """,
            (uid, r["day"], r["main_sleep_id"], nights.LABEL_VERSION, _json(r["labels"]), _json(r["flags"])),
        )
        written += len(cur.fetchall())
    cur = conn.execute(
        "DELETE FROM nights WHERE user_id = %s AND day BETWEEN %s AND %s AND NOT (day BETWEEN %s AND %s)",
        (uid, run.from_day, run.to_day, state.first_day, state.last_day),
    )
    return written + cur.rowcount


def read_inputs(conn, uid, window_from: dt.date, window_to: dt.date) -> nights.Inputs:
    """Read what nights.input_range says, into DataFrames built from cursor rows."""
    r = nights.input_range(window_from, window_to)

    def frame(sql, params, columns):
        return pd.DataFrame(conn.execute(sql, params).fetchall(), columns=columns)

    cols = ", ".join(nights.SESSION_COLUMNS)
    sessions = frame(f"SELECT {cols} FROM sleep_sessions WHERE user_id = %s AND source = 'oura' "
                     "AND day BETWEEN %s AND %s", (uid, *r["sessions_days"]), nights.SESSION_COLUMNS)
    workouts = frame("SELECT id, sport, start_at, end_at, tz, intensity FROM workouts WHERE user_id = %s "
                     "AND source = 'oura' AND end_at >= %s AND end_at < %s",
                     (uid, *r["workouts_ts"]), nights.WORKOUT_COLUMNS)
    scores = frame("SELECT id, day, kind, score FROM daily_scores WHERE user_id = %s AND source = 'oura' "
                   "AND kind IN ('sleep', 'readiness', 'activity') AND day BETWEEN %s AND %s",
                   (uid, *r["scores_days"]), nights.SCORE_COLUMNS)
    hr_docs = frame("SELECT external_id, day, body->'heart_rate'->'items' FROM provider_documents "
                    "WHERE user_id = %s AND provider = 'oura' AND resource_type = 'sleep' "
                    "AND day BETWEEN %s AND %s", (uid, *r["documents_days"]), nights.HR_DOC_COLUMNS)
    battery = frame("SELECT ts, (attrs->>'in_charger')::boolean FROM time_series WHERE user_id = %s "
                    "AND source = 'oura' AND metric = 'ring_battery' AND ts >= %s AND ts < %s",
                    (uid, *r["battery_ts"]), nights.BATTERY_COLUMNS)
    for df in (sessions, workouts, scores):
        df["id"] = df["id"].astype(str)
    return nights.Inputs(sessions, workouts, scores, hr_docs, battery)


def _log_run(conn, uid, run, outcome, written, now, t0):
    conn.execute(
        "INSERT INTO label_runs (user_id, kind, label_version, from_day, to_day, outcome, nights_written, "
        "started_at, finished_at) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)",
        (uid, run.kind, nights.LABEL_VERSION, run.from_day, run.to_day, outcome, written, now,
         now + dt.timedelta(seconds=time.monotonic() - t0)),
    )


def _json(obj):
    return Jsonb(obj, dumps=lambda o: json.dumps(o, allow_nan=False))


def _ms(t0) -> int:
    return int((time.monotonic() - t0) * 1000)


# --- Plans (plans/sleep-plan.md) ---------------------------------------------


def read_plan_inputs(conn, uid, night: dt.date):
    """The person's nights before `night`, their rested ratings, and their zone.

    Returns (nights_rows, ratings, timezone): rows as {"day", "labels", "flags"},
    ratings as {"occurred_at", "tz", "value"}."""
    rows = [{"day": d, "labels": lab, "flags": fl} for d, lab, fl in conn.execute(
        "SELECT day, labels, flags FROM nights WHERE user_id = %s AND day < %s ORDER BY day", (uid, night))]
    ratings = [{"occurred_at": t, "tz": tz, "value": v} for t, tz, v in conn.execute(
        "SELECT occurred_at, tz, value FROM manual_logs WHERE user_id = %s AND kind = 'rested_rating' "
        "AND value IS NOT NULL", (uid,))]
    tz = conn.execute("SELECT timezone FROM users WHERE id = %s", (uid,)).fetchone()[0]
    return rows, ratings, tz


PLAN_LOCK = 7402219  # planLockClass


@dataclass(frozen=True)
class PlanSetup:
    """What the plan step loads once at start: research, rules, the column legend, PLAN_AT_LOCAL."""
    research: pd.DataFrame
    rules: object
    legend: dict
    plan_at: dt.time


def plan_due(conn, now: dt.datetime, pl, *, setup: PlanSetup, after_due_check=None) -> None:
    """Make tonight's plan for every person who is due, one at a time."""
    users = conn.execute(
        "SELECT u.id, u.timezone FROM users u WHERE EXISTS (SELECT 1 FROM nights n WHERE n.user_id = u.id) ORDER BY u.id"
    ).fetchall()
    for uid, tz in users:
        night = plan_schedule.candidate_night(tz, now)
        if plan_schedule.due_night(tz, now, setup.plan_at, _plan_runs(conn, uid, night)) is None:
            continue
        _plan_person(conn, uid, tz, night, now, pl, setup, after_due_check)


def _plan_runs(conn, uid, night):
    return conn.execute("SELECT outcome, started_at FROM plan_runs WHERE user_id = %s AND night = %s",
                        (uid, night)).fetchall()


def _plan_person(conn, uid, tz, night, now, pl, setup: PlanSetup, after_due_check) -> None:
    t0 = time.monotonic()
    conn.execute("SELECT pg_advisory_lock(%s, hashtext(%s::text))", (PLAN_LOCK, str(uid)))
    try:
        try:
            # The lock, not a transaction, keeps "still due?" true until the insert. The model call
            # runs outside any transaction, so a slow call holds no table locks (plans/llm-planner.md, Review LR5).
            if plan_schedule.due_night(tz, now, setup.plan_at, _plan_runs(conn, uid, night)) != night:
                raise _NotDue
            if after_due_check is not None:
                after_due_check()
            out = _make(conn, uid, night, now, pl, setup)
            with conn.transaction():
                if plan_schedule.due_night(tz, now, setup.plan_at, _plan_runs(conn, uid, night)) != night:
                    raise _NotDue
                outcome = _store(conn, uid, night, now, out, t0)
        except _NotDue:
            log.debug("plan attempt skipped: made by another worker")
            return
        except Exception as e:  # noqa: BLE001 - any failure leaves no plan and is logged
            log.warning("plan attempt could not finish", extra={
                "error": type(e).__name__, "sqlstate": getattr(e, "sqlstate", None)})
            _plan_run_row(conn, uid, night, "failed", "error", None, now, t0)
            outcome = {"outcome": "failed", "engine_kind": None, "fallback_reason": None}
        level = logging.INFO if outcome["outcome"] == "ok" else logging.WARNING
        log.log(level, "plan attempt", extra={**outcome, "planner": pl.kind, "duration_ms": _ms(t0)})
    finally:
        # The failed row above is written before the lock is let go (plans/sleep-plan.md, Review R27).
        try:
            conn.execute("SELECT pg_advisory_unlock(%s, hashtext(%s::text))", (PLAN_LOCK, str(uid)))
        except psycopg.Error:
            pass


def _make(conn, uid, night, now, pl, setup: PlanSetup) -> dict:
    """Read, compute and ask the planner, outside any transaction. Writes nothing."""
    rows, ratings, _ = read_plan_inputs(conn, uid, night)
    f = facts.compute_facts(rows, ratings, night, setup.rules)
    reason = facts.no_plan_reason(f, setup.rules)
    if reason:
        return {"plan": None, "skip_reason": reason, "engine_version": None, "log": {}}
    text = prompt.build_prompt(night=night, tz=tz_of(conn, uid), plan_time=now, facts=f, nights_rows=rows,
                               research=setup.research, legend=setup.legend, rules=setup.rules)
    return planner.make_plan(pl, prompt_text=text, night=night, tz=tz_of(conn, uid), plan_time=now, facts=f,
                             rules=setup.rules, research=setup.research,
                             nights_flat=prompt.recent_flat(rows, night))


def _store(conn, uid, night, now, out: dict, t0) -> dict:
    """Insert the plan and its plan_runs row (or the skipped row). Returns the log fields."""
    if out["plan"] is None:
        _plan_run_row(conn, uid, night, "skipped", out["skip_reason"], out["engine_version"], now, t0)
        return {"outcome": "skipped", "reason": out["skip_reason"], "engine_kind": None, "fallback_reason": None,
                **out["log"]}
    plan = out["plan"]
    conn.execute(
        "INSERT INTO recommendations (user_id, night, engine_version, plan, confidence, explanation, "
        "explanation_source) VALUES (%s, %s, %s, %s, %s, %s, %s)",
        (uid, night, out["engine_version"], _json(plan), out["confidence"], plan["explanation"],
         out["explanation_source"]),
    )
    _plan_run_row(conn, uid, night, "ok", None, out["engine_version"], now, t0)
    return {"outcome": "ok", "engine_kind": plan["engine"]["kind"], "fallback_reason": plan["engine"]["fallback_reason"],
            "tips_kept": len(plan["tips"]), **out["log"]}


def tz_of(conn, uid) -> str:
    return conn.execute("SELECT timezone FROM users WHERE id = %s", (uid,)).fetchone()[0]


def _plan_run_row(conn, uid, night, outcome, reason, engine_version, now, t0):
    conn.execute(
        "INSERT INTO plan_runs (user_id, night, outcome, reason, engine_version, started_at, finished_at) "
        "VALUES (%s, %s, %s, %s, %s, %s, %s)",
        (uid, night, outcome, reason, engine_version, now, now + dt.timedelta(seconds=time.monotonic() - t0)),
    )
