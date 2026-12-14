"""Rounding half away from zero (Python's round and pandas' .round are half-even)."""

from decimal import ROUND_HALF_UP, Decimal


def _q(x, places: str):
    if x is None:
        return None
    return float(Decimal(str(x)).quantize(Decimal(places), rounding=ROUND_HALF_UP))


def round1(x):
    return _q(x, "0.1")


def round3(x):
    return _q(x, "0.001")
