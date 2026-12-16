"""The checks every day plan must pass before it is stored (plans/day-plan.md, Design 2). Pure.

Same idea as checks.py: fixed order, and a check that needs a value an
earlier check rejected is `not_run`. Any result but `passed` makes the day
null; the night plan is stored either way.
"""

import datetime as dt
import re

from . import rule_plan, zones

NAMES = ["shape", "times_valid", "in_order", "coffee_before_cutoff", "research_cited", "facts_match",
         "calendar_matches"]
ITEM_KEYS = {"key", "at_local", "at_utc", "why"}
WHY_KEYS = {
    "research": {"source", "finding_id", "text"},
    "your_nights": {"source", "fact", "value"},
    "calendar": {"source", "start_utc", "end_utc"},
}
_TIME = re.compile(r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$")


def check_day(day, plan, facts, research, busy, tz) -> list[dict]:
    out = {}

    def run(name, fn, needs=()):
        if any(out[n] != "passed" for n in needs):
            out[name] = "not_run"
        else:
            out[name] = "passed" if fn() else "failed"

    items = day.get("items") if isinstance(day, dict) else None

    def shape():
        if not isinstance(items, list) or day.get("date") != plan["evening_of"]:
            return False
        for x in items:
            if not isinstance(x, dict) or set(x) != ITEM_KEYS or not isinstance(x["why"], list):
                return False
            if not all(isinstance(w, dict) and set(w) == WHY_KEYS.get(w.get("source"), set()) for w in x["why"]):
                return False
        return True

    def times_valid():
        z = zones.zone(tz)
        for x in items:
            if not isinstance(x["at_local"], str) or not _TIME.match(x["at_local"]):
                return False
            try:
                wall = _wall(x["at_local"])
            except ValueError:
                return False
            # A time in a spring-forward gap does not survive the round trip.
            if wall.replace(tzinfo=z).astimezone(dt.UTC).astimezone(z).replace(tzinfo=None) != wall:
                return False
            if x["at_utc"] != _utc(rule_plan.instant(x["at_local"], tz)):
                return False
        return True

    def in_order():
        # On the evening's own day, from wake (the first item) on, and before bedtime.
        at = [rule_plan.instant(x["at_local"], tz) for x in items]
        bed = rule_plan.instant(plan["bedtime_target_local"], tz)
        return (all(x["at_local"][:10] == day["date"] for x in items)
                and at == sorted(at) and all(t < bed for t in at))

    def coffee_before_cutoff():
        coffee = [x for x in items if x["key"] == "coffee_by"]
        return all(_wall(x["at_local"]) <= _wall(plan["caffeine_cutoff_local"]) for x in coffee)

    whys = []  # every item's why, once the shape has passed

    def research_cited():
        ids = set(research["finding_id"])
        return all(w["finding_id"] in ids and isinstance(w["text"], str) for w in whys if w["source"] == "research")

    def facts_match():
        for w in whys:
            if w["source"] != "your_nights":
                continue
            v = facts.get(w["fact"])
            if v is None or isinstance(w["value"], bool) or not isinstance(w["value"], (int, float)) \
                    or float(w["value"]) != float(v):
                return False
        return True

    def calendar_matches():
        read = {(_utc(b["start_at"]), _utc(b["end_at"])) for b in busy}
        return all((w["start_utc"], w["end_utc"]) in read for w in whys if w["source"] == "calendar")

    run("shape", shape)
    whys = [w for x in items for w in x["why"]] if out["shape"] == "passed" else []
    run("times_valid", times_valid, ("shape",))
    run("in_order", in_order, ("shape", "times_valid"))
    run("coffee_before_cutoff", coffee_before_cutoff, ("shape", "times_valid"))
    run("research_cited", research_cited, ("shape",))
    run("facts_match", facts_match, ("shape",))
    run("calendar_matches", calendar_matches, ("shape",))
    return [{"name": n, "result": out[n]} for n in NAMES]


def all_passed(results) -> bool:
    return all(r["result"] == "passed" for r in results)


def _wall(s) -> dt.datetime:
    return dt.datetime.strptime(s, "%Y-%m-%dT%H:%M")


def _utc(t: dt.datetime) -> str:
    return t.astimezone(dt.UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
