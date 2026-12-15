"""Tip checks (plans/llm-planner.md, "Tips"). Pure.

A tip is kept only when every check passes, and only on an LLM plan. The 9
plan checks never see tips. These limits are constants, not rules-file knobs,
so rules-1 stays as it is.
"""

import math
import numbers
import re
from dataclasses import dataclass

MAX_TIPS = 3
# A tip is a habit to try, not a referral or a note about the ring.
TIP_BLOCKED_FACTORS = {"referral", "wearable_accuracy", "shift_work", "jet_lag"}
TIP_KEYS = {"finding_id", "text", "evidence"}
EVIDENCE_KEYS = {"day", "column", "value"}
MAX_EVIDENCE = 5

_CLOCK = re.compile(r"\b\d{1,2}:\d{2}\b")
_NUMBER = re.compile(r"\d+(?:\.\d+)?")


@dataclass(frozen=True)
class TipContext:
    research: object  # DataFrame of findings
    nights_flat: list  # the flat nights the prompt showed, oldest first
    banned_words: list


def check_tips(tips, tctx: TipContext) -> dict:
    """The whole list: {"kept": [tips], "tip_checks": [results], "tips_dropped_reason": str | None}."""
    if not isinstance(tips, list):
        return {"kept": [], "tip_checks": [], "tips_dropped_reason": "not_a_list"}
    results, seen = [], set()
    for t in tips:
        r = check_tip(t, tctx)
        fid = t.get("finding_id") if isinstance(t, dict) else None
        if isinstance(fid, str):
            if fid in seen:
                r["result"], r["failed"] = "failed", r["failed"] + ["tip_duplicate"]
            seen.add(fid)
        results.append(r)
    if len(tips) > MAX_TIPS:
        return {"kept": [], "tip_checks": results, "tips_dropped_reason": "too_many"}
    kept = [t for t, r in zip(tips, results) if r["result"] == "passed"]
    return {"kept": kept, "tip_checks": results, "tips_dropped_reason": None}


def check_tip(tip, tctx: TipContext) -> dict:
    fid = tip.get("finding_id") if isinstance(tip, dict) else None
    if not _shape(tip):
        failed = ["tip_shape"]  # the other checks need the shape
    else:
        failed = [name for name, fn in (("tip_finding", _finding), ("tip_evidence", _evidence),
                                        ("tip_numbers", _numbers), ("tip_wording", _wording))
                  if not fn(tip, tctx)]
    return {"finding_id": fid, "result": "failed" if failed else "passed", "failed": failed}


def _shape(t) -> bool:
    if not isinstance(t, dict) or set(t) != TIP_KEYS:
        return False
    if not isinstance(t["finding_id"], str) or not isinstance(t["text"], str):
        return False
    ev = t["evidence"]
    if not isinstance(ev, list) or not 1 <= len(ev) <= MAX_EVIDENCE:
        return False
    return all(isinstance(e, dict) and set(e) == EVIDENCE_KEYS for e in ev)


def _finding_row(fid, tctx):
    rows = tctx.research[tctx.research["finding_id"] == fid]
    return None if rows.empty else rows.iloc[0]


def _finding(t, tctx) -> bool:
    row = _finding_row(t["finding_id"], tctx)
    if row is None or _empty(row["recommendation"]) or not str(row["recommendation"]).strip():
        return False
    return row["factor"] not in TIP_BLOCKED_FACTORS


def _empty(v) -> bool:
    return v is None or v == "" or (isinstance(v, float) and math.isnan(v))


def _is_number(v) -> bool:
    return isinstance(v, numbers.Real) and not isinstance(v, bool)


def _same(value, cell) -> bool:
    """A bool cell matches only a bool, a number cell only a number (as floats), any other cell the same text."""
    if isinstance(cell, bool):
        return isinstance(value, bool) and value == cell
    if _is_number(cell):
        return _is_number(value) and float(value) == float(cell)
    return isinstance(value, str) and value == str(cell)


def _evidence(t, tctx) -> bool:
    by_day = {r["day"]: r for r in tctx.nights_flat}
    columns = set(tctx.nights_flat[0]) if tctx.nights_flat else set()
    for e in t["evidence"]:
        row = by_day.get(e["day"]) if isinstance(e["day"], str) else None
        if row is None or not isinstance(e["column"], str) or e["column"] not in columns:
            return False
        cell = row[e["column"]]
        if _empty(cell) or not _same(e["value"], cell):
            return False
    return True


def _numbers(t, tctx) -> bool:
    text = t["text"]
    if _CLOCK.search(text):
        return False
    allowed = {float(e["value"]) for e in t["evidence"] if _is_number(e["value"])}
    row = _finding_row(t["finding_id"], tctx)
    if row is not None:
        allowed |= {float(row[c]) for c in ("param_low", "param_high") if not _empty(row[c])}
    return all(float(n) in allowed for n in _NUMBER.findall(text))


def _wording(t, tctx) -> bool:
    return not any(re.search(r"\b" + re.escape(w) + r"\b", t["text"], re.IGNORECASE) for w in tctx.banned_words)
