# Plan: the web app

_Status: draft 2026-12-15. Branch `web-app`, on `email-auth` (PR #19, `plans/email-auth.md`). Asked by the user, 2026-12-15: "start building the FE, feel free to pull up online free UI/UX tempaltes to make it look sporty/lifestyle/resting vibes, make sure to include the login page, dashboard to show activities during the day, and the recommendations. Dashboarding and recommnedation messages should be the main part of the webpage. if the user is new, have an onboarding step by step setup to help the user get onboarded". Then: "yes build what is still open"._

User decisions already made: `web/` packages are Vite, React, TypeScript, Recharts and their type packages only (no router, CSS framework, test framework, or `@vitejs/plugin-react` unless Vite cannot build TSX without it). The token lives in `sessionStorage`. The Oura return redirect, logout and change password are approved.

## Goal

1. **No page.** Only curl works. People need sign-in, a first-run setup, and one screen with today's activity and tonight's plan.
2. **No logout.** A token works 90 days; a person on a shared machine cannot end it.
3. **No password change** while logged in; only the mailed reset.
4. **No login email for the page.** `/v1/me` has none, and email-auth G14 pins its 8 keys.
5. **Oura connect ends on JSON**, not back in the app.
6. **Checks skip `web/`.** `make test-full`, `vet`, `lint`, `build` must cover it.

**Done when** every gate passes; `make test-full`, `vet`, `lint`, `build` pass and run the `web/` steps; the build step has looked at every screen in a browser on localhost.

## Design

### 1. Front end, `web/` (W1)

- **Packages.** `npm install --save-exact vite react react-dom recharts typescript @types/react @types/react-dom`; lockfile committed; `make web-setup` runs `npm ci`. Versions go into `docs/project.md` Stack.
- **JSX without the plugin.** `vite.config.ts` sets automatic JSX, `jsxImportSource: 'react'` (esbuild: `esbuild: { jsx: 'automatic' }`). Read the installed Vite's types and README first; if it uses oxc, set oxc's equivalent. No fast refresh.
- **Dev server** `{ host: 'localhost', port: 5173, strictPort: true }`, same for `preview`. Never `0.0.0.0`.
- **API base.** Only `src/config.ts` reads `import.meta.env.VITE_API_URL`, through `apiBase(v)`: unset → `http://127.0.0.1:8080`; not a local origin (`localhost`, `127.0.0.1`, `[::1]`, as `localOrigin` in `cmd/gateway`) → throws. The page's origin must be in `CORS_ORIGINS`.
- **Logic runs under Node.** `src/lib/*.ts` have no JSX and no DOM globals, so `node --test` runs them with type stripping. tsconfig: `strict`, `noUnusedLocals`, `noUnusedParameters`, `verbatimModuleSyntax`, `erasableSyntaxOnly` (if the installed TS has it), `allowImportingTsExtensions`, `noEmit`, `moduleResolution: "bundler"`, `jsx: "react-jsx"`; imports carry `.ts`. The few `node:test`, `node:assert/strict`, `node:fs`, `node:path` calls get a local `src/node-shims.d.ts`, not `@types/node` (not approved).
- **`src/lib/`**:
  - `api.ts` `createApi({base, fetch, storage, onLoggedOut})`. `Authorization: Bearer` only on token routes; never a token in a URL. Errors → `ApiError{status, code, message, field}`; non-JSON or a fetch throw → `network`. A 401 on a token route clears storage and calls `onLoggedOut`; a 401 from login does not. Keys `sleepplanner.token`, `sleepplanner.user_id`. `logout()` posts, then clears storage whatever the answer. `changePassword` stores the new token. `updateUser(me, patch)` sends all 5 `UserInput` fields, since `PUT` resets omitted ones to defaults.
  - `time.ts` `zonedToday(tz, now)` (`Intl.DateTimeFormat`), `dayRange(tz, day)` (UTC instants of local midnights), `tonight` = today + 1 (the worker's `candidate_night`), `clock(utc, tz)` → `HH:MM`, `hhmm(local)`, `until(utc, now)`.
  - `format.ts` `9,312`, `412 kcal`, `7 h 30 min`; null or missing → `—`, never `0`.
  - `plan.ts` `pickTonight(items, night)`: that night's row with the newest `created_at`, else `{plan: null, latest}`; `timeline(plan, now)`: caffeine, workout, wind-down, bed, wake in time order, `{label, hhmm, passed}` from the `*_utc` keys; `warningText` for the 4 codes in `template.py`.
  - `activity.ts` `activitySummary(doc)`: `steps`, `active_calories`, `total_calories`, `score` of a `daily_activity` body (missing → null); `stepsWeek(docs, days)`: 7 entries, oldest first, null for a missing day; `hrPoints`.
  - `onboarding.ts` steps `welcome`, `profile`, `sleep`, `oura`, `done`; `stepFrom(settings)` reads `settings.onboarding_step`; `next`; `checkSleep` with the gateway's bounds (need 180–900 min, prep 0–600); `withStep(settings, step)` keeps other keys; `ouraReturn(search)`.
  - `screens.ts` `chooseScreen({hasToken, me, hash})` → `login`, `signup`, `verify`, `forgot`, `reset`, `loading`, `onboarding`, `dashboard`, `settings`. Hash routes, no router.
- **Screens (`src/ui/*.tsx`)**, thin over `lib`. Sign-up keeps the password in React state only and sends it with the code (email-auth A2); 429 and 503 `not_configured` get plain messages. **Onboarding**: name and zone (browser zone preset), sleep need and prep, connect Oura (`authorize_url`, same tab so `sessionStorage` survives) or skip, done; each step saves `onboarding_step`. **Dashboard**, two big cards first: *Tonight* (explanation, timeline with a countdown, tips, reasons, confidence, warnings) and *Today* (steps, calories, activity score, workouts with clock times in `me.timezone`, a heart-rate line for today and a 7-day steps bar in Recharts); then a smaller *Last night* (`nights/{today}/detail`). Empty states say what comes when. **Settings**: email, profile, change password, Oura status (`missing_scopes`, reconnect), log out.
- **Look.** Our own `src/styles.css`: night navy and dusk indigo for rest, coral/teal for activity, sand neutrals, rounded cards, a soft gradient on *Tonight*; system fonts; our own inline SVG icons; `prefers-reduced-motion`. Templates for ideas only: nothing downloaded or copied; no external URL in the page.
- **Model text** (explanation, tips, reasons) renders as React text, never HTML.

### 2. Logout: `POST /v1/me/logout` (W2)

Token only; no body read. New `APITokens.RevokeHash(ctx, hash)` sets `revoked_at` on that one live row (kept). 204, no body.

### 3. Change password: `POST /v1/me/password` (W3)

`ChangePasswordInput{current_password, new_password}`: current non-empty (no length rule, like `LoginInput`), new through `validPassword`. `takeSlot` before any read. Hash the new one, then one transaction with new `Logins.ByUser` (`FOR UPDATE`): no row or no password → 400 `no_password`; locked → 400 `wrong_password`, not counted; wrong → `Logins.Failed`, commit, 400 `wrong_password` field `current_password` ("...after 5 wrong tries, wait 15 minutes"); right → `SetPassword`, `RevokeAll`, `newToken`, 200 `{token, user_id, expires_at}`.

It **revokes every token, the caller's too, and returns one**, as reset does (D5): one rule for setting a password, a stolen token dies with the old password, and `RevokeAll`/`newToken` are reused as they are.

### 4. Login email: `GET /v1/me/login` (W4)

Token only. 200, exactly `{"email": string|null, "has_password": bool}`; no login row → `null`, `false`. `/v1/me` and `GET /v1/users/{id}` do not change, so G14 stands. `handleSelf` takes a fixed set (`GET /v1/me`, `GET /v1/me/login`, `POST /v1/me/logout`, `POST /v1/me/password`) and panics on any other.

### 5. Oura return: `WEB_APP_URL` (W5)

- `loadConfig` reads it. Unset → today's JSON. Set → must pass `localOrigin` and be in `CORS_ORIGINS`, else the gateway stops naming the var(s) (the CLI too, as fe-ready Decision 7). `config.webAppURL` → `apiConfig` → `api.Config.WebAppURL`.
- Every exit of `ouraCallback` goes through one `s.ouraReturn(w, status, code, message, body)`. Unset: today's exact bytes. Set: 303, `Location: <WEB_APP_URL>/?oura=<code>`, `Cache-Control: no-store`, no body; `code` is `connected`, or the JSON's error code (`not_configured`, `invalid_state`, `oauth_denied`, `invalid`, `oauth_exchange_failed`, `not_found`, `internal`). A 500 still logs via a new `logInternal(r, err)`, also used by `internalError`. Nothing from the query, no id, code, state or token in the URL.
- The page shows a banner for `?oura=`, removes it with `history.replaceState`, and on `connected` during onboarding goes to `done`.

### 6. Make targets

| Target | Adds |
| --- | --- |
| `web-setup` (new; `setup` calls it) | `cd web && npm ci` |
| `web-dev` (new) | `cd web && node_modules/.bin/vite` |
| `test-unit`, `test-full` | `node --test` over `web/tests/*.test.ts` (glob form checked in `node --help` first) |
| `vet` | `cd web && node_modules/.bin/tsc --noEmit -p .` |
| `lint` | `node web/scripts/lint.ts`: over `web/src` and `web/index.html`, each `localStorage`, `document.cookie`, `console.`, `dangerouslySetInnerHTML`, and any `http(s)://` not on localhost, 127.0.0.1 or `www.w3.org` is a finding; any → exit 1 |
| `build` | `cd web && node_modules/.bin/vite build` → `web/dist` |

`.gitignore` gets `web/node_modules/`, `web/dist/`. If `npm ci` fails in the sandbox on certificates, the user runs `make web-setup` (add to `docs/gotchas.md`).

## Invariants this keeps

- Every route but `/healthz`, the Oura callback and the 5 `/v1/auth/` routes needs a token: the 3 new ones use `handleSelf`.
- Nothing reachable beyond this machine: `WEB_APP_URL` and the API base are local origins; the dev server binds `localhost`.
- Request logs hold no ids or bodies; unknown JSON fields → 400 (`decodeInput`).
- A missing value stays null: the email route; every number on the page.
- OAuth tokens never returned or logged: the redirect carries one word.
- The newest `recommendations` row for a night is the current plan (`pickTonight`). API times stay UTC.
- email-auth: no password logged or returned; at most 4 hashes at once; setting a password revokes older tokens.
- **New** (in the PR): logout revokes exactly the caller's token; the page keeps the token only in `sessionStorage`, never in a URL, log or `localStorage`; model text never renders as HTML.

## Gates

Go database gates use `newTestServer` and `captureLogs`; page gates run under `node --test` with fake `fetch` and `storage`.

| # | Where | Asserts |
| --- | --- | --- |
| G1 | Logout, db | T1, T2 of one user: logout T1 → 204, 0 bytes; T1 on `/v1/me` → 401, T2 → 200; rows 2, revoked 1; T1 again → 401; no token → 401. |
| G2 | Email, db | Signed-up user → exactly keys `email`, `has_password`; lowercase; `true`. `set-email` only → `false`. No login → `null`, `false`. No token → 401. No hex/base64 of hash or salt. `/v1/me` still 8 keys. |
| G3 | Change password, db | Right → 200, 3 keys, 47-char token; new login 200, old 401; caller's old and a CLI token → 401; new → 200; another user's → 200. Wrong → 400 `wrong_password` field `current_password`, `failed_logins` 1; 5 wrong → `locked_until` now + 15 min ± 5 s; then right → same 400 bytes, hash unchanged. New of 9 runes → field `new_password`, count unchanged. Extra field → `invalid_json`. No password → `no_password`. No token → 401. |
| G4 | Slot, `package api`, db | 4 slots held → 429 `rate_limited`; hash, count, tokens unchanged. |
| G5 | `handleSelf`, unit | The 4 patterns do not panic; `POST /v1/me`, `GET /v1/me/x`, `POST /v1/me/login`, `GET /v1/other` panic. |
| G6 | Config, unit | Unset → `""`. `http://localhost:5173`, also in `CORS_ORIGINS` → set; `apiConfig` carries it. `.../`, `/app`, `https://example.com`, `*` → error naming `WEB_APP_URL`; not in `CORS_ORIGINS` → error naming both. |
| G7 | Oura return, db | Set: good → 303, `Location` = `http://localhost:5173/?oura=connected`, `no-store`, 0 bytes, connection active; bad state → `invalid_state`; `error=access_denied` → `oauth_denied`; exchange 400 → `oauth_exchange_failed`; Oura unset → `not_configured`. Unset: existing callback tests pass unchanged. |
| G8 | Logs, db | Over G1–G3, G7: no email, password, token, code or user id; request lines keep 7 keys. |
| W1 | `api.test.ts` | Login: 1 POST, JSON content type, no `Authorization`; then 2 storage keys. `me()`: `Bearer <token>`; URL lacks it. 401 on a token route → 0 keys, `onLoggedOut` once; on login → keys kept, `invalid_login`. 502 HTML → `network`. Logout → 1 call, 0 keys after 204, 500 and a throw. Change password → new token stored. `updateUser(me{prep 45, need 450}, {display_name})` → exactly 5 keys, 45, 450. `apiBase(undefined)` → `http://127.0.0.1:8080`; `https://example.com` throws. |
| W2 | `time`, `format` | Toronto at `2026-12-15T03:30Z` → `2026-12-14`, `05:00Z` to `05:00Z`, 24 h; 2026-03-08 → 23 h; 2026-11-01 → 25 h. `tonight` = +1 day. `clock('2026-12-15T12:05:00Z')` → `07:05`. 8100 s → `2 h 15 min`; past → `passed`. `9312` → `9,312`; null → `—`; 27000 s → `7 h 30 min`. |
| W3 | `plan`, `activity` | Fixture → 5 items in time order with its `HH:MM`; `now` between wind-down and bed → 3 passed. Two rows one night, shuffled → later `created_at`. None tonight → null, `latest` newest. 4 codes → 4 texts. No `steps` → null. 5 of 7 days → 7 entries, 2 null. |
| W4 | `onboarding`, `screens` | 5 steps in order. `{}` → `welcome`; `oura` → `oura`; `done` → none; `"x"` → `welcome`. `withStep({a:1})` keeps `a`. 174 and 906 min → error on `default_sleep_need_minutes`; 7.5 h → 450. `?oura=connected` → connected. No token + `#/settings` → `login`; no `me` → `loading`; not done + `#/settings` → `onboarding`; done → `settings`; `#/x` → `dashboard`; 9 names. |
| W5 | `worker/tests/test_web_plan_fixture.py` | Top keys of `web/tests/fixtures/plan.json` = keys of `llm_fakes.make_plan(NoModel())["plan"]`; tip keys = `tips.TIP_KEYS`; each reason has `about`, `source`, `text`. |
| W6 | `lint`, `config` | Each banned sample → 1 finding; `http://127.0.0.1:8080`, `http://www.w3.org/2000/svg` → 0. Real `web/src`, `index.html` → 0. `vite.config.ts`: host `localhost`, 5173, `strictPort`, `preview.host` `localhost`. |

Not gates: the look. The build step runs the gateway on the test database (port 18080, `CORS_ORIGINS` and `WEB_APP_URL` set to `http://localhost:5173`), `VITE_API_URL=http://localhost:18080 make web-dev`, seeds a user with activity docs, a night and a plan, looks at each screen at 1280 and 390 px, and notes what it saw in `handoff.md`. Never the real `sleep_planner` database.

## Order of work

0. **Gates commit**: `web/package.json`, lockfile, tsconfig, Makefile test wiring, all gates, compile-only stubs ("stub for the web-app gates": Go fields and functions; `src/lib` functions returning wrong values; stub `vite.config.ts` and `lint.ts`). Run all; each fails on behavior (404, a wrong value); record each in `handoff.md`.
1. Gateway routes and stores (Design 2–4): G1–G5, G8.
2. `WEB_APP_URL` and the callback: G6, G7.
3. `src/lib` and the plan fixture: W1–W5.
4. Screens, styles, charts, `lint.ts`, real `vite.config.ts`, the other targets: W6. Then the browser look.
5. Docs: README (web section, routes, `WEB_APP_URL`), `.env.example`, `docs/project.md` (Stack: Node 25, web packages; Commands; Style for `web/`; new invariants; `handleSelf` set), `scripts/smoke.sh` (`/v1/me/login`, logout), BACKLOG, `handoff.md`.

## Assumptions

- A1. 24-hour times, like the explanation text.
- A2. New user = `settings.onboarding_step` is not `done`. The existing CLI user sees setup once and can skip it.
- A3. Hash routes (`#/settings`).
- A4. No "sync now" button; the scheduler imports Oura data.
- A5. The page runs from `make web-dev`. `make build` proves `web/dist` builds; nothing serves it yet.
- A6. Change password revokes every token and returns one (Design 3).
- A7. A stolen token can lock the login for 15 minutes via wrong current passwords, as anyone can with 5 wrong logins (email-auth A9). Accepted on 127.0.0.1.

## Out of scope (to `BACKLOG.md`)

Sign-up from other devices and TLS (Stop-and-ask: reachable beyond localhost); a mail queue; serving `web/dist` from the gateway; a rested-rating and caffeine form; "sync now" and sync notices; deleting one's account from the page; themes.

## Open questions

None now. Two would be Stop-and-ask (dependencies) during the build: Vite cannot build TSX without `@vitejs/plugin-react`, or `tsc` cannot check `web/` without `@types/node`. Then the build stops and asks; it adds neither.
