# Build review: auto-merge, round 2 (alone, all checks)

`334de66...6012a90`. Round 1 fixes: 1 (phone bullet) and 3 (new makefile, .env, build config) landed; 4 is open until settings step b, as decided; 2 is only partly fixed, below.

1. **Low.** `.github/workflows/ci.yml:66` (round 1 #2, not fully fixed). Node prints a skip or todo *reason* in place of `SKIP` / `TODO`. Read from Node 26.15.1's reporter source (`formatTestReport`): `# ${typeof skip === 'string' && skip.length ? skip : 'SKIP'}`, the same for `todo`, and `# EXPECTED FAILURE` for `expectFailure`. So `describe("db", { skip: "no database" }, ...)` prints `# no database`, its summary stays `skipped 0`, and the job is green with those tests never run. `{ todo: "later" }` prints `# later` with `todo 1`, which no pattern matches, so a failing test passes. `expectFailure` is not matched either. This also makes `docs/project.md:159` ("skipped, marked todo or expected to fail turns it red") untrue. No test does any of this today. Smallest fix: add `﹣ |todo [1-9]|# EXPECTED FAILURE` to the `grep -E` pattern (`﹣`, U+FE63, is the mark Node puts before every skipped test or suite, whatever the reason).

## Decisions

1. **Fixed** in the commit that adds this file. Run on Node 26.15: a skipped suite with and without a reason, a skipped test with a reason, a todo with a reason and `expectFailure` each match now. The log of a full passing run matches 0 times.

Nothing high or medium, so no round 3.
