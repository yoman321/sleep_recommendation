"""Advice checks (plans/recap-advice.md, Design 3). Pure."""

from dataclasses import dataclass

CATEGORIES: list[str] = []  # stub for the recap-advice gates
MAX_ADVICE = 0  # stub for the recap-advice gates
BLOCKED_FACTORS: set[str] = set()  # stub for the recap-advice gates


@dataclass(frozen=True)
class AdviceContext:
    plan: dict
    facts: dict
    recap: list
    busy: list
    tz: str
    plan_time: object
    research: object
    rules: object


def check_item(item, actx: AdviceContext) -> dict:
    return {"result": "passed", "failed": []}  # stub for the recap-advice gates


def check_advice(items, actx: AdviceContext) -> dict:
    return {"kept": [], "advice_checks": None, "advice_dropped_reason": None}  # stub for the recap-advice gates
