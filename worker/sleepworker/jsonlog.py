"""One-line JSON logs, like the gateway's slog lines.

Each line has `time` (RFC 3339, UTC), `level`, `msg`, plus the record's
extra fields. Callers never pass a user id, a date or a health value.
"""

import datetime as dt
import json
import logging

_STD = set(vars(logging.makeLogRecord({}))) | {"message", "asctime", "taskName"}


class JsonFormatter(logging.Formatter):
    def format(self, record: logging.LogRecord) -> str:
        out = {
            "time": dt.datetime.fromtimestamp(record.created, dt.UTC).isoformat().replace("+00:00", "Z"),
            "level": record.levelname,
            "msg": record.getMessage(),
        }
        for k, v in vars(record).items():
            if k not in _STD:
                out[k] = v
        return json.dumps(out, default=str)


def setup(level: int = logging.INFO) -> None:
    h = logging.StreamHandler()
    h.setFormatter(JsonFormatter())
    log = logging.getLogger("sleepworker")
    log.handlers[:] = [h]
    log.setLevel(level)
    log.propagate = False
