# Build review: advice-fixes

1. Low. `web/tests/now.test.ts` ~line 164-167 (G5 cutoff case), `web/tests/fixtures/advice-plan.json`. Gate file changed after the gates commit `b64a3c4` (in `9d294b1`, and the fixture in the build commit). The plan sanctions it (Decisions 7, re-graded, stricter assertion) and the fixture change is the planned regeneration, so this is not a loosened gate. Still, the assertion `deepEqual(cut, whyLines({...p, advice: []}, ...))` plus the recap-only filter does not catch a join that adds only F005 text already in the row. Plan accepted this. Smallest fix: none needed; note it in the PR body as a gate edit.

No other findings. Security, money, invariants and scope checked: no new log key beyond one bool, no paid-call path added, default model and token limit unchanged, no files outside the plan changed.

## Decisions

1. **Applied (as the finding suggests: noted in the PR body, no code change).** The gate edit is plan Decisions 7, re-graded and stricter; the fixture change is the planned remake (only the 3 engine fields). The side claim is not right: `deepEqual(cut, whyLines({...p, advice: []}, ...))` is an exact list match, and a join puts the advice's whys before the row's own, so a joined F005 text would show twice and fail it. No change needed.
