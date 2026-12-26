# phone-section-tabs: build review round 1

Three lenses (security, gates-plan, rules), cross-checked, then verified. Confirmed: 2, both low. Rejected: 0. Security: no findings.

### gates-plan

1. **Low.** `web/tests/stats_fit.test.ts:54` and `web/tests/tabs_screen.test.ts:71`. Both are gate files added in 447eda1 and changed in 423ba8a (`git diff 447eda1 HEAD -- web/tests`).
   Why it breaks: the rule is that no gate test file changes after the gates commit. The two edits (`assert.fail` to `throw new Error`, `assert.doesNotMatch` to `assert.ok(!re.test(...))`) check the same thing, so nothing is loosened, and Build note 2 of the plan records them.
   Smallest fix: no code change (reverting would fail `tsc`). Name the two lines and the reason in the pull request body, so the user sees that gates changed after their commit.
   CONFIRMED: `git diff 447eda1 HEAD -- web/tests` shows both edits (`stats_fit.test.ts:54`, `tabs_screen.test.ts:71`), made in 423ba8a to files 447eda1 added; `~/.claude/agents/build-reviewer.md:14` makes any changed gate file a finding. Same checks, not loosened; recorded in the plan's Build note 2. No PR exists yet, so the PR body still has to name them.

Cross-check: no new findings, no disputes, and no finding of another lens repeats mine. Checked rules #1 against `mobile/src/ui/Dashboard.tsx:424-431`: the phone app still places its tag at `d.now`.

### rules

1. **Low.** `BACKLOG.md:46-48` (the new entries); `mobile/src/ui/Dashboard.tsx` `RestOfToday`, the `d.now >= 0` block.
   Why it breaks: `AGENTS.md`, Scope: out-of-scope findings go to `BACKLOG.md` under "Found while working". The phone app draws the same day line from `web/src/lib/dayline.ts` and still puts its "Now" tag in the line's row at `top: d.now`. By that layout the tag can cover the wind-down and bed times there too (bug 2; read from the code, not run). The new entries do not record it.
   Smallest fix: add one line under "Found while working": the phone app's Now tag does not use `nowTag` yet and can cover the wind-down and bed times.
   CONFIRMED: `mobile/src/ui/Dashboard.tsx:424-431` puts the tag inside the `st.now` row at `top: d.now`; `grep -rn nowTag mobile/src` shows only the unrelated style name (lines 428, 602), never `d.nowTag`. `git diff origin/main...HEAD -- BACKLOG.md` adds three entries (the web layout, the hero height, the browser check); none names the phone app's tag, and no other BACKLOG line does. The overlap on the phone itself is from reading the layout, not run.

## Cross-check

No new findings, no disputes, and no finding of another lens repeats mine.

## Decisions

- gates-plan #1: **Fixed** (no code change, as the finding says): the pull request body names both gate lines changed after 447eda1 (`web/tests/stats_fit.test.ts:54`, `web/tests/tabs_screen.test.ts:71`) and why (`tsc`: not in `node-shims.d.ts`); plan Build note 2 already records them.
- rules #1: **Fixed** in the commit after this file: `BACKLOG.md` "Found while working" gains the phone app's Now tag line.

Nothing high or medium, so no round 2.
