"""The rules file (worker/rules/rules-N.toml), checked against the research at load.

Every knob not marked user_choice names a finding that exists, whose
param_name matches, and whose range holds the value (plans/sleep-plan.md,
"Rules file").
"""

import math
import tomllib
from dataclasses import dataclass
from pathlib import Path

import pandas as pd


class RulesError(Exception):
    pass


# The knobs the day plan reads (plans/day-plan.md, Design 2): rules-1 lacks them.
DAY_KNOBS = (
    "coffee_by_minutes_after_wake", "coffee_before_busy_minutes", "lunch_earliest_minutes_after_midnight",
    "lunch_latest_minutes_after_midnight", "lunch_minutes", "calendar_morning_start_minutes_after_midnight",
    "calendar_morning_end_minutes_after_midnight", "calendar_max_wake_earlier_minutes",
)


def require_day_knobs(r: "Rules") -> None:
    missing = [k for k in DAY_KNOBS if k not in r.knobs]
    if missing:
        raise RulesError(f"rules {r.version} has no {', '.join(missing)}: use rules-2 or later")


@dataclass(frozen=True)
class Rules:
    version: str
    knobs: dict

    def value(self, key: str):
        return self.knobs[key]["value"]

    def is_user_choice(self, key: str) -> bool:
        return bool(self.knobs.get(key, {}).get("user_choice"))


def load_rules(path, research: pd.DataFrame) -> Rules:
    data = tomllib.loads(Path(path).read_text())
    version, knobs = data.get("rules_version"), data.get("knobs")
    if not version or not isinstance(knobs, dict):
        raise RulesError(f"{path}: needs rules_version and [knobs.*]")
    by_id = research.set_index("finding_id")
    for key, knob in knobs.items():
        if "value" not in knob:
            raise RulesError(f"rule {key}: no value")
        if knob.get("user_choice"):
            continue
        fid, pname = knob.get("finding_id"), knob.get("param_name")
        if fid not in by_id.index:
            raise RulesError(f"rule {key}: finding {fid} not in findings.csv")
        f = by_id.loc[fid]
        if f["param_name"] != pname:
            raise RulesError(f"rule {key}: finding {fid} has param_name {f['param_name']}, not {pname}")
        v, lo, hi = float(knob["value"]), f["param_low"], f["param_high"]
        lo = None if lo is None or (isinstance(lo, float) and math.isnan(lo)) else float(lo)
        hi = None if hi is None or (isinstance(hi, float) and math.isnan(hi)) else float(hi)
        if (lo is not None and v < lo) or (hi is not None and v > hi) or (lo is None and hi is None):
            raise RulesError(f"rule {key}: value {v} is outside finding {fid}'s range {lo} to {hi}")
    return Rules(version=version, knobs=knobs)
