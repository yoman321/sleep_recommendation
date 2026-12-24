# Impl review, PR B (`demo-users`), round 1

Risk high: three `build-reviewer` lenses (security, gates-plan, rules), cross-checked, then verified. base `origin/demo-account-copy` (PR B is stacked on PR A), since `origin/demo-account-copy`. Security and gates-plan found nothing, before and after the cross-check, so only the rules file had findings to verify.

### rules

1. LOW - gateway/internal/api/demo.go:34 and gateway/internal/store/users.go:125. The demo life is written twice: `demoLife = 24 * time.Hour` in api, `demoLife = "24 hours"` in store. Nothing ties them; if one changes, `expires_at` no longer matches when clean-up deletes the user. CONFIRMED.

REJECTED: 1 (rules #2, a Style note for the demo routes' plain `HandleFunc`: the Style bullet is scoped to routes that need a token; the callbacks and `/healthz` already use plain `HandleFunc` with no note, and the Invariants line names the two demo routes).

## Decisions

- rules #1: **Fixed** in the commit "demo-account PR B: one demo life constant". `store.DemoLife` (a `time.Duration`) is the only one; the SQL takes it as seconds through `make_interval(secs => @secs::float8)`, and `demoStart` builds `expires_at` from it. G12, G13, G15 and G10 pass after it.
- rules #2: **Rejected** by the verifier, as above. Kept rejected: the Style bullets list the helpers that check a token, and no route without one has a note.

No high or medium finding was confirmed, so there is no round 2.
