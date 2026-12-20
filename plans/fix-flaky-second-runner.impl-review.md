# Build review: fix-flaky-second-runner (round 1, all checks)

Gates: `git diff ff196d0 HEAD -- gateway/internal/api/` is empty; G23 and G24 are unchanged since the gates commit. `go vet ./...` is clean. Plan steps (Design 1, comments in `schedule.go` and `sync.go`, G18 wait, `pool_max_conns=8`, BACKLOG and gotchas entries dropped) are built. No security, money or invariant issue found.

1. **low** — `docs/gotchas.md` last line (diff vs `origin/main`). Besides dropping the flaky-test entry, the commit adds an unrelated entry (`make build` EPERM on `web/node_modules/.vite-temp`). The plan's scope names only the removal ("Out of scope", Docs). Fix: remove the new line, or log it in the plan's Decisions as a "something that cost over ten minutes" gotcha under AGENTS.md Sessions.

2. **low** — `gateway/internal/providers/oura/schedule.go`, `runOne` doc comment (about line 350). The added clause leaves one over-long line ("no refresh can follow; an undone run's on the pool, after the rollback. A run cut by"), so the paragraph is badly wrapped. Fix: re-wrap the comment.

## Decisions

1. **Rejected.** The new `docs/gotchas.md` line is the update AGENTS.md "Before ending" asks for: `make build` failed in this worktree for a non-obvious sandbox reason (a linked `web/node_modules` is read-only, Vite writes into it). It is one line, docs only, and the next worktree session hits the same thing. Logged here.
2. **Fixed** in 32ebe3a: the paragraph is re-wrapped, comment only.

No high or medium finding, so no second review round.
