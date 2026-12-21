# demo-account PR A: implementation review, lens gates-plan, round 1

No findings.

Checked: gates commit 6f5a66a; no gate file (any _test.go, demotest.go, test_demo_users.py) changed after it (git diff 6f5a66a HEAD on those paths is empty). Every PR A step (Design 1, Shift, Makefile, .gitignore, docs lines for PR A) is built. Nothing outside PR A scope changed (PR B files untouched).

## Cross-check

Read the security and rules files. Nothing from them changes my count of gates or plan misses.

- rules #1 holds: `gateway demo` with no subcommand skips `runDemo` and starts the gateway (`main.go` line 211, `len(os.Args) > 2`). Plan Design 1 says `main.go` sends `demo` to `runDemo`, so this is a plan-wiring miss I did not see. Smallest fix is the one rules gives.
- SAME AS rules #2 for security #1 (existing folder keeps its mode; plan Design 1 says the folder is 0700).
- DISPUTE security #2: the plan fixes the kept type list in Design 1 and G3 (`demo.OuraTypes` includes `workout`), and the user approved it ("the rest is ok"). Dropping `label` is a new product rule outside plan scope.
