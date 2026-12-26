# mobile-app

_Status: draft 2026-12-25. Risk: high._

Asked by the user: "I want to try this app on my phone for myself actually, build the phone app, I would use reacdt-native since it works on both android and iphone". Offered an installable web app instead, they chose "React Native (Expo)". Added 2026-12-25: "Delete my account" and a Privacy screen, so other people can trust it; they want it "easily downloadable", for free.

## Goal

1. No phone app. Expo (TypeScript) in a new `mobile/`, with web's screens: sign in (login, signup, verify, forgot, reset), main screen (option E), onboarding, settings, demo.
2. Two copies of the logic would drift. `mobile/` imports `web/src/lib/` read only, never copies it.
3. The token must not leak from a phone (A2).
4. The web rules must hold on the phone, checked by `make`.
5. A person cannot delete their data from the app. Trust needs a way out.
6. A person cannot see what is kept, where, and who sees it. Trust needs plain words that are true.
7. How others get the app (A3, answered): a free Android APK later; iPhone users use the web app from a link. The code does not depend on it.

**Done when:** G1–G14 seen failing first, then pass; `make test-full`, `vet`, `lint`, `build` exit 0 with mobile in them; `expo export` for android and ios holds `Can't reach the sleep planner right now` (from `web/src/lib/api.ts`); once public-api's URL exists, on a phone in Expo Go: sign in, the demo, the dashboard times match the web page's, and Delete my account ends on sign-in.

## Design

### 1. App (`mobile/`)

- `package.json` (A1), `package-lock.json`, `app.json` (Design 7), `index.ts` (`registerRootComponent`), `tsconfig.json`, `metro.config.js`, `.gitignore` (`node_modules`, `.expo`, `dist`), `src/node-shims.d.ts` (as web's).
- `src/ui/`: `App.tsx`, `Auth.tsx`, `Dashboard.tsx`, `Onboarding.tsx`, `Settings.tsx`, `Privacy.tsx`, `common.tsx` (`Field`, `Notice`, `Button`, `Fold` for `<details>`, `ZoneField`, `useSubmit`, `useLoad`, `useNow`), `Icons.tsx` (Views/Text). Thin: they place what lib returns.
- `src/lib/` (no React or native import, so `node --test` runs it):
  - `config.ts` `baseCheck(v)`: unset → `http://127.0.0.1:8090`; `https://<host>[:port]` ok; `http://` only for `localhost`, `127.0.0.1`, `[::1]`; a path, query, user or other scheme → `{ok:false, message}`. String rules, no `new URL` (RN's lacks getters). Only `src/config.ts` reads `process.env.EXPO_PUBLIC_API_URL`; a bad value shows an error screen.
  - `routes.ts`: the route is a state value holding web's hash strings, so `chooseScreen` is reused. `mobileScreen(route, s)`: `"#/privacy"` → `privacy` in any state, else `chooseScreen`. `routeFor`, `backRoute` (Android `BackHandler`; privacy goes back to where it came from). `mobileLinks(me)`: `topLinks(me)`, plus `privacy` before `leave_demo` for a demo user.
  - `colors.ts`: `palette(vars)` strips `--t-` from `themeFor(...).vars`; `MOBILE_PAIRS`, the fg/bg pairs the screens use; `arcDots(n)` on web's sky curve (`top = 132 − 440·t(1−t)`, as `skyBody`).
  - `words.ts`: `greeting`, `longDay` (fixed English names, no `toLocale*`), `message`, `OURA_WORDS`, `GCAL_WORDS`, `zoneOk`. Copied from `web/src/ui/` (not lib; BACKLOG: move to lib).
  - `stats.ts` `nightStats(detail)`: last night's 7 stats, `DASH` for null.
  - `store.ts` (Design 3), `account.ts` (Design 5), `privacy.ts` (Design 6).
- `App.tsx`: `createApi({ base, fetch: (u, i) => fetch(u, i), storage, onLoggedOut })`; colours from `themeFor` each minute and on `AppState` `active`; `StatusBar` from `theme.scheme`; times via `clock` in the person's zone.
- Zone field: Hermes may lack `Intl.supportedValuesOf`: the phone's zone plus a text box checked by `zoneOk`.
- Connect Oura / Google Calendar: `Linking.openURL(authorize_url)`; connections read again on `AppState` `active`. Works only once the gateway's callbacks are reachable from the phone (public-api).
- `metro.config.js`: `expo/metro-config` default plus `watchFolders: [../web/src/lib]`; Metro tries the exact file name first, so `./api.ts` imports resolve.

### 2. Reuse, not copy

Relative imports (`../../../web/src/lib/api.ts`); web's lib imports nothing outside itself. G9 refuses a mobile declaration named like a web lib export.

### 3. Token store

`store.ts` `loadStore(backend)`: reads `TOKEN_KEY`, `USER_KEY` once (`getItemAsync`), then is the sync `KeyValueStore` `createApi` needs. Writes change memory, then queue `setItemAsync`/`deleteItemAsync` in order. `flush()` waits and rejects if a write failed. `src/secure.ts` (native only) binds expo-secure-store with `keychainAccessible: WHEN_UNLOCKED_THIS_DEVICE_ONLY`. Screen is `loading` until the store loads. Sign out: `api.logout()`, then `flush()`.

### 4. Checks in make

- `mobile/scripts/lint.ts`: imports `findings` from `web/scripts/lint.ts`, adds bans: `AsyncStorage`, `WebView`, `react-native-webview`, `innerHTML`, `dangerouslySetInnerHTML`, `sessionStorage`, `toLocaleTimeString`, `toLocaleDateString`, `hour12`, `h12`, `XMLHttpRequest`, `energy_kcal`, `avg_heart_rate`, `calories`. One outside URL is allowed: exactly `https://github.com/yoman321/sleep_recommendation`, only in `src/lib/privacy.ts`. Counts: `fetch(` 1 (App.tsx), `process.env` 1 (`src/config.ts`), `setItemAsync(` 1 (`src/secure.ts`, with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`); the G9 check. Walks `src`, `scripts`, `index.ts`, `app.json`.
- `Makefile`: `MOBILE_TEST := cd mobile && node --test 'tests/*.test.ts'` in `test-unit`, `test-full`; `cd mobile && node_modules/.bin/tsc --noEmit -p .` in `vet`; `@node mobile/scripts/lint.ts` in `lint`; `mobile-setup` (`npm ci`); `mobile-dev` (Metro on `127.0.0.1:8091`; gateway via `HTTP_ADDR=127.0.0.1:8090 make run`, 8080 here is the LLM); `setup` calls `mobile-setup`.
- Docs, mobile parts only: `README.md`; `docs/project.md` (commands, Stack, Style, invariants I1 and I2 below); `docs/architecture.md` (new "Phone app" part, and `deleteUser`); `BACKLOG.md`; `handoff.md`.

### 5. Delete my account

- `web/src/lib/api.ts` (approved 2026-12-25; the only `web/` change, web's UI does not use it yet): `Api.deleteUser(me: User): Promise<void>` = `call("DELETE", base + "/v1/users/" + encodeURIComponent(me.id), { token: true })`, then `clear()`, as `logout` clears. An error throws before `clear()`, so the token stays (a 401 already clears in `call`). The route exists: `DELETE /v1/users/{userID}` (`server.go:322`, owner checked, 204, rows go by `ON DELETE CASCADE`).
- `account.ts`: `confirmDelete(typed)` true only for `DELETE` after trim, case kept. `deleteAccount(api, me, store)`: `deleteUser`, then `flush()`; returns `"deleted"` or `"deleted_phone_kept"` (flush failed; the token no longer works anyway); a delete error throws.
- Settings card "Delete my account" (normal users only; demo users have no Settings): what goes, a text box, the button enabled only when `confirmDelete`; then route `#/login`.

### 6. Privacy screen

`privacy.ts` `PRIVACY: { heading, lines: string[], cites: string[] }[]`, plain text, six sections; `Privacy.tsx` only shows it. Reached from the sign-in screen, Settings, and a demo user's top bar. Each `cites` entry is a phrase copied word for word from `docs/project.md` Invariants (I1, I2 once added):

1. What is kept: email, password only as a PBKDF2 hash; profile and settings; from Oura sleep, readiness, activity, workouts, and Oura's answers as received; from Google Calendar busy start and end only, never title, people or place; your logs; nights and plans. Cites: `busy_blocks` hold start, end and `tz` only; Passwords are stored only as PBKDF2; `raw_payloads` is append-only.
2. Where: one Postgres database on the server that runs this app, not on the phone; the phone keeps only your sign-in, in its keychain. Cites: I1.
3. Who sees it: only someone with your sign-in, and only your own rows; Oura and Google keys stored only encrypted, never shown; server logs hold no data. Whoever runs the server can read its database: said plainly. Cites: needs a Bearer token; OAuth tokens are stored only AES-GCM encrypted; Request logs hold method, route pattern, status and duration.
4. What is never sent: no trackers, analytics or ads; Claude sees only the recap's lines, only with AI advice on; a demo account never. Cites: I2; `settings.ai_advice`; The prompt holds the recap's lines; A demo user is never sent to a model.
5. Delete everything: Settings → Delete my account removes every row, Oura's raw answers too, at once; signing out removes the sign-in from this phone. Cites: Deleting a user deletes every row they own; I1.
6. Source code: `https://github.com/yoman321/sleep_recommendation` (A9). Cites: I2.

New invariants, added to `docs/project.md` in this PR: **I1** = A2. **I2**: the phone app reaches only the gateway: no analytics, trackers or ads; its one outside URL is the source link (`mobile/scripts/lint.ts`).

### 7. App identity (A3-neutral)

`app.json`: `name` `Sleep planner`, `slug` `sleep-planner`, `version` `1.0.0`, `ios.bundleIdentifier` and `android.package` `io.github.yoman321.sleepplanner` (A8); no `extra.eas.projectId`, no `updates.url`. Expo Go runs it as is.

## Invariants this keeps

- Plan and model text only in `<Text>`; no WebView or HTML (G8).
- Missing number → `DASH`, null never 0 (G7).
- Times 24-hour, in the person's zone (G6, G8).
- Only data that can change sleep (G8 bans the other fields).
- All API calls through `createApi`, `deleteUser` included (G8, G11).
- No secret in the bundle: one `EXPO_PUBLIC_` name in one file (G8); Expo inlines only names the code reads.
- Logout revokes exactly the calling token: `api.logout`.
- Deleting a user deletes every row they own: the existing route, unchanged (G11, G12).
- Demo users: no Settings, so no delete; never sent to a model (G3, G13).
- Gateway on `127.0.0.1` until TLS: unchanged; `baseCheck` refuses plain HTTP off the device.
- Web's `sessionStorage` rule: web keeps it. New: I1, I2.

## Gates

Unit, `node --test`, in `mobile/tests/`, no network, no database.

- G1 `config.test.ts`: ok and the same string for `https://sleep.example.org`, `https://sleep.example.org:8443`, `http://127.0.0.1:8090`, `http://localhost:8090`, `http://[::1]:8090`; `http://127.0.0.1:8090` for unset and `""`; `ok:false` for 8 of 8: `http://192.168.1.5:8090`, `http://sleep.example.org`, `https://a.org/`, `https://a.org/v1`, `https://a.org?x=1`, `https://u@a.org`, `ftp://a.org`, `sleep.example.org`.
- G2 `store.test.ts`, fake backend: 2 reads at load; token → `hasToken()`; login via `createApi` → ops `[set token, set user]`; logout → `[…, del token, del user]`, 0 keys; a 401 → 0 keys; a failing delete → `flush()` rejects.
- G3 `routes.test.ts`: `mobileScreen(routeFor(s))` = `s` for all 9 web screens; `#/privacy` → `privacy` signed out, loading, demo and normal (4 of 4); `backRoute`: signup, forgot → `#/login`; verify → `#/signup`; reset → `#/forgot`; settings → `#/`; dashboard, login → null; demo on `#/settings` → dashboard; `mobileLinks`: normal `[today, settings]`, demo `[today, privacy, leave_demo]`.
- G4 `colors.test.ts`: `palette` key count = `themeVars` count, each `#RRGGBB`; `MOBILE_PAIRS` not in `TEXT_PAIRS`: 0; each ≥ 4.5:1 at 1440 minutes × 3 looks, plus web G3's wake/bed days.
- G5 `arc.test.ts`: `arcDots(10)` has 11; dot 0 `{0,132}`, dot 5 `{50,22}`, dot 10 `{100,132}`; `skyBody` at 15 hours on the curve within 0.01.
- G6 `words.test.ts`: `greeting` 04:59, 05:00, 12:00, 18:00 → night, morning, afternoon, evening; `longDay("2026-12-25")` = `Friday, December 25`, `longDay("2027-02-28")` = `Sunday, February 28`; `message` = web's strings for `rate_limited`, the 4 `not_configured` cases, a lowercase message; `zoneOk` `Europe/Paris` true, `Mars/Base` and `""` false.
- G7 `stats.test.ts`: all-null → 7 values, all `—`; efficiency 0 → `0%`; lowest heart rate 48 → `48 bpm`.
- G8 `lint.test.ts`: each banned sample 1 finding; the source URL in `src/lib/privacy.ts` 0, in another file 1, `https://github.com/other` in privacy.ts 1; real tree 0; counts `fetch(` 1, `process.env` 1, `setItemAsync(` 1.
- G9 `nocopy.test.ts`: web lib exports N > 0; mobile declarations with those names 0; files importing `createApi` from `web/src/lib/api.ts` ≥ 1.
- G10 `make_config.test.ts`: `vet`, `lint`, `test-unit`, `test-full` recipes each name `mobile`; `mobile-dev` holds `8091` and localhost.
- G11 `delete_user.test.ts`, fake fetch and store: `deleteUser(me)` on 204 sends 1 request, method `DELETE`, URL `<base>/v1/users/<id>`, `Authorization: Bearer <token>`; then 0 keys. On 500: rejects with `ApiError` status 500; 2 keys left, token unchanged.
- G12 `account.test.ts`: `confirmDelete`: `DELETE`, ` DELETE ` true; `delete`, `DELET`, `""` false (5 of 5). `deleteAccount`: calls in order `[deleteUser, flush]`; flush failure → `"deleted_phone_kept"`; delete failure → throws, flush calls 0.
- G13 `privacy.test.ts`: 6 sections; every section has ≥ 1 cite, and cites missing from the `## Invariants` part of `docs/project.md`: 0; `https://` count in `PRIVACY` 1, equal to the source URL; text holds `start and end`, `encrypted`, `AI advice`, `demo`, `Delete my account`, `every row`, `no trackers`.
- G14 `app_config.test.ts`: `app.json` `expo.version` `1.0.0`, `ios.bundleIdentifier` and `android.package` `io.github.yoman321.sleepplanner`; `extra.eas` and `updates.url` absent.

## Assumptions

- A1 (approved 2026-12-25): exact pins `expo` 58.1.5, `react` 19.3.0, `react-native` 0.88.2, `expo-secure-store` 58.0.4, `react-native-safe-area-context` 5.11.1; dev `typescript` 7.0.2, `@types/react` 19.3.4. No svg, chart, navigation or state library.
- A2 (approved 2026-12-25; becomes I1 in `docs/project.md`): the phone keeps its token only in the OS keychain/keystore via expo-secure-store (`WHEN_UNLOCKED_THIS_DEVICE_ONLY`), never AsyncStorage, files, a URL or a log; it stays across restarts; signing out deletes it.
- A3 (answered by the user 2026-12-25: "APK + iPhone web app"): other people get a free Android APK (for example on GitHub Releases); iPhone users use the web app from a link, since iPhone has no free install for others. Building and hosting the APK is a follow-up (BACKLOG), as is hosting the web app (public-api). This PR tests through Expo Go only, on the user's own phones.
- A4: mobile targets need Node 26 (Expo 58's `engines`). This server has no Node: verify runs where Node is.
- A5, after install, before gates: `expo start --help` (port, localhost flags), `registerRootComponent`, `expo/metro-config`, Babel on `watchFolders` files, RN types plus `DOM` lib on web's `RequestInit`/`Response`.
- A6, after install and on the phone: RN 0.88 `URLSearchParams(obj).toString()` (`readUrls`); Hermes `formatToParts` with `timeZone` and `hourCycle: "h23"` (`time.ts`). A failure → Q5.
- A7: unset API URL → `http://127.0.0.1:8090` (matches `mobile-dev`).
- A8: bundle id and package `io.github.yoman321.sleepplanner`.
- A9: the source link is this repo's `origin` (`.git/config`). Others can open it only if the repo is public: the user's choice, not this PR's.

## Out of scope

To `BACKLOG.md`: move `message`, `OURA_WORDS`, `GCAL_WORDS` into `web/src/lib`; Delete my account on the web page; Oura/Google connect from the phone (public callbacks); store or APK builds (EAS, TestFlight, Play, GitHub Releases); push notifications; `make build` exporting the mobile bundle.

## Open questions

- Q4 (decided by the main session 2026-12-25, nothing in this PR opens a port): the API is reached only through public-api's HTTPS URL (`EXPO_PUBLIC_API_URL`), or a local URL on the same device; `baseCheck` refuses plain HTTP off the device, so no security rule changes. Metro on this server stays on `127.0.0.1:8091`. The README lists the user's own options to reach Metro from a phone, each run by the user: Metro on the Mac on home Wi-Fi, an `ssh -L` forward bound to the Mac's LAN address, or Android over USB with `adb reverse`. Until the public URL exists, the phone app can show only its sign-in screen's error, the Privacy screen and the error for an unreachable gateway.
- Q5 (Stop and ask, only if A6 fails): a small `web/src/lib` change (`readUrls` query building, or `Intl` in `time.ts`). Beyond `deleteUser`, `web/` is off-limits.
- public-api also edits `README.md`, `docs/project.md`, `handoff.md`: this work touches only their mobile parts and two new invariants; merge order may need a rebase.
