# Build review: plans/fe-ready.md

Gates: no test file added in 107ed03 changed after it (`git diff 107ed03 HEAD -- '*_test.go'` is empty). The grep for leftover 302 checks finds only comments and the `Location` "want none" check in `fe_ready_test.go`. Security checks (CORS, `/v1/me`, logging) found nothing beyond the items below.

## Findings

1. **low** - `gateway/cmd/gateway/main.go` `localOrigin` (~line 137). The port check is "1 to 5 digits", so `http://localhost:0` and `http://localhost:99999` are accepted. No real origin has them. Harmless (the entry only matches an `Origin` header that never comes), but it silently accepts a typo. Smallest fix: parse the port with `strconv.Atoi` and require 1..65535, and add `http://localhost:0` and `http://localhost:70000` to G1's bad list. This needs a plan note, since the plan froze at "1 to 5 digits"; otherwise log it in `BACKLOG.md` and leave it.

2. **low** - `docs/project.md` (Stack, "Worker settings" area) and the Invariants "Every route but ... needs a token" rule. `CORS_ORIGINS` is a new gateway setting and `GET /v1/me` a new token-only route form (`handleSelf`). The plan said "no invariant change", which holds. But `AGENTS.md` says to update `docs/project.md` when the stack, style or commands change, and the "Style" section describes how routes are registered (`mount`, `handle`). A short Style line, "token-only routes use `handleSelf`, only for `GET /v1/me`", is missing. Smallest fix: add that one line to Style.

3. **low** - `gateway/internal/api/cors.go` line 21-22. `Vary: Origin` is added on every request, but for a preflight from a listed origin the response also depends on `Access-Control-Request-Method`. Browsers key preflight caches on the origin and the request headers, so this has no real effect with `Max-Age: 600`. No change needed unless a shared cache sits in front. Smallest fix: none now. Noted for when a proxy exists.

## Decisions

1. **Logged, no change.** Harmless: such an entry never matches a real `Origin`. The plan froze at "1 to 5 digits"; changing it means a plan change and a re-grade for no user-visible gain. In `BACKLOG.md`.
2. **Applied.** One line in `docs/project.md` Style: token routes use `s.handle`; `GET /v1/me` uses `s.handleSelf`, which refuses any other pattern.
3. **No change.** As the review says: no effect for browsers; revisit if a shared cache is ever put in front.
