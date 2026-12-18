"""Advice checks (plans/recap-advice.md, Design 3). Pure.

An advice item is one thing to do today: a category from a fixed menu, a local
time, one sentence, and 1 to 3 reasons (a recap line or a research finding).
Items are checked only on an LLM plan that passed the 9 plan checks, against
that plan's times. A failed item is dropped; the plan is kept.
An item that names a cutoff sits at it (plans/advice-fixes.md, Design 3), and
the list says whether the recap's worst line was answered (Design 1). A number
in advice is one written in what it cites, and a caffeine item names no second
stop time (plans/advice-numbers.md). The plan time counts to the minute, and an
item at its own cutoff that names it may sit in a busy time (plans/advice-time-fixes.md).
"""

import datetime as dt
import re
from dataclasses import dataclass

import pandas as pd

from . import checks, day_plan, recap, rule_plan, zones

CATEGORIES = ["caffeine", "exercise", "nap", "light", "meal", "alcohol", "screens", "wind_down"]
MAX_ADVICE = 5
MAX_WHY = 3
# Advice is a habit to try, not a referral or a note about the ring.
BLOCKED_FACTORS = {"referral", "wearable_accuracy", "shift_work", "jet_lag"}
ITEM_KEYS = {"category", "at_local", "text", "why"}
WHY_KEYS = {"recap": {"source", "line"}, "research": {"source", "finding_id"}}
CUTOFFS = {"caffeine": "caffeine_cutoff_local", "exercise": "workout_cutoff_local"}
DEADLINES = ("caffeine_cutoff_local", "workout_cutoff_local")  # the plan's "by" times

_TIME = re.compile(r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$")
_CLOCK = re.compile(r"\b(\d{1,2}):(\d{2})\b")
_NUMBER = re.compile(r"\d+(?:\.\d+)?")
_FINDING_ID = re.compile(r"\bF\d+\b")


@dataclass(frozen=True)
class AdviceContext:
    plan: dict  # the final plan, its five local times
    facts: dict
    recap: list  # the recap lines the prompt showed
    busy: list  # blocks, {"start_at", "end_at"}
    tz: str
    plan_time: dt.datetime
    research: object  # DataFrame of findings
    rules: object


def check_advice(items, actx: AdviceContext) -> dict:
    """The whole list: {"kept": [stored items], "advice_checks": [results], "advice_dropped_reason": str | None,
    "advice_worst": [recap keys], "advice_answered_worst": bool | None}."""
    worst = recap.worst(actx.recap)

    def result(kept, results, dropped):
        # Measured, never enforced: a miss keeps the advice (A2). Only kept items count (A3).
        answered = None if not worst else any(
            w["source"] == "recap" and w["line"] == worst[0] for it in kept for w in it["why"])
        return {"kept": kept, "advice_checks": results, "advice_dropped_reason": dropped,
                "advice_worst": worst, "advice_answered_worst": answered}

    if not isinstance(items, list):
        return result([], [], "not_a_list")
    if len(items) > MAX_ADVICE:
        return result([], [], "too_many")
    results, seen = [], set()
    for it in items:
        r = check_item(it, actx)
        if isinstance(it, dict) and isinstance(it.get("category"), str) and isinstance(it.get("at_local"), str):
            key = (it["category"], it["at_local"])
            if key in seen:
                r = {"result": "failed", "failed": r["failed"] + ["advice_duplicate"]}
            seen.add(key)
        results.append(r)
    kept = [_stored(it, actx) for it, r in zip(items, results) if r["result"] == "passed"]
    return result(kept, results, None)


def check_item(item, actx: AdviceContext) -> dict:
    """{"result": "passed" | "failed", "failed": [check names]}. The time checks need a valid time."""
    if not _shape(item):
        return {"result": "failed", "failed": ["advice_shape"]}  # the other checks need the shape
    failed = []
    if item["category"] not in CATEGORIES:
        failed.append("advice_category")
    t = _wall(item["at_local"], actx.tz)
    if t is None or not _time_ok(t, actx):
        failed.append("advice_time")
    if t is not None:
        cutoff = CUTOFFS.get(item["category"])
        if cutoff and t > _wall(actx.plan[cutoff], actx.tz):
            failed.append("advice_cutoffs")
        if any(s <= t < e for s, e in _blocks(actx)) and not _at_own_cutoff(item, actx):
            failed.append("advice_free")
        if not _at_deadline(item, actx):
            failed.append("advice_deadline")
        if item["category"] == "caffeine" and not _one_caffeine_time(item, actx):
            failed.append("advice_caffeine_time")
    if not _cites(item, actx):
        failed.append("advice_cites")
    if not _numbers(item, actx):
        failed.append("advice_numbers")
    if not _wording(item, actx):
        failed.append("advice_wording")
    return {"result": "failed" if failed else "passed", "failed": failed}


def _shape(item) -> bool:
    if not isinstance(item, dict) or set(item) != ITEM_KEYS:
        return False
    if not all(isinstance(item[k], str) for k in ("category", "at_local", "text")) or not item["text"].strip():
        return False
    why = item["why"]
    if not isinstance(why, list) or not 1 <= len(why) <= MAX_WHY:
        return False
    for w in why:
        # The schema only guides the model: a source that is not a string must fail here, not raise.
        if not isinstance(w, dict) or not isinstance(w.get("source"), str) or WHY_KEYS.get(w["source"]) != set(w):
            return False
        if not all(isinstance(v, str) for v in w.values()):
            return False
    return True


def _wall(local: str, tz: str) -> dt.datetime | None:
    """A real local wall time, or None (a bad form, or a spring-forward gap)."""
    if not _TIME.match(local):
        return None
    try:
        wall = dt.datetime.strptime(local, "%Y-%m-%dT%H:%M")
    except ValueError:
        return None
    z = zones.zone(tz)
    back = wall.replace(tzinfo=z).astimezone(dt.UTC).astimezone(z).replace(tzinfo=None)
    return wall if back == wall else None


def _time_ok(t: dt.datetime, actx) -> bool:
    """On the evening's day, from today's wake and the plan time, before bed."""
    evening = dt.date.fromisoformat(actx.plan["evening_of"])
    if t.date() != evening or t < day_plan.wake_today(actx.facts, evening):
        return False
    # To the minute: the prompt shows "plan made at" as HH:MM (plans/advice-time-fixes.md).
    z = zones.zone(actx.tz)
    if t.replace(tzinfo=z) < actx.plan_time.astimezone(z).replace(second=0, microsecond=0):
        return False
    return t < _wall(actx.plan["bedtime_target_local"], actx.tz)


def _blocks(actx):
    z = zones.zone(actx.tz)
    return [(b["start_at"].astimezone(z).replace(tzinfo=None), b["end_at"].astimezone(z).replace(tzinfo=None))
            for b in actx.busy]


def _lines(actx) -> dict:
    return {x["key"]: x for x in actx.recap}


def _finding(fid, actx):
    rows = actx.research[actx.research["finding_id"] == fid]
    return None if rows.empty else rows.iloc[0]


def _cites(item, actx) -> bool:
    lines = _lines(actx)
    for w in item["why"]:
        if w["source"] == "recap":
            line = lines.get(w["line"])
            if line is None or not line["citable"]:
                return False
        else:
            row = _finding(w["finding_id"], actx)
            if row is None or row["factor"] in BLOCKED_FACTORS or _empty(row["recommendation"]):
                return False
    return True


def _numbers(item, actx) -> bool:
    """Every clock is the item's own, a plan time, or in a cited line; every other number is written in
    a cited line or in a cited finding's Suggested action (R2; plans/advice-numbers.md). The prompt shows
    that line, and _stored shows it as the reason, so the person sees where each number comes from."""
    lines = _lines(actx)
    cited = [lines[w["line"]]["text"] for w in item["why"] if w["source"] == "recap" and w["line"] in lines]
    clocks = {item["at_local"][11:16]} | {actx.plan[k][11:16] for k, _ in rule_plan.TIME_KEYS}
    for text in cited:
        clocks |= {_hhmm(m) for m in _CLOCK.finditer(text)}
    for w in item["why"]:
        row = _finding(w["finding_id"], actx) if w["source"] == "research" else None
        if row is not None and not _empty(row["recommendation"]):
            cited.append(str(row["recommendation"]))
    numbers = {x for text in cited for x in _said(text)}

    text = _FINDING_ID.sub(" ", item["text"])
    if any(_hhmm(m) not in clocks for m in _CLOCK.finditer(text)):
        return False
    return all(x in numbers for x in _said(text))


def _said(text: str) -> list[float]:
    """The non-clock numbers in a text, digits and number words ("two") alike."""
    text = _CLOCK.sub(" ", text)
    return ([float(x) for x in _NUMBER.findall(text)]
            + [float(checks.NUMBER_WORDS[m.group(1).lower()]) for m in checks._NUMBER_WORD.finditer(text)])


def _at_deadline(item, actx) -> bool:
    """An item whose text names a cutoff's clock is placed at that cutoff (finding ids stripped)."""
    said = {_hhmm(m) for m in _CLOCK.finditer(_FINDING_ID.sub(" ", item["text"]))}
    at = item["at_local"][11:16]
    return all(actx.plan[k][11:16] == at for k in DEADLINES if actx.plan.get(k) and actx.plan[k][11:16] in said)


def _at_own_cutoff(item, actx) -> bool:
    """A caffeine or exercise item at its own cutoff that names it: a deadline, not an action in a busy
    time. advice_deadline forces it there, so advice_free gives way (plans/advice-time-fixes.md)."""
    cutoff = CUTOFFS.get(item["category"])
    if not cutoff or item["at_local"] != actx.plan[cutoff]:
        return False
    said = {_hhmm(m) for m in _CLOCK.finditer(_FINDING_ID.sub(" ", item["text"]))}
    return actx.plan[cutoff][11:16] in said


def _one_caffeine_time(item, actx) -> bool:
    """A caffeine item names its own clock only at the cutoff: no second stop time (clocks only, no words)."""
    said = {_hhmm(m) for m in _CLOCK.finditer(_FINDING_ID.sub(" ", item["text"]))}
    at = item["at_local"][11:16]
    return at not in said or at == actx.plan["caffeine_cutoff_local"][11:16]


def _wording(item, actx) -> bool:
    for w in actx.rules.value("banned_words"):
        if re.search(r"\b" + re.escape(w) + r"\b", item["text"], re.IGNORECASE):
            return False
    return True


def _stored(item, actx) -> dict:
    """What the plan keeps: the item, its UTC twin, and each reason's text, added by code."""
    lines = _lines(actx)
    why = []
    for w in item["why"]:
        if w["source"] == "recap":
            why.append({**w, "text": lines[w["line"]]["text"]})
        else:
            why.append({**w, "text": str(_finding(w["finding_id"], actx)["recommendation"])})
    at_utc = rule_plan.instant(item["at_local"], actx.tz).astimezone(dt.UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
    return {"category": item["category"], "at_local": item["at_local"], "at_utc": at_utc, "text": item["text"],
            "why": why}


def _hhmm(m) -> str:
    return f"{int(m.group(1)):02d}:{m.group(2)}"


def _empty(v) -> bool:
    return v is None or (isinstance(v, float) and pd.isna(v)) or (isinstance(v, str) and not v.strip())
