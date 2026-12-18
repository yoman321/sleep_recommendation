"""The Claude planner: one Messages API call per plan (plans/llm-planner.md).

It only fetches the model's text. planner.make_plan still parses it and runs
every check, so nothing here decides what is stored. `anthropic` is imported
only when a real client is built, so PLANNER=none never loads it.
"""

from . import advice, checks, planner, recap


class ClaudeNotConfigured(Exception):
    """The SDK found no API key, auth token or profile."""


class ModelAnswerUnusable(Exception):
    """The answer has no usable text: a refusal, a max_tokens stop, or no text block."""

    def __init__(self, stop_reason):
        super().__init__(stop_reason)
        self.stop_reason = stop_reason


def _object(props: dict) -> dict:
    # Structured outputs wants every key required and no extra keys (Review LR3).
    return {"type": "object", "properties": props, "required": list(props), "additionalProperties": False}


_STR = {"type": "string"}
_NUM = {"type": "number"}
_REASON_TYPES = {"value": _NUM}  # every other reason key is a string


def _reason(source: str, keys: set) -> dict:
    props = {k: ({"type": "string", "enum": [source]} if k == "source" else _REASON_TYPES.get(k, _STR))
             for k in sorted(keys)}
    return _object(props)


# An advice item (plans/recap-advice.md): a reason is a recap line by its key, or a finding id.
_ADVICE = _object({
    "category": {"type": "string", "enum": advice.CATEGORIES},
    "at_local": _STR,
    "text": _STR,
    # No minItems/maxItems beyond 0 or 1: the advice checks enforce 1 to 3 (Review LR3).
    "why": {"type": "array", "items": {"anyOf": [
        _object({"source": {"type": "string", "enum": ["recap"]}, "line": {"type": "string", "enum": recap.LINE_KEYS}}),
        _object({"source": {"type": "string", "enum": ["research"]}, "finding_id": _STR}),
    ]}},
})

def _field(key: str, typ) -> dict:
    if key == "reasons":
        return {"type": "array", "items": {"anyOf": [_reason(s, keys) for s, keys in checks.REASON_KEYS.items()]}}
    if key == "warnings":
        return {"type": "array", "items": _STR}
    return _NUM if typ == (int, float) else _STR


# A guide for the model only; the checks still run on every answer.
SCHEMA = _object({
    **{k: _field(k, typ) for k, typ in checks.REQUIRED.items()},
    "advice": {"type": "array", "items": _ADVICE},  # at most 5: checked in code
})


class ClaudePlanner(planner.Planner):
    kind = "claude"

    def __init__(self, model: str, client=None):
        if client is None:
            import anthropic

            try:
                # 600 s, as the SDK default, but set by us: the SDK then skips its non-streaming guard, so
                # max_tokens 32000 is allowed (plans/llm-prompt-3.md). One retry of its own, no loop of ours (LR12).
                client = anthropic.Anthropic(timeout=600, max_retries=1)
            except anthropic.CredentialsError as e:
                # A named profile, or ANTHROPIC_CONFIG_DIR, with no usable profile in it.
                raise ClaudeNotConfigured from e
        # Anthropic() with no credentials does not raise; each call would (Review LR2).
        if client.api_key is None and client.auth_token is None and client.credentials is None:
            raise ClaudeNotConfigured
        self.client = client
        self.name = model
        self.last_call = None

    def propose(self, prompt_text: str) -> str:
        self.last_call = None  # never the previous person's call (Review LR8)
        resp = self.client.messages.create(
            model=self.name,
            max_tokens=32000,
            thinking={"type": "adaptive"},
            output_config={"effort": "high", "format": {"type": "json_schema", "schema": SCHEMA}},
            messages=[{"role": "user", "content": prompt_text}],
        )
        self.last_call = {"served_model": resp.model, "stop_reason": resp.stop_reason,
                          "input_tokens": resp.usage.input_tokens, "output_tokens": resp.usage.output_tokens}
        if resp.stop_reason == "end_turn":
            for block in resp.content:
                if block.type == "text":
                    return block.text
        raise ModelAnswerUnusable(resp.stop_reason)

    def params(self, prompt_text: str) -> dict:
        """Stub for the worker-scale gates."""
        return {}

    def submit(self, items) -> str:
        """Stub for the worker-scale gates."""
        return ""
