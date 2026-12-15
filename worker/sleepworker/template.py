"""The template explanation, built only from the plan object. Pure."""

WARNING_TEXT = {
    "caffeine_cutoff_already_passed": "Your caffeine cutoff ({caffeine}) has already passed today.",
    "workout_cutoff_already_passed": "Your workout cutoff ({workout}) has already passed today.",
    "wind_down_already_passed": "Your wind-down time ({wind_down}) has already passed.",
    "bedtime_already_passed": "Your bedtime ({bed}) has already passed.",
}


def explain(plan: dict) -> str:
    t = {
        "bed": _hhmm(plan["bedtime_target_local"]),
        "wake": _hhmm(plan["wake_time_local"]),
        "wind_down": _hhmm(plan["wind_down_start_local"]),
        "caffeine": _hhmm(plan["caffeine_cutoff_local"]),
        "workout": _hhmm(plan["workout_cutoff_local"]),
    }
    parts = [
        f"Aim to be in bed by {t['bed']} to wake around {t['wake']} with about {plan['sleep_need_hours']:.1f} hours of sleep.",
        f"Start winding down at {t['wind_down']}.",
        f"Have your last caffeine by {t['caffeine']} and finish hard workouts by {t['workout']}.",
    ]
    parts += [WARNING_TEXT[w].format(**t) for w in plan["warnings"]]
    return " ".join(parts)


def _hhmm(local: str) -> str:
    return local[11:16]
