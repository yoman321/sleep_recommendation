"""Gates L1 to L5 and L11 (plans/llm-planner.md): the package, the settings, ClaudePlanner, build_planner.
Also Q7, Q8 and guard G-timeout (plans/llm-prompt-3.md): max_tokens 32000, the Haiku default.

Only L1 and L3b import `anthropic` here (Review LR13). The rest use the fake
client in llm_fakes, so before the build they fail on missing behaviour.
"""

import importlib
import json
import os
import re
import sys
import types
from pathlib import Path

import pytest

import llm_fakes as lf
from sleepworker import checks, config, planner

REQUIREMENTS = Path(__file__).resolve().parents[1] / "requirements.txt"
REQUEST_KEYS = {"model", "max_tokens", "thinking", "output_config", "messages"}


def claude():
    return importlib.import_module("sleepworker.claude_planner")


def clear_anthropic_env(monkeypatch):
    for k in list(os.environ):
        if k.startswith("ANTHROPIC_"):
            monkeypatch.delenv(k)


# L1 ---------------------------------------------------------------------------


def test_l1_package():
    import anthropic

    pins = re.findall(r"^anthropic==(\S+)\s*$", REQUIREMENTS.read_text(), re.M)
    assert pins == [anthropic.__version__], pins


# L2 ---------------------------------------------------------------------------


def test_l2_settings(monkeypatch):
    monkeypatch.delenv("PLANNER", raising=False)
    assert config.planner() == "none"
    for value, want in (("", "none"), ("none", "none"), ("claude", "claude")):
        monkeypatch.setenv("PLANNER", value)
        assert config.planner() == want, value
    for bad in ("Claude", "openai"):
        monkeypatch.setenv("PLANNER", bad)
        with pytest.raises(SystemExit) as e:
            config.planner()
        assert "PLANNER" in str(e.value), bad

    monkeypatch.delenv("PLANNER_MODEL", raising=False)
    assert config.planner_model() == "claude-haiku-5-5"  # D1, plans/llm-prompt-3.md
    monkeypatch.setenv("PLANNER_MODEL", "claude-opus-5-5")
    assert config.planner_model() == "claude-opus-5-5"


# L3 ---------------------------------------------------------------------------


def check_request(body):
    """What L3 lists, on the kwargs of the call or the JSON body of the request."""
    assert set(body) == REQUEST_KEYS, sorted(body)
    assert body["model"] == "claude-sonnet-5-5"
    assert body["max_tokens"] == 32000  # D3, plans/llm-prompt-3.md
    assert body["thinking"] == {"type": "adaptive"}
    assert body["output_config"]["effort"] == "high"
    assert body["output_config"]["format"]["type"] == "json_schema"
    assert body["messages"] == [{"role": "user", "content": "PROMPT-TEXT"}]
    for k in ("system", "betas", "fallbacks"):
        assert k not in body, k


def test_l3_request():
    cp = claude()
    fake = lf.FakeClient(lf.response())
    cp.ClaudePlanner("claude-sonnet-5-5", client=fake).propose("PROMPT-TEXT")
    assert len(fake.calls) == 1
    kw = fake.calls[0]
    check_request(kw)
    assert kw["output_config"]["format"]["schema"] == cp.SCHEMA


# L3b --------------------------------------------------------------------------


def real_sdk_client(seen):
    """The real SDK on a local transport (no network). Built as ClaudePlanner builds its own:
    timeout=600, max_retries=1, so max_tokens 32000 goes without streaming (plans/llm-prompt-3.md Q7)."""
    import anthropic
    import httpx2  # the SDK's HTTP library (anthropic 2.x)

    def handler(request):
        seen.append(request)
        return httpx2.Response(200, json={
            "id": "msg_test", "type": "message", "role": "assistant", "model": "claude-sonnet-5-5",
            "content": [{"type": "text", "text": "CANNED"}], "stop_reason": "end_turn", "stop_sequence": None,
            "usage": {"input_tokens": 10, "output_tokens": 5}})

    return anthropic.Anthropic(api_key=lf.KEY, http_client=httpx2.Client(transport=httpx2.MockTransport(handler)),
                               timeout=600, max_retries=1)


def test_l3b_request_on_real_sdk(monkeypatch):
    clear_anthropic_env(monkeypatch)
    seen = []
    client = real_sdk_client(seen)
    got = claude().ClaudePlanner("claude-sonnet-5-5", client=client).propose("PROMPT-TEXT")
    assert got == "CANNED"
    assert len(seen) == 1
    req = seen[0]
    assert req.method == "POST"
    assert req.url.path == "/v1/messages"
    raw = req.content.decode()
    check_request(json.loads(raw))
    assert "anthropic-beta" not in req.headers
    assert lf.KEY not in raw
    assert req.headers.get("authorization") == f"Bearer {lf.KEY}"  # L9
    assert "x-api-key" not in req.headers
    others = [name for name, value in req.headers.items() if name.lower() != "authorization" and lf.KEY in value]
    assert others == [], others


# Q7, Q8, G-timeout (plans/llm-prompt-3.md) -----------------------------------


def test_q7_request():
    fake = lf.FakeClient(lf.response())
    claude().ClaudePlanner(lf.MODEL, client=fake).propose("PROMPT-TEXT")
    assert len(fake.calls) == 1
    kw = fake.calls[0]
    assert kw["max_tokens"] == 32000
    assert kw["output_config"]["effort"] == "high"
    check_request(kw)


def test_q7_request_on_real_sdk(monkeypatch):
    clear_anthropic_env(monkeypatch)
    seen = []
    client = real_sdk_client(seen)
    # No ValueError ("Streaming is required") at 32000 with this client.
    assert claude().ClaudePlanner("claude-sonnet-5-5", client=client).propose("PROMPT-TEXT") == "CANNED"
    assert len(seen) == 1
    body = json.loads(seen[0].content.decode())
    assert body["max_tokens"] == 32000
    check_request(body)


def test_q8_default_model(monkeypatch):
    monkeypatch.delenv("PLANNER_MODEL", raising=False)
    assert config.planner_model() == "claude-haiku-5-5"
    monkeypatch.setenv("PLANNER_MODEL", "")
    assert config.planner_model() == "claude-haiku-5-5"
    monkeypatch.setenv("PLANNER_MODEL", "claude-sonnet-5-5")
    assert config.planner_model() == "claude-sonnet-5-5"


def test_g_timeout(monkeypatch):
    """Regression guard (Review PR4): what lets max_tokens 32000 go without streaming. No call is made."""
    clear_anthropic_env(monkeypatch)
    monkeypatch.setenv("ANTHROPIC_API_KEY", lf.KEY)
    pl = claude().ClaudePlanner("claude-haiku-5-5")
    assert pl.client.timeout == 600
    assert pl.client.max_retries == 1


# L4 ---------------------------------------------------------------------------


UNUSABLE = {
    "refusal": lf.response("refusal", blocks=(("text", "I can't help with that."),), input_tokens=900, output_tokens=40),
    "max_tokens": lf.response("max_tokens", blocks=(("thinking", "..."), ("text", '{"night": "2026-')),
                              input_tokens=900, output_tokens=16000),
    "end_turn": lf.response("end_turn", blocks=(("thinking", "..."),), input_tokens=900, output_tokens=40),
}


def test_l4_answer():
    cp = claude()
    pl = cp.ClaudePlanner(lf.MODEL, client=lf.FakeClient(lf.response(blocks=(("thinking", "hmm"), ("text", "ABC")))))
    assert pl.last_call is None
    assert pl.propose("P") == "ABC"
    assert pl.last_call == {"served_model": lf.SERVED, "stop_reason": "end_turn",
                            "input_tokens": 1200, "output_tokens": 300}

    for stop, resp in UNUSABLE.items():
        pl = cp.ClaudePlanner(lf.MODEL, client=lf.FakeClient(resp))
        with pytest.raises(cp.ModelAnswerUnusable):
            pl.propose("P")
        assert pl.last_call["stop_reason"] == stop, stop

    # A good call, then a refusal: last_call is the refusal's (Review LR8).
    pl = cp.ClaudePlanner(lf.MODEL, client=lf.FakeClient(lf.response(), UNUSABLE["refusal"]))
    pl.propose("P")
    with pytest.raises(cp.ModelAnswerUnusable):
        pl.propose("P")
    assert pl.last_call == {"served_model": lf.SERVED, "stop_reason": "refusal", "input_tokens": 900, "output_tokens": 40}

    # A good call, then an SDK error: last_call is reset.
    pl = cp.ClaudePlanner(lf.MODEL, client=lf.FakeClient(lf.response(), lf.APIConnectionError("down")))
    pl.propose("P")
    with pytest.raises(lf.APIConnectionError):
        pl.propose("P")
    assert pl.last_call is None


@pytest.mark.parametrize("stop", sorted(UNUSABLE))
def test_l4_unusable_answer_is_model_error(stop):
    pl = claude().ClaudePlanner(lf.MODEL, client=lf.FakeClient(UNUSABLE[stop]))
    e = lf.make_plan(pl)["plan"]["engine"]
    assert (e["kind"], e["fallback_reason"], e["llm_checks"]) == ("rules", "model_error", None)
    assert e["model_call"]["stop_reason"] == stop


def test_l4_sdk_error_is_model_error():
    pl = claude().ClaudePlanner(lf.MODEL, client=lf.FakeClient(lf.APIConnectionError("down")))
    e = lf.make_plan(pl)["plan"]["engine"]
    assert (e["kind"], e["fallback_reason"], e["llm_checks"]) == ("rules", "model_error", None)
    assert "model_call" in e and e["model_call"] is None


# L5 ---------------------------------------------------------------------------

BANNED = {"maxItems", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf",
          "minLength", "maxLength", "oneOf", "not"}


def resolve(schema, node):
    ref = node.get("$ref")
    if ref is None:
        return node
    assert ref.startswith("#/"), ref
    out = schema
    for part in ref[2:].split("/"):
        out = out[part]
    return out


def walk(node):
    """Every schema node: properties, items, anyOf/allOf, $defs, a schema-valued additionalProperties."""
    yield node
    for child in (node.get("properties") or {}).values():
        yield from walk(child)
    items = node.get("items")
    for child in (items if isinstance(items, list) else [items] if isinstance(items, dict) else []):
        yield from walk(child)
    for k in ("anyOf", "allOf", "prefixItems"):
        for child in node.get(k) or []:
            yield from walk(child)
    for k in ("$defs", "definitions"):
        for child in (node.get(k) or {}).values():
            yield from walk(child)
    if isinstance(node.get("additionalProperties"), dict):
        yield from walk(node["additionalProperties"])


def test_l5_schema():
    schema = claude().SCHEMA
    json.dumps(schema)  # sent as is
    # G4 (plans/recap-advice.md): advice, not tips; the menu and the 16 recap line keys.
    assert set(schema["required"]) == set(checks.REQUIRED) | {"advice"}
    adv = resolve(schema, resolve(schema, schema["properties"]["advice"])["items"])
    assert set(adv["properties"]) == {"category", "at_local", "text", "why"}
    assert adv["properties"]["category"]["enum"] == [
        "caffeine", "exercise", "nap", "light", "meal", "alcohol", "screens", "wind_down"]
    whys = [resolve(schema, o) for o in resolve(schema, adv["properties"]["why"]["items"])["anyOf"]]
    recap_why = [w for w in whys if w["properties"]["source"]["enum"] == ["recap"]]
    assert len(whys) == 2 and len(recap_why) == 1, whys
    assert recap_why[0]["properties"]["line"]["enum"] == [
        "sleep", "fall_asleep", "bedtime", "wake", "efficiency", "hrv", "resting_hr", "readiness", "workouts",
        "naps", "rested", "caffeine", "alcohol", "busy_today", "first_commitment", "code_plan"]

    reasons = resolve(schema, schema["properties"]["reasons"])
    options = [resolve(schema, o) for o in resolve(schema, reasons["items"])["anyOf"]]
    assert {frozenset(o["properties"]) for o in options} == {frozenset(v) for v in checks.REASON_KEYS.values()}
    assert len(options) == len(checks.REASON_KEYS)

    unions = 0
    for node in walk(schema):
        is_object = node.get("type") == "object" or "properties" in node
        if is_object:
            assert node.get("additionalProperties") is False, node
            props = list(node.get("properties") or {})
            assert sorted(node.get("required", [])) == sorted(props), node
        bad = BANNED & set(node)
        assert not bad, (bad, node)
        assert node.get("minItems", 0) in (0, 1), node
        if "anyOf" in node:
            assert not ({"type", "properties"} & set(node)), node
        if "anyOf" in node or isinstance(node.get("type"), list):
            unions += 1
    assert unions <= 16, unions


# L11 --------------------------------------------------------------------------


@pytest.fixture
def no_anthropic(monkeypatch):
    """Building anthropic.Anthropic raises. With the SDK not loaded, a stand-in module takes its place."""
    importlib.import_module("sleepworker.__main__")
    before = set(sys.modules)

    class Built:
        def __init__(self, *a, **kw):
            raise AssertionError("anthropic.Anthropic was built")

    mod = sys.modules.get("anthropic")
    if mod is None:
        mod = types.ModuleType("anthropic")
        mod.__getattr__ = lambda name: Built
        monkeypatch.setitem(sys.modules, "anthropic", mod)
    monkeypatch.setattr(mod, "Anthropic", Built, raising=False)
    yield
    # Modules first loaded against the stand-in must not leak into later tests.
    for name in set(sys.modules) - before:
        if name.startswith(("sleepworker", "anthropic")):
            sys.modules.pop(name, None)


def test_l11_off_means_off(monkeypatch, no_anthropic):
    monkeypatch.delenv("PLANNER", raising=False)
    wm = importlib.import_module("sleepworker.__main__")
    pl = wm.build_planner()
    assert isinstance(pl, planner.NoModel), type(pl)
