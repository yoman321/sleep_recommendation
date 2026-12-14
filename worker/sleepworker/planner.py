"""The LLM side, without a model: the Planner interface and the plan flow.

No model is chosen yet (plans/sleep-plan.md, S4). NoModel stands in, so
every real plan is a rule plan and nothing leaves the machine. A later plan
adds a real Planner; nothing else changes.
"""

import json

from . import checks, rule_plan

PROMPT_VERSION = "prompt-1"


class NoModelConfigured(Exception):
    pass


class Planner:
    name = "none"

    def propose(self, prompt_text: str) -> str:
        """The model's raw text answer to the prompt."""
        raise NotImplementedError


class NoModel(Planner):
    def propose(self, prompt_text: str) -> str:
        raise NoModelConfigured


def make_plan(pl: Planner, *, prompt_text: str, night, tz, plan_time, facts, rules, research) -> dict:
    """Ask the planner, check its answer, fall back to the rule plan.

    Returns {"plan": the stored object or None, "confidence", "explanation_source",
    "engine_version", "skip_reason"}. skip_reason is "rule_plan_failed_checks" when
    even the rule plan fails a check; then nothing is stored."""
    ctx = checks.Context(night=night, tz=tz, plan_time=plan_time, facts=facts, rules=rules, research=research)
    rule = rule_plan.make_rule_plan(facts, rules, research, tz=tz, night=night, plan_time=plan_time)

    llm_checks, fallback = None, None
    try:
        raw = pl.propose(prompt_text)
    except NoModelConfigured:
        fallback = "no_model_configured"
    except Exception:  # noqa: BLE001 - any model failure means the rule plan
        fallback = "model_error"
    else:
        try:
            proposal = json.loads(raw)
        except (TypeError, ValueError):
            proposal = raw  # not JSON: shape fails
        llm_checks = checks.run_checks(proposal, ctx)
        if checks.all_passed(llm_checks):
            engine = {"kind": "llm", "rules_version": rules.version, "prompt_version": PROMPT_VERSION,
                      "fallback_reason": None, "checks": llm_checks, "llm_checks": llm_checks}
            return _result(proposal, engine, rule["confidence"], "llm", f"llm-{pl.name}-{PROMPT_VERSION}")
        fallback = "check_failed"

    own = checks.run_checks(rule["proposal"], ctx)
    if not checks.all_passed(own):
        return {"plan": None, "confidence": None, "explanation_source": None, "engine_version": rules.version,
                "skip_reason": "rule_plan_failed_checks"}
    engine = {"kind": "rules", "rules_version": rules.version, "prompt_version": None,
              "fallback_reason": fallback, "checks": own, "llm_checks": llm_checks}
    return _result(rule["proposal"], engine, rule["confidence"], "template", rules.version)


def _result(proposal, engine, confidence, source, version):
    plan = dict(proposal)
    plan.update(rule_plan.utc_times(proposal))
    plan["engine"] = engine
    return {"plan": plan, "confidence": confidence, "explanation_source": source,
            "engine_version": version, "skip_reason": None}
