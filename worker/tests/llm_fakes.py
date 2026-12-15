"""Test helpers for the gates of plans/llm-planner.md: a fake Anthropic client, a local error class, tips.

No import of `anthropic` here (Review LR13): the fake client stands in for it.
"""

import copy
import json
from types import SimpleNamespace

import plan_fixtures as fx
from sleepworker import facts, nights, planner, rule_plan

MODEL = "claude-sonnet-5-5"
SERVED = "claude-sonnet-5-5-20261201"  # what a response says it was served by
KEY = "sk-test-SENTINEL-KEY"
SENTINELS = ("SENTINEL-ANSWER", "SENTINEL-ERROR", "SENTINEL-PROMPT", KEY)


class APIConnectionError(Exception):
    """Stands in for the SDK's error of the same name. Only the class name is logged and asserted."""


def response(stop_reason="end_turn", blocks=(("text", "ABC"),), model=SERVED, input_tokens=1200, output_tokens=300):
    """A canned Messages API response, shaped like the SDK's: blocks are (type, text)."""
    content = [SimpleNamespace(type=kind, text=value) if kind == "text"
               else SimpleNamespace(type=kind, thinking=value, signature="sig")
               for kind, value in blocks]
    return SimpleNamespace(id="msg_test", type="message", role="assistant", model=model, content=content,
                           stop_reason=stop_reason, stop_sequence=None,
                           usage=SimpleNamespace(input_tokens=input_tokens, output_tokens=output_tokens))


class FakeClient:
    """`.messages.create(**kwargs)` records kwargs and gives the next reply, or raises it."""

    api_key = "x"
    auth_token = None
    credentials = None

    def __init__(self, *replies):
        self.calls = []
        self.replies = list(replies)
        self.messages = SimpleNamespace(create=self._create)

    def _create(self, **kwargs):
        self.calls.append(kwargs)
        reply = self.replies.pop(0)
        if isinstance(reply, BaseException):
            raise reply
        return reply


class FakePlanner(planner.Planner):
    name = "fake"

    def __init__(self, answer=None, error=None):
        self.answer, self.error = answer, error

    def propose(self, prompt_text: str) -> str:
        if self.error:
            raise self.error
        return self.answer


def proposal():
    """The P3 proposal: the rule plan of the fixed example, which passes all 9 checks."""
    df, r = fx.load()
    f = facts.compute_facts(fx.nights_rows(), [], fx.NIGHT, r)
    p = rule_plan.make_rule_plan(f, r, df, tz=fx.TZ, night=fx.NIGHT, plan_time=fx.plan_time())["proposal"]
    return copy.deepcopy(p)


def move(p, key, new_local):
    """Move one time, and the explanation's clock time with it."""
    old = p[key][11:16]
    p[key] = new_local
    p["explanation"] = p["explanation"].replace(old, new_local[11:16])


def flat_nights(rows=None):
    """The flat nights the prompt shows for the fixed example: before the night, oldest first, last 28."""
    rows = fx.nights_rows() if rows is None else rows
    past = sorted((r for r in rows if r["day"] < fx.NIGHT), key=lambda r: r["day"])[-28:]
    return [nights.flatten_night(r["day"], r["labels"], r["flags"]) for r in past]


def cell(day, column):
    """One cell of flat_nights(), for evidence copied from the table."""
    for row in flat_nights():
        if row["day"] == day:
            return row[column]
    raise AssertionError(f"no night {day}")


def tip(finding_id="F038", text="Keep your wake time close to the same time each day.", evidence=None):
    if evidence is None:
        evidence = [
            {"day": "2026-12-14", "column": "wake_minutes_after_6pm", "value": cell("2026-12-14", "wake_minutes_after_6pm")},
            {"day": "2026-12-13", "column": "total_sleep_minutes", "value": cell("2026-12-13", "total_sleep_minutes")},
        ]
    return {"finding_id": finding_id, "text": text, "evidence": evidence}


def answer(tips=None, p=None):
    """The model's raw text: a proposal plus a `tips` key (left out when tips is None)."""
    p = proposal() if p is None else p
    if tips is not None:
        p = dict(p, tips=tips)
    return json.dumps(p)


def make_plan(pl, **extra):
    """planner.make_plan on the fixed example, with the flat nights the prompt showed."""
    df, r = fx.load()
    f = facts.compute_facts(fx.nights_rows(), [], fx.NIGHT, r)
    return planner.make_plan(pl, prompt_text="(prompt)", night=fx.NIGHT, tz=fx.TZ, plan_time=fx.plan_time(),
                             facts=f, rules=r, research=df, **extra)
