"""The worker's database side: who is due, and one person's night build.

Only this module and db touch the database (plans/oura-nights.md, "The
build"). One person is built in one transaction under a session-level
advisory lock taken before the transaction, so the re-check under the lock
sees any other worker's commit.
"""

import datetime as dt
import hashlib
import json
import logging
import time
import uuid
from collections import Counter
from dataclasses import dataclass

import pandas as pd
import psycopg
from psycopg.types.json import Jsonb

from . import busy_warnings, claude_planner, day_plan, facts, nights, plan_schedule, planner, prompt, recap, rule_plan, schedule, zones

log = logging.getLogger("sleepworker")

LABEL_LOCK = 7402218  # labelLockClass, after the sync's 7402217

# Active: some token of the person used in this span, by the database clock (plans/worker-scale.md,
# Design 1). The gateway's store.inactiveAfter is the same. An inactive person gets no build and no plan.
INACTIVE_AFTER = "14 days"
ACTIVE_SQL = ("EXISTS (SELECT 1 FROM api_tokens k WHERE k.user_id = u.id "
              f"AND k.last_used_at > now() - interval '{INACTIVE_AFTER}')")


def run_due(conn: psycopg.Connection, now: dt.datetime) -> None:
    """Build every due person's nights, one at a time, oldest build first."""
    users = conn.execute(
        """
        SELECT u.id FROM users u
        WHERE EXISTS (SELECT 1 FROM sleep_sessions s WHERE s.user_id = u.id AND s.source = 'oura')
          AND """ + ACTIVE_SQL + """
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
               -- A kept import, or a run as wide as a recent build or wider (a catch-up after
               -- an inactive spell, plans/worker-scale.md): either makes one full build.
               (SELECT max(started_at) FROM sync_runs WHERE user_id = u.id AND provider = 'oura'
                  AND outcome IN ('ok', 'partial') AND (kind = 'import' OR to_day - from_day >= %(recent)s)),
               -- A build follows each kept fetch (plans/oura-fetch-times.md, Design 4).
               (SELECT max(finished_at) FROM sync_runs WHERE user_id = u.id AND provider = 'oura'
                  AND outcome IN ('ok', 'partial')),
               (SELECT max(started_at) FROM label_runs WHERE user_id = u.id AND outcome = 'ok')
        FROM users u
        LEFT JOIN LATERAL (
            SELECT started_at, from_day FROM label_runs
            WHERE user_id = u.id AND outcome = 'ok' AND kind = 'full' AND label_version = %(v)s
            ORDER BY started_at DESC LIMIT 1) f ON true
        WHERE u.id = %(uid)s
        """,
        {"uid": uid, "v": nights.LABEL_VERSION, "recent": schedule.RECENT_DAYS},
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


def read_intake(conn, uid, night: dt.date) -> list[dict]:
    """Caffeine and alcohol logs near yesterday (the evening's day before), for the recap
    (plans/recap-advice.md, Design 1). Never the note: only kind, time, zone and value.
    The recap keeps the ones whose own-zone date is yesterday."""
    evening = night - dt.timedelta(days=1)
    lo = dt.datetime.combine(evening - dt.timedelta(days=2), dt.time(0, 0), dt.UTC)
    hi = dt.datetime.combine(evening + dt.timedelta(days=1), dt.time(0, 0), dt.UTC)
    return [{"kind": k, "occurred_at": t, "tz": tz, "value": v} for k, t, tz, v in conn.execute(
        "SELECT kind, occurred_at, tz, value FROM manual_logs WHERE user_id = %s AND kind IN ('caffeine', 'alcohol') "
        "AND occurred_at >= %s AND occurred_at < %s ORDER BY occurred_at", (uid, lo, hi))]


PLAN_LOCK = 7402219  # planLockClass
BATCH_WAIT = dt.timedelta(minutes=90)  # a batch not ended this long after it was sent is cancelled: rows late


@dataclass(frozen=True)
class PlanSetup:
    """What the plan step loads once at start: research, rules, the column legend, PLAN_AT_LOCAL,
    and PLANNER_BATCH (plans/worker-scale.md). Only load_plan_setup reads PLANNER_BATCH."""
    research: pd.DataFrame
    rules: object
    legend: dict
    plan_at: dt.time
    batch: bool = False


@dataclass(frozen=True)
class DayInputs:
    """What a plan reads beyond the nights, and the hashes (plans/day-plan.md, "When").
    inputs_hash covers everything the plan was made from: a batch answer made from other inputs is
    not used. replan_hash covers only what re-plans: busy blocks and last night (plans/worker-scale.md)."""
    busy: list  # blocks overlapping the morning window, as {"start_at", "end_at"}
    prep_minutes: int
    tz: str
    inputs_hash: str
    ai_on: bool = True  # users.settings.ai_advice missing or true (plans/recap-advice.md, Design 4)
    replan_hash: str | None = None
    demo: bool = False  # users.is_demo: never sent to a model (plans/demo-account.md, Design 6)


def read_day_inputs(conn, uid, night: dt.date, rules) -> DayInputs:
    """Busy blocks from calendar_morning_start on the evening to calendar_morning_end on the
    night, last night's row, prep_minutes and the zone; and the SHA-256 hashes of them."""
    # A missing key or JSON true is on; anything else, JSON null included, is off: fail closed.
    # A demo user is never sent to a model, whatever its settings say (plans/demo-account.md, Design 6).
    tz, prep, ai_on, demo = conn.execute(
        "SELECT timezone, prep_minutes, "
        "(NOT (settings ? 'ai_advice') OR settings -> 'ai_advice' = 'true'::jsonb) AND NOT is_demo, is_demo "
        "FROM users WHERE id = %s", (uid,)).fetchone()
    z, evening = zones.zone(tz), night - dt.timedelta(days=1)

    def at(day, knob):
        wall = dt.datetime.combine(day, dt.time(0, 0)) + dt.timedelta(minutes=rules.value(knob))
        return wall.replace(tzinfo=z)

    lo = at(evening, "calendar_morning_start_minutes_after_midnight")
    hi = at(night, "calendar_morning_end_minutes_after_midnight")
    busy = [{"start_at": s, "end_at": e} for s, e in conn.execute(
        "SELECT start_at, end_at FROM busy_blocks WHERE user_id = %s AND start_at < %s AND end_at > %s "
        "ORDER BY start_at, end_at", (uid, hi, lo))]
    last = conn.execute("SELECT day, labels, flags FROM nights WHERE user_id = %s AND day = %s",
                        (uid, evening)).fetchone()
    replan = {
        "busy": [[_iso(b["start_at"]), _iso(b["end_at"])] for b in busy],
        "last_night": None if last is None else {"day": last[0].isoformat(), "labels": last[1], "flags": last[2]},
    }
    hashed = {**replan, "prep_minutes": prep, "timezone": tz}
    if not ai_on:
        # Only when off: every hash stored before stays the same, so shipping this re-plans no one.
        # In the replan hash too: turning AI off re-plans, which calls no model.
        hashed["ai_advice"] = replan["ai_advice"] = False
    return DayInputs(busy, prep, tz, _sha(hashed), bool(ai_on), _sha(replan), bool(demo))


def _sha(obj) -> str:
    canonical = json.dumps(obj, sort_keys=True, separators=(",", ":"), allow_nan=False)
    return hashlib.sha256(canonical.encode()).hexdigest()


def plan_due(conn, now: dt.datetime, pl, *, setup: PlanSetup, after_due_check=None) -> None:
    """Make tonight's plan, or a re-plan, for every active person who is due, one at a time.
    With setup.batch and a claude planner, a night's first plan in the batch window is sent in
    one Message Batch at the end of the pass instead (plans/worker-scale.md, Design 3)."""
    users = conn.execute(
        "SELECT u.id, u.timezone FROM users u WHERE EXISTS (SELECT 1 FROM nights n WHERE n.user_id = u.id) "
        "AND " + ACTIVE_SQL + " ORDER BY u.id"
    ).fetchall()
    claude = pl.kind == "claude"
    batching = setup.batch and claude
    later = []
    for uid, tz in users:
        night = plan_schedule.candidate_night(tz, now)
        due = _due(conn, uid, tz, night, now, setup, claude)
        if due is None:
            continue
        if batching and _batchable(conn, uid, tz, night, now, setup, *due):
            later.append((uid, tz, night, due[0]))
            continue
        _plan_person(conn, uid, tz, night, now, pl, setup, after_due_check)
    if later:
        _submit(conn, now, pl, setup, later)


def _due(conn, uid, tz, night, now, setup: PlanSetup, claude: bool):
    """(day inputs, runs) when the night's plan is due now, else None. While a batch request for
    the night is pending, a claude planner waits for it: a sent request is never paid for twice."""
    if claude and _pending_batch(conn, uid, night):
        return None
    inp = read_day_inputs(conn, uid, night, setup.rules)
    runs = _plan_runs(conn, uid, night)
    # One model answer a night (plans/one-plan-a-day.md): a re-plan that would call a model is made
    # only while no plan of the night came from one. Re-plans that call no model keep today's rules,
    # and from EVENING_REPLAN a night a model answered gets them too, with no call (_plan_person;
    # plans/oura-fetch-times.md, Design 5).
    model = claude and inp.ai_on and _model_planned(conn, uid, night)
    replans = not model or plan_schedule.evening_open(tz, now)
    # The first plan waits for last night (plans/oura-fetch-times.md, Design 4).
    ready = any(outcome in ("ok", "skipped") for outcome, _, _ in runs) or \
        _morning_ready(conn, uid, tz, now, setup.plan_at)
    if plan_schedule.due_night(tz, now, setup.plan_at, runs, inp.replan_hash, _bedtime(conn, uid, night),
                               replans=replans, ready=ready) != night:
        return None
    return inp, runs


def _morning_ready(conn, uid, tz, now, plan_at) -> bool:
    """Last night is in, for the night's first plan. True with no active Oura connection holding a
    token: nothing will come. Else a kept Oura daily or import that started at or after today's
    plan_at, local, and an ok night build that started after it finished. Not the nights row: a
    probe or page run brings sleep without its scores, and a model plan is not made again."""
    since = dt.datetime.combine(zones.today(tz, now), plan_at, zones.zone(tz))
    return conn.execute(
        "SELECT NOT EXISTS (SELECT 1 FROM connections WHERE user_id = %(uid)s AND provider = 'oura' "
        "AND status = 'active' AND access_token_enc IS NOT NULL) "
        "OR EXISTS (SELECT 1 FROM sync_runs s WHERE s.user_id = %(uid)s AND s.provider = 'oura' "
        "AND s.kind IN ('daily', 'import') AND s.outcome IN ('ok', 'partial') AND s.started_at >= %(since)s "
        "AND EXISTS (SELECT 1 FROM label_runs l WHERE l.user_id = s.user_id AND l.outcome = 'ok' "
        "AND l.started_at > s.finished_at))", {"uid": uid, "since": since}).fetchone()[0]


def _model_planned(conn, uid, night) -> bool:
    """Some plan of the night came from a model answer. model_call is set only when a response came
    back, which is when a call is billed; a rule plan with no call, or a call that never answered, has null."""
    return conn.execute("SELECT EXISTS (SELECT 1 FROM recommendations WHERE user_id = %s AND night = %s "
                        "AND jsonb_typeof(plan->'engine'->'model_call') = 'object')", (uid, night)).fetchone()[0]


def _has_plan(conn, uid, night) -> bool:
    return conn.execute("SELECT EXISTS (SELECT 1 FROM recommendations WHERE user_id = %s AND night = %s)",
                        (uid, night)).fetchone()[0]


def _plan_runs(conn, uid, night):
    return conn.execute("SELECT outcome, started_at, replan_hash FROM plan_runs WHERE user_id = %s AND night = %s",
                        (uid, night)).fetchall()


def _bedtime(conn, uid, night) -> dt.datetime | None:
    """The newest plan's bedtime for the night: no re-plan after it."""
    row = conn.execute("SELECT plan->>'bedtime_target_utc' FROM recommendations WHERE user_id = %s AND night = %s "
                       "ORDER BY created_at DESC LIMIT 1", (uid, night)).fetchone()
    return dt.datetime.fromisoformat(row[0]) if row and row[0] else None


def _iso(t: dt.datetime) -> str:
    return t.astimezone(dt.UTC).strftime("%Y-%m-%dT%H:%M:%SZ")


def _plan_person(conn, uid, tz, night, now, pl, setup: PlanSetup, after_due_check) -> None:
    t0 = time.monotonic()
    replan = False
    claude = pl.kind == "claude"
    conn.execute("SELECT pg_advisory_lock(%s, hashtext(%s::text))", (PLAN_LOCK, str(uid)))
    try:
        try:
            # The lock, not a transaction, keeps "still due?" true until the insert. The model call
            # runs outside any transaction, so a slow call holds no table locks (plans/llm-planner.md, Review LR5).
            due = _due(conn, uid, tz, night, now, setup, claude)
            if due is None:
                raise _NotDue
            inp, runs = due
            replan = any(outcome in ("ok", "skipped") for outcome, _, _ in runs)
            if inp.demo and not replan and _has_plan(conn, uid, night):
                # The snapshot's plan for tonight, copied at the start: adopt it as the night's first
                # plan, with the hashes it stands for, so a later change re-plans and nothing else does.
                with conn.transaction():
                    if _due(conn, uid, tz, night, now, setup, claude) is None:
                        raise _NotDue
                    _plan_run_row(conn, uid, night, "ok", None, None, now, t0, inp.inputs_hash, inp.replan_hash)
                log.info("plan attempt", extra={"outcome": "ok", "engine_kind": "demo_copied", "planner": pl.kind,
                                                 "replan": False, "duration_ms": _ms(t0)})
                return
            if not inp.ai_on:
                pl = planner.PersonOff()  # never asked, never sent
            elif replan and _model_planned(conn, uid, night):
                pl = planner.ModelAnswered()  # one model answer a night: this re-plan asks none
            if after_due_check is not None:
                after_due_check()
            out = _make(conn, uid, night, now, pl, setup, inp)
            with conn.transaction():
                if _due(conn, uid, tz, night, now, setup, claude) is None:
                    raise _NotDue
                # The hashes of what this plan was made from; a change since then re-plans next time.
                outcome = _store(conn, uid, night, now, out, t0, inp)
        except _NotDue:
            log.debug("plan attempt skipped: made by another worker")
            return
        except Exception as e:  # noqa: BLE001 - any failure leaves no plan and is logged
            log.warning("plan attempt could not finish", extra={
                "error": type(e).__name__, "sqlstate": getattr(e, "sqlstate", None)})
            _plan_run_row(conn, uid, night, "failed", "error", None, now, t0, None)
            outcome = {"outcome": "failed", "engine_kind": None, "fallback_reason": None}
        level = logging.INFO if outcome["outcome"] == "ok" else logging.WARNING
        log.log(level, "plan attempt", extra={**outcome, "planner": pl.kind, "replan": replan, "duration_ms": _ms(t0)})
    finally:
        # The failed row above is written before the lock is let go (plans/sleep-plan.md, Review R27).
        _unlock_plan(conn, uid)


def _unlock_plan(conn, uid) -> None:
    try:
        conn.execute("SELECT pg_advisory_unlock(%s, hashtext(%s::text))", (PLAN_LOCK, str(uid)))
    except psycopg.Error:
        pass  # a broken connection drops its locks anyway


def _prepare(conn, uid, night, now, setup: PlanSetup, inp: DayInputs) -> dict:
    """Read and compute what a plan needs, outside any transaction: the facts, a skip reason,
    the rule plan, the recap and the prompt (empty when AI is off). Writes nothing."""
    rows, ratings, _ = read_plan_inputs(conn, uid, night)
    f = facts.compute_facts(rows, ratings, night, setup.rules, busy=inp.busy, prep_minutes=inp.prep_minutes,
                            tz=inp.tz)
    reason = facts.no_plan_reason(f, setup.rules)
    if reason:
        return {"facts": f, "skip_reason": reason}
    # The rule plan once: the recap shows it, and make_plan falls back to it.
    rule = rule_plan.make_rule_plan(f, setup.rules, setup.research, tz=inp.tz, night=night, plan_time=now)
    lines, text = [], ""
    if inp.ai_on:
        lines = recap.build_recap(rows, ratings, read_intake(conn, uid, night), inp.busy, inp.tz, night, f,
                                  rule["proposal"], rules=setup.rules)
        text = prompt.build_prompt(night=night, tz=inp.tz, plan_time=now, facts=f, recap=lines,
                                   research=setup.research, rules=setup.rules)
    return {"facts": f, "skip_reason": None, "rule": rule, "recap": lines, "prompt": text}


def _make(conn, uid, night, now, pl, setup: PlanSetup, inp: DayInputs) -> dict:
    """Read, compute and ask the planner, outside any transaction. Writes nothing.
    Code adds the day items and the calendar warnings to the final plan, whoever proposed it
    (plans/day-plan.md, Q11; plans/short-night-warning.md)."""
    p = _prepare(conn, uid, night, now, setup, inp)
    if p["skip_reason"]:
        return {"plan": None, "skip_reason": p["skip_reason"], "engine_version": None, "log": {}}
    f = p["facts"]
    out = planner.make_plan(pl, prompt_text=p["prompt"], night=night, tz=inp.tz, plan_time=now, facts=f,
                            rules=setup.rules, research=setup.research, recap=p["recap"], busy=inp.busy,
                            rule=p["rule"])
    if out["plan"] is not None:
        day_plan.add_day(out["plan"], f, setup.rules, inp.busy, inp.tz, setup.research)
        busy_warnings.add_warnings(out["plan"], inp.busy, inp.tz, setup.rules, inp.prep_minutes)
    return out


def _store(conn, uid, night, now, out: dict, t0, inp: DayInputs) -> dict:
    """Insert the plan and its plan_runs row (or the skipped row). Returns the log fields."""
    hashes = (inp.inputs_hash, inp.replan_hash)
    if out["plan"] is None:
        _plan_run_row(conn, uid, night, "skipped", out["skip_reason"], out["engine_version"], now, t0, *hashes)
        return {"outcome": "skipped", "reason": out["skip_reason"], "engine_kind": None, "fallback_reason": None,
                **out["log"]}
    plan = out["plan"]
    conn.execute(
        "INSERT INTO recommendations (user_id, night, engine_version, plan, confidence, explanation, "
        "explanation_source) VALUES (%s, %s, %s, %s, %s, %s, %s)",
        (uid, night, out["engine_version"], _json(plan), out["confidence"], plan["explanation"],
         out["explanation_source"]),
    )
    _plan_run_row(conn, uid, night, "ok", None, out["engine_version"], now, t0, *hashes)
    return {"outcome": "ok", "engine_kind": plan["engine"]["kind"], "fallback_reason": plan["engine"]["fallback_reason"],
            "advice_kept": len(plan["advice"]), **out["log"]}


def _plan_run_row(conn, uid, night, outcome, reason, engine_version, now, t0, inputs_hash, replan_hash=None):
    conn.execute(
        "INSERT INTO plan_runs (user_id, night, outcome, reason, engine_version, started_at, finished_at, "
        "inputs_hash, replan_hash) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)",
        (uid, night, outcome, reason, engine_version, now, now + dt.timedelta(seconds=time.monotonic() - t0),
         inputs_hash, replan_hash),
    )


# --- Batched first plans (plans/worker-scale.md, Design 3) --------------------------
#
# A row of plan_batch_requests per sent request: pending until its batch ends, then used,
# superseded, failed, late or stale. Only pending blocks a plan; the others leave the
# night to the direct (sync) path, which then runs as it does without batching.


def _pending_batch(conn, uid, night) -> bool:
    return conn.execute("SELECT EXISTS (SELECT 1 FROM plan_batch_requests WHERE user_id = %s AND night = %s "
                        "AND state = 'pending')", (uid, night)).fetchone()[0]


def _batchable(conn, uid, tz, night, now, setup: PlanSetup, inp: DayInputs, runs) -> bool:
    """The night's first plan, AI on, in the batch window, and never batched before."""
    if not inp.ai_on or any(outcome in ("ok", "skipped") for outcome, _, _ in runs):
        return False
    if not plan_schedule.in_batch_window(tz, now, setup.plan_at):
        return False
    return not conn.execute("SELECT EXISTS (SELECT 1 FROM plan_batch_requests WHERE user_id = %s AND night = %s)",
                            (uid, night)).fetchone()[0]


def _submit(conn, now, pl, setup: PlanSetup, candidates) -> None:
    """Claim each candidate's night under its plan lock, then send every claimed prompt in one batch."""
    sent = []  # (row id, custom_id, prompt)
    for uid, tz, night, inp in candidates:
        try:
            p = _prepare(conn, uid, night, now, setup, inp)
        except Exception:  # noqa: BLE001 - the direct path meets the same error and writes the failed run
            p = {"skip_reason": "error"}
        if p["skip_reason"]:
            # Nothing to ask (or an error): the direct path stores the skipped or failed run, with no call.
            _plan_person(conn, uid, tz, night, now, pl, setup, None)
            continue
        # Busy: another worker is planning this person now. Try again next pass, never wait here.
        if not conn.execute("SELECT pg_try_advisory_lock(%s, hashtext(%s::text))", (PLAN_LOCK, str(uid))).fetchone()[0]:
            continue
        try:
            due = _due(conn, uid, tz, night, now, setup, True)
            if due is None or not _batchable(conn, uid, tz, night, now, setup, *due):
                continue
            custom_id = uuid.uuid4().hex  # random: the user id never leaves the machine
            row = conn.execute(
                "INSERT INTO plan_batch_requests (user_id, night, custom_id, plan_time, inputs_hash, state) "
                "VALUES (%s, %s, %s, %s, %s, 'pending') ON CONFLICT (user_id, night) DO NOTHING RETURNING id",
                (uid, night, custom_id, now, inp.inputs_hash)).fetchone()
            if row is not None:
                sent.append((row[0], custom_id, p["prompt"]))
        finally:
            _unlock_plan(conn, uid)
    if not sent:
        return
    ids = [r[0] for r in sent]
    try:
        batch_id = pl.submit([(c, text) for _, c, text in sent])
    except Exception as e:  # noqa: BLE001 - the rows fail; the direct path plans them next pass
        log.warning("plan batch could not be sent", extra={"error": type(e).__name__, "requests": len(sent)})
        conn.execute("UPDATE plan_batch_requests SET state = 'failed', settled_at = %s WHERE id = ANY(%s)", (now, ids))
        return
    conn.execute("UPDATE plan_batch_requests SET batch_id = %s, submitted_at = %s WHERE id = ANY(%s)",
                 (batch_id, now, ids))
    log.info("plan batch sent", extra={"requests": len(sent)})


def poll_batches(conn, now: dt.datetime, pl, *, setup: PlanSetup) -> None:
    """Read every batch with pending rows: store the used answers, settle the rest, cancel late batches.
    Runs whenever the planner is claude, batching on or off, so a request sent is always read."""
    if pl.kind != "claude":
        return
    groups = conn.execute(
        "SELECT batch_id, min(coalesce(submitted_at, plan_time)) FROM plan_batch_requests WHERE state = 'pending' "
        "GROUP BY batch_id").fetchall()
    for batch_id, sent_at in groups:
        status = None
        if batch_id is not None:
            try:
                status = pl.batch_status(batch_id)
            except Exception as e:  # noqa: BLE001 - tried again next pass
                log.warning("plan batch could not be read", extra={"error": type(e).__name__})
                continue
        if status == "ended":
            try:
                results = pl.batch_results(batch_id)
            except Exception as e:  # noqa: BLE001 - tried again next pass
                log.warning("plan batch could not be read", extra={"error": type(e).__name__})
                continue
            counts = Counter()
            for row in _pending_rows(conn, batch_id):
                state = _apply(conn, row, results.get(row[2]), now, pl, setup)
                if state is not None:
                    counts[state] += 1
            log.info("plan batch ended", extra=dict(counts))
        elif now - sent_at >= BATCH_WAIT:
            if batch_id is not None:
                try:
                    pl.cancel(batch_id)
                except Exception:  # noqa: BLE001 - the rows are late either way
                    pass
            # A request already done before the cancel may still be billed; the direct path pays again (A3).
            cur = conn.execute("UPDATE plan_batch_requests SET state = 'late', settled_at = %s "
                               "WHERE batch_id IS NOT DISTINCT FROM %s AND state = 'pending'", (now, batch_id))
            log.warning("plan batch late", extra={"requests": cur.rowcount})


def _pending_rows(conn, batch_id):
    return conn.execute(
        "SELECT r.id, r.user_id, r.custom_id, r.night, r.plan_time, r.inputs_hash, r.submitted_at, u.timezone "
        "FROM plan_batch_requests r JOIN users u ON u.id = r.user_id "
        "WHERE r.batch_id = %s AND r.state = 'pending' ORDER BY r.id", (batch_id,)).fetchall()


def _apply(conn, row, result, now, pl, setup: PlanSetup) -> str | None:
    """Settle one pending row under the person's plan lock; store its plan when the answer still fits.
    Returns the new state, or None when another worker holds the person or settled the row first."""
    rid, uid, _, night, plan_time, inputs_hash, submitted_at, tz = row
    t0 = time.monotonic()
    # Busy: another worker is planning this person, maybe through a slow call. Never wait: the row
    # stays pending and is tried next pass (impl-review 3).
    if not conn.execute("SELECT pg_try_advisory_lock(%s, hashtext(%s::text))", (PLAN_LOCK, str(uid))).fetchone()[0]:
        return None
    try:
        if conn.execute("SELECT state FROM plan_batch_requests WHERE id = %s", (rid,)).fetchone()[0] != "pending":
            return None
        state = _settle_state(conn, uid, night, now, tz, result, setup)
        if state != "use":
            _settle(conn, rid, state, now)
            return state
        inp = read_day_inputs(conn, uid, night, setup.rules)
        # Used even when the inputs changed since it was sent: the checks run on the fresh inputs, and
        # a second paid call would break one call a night (plans/one-plan-a-day.md, Design 2).
        inputs_changed = inp.inputs_hash != inputs_hash
        answer = claude_planner.BatchAnswer(pl.name, result.message)  # make_plan runs the same checks
        try:
            # The checks use the time the prompt said; the run starts when the request was sent.
            out = _make(conn, uid, night, plan_time, answer, setup, inp)
            with conn.transaction():
                outcome = _store(conn, uid, night, submitted_at, out, t0, inp)
                _settle(conn, rid, "used", now)
        except Exception as e:  # noqa: BLE001 - the row fails; the direct path plans the night
            log.warning("plan attempt could not finish", extra={
                "error": type(e).__name__, "sqlstate": getattr(e, "sqlstate", None), "batch": True})
            _settle(conn, rid, "failed", now)
            return "failed"
        level = logging.INFO if outcome["outcome"] == "ok" else logging.WARNING
        log.log(level, "plan attempt", extra={**outcome, "planner": pl.kind, "replan": False, "batch": True,
                                              "inputs_changed": inputs_changed, "duration_ms": _ms(t0)})
        return "used"
    finally:
        _unlock_plan(conn, uid)


def _settle_state(conn, uid, night, now, tz, result, setup: PlanSetup) -> str:
    """'use', or why not: failed, stale, superseded."""
    if result is None or result.type != "succeeded":
        return "failed"
    if night != plan_schedule.candidate_night(tz, now):
        return "stale"  # nothing is made late
    active = conn.execute("SELECT " + ACTIVE_SQL + " FROM users u WHERE u.id = %s", (uid,)).fetchone()
    if not (active and active[0]):
        return "superseded"
    if any(outcome in ("ok", "skipped") for outcome, _, _ in _plan_runs(conn, uid, night)):
        return "superseded"  # planned meanwhile, by a pass with no claude planner
    if not read_day_inputs(conn, uid, night, setup.rules).ai_on:
        return "superseded"  # no model text is stored when AI is off
    return "use"


def _settle(conn, rid, state, now) -> None:
    conn.execute("UPDATE plan_batch_requests SET state = %s, settled_at = %s WHERE id = %s", (state, now, rid))

