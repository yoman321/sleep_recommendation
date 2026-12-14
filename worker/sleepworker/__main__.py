"""Run the worker: `python -m sleepworker run` (a pass now, then one a minute) or `once`."""

import datetime as dt
import logging
import signal
import sys
import threading

from . import config, db, jsonlog, runner

log = logging.getLogger("sleepworker")
TICK_SECONDS = 60


class Shutdown(BaseException):
    """Raised by SIGINT/SIGTERM. Not an Exception, so a build in progress rolls back and writes no row."""


def one_pass(conn) -> None:
    runner.run_due(conn, dt.datetime.now(dt.UTC))


def main(argv: list[str]) -> int:
    if len(argv) != 1 or argv[0] not in ("run", "once"):
        print("usage: python -m sleepworker run | once", file=sys.stderr)
        return 2
    jsonlog.setup()
    conn = db.connect(config.database_url())
    stop = threading.Event()

    def on_signal(signum, frame):
        stop.set()
        raise Shutdown

    signal.signal(signal.SIGINT, on_signal)
    signal.signal(signal.SIGTERM, on_signal)
    try:
        if argv[0] == "once":
            one_pass(conn)
            return 0
        log.info("worker started")
        while not stop.is_set():
            try:
                one_pass(conn)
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
