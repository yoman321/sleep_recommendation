"""The research tables (data/research/findings.csv and sources.csv), read with pandas.

A blank cell means "not given" and stays NaN, never 0. The worker never
writes these files.
"""

from pathlib import Path

import pandas as pd

FINDING_COLUMNS = [
    "finding_id", "source_id", "factor", "exposure", "outcome", "direction", "effect_size", "effect_unit",
    "ci_low", "ci_high", "param_name", "param_low", "param_high", "param_unit", "evidence_level",
    "summary", "caveats", "recommendation",
]
SOURCE_COLUMNS = [
    "source_id", "title", "first_author", "year", "journal", "study_type", "n", "population",
    "doi", "pmid", "url", "retrieved_on",
]


class ResearchError(Exception):
    pass


def load_research(directory) -> pd.DataFrame:
    """findings.csv left-joined with sources.csv on source_id."""
    d = Path(directory)
    frames = {}
    for name, cols in (("findings.csv", FINDING_COLUMNS), ("sources.csv", SOURCE_COLUMNS)):
        p = d / name
        if not p.exists():
            raise ResearchError(f"research file missing: {p}")
        df = pd.read_csv(p, dtype=str, keep_default_na=False, na_values=[""])
        missing = [c for c in cols if c not in df.columns]
        if missing:
            raise ResearchError(f"{name} is missing column {', '.join(missing)}")
        frames[name] = df
    f = frames["findings.csv"]
    dup = f["finding_id"][f["finding_id"].duplicated()].unique()
    if len(dup):
        raise ResearchError(f"findings.csv has duplicate finding_id {', '.join(dup)}")
    for c in ("effect_size", "ci_low", "ci_high", "param_low", "param_high"):
        f[c] = pd.to_numeric(f[c])
    return f.merge(frames["sources.csv"], on="source_id", how="left")
