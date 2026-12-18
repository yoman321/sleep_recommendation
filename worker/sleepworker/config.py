"""Worker settings, read from the environment (the Makefile loads .env)."""

import os
from pathlib import Path


def database_url() -> str:
    url = os.environ.get("DATABASE_URL", "")
    if not url:
        raise SystemExit("DATABASE_URL is not set")
    return url


# The repo root: the parent of worker/. Relative paths below resolve from it.
REPO_ROOT = Path(__file__).resolve().parents[2]


def _path(var: str, default: str) -> Path:
    p = Path(os.environ.get(var) or default)
    return p if p.is_absolute() else REPO_ROOT / p


def research_dir() -> Path:
    return _path("RESEARCH_DIR", "data/research")


def rules_file() -> Path:
    return _path("RULES_FILE", "worker/rules/rules-2.toml")


def plan_at_local() -> str:
    """PLAN_AT_LOCAL, HH:MM: when tonight's plan is made, in each person's own zone."""
    return os.environ.get("PLAN_AT_LOCAL", "")


def planner() -> str:
    """PLANNER: `none` (the default; nothing leaves the machine) or `claude` (plans/llm-planner.md)."""
    value = os.environ.get("PLANNER") or "none"
    if value not in ("none", "claude"):
        raise SystemExit(f"PLANNER must be none or claude, not {value!r}")
    return value


def planner_model() -> str:
    """PLANNER_MODEL: the Claude model id asked when PLANNER=claude."""
    return os.environ.get("PLANNER_MODEL") or "claude-haiku-5-5"


def planner_batch() -> bool:
    """PLANNER_BATCH: `on` (the default) sends the night's first plan in a Message Batch, 50% less;
    `off` makes every plan a direct call (plans/worker-scale.md, Design 3)."""
    value = os.environ.get("PLANNER_BATCH") or "on"
    if value not in ("on", "off"):
        raise SystemExit(f"PLANNER_BATCH must be on or off, not {value!r}")
    return value == "on"
