"""Time zones and today's date, the same rule as Go's oura.Today and oura.Zone.

A zone is an IANA name or a fixed offset such as -05:00. Anything else is UTC.
"""

import datetime as dt
import re
from zoneinfo import ZoneInfo

_OFFSET = re.compile(r"^([+-])(\d{2}):(\d{2})$")


def zone(tz: str) -> dt.tzinfo:
    m = _OFFSET.match(tz or "")
    if m:
        sign = -1 if m.group(1) == "-" else 1
        return dt.timezone(sign * dt.timedelta(hours=int(m.group(2)), minutes=int(m.group(3))))
    if tz and tz != "Local":
        try:
            return ZoneInfo(tz)
        except (ValueError, KeyError, OSError):
            pass
    return dt.UTC


def today(tz: str, now: dt.datetime) -> dt.date:
    return now.astimezone(zone(tz)).date()
