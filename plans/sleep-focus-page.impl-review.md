# sleep-focus-page: build review

Checked: gates (`git diff 2f22650..HEAD -- web/tests` is empty: no gate changed), plan steps, mirrors of `recap.py` (`WORST_ORDER`, `OFF_RULES`, `RESTED_OFF_AT`, window 28/7, half-even usual, 1-decimal last, floored `_hm`, `_rested`, `_readiness_usual`: all match), `package.json`/lock (only `recharts` and its 38 packages leave; no additions), security (no log lines, no secret, note dropped at `restedLogs` in `api.ts`, plain-text rendering, no new URL, no paid call), scope (web, docs, plan only). `node --test 'tests/*.test.ts'`: 74 pass, 0 skipped.

## Findings

1. **medium** `web/src/ui/Dashboard.tsx` TodayCard (`todayView(... workouts.data ?? [], last.data?.naps ?? [] ...)`, skeleton gated on `tonight.loading` only). While workouts or last night are still loading, or their read failed, the card says "No workouts recorded today." / "No naps recorded today." A missing read becomes a claim of none, which breaks "a missing value stays null" and the plan's own rule for the other card (no all-clear while a read is not loaded). The error notice shows on failure, but the false line sits beside it, and during loading there is no notice at all.
   Fix: show the skeleton while `tonight.loading || workouts.loading || last.loading`, and when `workouts.error` or `last.error` is set, pass a null for that list and leave out its section (or show nothing for it) instead of the "No ... recorded" line. Needs a small `todayView` change (nullable lists), which the plan did not cover, so decide whether to amend the plan or accept.

2. **low** `web/src/ui/Dashboard.tsx` TodayCard `anyError = workouts.error ?? last.error`. A failed `tonight` read gives "No plan for tonight yet, so there is no bedtime to compare." with no error on this card. TonightCard shows the error, so the page is not silent. Fix: add `tonight.error` to `anyError`, or accept.

3. **low** `web/src/ui/Dashboard.tsx` `Sections`: `key={l.text}` and `key={sec.heading ?? i}`. Two identical lines (two equal naps or workouts with the same text) share a key, so React warns and may drop one. Fix: key by index (`key={i}`) for lines.

## Fixes (main session)

1. Fixed in `Dashboard.tsx` `TodayCard`: the skeleton shows while tonight, workouts or last night is loading; a failed workouts or last-night read drops its section, so no "No ... recorded" line stands for a missing read. Done on the screen, by filtering `todayView`'s sections by heading, so `todayView` and its gates (frozen plan) are unchanged.
2. Fixed: `tonight.error` is in `anyError`.
3. Fixed: `Sections` keys lines and sections by index.
