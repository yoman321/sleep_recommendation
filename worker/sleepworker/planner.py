"""The LLM side: the Planner interface and the plan flow.

NoModel stands in when PLANNER=none, so every plan is a rule plan and nothing
leaves the machine. PersonOff stands in for a person who turned AI advice off
(plans/recap-advice.md, Design 4), and ModelAnswered for a re-plan of a night
a model already answered (plans/oura-fetch-times.md, Design 5). ClaudePlanner
(claude_planner.py) is the real one (plans/llm-planner.md).
"""

import json

from . import advice, checks, rule_plan

PROMPT_VERSION = "prompt-9"  # a named cutoff may sit in a busy time; plan time to the minute (plans/advice-time-fixes.md)
# What each reason source cites: a name, never text (engine.reason_checks).
CITE = {"rule": "rule", "your_nights": "fact", "research": "finding_id"}


class NoModelConfigured(Exception):
    pass


class Planner:
    name = "none"
    kind = "none"  # the PLANNER value that picks it; logged as `planner`

    def propose(self, prompt_text: str) -> str:
        """The model's raw text answer to the prompt."""
        raise NotImplementedError


class NoModel(Planner):
    def propose(self, prompt_text: str) -> str:
        raise NoModelConfigured


class ModelAnsweredAlready(Exception):
    pass


class ModelAnswered(Planner):
    """A model already answered for the night: a re-plan asks none (plans/oura-fetch-times.md, Design 5)."""

    kind = "model_answered"

    def propose(self, prompt_text: str) -> str:
        raise ModelAnsweredAlready


class PersonAiOff(Exception):
    pass


class PersonOff(Planner):
    """The person's `settings.ai_advice` is off: never asked, never sent."""

    kind = "person_off"

    def propose(self, prompt_text: str) -> str:
        raise PersonAiOff


def make_plan(pl: Planner, *, prompt_text: str, night, tz, plan_time, facts, rules, research,
              recap=(), busy=(), rule=None) -> dict:
    """Ask the planner, check its answer and its advice, fall back to the rule plan.

    `recap` is what the prompt showed (recap.build_recap) and `busy` the day's blocks; advice
    is checked against them and the LLM plan's times (advice.py). Advice is kept only on an LLM
    plan; a stored plan always has `advice`, and `tips` [] (tips are gone: plans/recap-advice.md).
    `rule` is the rule plan when the caller made it already (for the recap), else it is made here.
    On a kept LLM plan, a reason whose text fails checks.check_reason is dropped.

    Returns {"plan": the stored object or None, "confidence", "explanation_source",
    "engine_version", "skip_reason"}. skip_reason is "rule_plan_failed_checks" when
    even the rule plan fails a check; then nothing is stored. "log" holds the
    model fields of the `plan attempt` line (no text, only names and the stop reason)."""
    ctx = checks.Context(night=night, tz=tz, plan_time=plan_time, facts=facts, rules=rules, research=research)
    if rule is None:
        rule = rule_plan.make_rule_plan(facts, rules, research, tz=tz, night=night, plan_time=plan_time)

    llm_checks, fallback, error_class = None, None, None
    try:
        raw = pl.propose(prompt_text)
    except NoModelConfigured:
        fallback = "no_model_configured"
    except PersonAiOff:
        fallback = "ai_off_for_person"
    except ModelAnsweredAlready:
        fallback = "model_answered"
    except Exception as e:  # noqa: BLE001 - any model failure means the rule plan
        fallback = "model_error"
        error_class = type(e).__name__  # the class only: a message can quote the request
    # The served model, stop reason and token counts; never text (Review LR8, LR11).
    last = getattr(pl, "last_call", None)
    model_call = dict(last) if last is not None else None
    logged = {}
    if fallback not in ("no_model_configured", "ai_off_for_person", "model_answered"):  # a model was asked
        logged["model_stop_reason"] = model_call["stop_reason"] if model_call else None
    if error_class is not None:
        logged["model_error_class"] = error_class
    if fallback is None:
        try:
            proposal = json.loads(raw)
        except (TypeError, ValueError):
            proposal = raw  # not JSON: shape fails
        # The 9 checks never see advice: it is taken out, and checked only against a plan that passed.
        given = proposal.pop("advice", None) if isinstance(proposal, dict) else None
        llm_checks = checks.run_checks(proposal, ctx)
        if checks.all_passed(llm_checks):
            actx = advice.AdviceContext(plan=proposal, facts=facts, recap=list(recap), busy=list(busy), tz=tz,
                                        plan_time=plan_time, research=research, rules=rules)
            adv = advice.check_advice(given, actx)
            # A reason whose text has a wrong number is dropped; the plan is kept (plans/reason-text-check.md).
            reason_checks = [{"about": r["about"], "source": r["source"], "cites": r[CITE[r["source"]]],
                              "result": checks.check_reason(r, proposal, ctx)} for r in proposal["reasons"]]
            proposal["reasons"] = [r for r, c in zip(proposal["reasons"], reason_checks) if c["result"] != "failed"]
            logged["reasons_dropped"] = sum(c["result"] == "failed" for c in reason_checks)
            logged["advice_answered_worst"] = adv["advice_answered_worst"]  # a bool or null: never a line key
            engine = {"kind": "llm", "rules_version": rules.version, "prompt_version": PROMPT_VERSION,
                      "fallback_reason": None, "checks": llm_checks, "llm_checks": llm_checks,
                      "model_call": model_call, "tip_checks": None, "tips_dropped_reason": None,
                      "advice_checks": adv["advice_checks"], "advice_dropped_reason": adv["advice_dropped_reason"],
                      "advice_worst": adv["advice_worst"], "advice_answered_worst": adv["advice_answered_worst"],
                      "reason_checks": reason_checks}
            return _result(proposal, adv["kept"], engine, rule["confidence"], "llm",
                           f"llm-{pl.name}-{PROMPT_VERSION}", logged)
        fallback = "check_failed"

    own = checks.run_checks(rule["proposal"], ctx)
    if not checks.all_passed(own):
        return {"plan": None, "confidence": None, "explanation_source": None, "engine_version": rules.version,
                "skip_reason": "rule_plan_failed_checks", "log": logged}
    # A rule plan never holds model text: its advice is always [] (L6); the plan checks stay for debugging.
    engine = {"kind": "rules", "rules_version": rules.version, "prompt_version": None,
              "fallback_reason": fallback, "checks": own, "llm_checks": llm_checks, "model_call": model_call,
              "tip_checks": None, "tips_dropped_reason": None, "advice_checks": None,
              "advice_dropped_reason": None, "advice_worst": None, "advice_answered_worst": None,
              "reason_checks": None}
    return _result(rule["proposal"], [], engine, rule["confidence"], "template", rules.version, logged)


def _result(proposal, kept_advice, engine, confidence, source, version, logged):
    plan = dict(proposal)
    plan.update(rule_plan.utc_times(proposal))
    plan["tips"] = []  # old rows keep theirs; new rows have advice instead
    plan["advice"] = kept_advice
    plan["engine"] = engine
    return {"plan": plan, "confidence": confidence, "explanation_source": source,
            "engine_version": version, "skip_reason": None, "log": logged}
