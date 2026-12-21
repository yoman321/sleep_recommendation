# Impl review (security), PR A, round 1

1. **Low.** `gateway/internal/demo/snapshot.go` `writeFile` (os.MkdirAll(..., 0o700)) and `gateway/cmd/gateway/main.go` `--out`. `--out` can name any path. The file is 0600, but a folder that already exists keeps its mode, and the snapshot (health data) can land outside the git-ignored `/demo/`. Plan Design 1 only promises 0700 for the folder it makes. Smallest fix: none required for the default path; optionally in `runDemo` refuse an `--out` that is not under `demo/`, or note in README that `--out` outside `/demo/` is not ignored by git.
   CONFIRMED: gateway/internal/demo/snapshot.go:272 MkdirAll(filepath.Dir(path), 0o700) keeps an existing folder mode; gateway/cmd/gateway/main.go:242 `--out` takes any path.

2. **Low.** `gateway/internal/demo/snapshot.go`, `oura_doc` query with `OuraTypes` including `workout`. Oura workout documents carry a user-typed `label` field. Plan Design 1 says other types are left out because "some hold free text", yet `workout` is kept whole. Not a leak by design (the user approved the type list), but G3 does not assert on it. Smallest fix: drop `label` from `workout` docs like `email` from `personal_info`, or state in the plan that it stays.
   REJECTED: plans/demo-account.md:60 names `workout` in the kept types and says "the rest stays, per the user"; gateway/internal/demo/types.go:8 matches it. The dispute in gates-plan holds, and the finding itself says it is not a leak by design.

No other security or money finding: reads are read-only twice (`db.OpenReadOnly`, `beginSource`), queries are parameterized, secrets tables are never read, `runDemo` discards slog and prints only a count, errors hold no row values, `/demo/` is git-ignored, tests use fixtures with no network, no paid call is added.

## Cross-check

- Finding 1 (existing folder keeps its mode): SAME AS rules #2.
- Seen from rules #1 (not a new finding of mine, I agree with it): a bare `gateway demo` at `main.go:211` (`len(os.Args) > 2`) skips `runDemo` and starts the real gateway on `DATABASE_URL`. This matters for security too: a mistyped demo command serves the real database. Same fix, `len(os.Args) > 1`. Severity stays Low.
- gates-plan: no findings; nothing to dispute.
