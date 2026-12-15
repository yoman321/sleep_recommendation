"""Gates L8 (stored plan), L10, L12, L13 (plans/llm-planner.md): the planner through plan_due, against the database.

Only L12 imports `anthropic` here (Review LR13). L10 uses build_planner()'s
ClaudePlanner with its `client` swapped for the fake in llm_fakes.
"""

import importlib
import json
import logging
import os

import psycopg
import pytest

import llm_fakes as lf
from sleepworker import db, planner, runner
from test_plan_runner import Logs, due, local, recs, seed_nights
from test_plan_runner import setup as plan_setup

SDK_LOGGERS = ("anthropic", "httpx2", "httpcore2")


def main_module():
    return importlib.import_module("sleepworker.__main__")


def clear_anthropic_env(monkeypatch):
    for k in list(os.environ):
        if k.startswith("ANTHROPIC_"):
            monkeypatch.delenv(k)


# L8 (stored plan) ----------------------------------------------------------------


def test_l8_plan_due_with_no_model(db_url, admin, make_user):
    u = make_user()
    seed_nights(admin, u)
    due(db_url, local("2026-12-14", "15:00"))
    r = recs(admin, u)
    assert len(r) == 1
    plan = r[0][4]
    assert plan["tips"] == []
    assert "tip_checks" in plan["engine"] and plan["engine"]["tip_checks"] is None


# L10 --------------------------------------------------------------------------


def bad_answer():
    """A plan that fails `wording`, with the answer sentinel in its explanation and in a tip."""
    p = lf.proposal()
    p["explanation"] += " SENTINEL-ANSWER helps insomnia."
    return lf.answer([lf.tip(text="SENTINEL-ANSWER every night.")], p)


@pytest.fixture
def sdk_loggers():
    saved = {n: logging.getLogger(n).level for n in SDK_LOGGERS}
    for n in SDK_LOGGERS:
        logging.getLogger(n).setLevel(logging.DEBUG)
    yield
    for n, level in saved.items():
        logging.getLogger(n).setLevel(level)


@pytest.mark.parametrize("debug", [False, True], ids=["plain", "anthropic_log_debug"])
def test_l10_logs_and_secrets(debug, db_url, admin, make_user, monkeypatch, capfd, sdk_loggers):
    clear_anthropic_env(monkeypatch)
    monkeypatch.setenv("ANTHROPIC_API_KEY", lf.KEY)
    if debug:
        monkeypatch.setenv("ANTHROPIC_LOG", "debug")
    monkeypatch.setenv("PLANNER", "claude")
    monkeypatch.delenv("PLANNER_MODEL", raising=False)

    users, fakes = [], []
    with Logs() as logs:
        pl = main_module().build_planner()
        assert type(pl).__name__ == "ClaudePlanner", type(pl)
        for reply in (lf.response(blocks=(("text", bad_answer()),)), lf.APIConnectionError("SENTINEL-ERROR")):
            fake = lf.FakeClient(reply)
            pl.client = fake
            u = make_user()
            seed_nights(admin, u)
            users.append(u)
            fakes.append(fake)
            due(db_url, local("2026-12-14", "15:00"), pl)

    # The sentinels really went in: the prompt held SENTINEL-PROMPT, and both fakes were asked.
    assert [len(f.calls) for f in fakes] == [1, 1]
    assert "SENTINEL-PROMPT" in fakes[0].calls[0]["messages"][0]["content"]

    lines = logs.lines()
    out, err = capfd.readouterr()
    seen = json.dumps(lines) + out + err
    for s in lf.SENTINELS:
        assert s not in seen, s

    attempts = [x for x in lines if x.get("msg") == "plan attempt"]
    assert len(attempts) == 2, attempts
    assert all(x.get("planner") == "claude" for x in attempts), attempts
    assert attempts[0]["fallback_reason"] == "check_failed"
    assert attempts[1]["fallback_reason"] == "model_error"
    assert attempts[1].get("model_error_class") == "APIConnectionError"

    for n in SDK_LOGGERS:
        assert logging.getLogger(n).level == logging.WARNING, n

    for u in users:
        stored = admin.execute("SELECT plan::text, explanation FROM recommendations WHERE user_id = %s",
                               (u,)).fetchall()
        assert len(stored) == 1
        for s in lf.SENTINELS:
            assert s not in stored[0][0] and s not in stored[0][1], s


# L12 --------------------------------------------------------------------------


def test_l12_no_credentials(db_url, admin, make_user, monkeypatch, tmp_path):
    import anthropic  # noqa: F401 - the real SDK builds the client; nothing is monkeypatched

    clear_anthropic_env(monkeypatch)
    monkeypatch.setenv("ANTHROPIC_CONFIG_DIR", str(tmp_path))
    monkeypatch.setenv("PLANNER", "claude")
    monkeypatch.delenv("PLANNER_MODEL", raising=False)

    with Logs() as logs:
        pl = main_module().build_planner()
    assert isinstance(pl, planner.NoModel), type(pl)
    errors = [x for x in logs.lines() if x["level"] == "ERROR"]
    assert len(errors) == 1, errors
    assert errors[0]["msg"] == "planner off: claude not configured"
    assert {k for k in errors[0] if k not in ("time", "level", "msg")} == {"error"}, errors[0]
    assert errors[0]["error"] == "ClaudeNotConfigured"

    u = make_user()
    seed_nights(admin, u)
    due(db_url, local("2026-12-14", "15:00"), pl)
    r = recs(admin, u)
    assert len(r) == 1
    assert r[0][4]["engine"]["fallback_reason"] == "no_model_configured"


# L13 --------------------------------------------------------------------------


def test_l13_call_outside_transaction(db_url, admin, make_user):
    u = make_user()
    seed_nights(admin, u)
    conn = db.connect(db_url)
    seen = []

    class Probe(planner.Planner):
        name = "probe"

        def propose(self, prompt_text):
            locks = admin.execute("SELECT count(*) FROM pg_locks WHERE locktype = 'relation' AND pid = %s",
                                  (conn.info.backend_pid,)).fetchone()[0]
            seen.append((conn.info.transaction_status, locks))
            raise planner.NoModelConfigured

    try:
        runner.plan_due(conn, local("2026-12-14", "15:00"), Probe(), setup=plan_setup())
    finally:
        conn.close()
    assert len(seen) == 1, "propose was called once"
    status, locks = seen[0]
    assert status == psycopg.pq.TransactionStatus.IDLE, status.name
    assert locks == 0
    assert len(recs(admin, u)) == 1
