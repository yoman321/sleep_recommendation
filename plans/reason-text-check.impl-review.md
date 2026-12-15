# Build review: plans/reason-text-check.md

Gates: no test file added in 541e22a changed after it. Worker tests: 139 passed, 18 skipped.

**B1. Low. `BACKLOG.md` (not in the diff).** The plan's Scope "Out" says three items go to `BACKLOG.md`: research reason numbers, number words in `explanation`, and whether the plan follows the rule it cites (wind-down 3 h vs the 60-minute rule). None was added. The item this plan closes ("Found while working", last item) is still open. AGENTS.md: out-of-scope findings go to `BACKLOG.md`. Fix: add the three items and remove or close the old one.

**B2. Low. `handoff.md` (not in the diff).** The build changes the prompt version, `engine` shape and log fields, but `handoff.md` is not rewritten. AGENTS.md "Before ending a session" and "Boundaries" (current before a pull request). Fix: rewrite `handoff.md` whole.

**B3. Low. `worker/sleepworker/checks.py:193-194`.** `float(x)` over every non-null `ctx.facts` value assumes all facts are numbers. True today (`facts.compute_facts` returns five numbers). A future string or bool fact makes `check_reason` raise in `make_plan` after the 9 checks, which loses the plan path instead of failing the reason. Fix: skip values that are not `int` or `float` (and not `bool`).

## Decisions

| Finding | Decision |
| --- | --- |
| B1 | Already done in 7893978 (committed while the review ran): the three Out items are in `BACKLOG.md` and the closed item is gone. |
| B2 | Partly rejected. `handoff.md` was updated in 7893978, but only its "Open work" line, not rewritten whole: the session that started this one asked for a short change, because branch `api-auth` rewrites `handoff.md` at the same time and a whole rewrite would conflict at merge. |
| B3 | Apply: only `int`/`float` (not `bool`) fact values are allowed numbers. |
