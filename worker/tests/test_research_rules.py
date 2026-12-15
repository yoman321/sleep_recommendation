"""Gates P1, P2, P2b and the Python half of P15 (plans/sleep-plan.md)."""

import csv
import math
import shutil
import tomllib
from pathlib import Path

import pytest

from sleepworker import research, rules

FIXTURE = Path(__file__).parent / "fixtures" / "research"
REPO = Path(__file__).resolve().parents[2]
RULES_1 = REPO / "worker" / "rules" / "rules-1.toml"


def copy_fixture(tmp_path, edit_findings=None):
    d = tmp_path / "research"
    shutil.copytree(FIXTURE, d)
    if edit_findings:
        p = d / "findings.csv"
        with p.open() as f:
            r = csv.DictReader(f)
            header, rows = list(r.fieldnames), list(r)
        header, rows = edit_findings(header, rows)
        with p.open("w", newline="") as f:
            w = csv.DictWriter(f, header, lineterminator="\n", extrasaction="ignore")
            w.writeheader()
            w.writerows(rows)
    return d


# P1 ---------------------------------------------------------------------------


def test_p1_research_load():
    df = research.load_research(FIXTURE)
    f005 = df.set_index("finding_id").loc["F005"]
    assert f005["param_low"] == 8.8
    assert math.isnan(f005["param_high"])
    assert f005["first_author"]


def test_p1_missing_column(tmp_path):
    d = copy_fixture(tmp_path, lambda h, rows: ([c for c in h if c != "param_name"], rows))
    with pytest.raises(research.ResearchError, match="param_name"):
        research.load_research(d)


def test_p1_duplicate_id(tmp_path):
    d = copy_fixture(tmp_path, lambda h, rows: (h, rows + [r for r in rows if r["finding_id"] == "F001"]))
    with pytest.raises(research.ResearchError, match="F001"):
        research.load_research(d)


# P2 ---------------------------------------------------------------------------


def rules_copy(tmp_path, change):
    data = tomllib.loads(RULES_1.read_text())
    change(data["knobs"])
    return tmp_path / "rules.toml", data


def write_toml(path, data):
    lines = [f'rules_version = "{data["rules_version"]}"', ""]
    for key, knob in data["knobs"].items():
        lines.append(f"[knobs.{key}]")
        for k, v in knob.items():
            if isinstance(v, bool):
                lines.append(f"{k} = {'true' if v else 'false'}")
            elif isinstance(v, str):
                lines.append(f'{k} = "{v}"')
            elif isinstance(v, list):
                lines.append(f"{k} = [" + ", ".join(f'"{x}"' for x in v) + "]")
            else:
                lines.append(f"{k} = {v}")
        lines.append("")
    path.write_text("\n".join(lines))
    return path


def test_p2_rules_1_loads():
    r = rules.load_rules(RULES_1, research.load_research(FIXTURE))
    assert r.version == "rules-1"
    assert r.value("sleep_need_default_hours") == 8.0
    assert r.value("caffeine_cutoff_hours_before_bedtime") == 9.0
    assert r.value("workout_cutoff_hours_before_bedtime") == 4.0
    assert r.value("wind_down_minutes_before_bedtime") == 60
    assert r.value("llm_min_caffeine_hours_before_bedtime") == 4.0
    assert r.value("llm_min_workout_hours_before_bedtime") == 1.0
    assert r.value("llm_min_hours_bedtime_to_wake") == 7.0
    assert r.value("llm_max_wake_shift_minutes") == 60
    assert "you have" in r.value("banned_words")
    assert r.is_user_choice("wind_down_minutes_before_bedtime")
    assert not r.is_user_choice("sleep_need_default_hours")


@pytest.mark.parametrize("key,change", [
    ("caffeine_cutoff_hours_before_bedtime", lambda k: k["caffeine_cutoff_hours_before_bedtime"].update(value=8.0)),
    ("sleep_need_default_hours", lambda k: k["sleep_need_default_hours"].update(value=9.5)),
    ("workout_cutoff_hours_before_bedtime", lambda k: k["workout_cutoff_hours_before_bedtime"].update(finding_id="F999")),
    ("caffeine_cutoff_hours_before_bedtime",
     lambda k: k["caffeine_cutoff_hours_before_bedtime"].update(param_name="workout_cutoff_h")),
])
def test_p2_mismatch_names_the_key(tmp_path, key, change):
    path, data = rules_copy(tmp_path, change)
    with pytest.raises(rules.RulesError, match=key):
        rules.load_rules(write_toml(path, data), research.load_research(FIXTURE))


def test_p2_param_high_only(tmp_path):
    def high_30(h, rows):
        for r in rows:
            if r["finding_id"] == "F029":
                r["param_low"], r["param_high"] = "", "30"
        return h, rows
    df = research.load_research(copy_fixture(tmp_path, high_30))
    for value, ok in ((40, False), (20, True)):
        path, data = rules_copy(tmp_path, lambda k: k.update(
            evening_light_max_lux={"value": value, "param_name": "evening_light_max_lux", "finding_id": "F029"}))
        write_toml(path, data)
        if ok:
            rules.load_rules(path, df)
        else:
            with pytest.raises(rules.RulesError, match="evening_light_max_lux"):
                rules.load_rules(path, df)


def test_p2_user_choice_needs_no_finding(tmp_path):
    path, data = rules_copy(tmp_path, lambda k: k.update(new_knob={"value": 5, "user_choice": True}))
    r = rules.load_rules(write_toml(path, data), research.load_research(FIXTURE))
    assert r.value("new_knob") == 5


# P2b --------------------------------------------------------------------------


def test_p2b_rules_match_real_research():
    real = REPO / "data" / "research"
    if not (real / "findings.csv").exists():
        pytest.skip("data/research/findings.csv not merged yet")
    rules.load_rules(RULES_1, research.load_research(real))


# P15 (Python half) ------------------------------------------------------------


def test_p15_cascade(admin, make_user):
    uid = make_user()
    admin.execute(
        "INSERT INTO recommendations (user_id, night, engine_version, plan) VALUES (%s, '2026-12-15', 'rules-1', '{}')",
        (uid,))
    admin.execute(
        "INSERT INTO plan_runs (user_id, night, outcome, engine_version, started_at, finished_at) "
        "VALUES (%s, '2026-12-15', 'ok', 'rules-1', now(), now())", (uid,))
    admin.execute("DELETE FROM users WHERE id = %s", (uid,))
    assert admin.execute("SELECT count(*) FROM plan_runs WHERE user_id = %s", (uid,)).fetchone()[0] == 0
    assert admin.execute("SELECT count(*) FROM recommendations WHERE user_id = %s", (uid,)).fetchone()[0] == 0
