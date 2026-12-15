# Build review: API auth

1. **Medium. `gateway/internal/api/auth_test.go` (added after the gates commit c53b67c).** The gates commit added this file. A later commit adds 19 lines: the `sync` import, `userTokens`, `addToken`, `tokenOf` (after `newTokenUser`, near L52). The change only adds helpers, and no assertion is loosened. But the rule is that no gate file changes after the gates commit, and the plan lists edits (a) to (f) only to existing tests, not to gate files. Fix: move `userTokens`, `addToken` and `tokenOf` into a new non-gate helper file, for example `gateway/internal/api/token_helpers_test.go`, and restore `auth_test.go` to its c53b67c bytes.

2. **Low. `scripts/smoke.sh`, the `USER_ID=` and `TOKEN=` lines and the `trap` line (about L36 to L40).** The `trap ... EXIT` is set after `token create`. With `set -e`, if `token create` fails, the script exits with the user already made and no trap to delete it. The user row stays in the dev database. Fix: set the trap right after `USER_ID=` and have it delete the user through the CLI path when `TOKEN` is empty, or make the token first inside a guarded block.

3. **Low. `deploy/compose.yaml` L31 and `gateway/Dockerfile` L12.** The compose file still publishes `"8080:8080"` on every interface, and the container's `HTTP_ADDR=:8080`. Tokens now cross the network in clear text on that port, and the invariant "stays on localhost until TLS exists" does not hold for `make up`. Agents may not edit these files. This is on the plan's "Needs the user" list, so it is not a code miss. Fix: the user changes the port map to `"127.0.0.1:8080:8080"`. The PR body must list it as an open item.

4. **Low. `AGENTS.md`.** It still says "The API has no auth. It must stay on localhost until auth exists.", the `make run` comment says `:8080`, and there is no `make admin` line. Agents may not write it. The PR body must carry the paste from the plan under "Needs the user", the Style exception for `api_tokens` (no `tableSpec` and no `mount` line), and the `AGENTS.md` text, as Stop-and-ask items. Fix: confirm the PR body has all of these.

## Decisions

1. **Applied.** `userTokens`, `addToken` and `tokenOf` moved to `gateway/internal/api/token_helpers_test.go`; `auth_test.go` is back to its bytes at the gates commit `c53b67c`.
2. **Applied, smaller.** The trap is set before the user is made. With a token it deletes the user through the API, as before. Without one it prints the user id left behind: the CLI has no user delete, and adding one is outside the plan.
3. **For the user.** Agents may not edit `deploy/compose.yaml` or `gateway/Dockerfile`. Listed in the PR body: publish `"127.0.0.1:8080:8080"`.
4. **For the user.** Agents may not write `AGENTS.md`. The PR body carries the paste, the Style exception and the choices to confirm.
