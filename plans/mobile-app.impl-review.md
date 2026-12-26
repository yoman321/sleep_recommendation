# Build review round 1: mobile-app

Base `origin/main`, since `origin/main`, gates commit 0b7e6ef. Risk high: three lenses (security, gates-plan, rules), cross-check, three verifiers. 10 findings CONFIRMED (one repeat kept once below, so 9), 0 REJECTED. None high or medium. The security and rules reviewers first returned a short pass; each was asked for a full file-by-file pass before the cross-check.

### security

1. **Low.** `mobile/scripts/lint.ts` (COUNTED, IMPORT_STORE). The pinned-call counts and the keychain import rule can be dodged: `const f = fetch; f(...)`, `fetch (...)`, `globalThis["fetch"]`, `import("expo-secure-store")`, `Linking["open" + "URL"]`, and `openURL(` is counted but its argument is not checked. No current file does this. Fix: widen the regexes, ban `globalThis`, allow `Linking` only in Privacy.tsx.
2. **Low.** `mobile/src/ui/App.tsx` `pending`. After Sign up, the typed password stays in React state after the person goes Back from Verify or to Login, for the rest of the session. Never logged, stored or shown. Fix: drop `pending` when the route leaves Verify or Reset.

### gates-plan

1. **Low.** Design 6 and G13 still say I1 is cited by its full sentence; `privacy.ts` cites two parts (Build note 1). Fix: update Design 6.
2. **Low.** Build note 6: G9's first test passed before the work existed. AGENTS.md calls that a plan defect. Fix: strengthen it so it fails with no code, or state in Decisions it is a deliberate guard.
3. **Low.** The plan says `metro.config.js`; the file is `metro.config.cjs`, with no Build note. (SAME AS rules #4.)
4. **Low.** Design 1 says `backRoute(route, from)`; the code and G3 take the screen name. Fix: update Design 1.

DISPUTE rules #2 (kept with the finding below): G7 does pin `nightStats` values, though not against web's source.

### rules

1. **Low.** `docs/project.md` Commands comments for `make setup`, `test-unit`, `test-full`, `vet`, `lint` still describe the old scope, without the phone app.
2. **Low.** `docs/project.md` Style "Phone app" bullet names only `greeting` and `message` as copies of web screen code; `nightStats` and `longDay` are copies too. (Dispute from gates-plan: G7 pins `nightStats` values, not web's source; the finding stands as a docs gap.)
3. **Low.** The same Style bullet states the lint counts more strongly than the regexes give (security #1).

## Decisions

- security #1: **Fixed** (82dbc07). Each pinned name counts with or without a call after it (`\bfetch\b(?!\s*:)`, `\bopenURL\b`, `\bsetItemAsync\b`), so an alias or `fetch (` is a second hit; `openURL` needs `SOURCE_URL` on its line; a dynamic `import("expo-secure-store")` is an importer; `globalThis` is banned; `Linking` only in `src/ui/Privacy.tsx`. New `mobile/tests/lint_dodge.test.ts` failed 2 of 3 on the old lint, passes on the new; the frozen G8 still passes.
- security #2: **Fixed** (82dbc07). An effect in `App.tsx` sets `pending` to null whenever the route is not `#/verify` or `#/reset`.
- gates-plan #1: **Fixed** (82dbc07). Design 6 says I2 is cited whole and I1 by its two parts, with the reason; G13 still holds both whole sentences in `docs/project.md`.
- gates-plan #2: **Rejected.** The test asserts "no mobile declaration is named like a web lib export". A "no copy" guard has nothing to find before code exists, and with the stubs there it had nothing to find either; any assertion added to make it fail red (say, "the lib is non-empty") would test a different thing. Its pair in G9 ("exactly one file calls `createApi(`") failed red as it should. Kept as a deliberate guard, logged in Build note 6, and listed in the PR body for the user.
- gates-plan #3 / rules #4: **Fixed** (82dbc07). Design 1 names `metro.config.cjs`, with the reason (CommonJS under `"type": "module"`); Build note 9.
- gates-plan #4: **Fixed** (82dbc07). Design 1 says `backRoute(screen, from)`.
- rules #1: **Fixed** (82dbc07). The five Commands comments name the phone app (`make mobile-setup`, phone-app tests, tsc over `mobile/`, lint over `mobile/`).
- rules #2: **Fixed** (82dbc07). The bullet names `longDay` and `nightStats` as copies pinned by values in G6 and G7, not against web's source.
- rules #3: **Fixed** (82dbc07). The bullet lists the widened rules and says they are text checks a reviewer still backs.
