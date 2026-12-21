# demo-account PR A, build review, lens rules, round 1

1. **Low.** `gateway/cmd/gateway/main.go` line 211: `len(os.Args) > 2 && os.Args[1] == "demo"`. A bare `gateway demo` (no subcommand) skips `runDemo`, falls through and starts the gateway, which by default migrates and serves on `DATABASE_URL`. A mistyped demo command should print the usage error, as `runDemo` does for a wrong subcommand, not start a server. `user` and `token` use `len(os.Args) > 1`. Fix: change to `len(os.Args) > 1`; `runDemo(os.Args[2:])` then gets an empty slice and returns the "want: demo snapshot ..." error.

   REJECTED: a bare `gateway demo` does not start the server. It reaches `gateway/cmd/gateway/main.go:300-307`, where `len(os.Args) > 1` hits the default case and returns `unknown command "demo"`. Only the usage text differs.

2. **Low.** `gateway/internal/demo/snapshot.go` `writeFile` (`os.MkdirAll(filepath.Dir(path), 0o700)`). Design 1 and the doc comment say the folder is 0700, but `MkdirAll` leaves an existing folder (made 0755 by hand or an earlier tool) as it is. The file is 0600, so the data stays closed, but the stated rule is not enforced. Fix: after `MkdirAll`, `os.Chmod(dir, 0o700)` when the folder is the one the command made, or say in the comment that an existing folder keeps its mode.

   CONFIRMED: `gateway/internal/demo/snapshot.go:272` `os.MkdirAll(..., 0o700)` leaves an existing folder mode unchanged.

## Cross-check

- #2 SAME AS security #1 (the folder mode part). Security also notes `--out` can point outside the git-ignored `/demo/`. Not a rules breach: Design 1 makes `--out` a flag with a default, and no rule forbids it. No change.
- security #2 (`workout` `label` free text): not a rules finding. The type list is the plan's and the user's (Design 1 names `workout`), so I do not dispute it or repeat it.
- gates-plan: no findings. No dispute.
