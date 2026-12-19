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

    def params(self, prompt_text: str) -> dict:
        """The Messages API arguments for one plan: the sync call and each batch request send exactly these."""
        return {
            "model": self.name,
            "max_tokens": 32000,
            "thinking": {"type": "adaptive"},
            "output_config": {"effort": "high", "format": {"type": "json_schema", "schema": SCHEMA}},
            "messages": [{"role": "user", "content": prompt_text}],
        }

    def propose(self, prompt_text: str) -> str:
        self.last_call = None  # never the previous person's call (Review LR8)
        resp = self.client.messages.create(**self.params(prompt_text))
        self.last_call = _call(resp)
        return _text(resp)

    # Message Batches (plans/worker-scale.md, Design 3). custom_ids are random, made by the runner.

    def submit(self, items) -> str:
        """Send (custom_id, prompt_text) pairs as one batch. Returns the batch id."""
        batch = self.client.messages.batches.create(
            requests=[{"custom_id": cid, "params": self.params(text)} for cid, text in items])
        return batch.id

    def batch_status(self, batch_id: str) -> str:
        return self.client.messages.batches.retrieve(batch_id).processing_status

    def batch_results(self, batch_id: str) -> dict:
        """custom_id -> result. Results come in any order."""
        return {item.custom_id: item.result for item in self.client.messages.batches.results(batch_id)}

    def cancel(self, batch_id: str) -> None:
        self.client.messages.batches.cancel(batch_id)


class BatchAnswer(planner.Planner):
    """A batch result, handed to planner.make_plan as if the model answered now: the same checks run."""

    kind = "claude"

    def __init__(self, model: str, message):
        self.name = model
        self.message = message
        self.last_call = None

    def propose(self, prompt_text: str) -> str:
        self.last_call = {**_call(self.message), "batch": True}
        return _text(self.message)


def _call(resp) -> dict:
    """What is stored and logged of a call: no text (Review LR8, LR11)."""
    return {"served_model": resp.model, "stop_reason": resp.stop_reason,
            "input_tokens": resp.usage.input_tokens, "output_tokens": resp.usage.output_tokens}


def _text(resp) -> str:
    if resp.stop_reason == "end_turn":
        for block in resp.content:
            if block.type == "text":
                return block.text
    raise ModelAnswerUnusable(resp.stop_reason)
