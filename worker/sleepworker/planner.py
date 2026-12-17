"""The LLM side: the Planner interface and the plan flow.

NoModel stands in when PLANNER=none, so every plan is a rule plan and nothing
leaves the machine. ClaudePlanner (claude_planner.py) is the real one
(plans/llm-planner.md).
"""

import json

from . import checks, rule_plan, tips

PROMPT_VERSION = "prompt-5"  # prompt-4 plus the day-plan facts (plans/day-plan.md, Design 2)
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


class PersonAiOff(Exception):
    pass  # stub for the recap-advice gates


class PersonOff(Planner):
    pass  # stub for the recap-advice gates


def make_plan(pl: Planner, *, prompt_text: str, night, tz, plan_time, facts, rules, research,
              nights_flat=(), recap=(), busy=(), rule=None) -> dict:  # recap, busy, rule: stub for the recap-advice gates
    """Ask the planner, check its answer and its tips, fall back to the rule plan.

    `nights_flat` is what the prompt showed (prompt.recent_flat); tip evidence is
    checked against it. Tips are kept only on an LLM plan; a stored plan always has `tips`.
    On a kept LLM plan, a reason whose text fails checks.check_reason is dropped.

    Returns {"plan": the stored object or None, "confidence", "explanation_source",
    "engine_version", "skip_reason"}. skip_reason is "rule_plan_failed_checks" when
    even the rule plan fails a check; then nothing is stored. "log" holds the
    model fields of the `plan attempt` line (no text, only names and the stop reason)."""
    ctx = checks.Context(night=night, tz=tz, plan_time=plan_time, facts=facts, rules=rules, research=research)
    rule = rule_plan.make_rule_plan(facts, rules, research, tz=tz, night=night, plan_time=plan_time)

    llm_checks, fallback, error_class = None, None, None
    tip_out = {"kept": [], "tip_checks": None, "tips_dropped_reason": None}  # no model answered
    try:
        raw = pl.propose(prompt_text)
    except NoModelConfigured:
        fallback = "no_model_configured"
    except Exception as e:  # noqa: BLE001 - any model failure means the rule plan
        fallback = "model_error"
        error_class = type(e).__name__  # the class only: a message can quote the request
    # The served model, stop reason and token counts; never text (Review LR8, LR11).
    last = getattr(pl, "last_call", None)
    model_call = dict(last) if last is not None else None
    logged = {}
    if fallback != "no_model_configured":  # a model was asked
        logged["model_stop_reason"] = model_call["stop_reason"] if model_call else None
    if error_class is not None:
        logged["model_error_class"] = error_class
    if fallback is None:
        try:
            proposal = json.loads(raw)
        except (TypeError, ValueError):
            proposal = raw  # not JSON: shape fails
        # The 9 checks never see tips: they are taken out and checked apart.
        given = proposal.pop("tips", None) if isinstance(proposal, dict) else None
        tctx = tips.TipContext(research=research, nights_flat=list(nights_flat),
                               banned_words=rules.value("banned_words"))
        tip_out = tips.check_tips(given, tctx)
        llm_checks = checks.run_checks(proposal, ctx)
        if checks.all_passed(llm_checks):
            # A reason whose text has a wrong number is dropped; the plan is kept (plans/reason-text-check.md).
            reason_checks = [{"about": r["about"], "source": r["source"], "cites": r[CITE[r["source"]]],
                              "result": checks.check_reason(r, proposal, ctx)} for r in proposal["reasons"]]
            proposal["reasons"] = [r for r, c in zip(proposal["reasons"], reason_checks) if c["result"] != "failed"]
            logged["reasons_dropped"] = sum(c["result"] == "failed" for c in reason_checks)
            engine = {"kind": "llm", "rules_version": rules.version, "prompt_version": PROMPT_VERSION,
                      "fallback_reason": None, "checks": llm_checks, "llm_checks": llm_checks,
                      "model_call": model_call, "tip_checks": tip_out["tip_checks"],
                      "tips_dropped_reason": tip_out["tips_dropped_reason"], "reason_checks": reason_checks}
            return _result(proposal, tip_out["kept"], engine, rule["confidence"], "llm",
                           f"llm-{pl.name}-{PROMPT_VERSION}", logged)
        fallback = "check_failed"

    own = checks.run_checks(rule["proposal"], ctx)
    if not checks.all_passed(own):
        return {"plan": None, "confidence": None, "explanation_source": None, "engine_version": rules.version,
                "skip_reason": "rule_plan_failed_checks", "log": logged}
    # A rule plan never holds model text: its tips are always [] (L6); the results stay for debugging.
    engine = {"kind": "rules", "rules_version": rules.version, "prompt_version": None,
              "fallback_reason": fallback, "checks": own, "llm_checks": llm_checks, "model_call": model_call,
              "tip_checks": tip_out["tip_checks"], "tips_dropped_reason": tip_out["tips_dropped_reason"],
              "reason_checks": None}
    return _result(rule["proposal"], [], engine, rule["confidence"], "template", rules.version, logged)


def _result(proposal, kept_tips, engine, confidence, source, version, logged):
    plan = dict(proposal)
    plan.update(rule_plan.utc_times(proposal))
    plan["tips"] = kept_tips
    plan["engine"] = engine
    return {"plan": plan, "confidence": confidence, "explanation_source": source,
            "engine_version": version, "skip_reason": None, "log": logged}
