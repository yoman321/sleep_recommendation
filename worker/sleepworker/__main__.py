"""Run the worker: `python -m sleepworker run` (a pass now, then one a minute) or `once`.

A pass builds nights (plans/oura-nights.md), then makes tonight's plans
(plans/sleep-plan.md). If the research or rules cannot be loaded, the plan
step stays off and night builds go on.
"""

import datetime as dt
import logging
import signal
import sys
import threading

from . import config, db, jsonlog, plan_schedule, planner, prompt, research, rules, runner

log = logging.getLogger("sleepworker")
TICK_SECONDS = 60


class Shutdown(BaseException):
    """Raised by SIGINT/SIGTERM. Not an Exception, so a build in progress rolls back and writes no row."""


def load_plan_setup() -> runner.PlanSetup | None:
    try:
        df = research.load_research(config.research_dir())
        return runner.PlanSetup(
            research=df,
            rules=rules.load_rules(config.rules_file(), df),
            legend=prompt.load_legend(config.REPO_ROOT / "docs" / "label-spec.md"),
            plan_at=plan_schedule.parse_plan_at(config.plan_at_local()),
        )
    except (research.ResearchError, rules.RulesError, OSError, ValueError) as e:
        log.error("plan step off: research or rules not loaded", extra={"error": type(e).__name__, "detail": str(e)})
        return None


def one_pass(conn, setup) -> None:
    now = dt.datetime.now(dt.UTC)
    runner.run_due(conn, now)
    if setup is not None:
        # No model is chosen yet (plans/sleep-plan.md, S4): every plan is a rule plan.
        runner.plan_due(conn, now, planner.NoModel(), setup=setup)


def main(argv: list[str]) -> int:
    if len(argv) != 1 or argv[0] not in ("run", "once"):
        print("usage: python -m sleepworker run | once", file=sys.stderr)
        return 2
    jsonlog.setup()
    conn = db.connect(config.database_url())
    setup = load_plan_setup()
    stop = threading.Event()

    def on_signal(signum, frame):
        stop.set()
        raise Shutdown

    signal.signal(signal.SIGINT, on_signal)
    signal.signal(signal.SIGTERM, on_signal)
    try:
        if argv[0] == "once":
            one_pass(conn, setup)
            return 0
        log.info("worker started")
        while not stop.is_set():
            try:
                one_pass(conn, setup)
            except Exception as e:  # noqa: BLE001 - one bad pass must not stop the loop
                log.error("worker pass failed", extra={"error": type(e).__name__,
                                                       "sqlstate": getattr(e, "sqlstate", None)})
            stop.wait(TICK_SECONDS)
    except Shutdown:
        pass
    finally:
        conn.close()
    log.info("worker stopped")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
