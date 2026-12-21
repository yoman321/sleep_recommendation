# demo-account PR A, build review round 1

Three reviewers (security, gates-plan, rules), each cross-checked the other two; one verifier per file. Since `origin/main`. PR A only (Design 1, `Shift`, G1-G7, G18).

### security

1. **Low.** `gateway/internal/demo/snapshot.go` `writeFile` (`os.MkdirAll(..., 0o700)`) and `gateway/cmd/gateway/main.go` `--out`. `--out` can name any path. The file is 0600, but a folder that already exists keeps its mode, and the snapshot can land outside the git-ignored `/demo/`. SAME AS rules #2.
   CONFIRMED: `snapshot.go:272` `MkdirAll` keeps an existing folder's mode; `main.go:242` `--out` takes any path.

### gates-plan

No findings.

### rules

No confirmed finding beyond security #1 (rules #2 is the same).

Rejected: 2. Security #2 (`workout` docs keep Oura's `label`): the plan names `workout` and the user approved the kept types ("the rest is ok"). Rules #1 (bare `gateway demo` starts the server): it does not; it reaches `main.go:300-307` and returns `unknown command "demo"` before any migrate.

## Decisions

- security #1: **Fixed** in a561b52. The code comment and README now say the real rule: a folder the command makes is 0700; an existing one keeps its mode, since `--out` may name a folder the person uses for other things (changing its mode would surprise them). The file is 0600 either way. `--out` is a flag only, not in `make demo-snapshot`; the default is under the ignored `/demo/` (G7).
