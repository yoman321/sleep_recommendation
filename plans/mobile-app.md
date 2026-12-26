# mobile-app

_Status: frozen 2026-12-25. Risk: high._

Asked by the user: "I want to try this app on my phone for myself actually, build the phone app, I would use reacdt-native since it works on both android and iphone". Offered an installable web app instead, they chose "React Native (Expo)". Added 2026-12-25: "Delete my account" and a Privacy screen, so other people can trust it; they want it "easily downloadable", for free.

## Goal

1. No phone app. Expo (TypeScript) in a new `mobile/`, with web's screens: sign in (login, signup, verify, forgot, reset), main screen (option E), onboarding, settings, demo.
2. Two copies of the logic would drift. `mobile/` imports `web/src/lib/` read only, never copies it.
3. The token must not leak from a phone (A2).
4. The web rules must hold on the phone, checked by `make`.
5. A person cannot delete their data from the app. Trust needs a way out.
6. A person cannot see what is kept, where, and who sees it. Trust needs plain words that are true.
7. How others get the app (A3, answered): a free Android APK later; iPhone users use the web app from a link. The code does not depend on it.

**Done when** (all run by this PR's session, under Node 26, A4): G1–G14 seen failing first, then pass; `make test-full`, `vet`, `lint`, `build` exit 0 with mobile in them; `expo export` for android and ios holds `Can't reach the sleep planner right now` (from `web/src/lib/api.ts`), its output pasted in the PR.

**After merge** (the user, written to `handoff.md` and `BACKLOG.md`, not part of Done): on a phone in Expo Go, once public-api's URL exists: sign in, the demo, dashboard times match the web page's, Privacy opens from sign-in and Settings, Delete my account ends on sign-in.

## Design

### 1. App (`mobile/`)

- `package.json` (A1), `package-lock.json`, `app.json` (Design 7), `index.ts` (`registerRootComponent`), `tsconfig.json`, `metro.config.cjs`, `.gitignore` (`node_modules`, `.expo`, `dist`), `src/node-shims.d.ts` (as web's).
- `src/ui/`: `App.tsx`, `Auth.tsx`, `Dashboard.tsx`, `Onboarding.tsx`, `Settings.tsx`, `Privacy.tsx`, `common.tsx` (`Field`, `Notice`, `Button`, `Fold` for `<details>`, `ZoneField`, `useSubmit`, `useLoad`, `useNow`), `Icons.tsx` (Views/Text). Thin: they place what lib returns.
- `src/lib/` (no React or native import, so `node --test` runs it):
  - `config.ts` `baseCheck(v)`: unset → `http://127.0.0.1:8090`; `https://<host>[:port]` ok, `<host>` being dot-separated labels of `[a-z0-9-]`; `http://` only when the whole host is exactly `localhost`, `127.0.0.1` or `[::1]`, port optional; lower-case scheme only; an empty host, a path, query, `@` or other scheme → `{ok:false, message}`. Whole-string rules (one anchored pattern per form), never a prefix match, no `new URL` (RN's lacks getters). Only `src/config.ts` reads `process.env.EXPO_PUBLIC_API_URL`; a bad value shows an error screen.
  - `routes.ts`: the route is a state value holding web's hash strings, so `chooseScreen` is reused. `mobileScreen(route, s)`: `"#/privacy"` → `privacy` in any state, else `chooseScreen`. `backRoute(screen, from)` (takes `mobileScreen`'s screen name, Build note 2; Android `BackHandler`; `from` is the route Privacy was opened from, kept in App state, and privacy goes back to it). `mobileLinks(me)`: `topLinks(me)`, plus `privacy` before `leave_demo` for a demo user. `privacyEntry(screen, me)`: whether a screen shows the Privacy link (login, settings, a demo user's dashboard).
  - `colors.ts`: `palette(vars)` strips `--t-` from `themeFor(...).vars`; `MOBILE_PAIRS`, the fg/bg pairs the screens use; `arcDots(n)` on web's sky curve (`top = 132 − 440·t(1−t)`, as `skyBody`).
  - `words.ts`: `greeting(tz, now)`, `longDay` (fixed English names, no `toLocale*`), `message`, `zoneOk`. `greeting` and `message` are copied from `web/src/ui/` (not lib); G6 reads both web sources so the copies cannot drift (BACKLOG: move both to lib).
  - `stats.ts` `nightStats(detail)`: the same 7 stats as web's `NightDetails` (`web/src/ui/Dashboard.tsx`), in order, as `{label, value}`: `asleep` (`duration(total_sleep_seconds)`), `deep` (`duration(deep_seconds)`), `REM` (`duration(rem_seconds)`), `efficiency` (`efficiency + "%"`), `lowest heart rate` (`lowest_heart_rate + " bpm"`), `sleep score` (`num(oura_sleep_score.score)`), `readiness` (`num(oura_readiness_score.score)`); `DASH` for each null.
  - `store.ts` (Design 3), `account.ts` (Design 5), `privacy.ts` (Design 6).
- `App.tsx`: `createApi({ base, fetch: (u, i) => fetch(u, i), storage, onLoggedOut })`; wraps everything in `SafeAreaProvider`, and each screen's root is a `SafeAreaView` (both from react-native-safe-area-context, exports checked in `lib/typescript/src/`), so nothing sits under the notch or the home bar; colours from `themeFor` each minute and on `AppState` `active`; `StatusBar` from `theme.scheme`; times via `clock` in the person's zone.
- Settings cards, as web's: Sign-in (email, password set or not, Sign out), Change password, Profile and plan, Oura and Google Calendar (state only), AI advice (on/off), Look, a Privacy link, Delete my account (Design 5).
- Zone field: Hermes may lack `Intl.supportedValuesOf`: the phone's zone plus a text box checked by `zoneOk`.
- Oura and Google Calendar: the phone shows connection state only (`api.connections`, `isConnected`), with one line: "Connect it on the web page." The onboarding ring step shows the same, with Next / Skip for now. No authorize URL is opened from the phone (Out of scope).
- `Linking.openURL` is used once: `Linking.openURL(SOURCE_URL)` on the Privacy screen (`src/ui/Privacy.tsx`), on a tap; G8 counts it. `SOURCE_URL` is exported by `src/lib/privacy.ts`, the only file holding the literal; `Privacy.tsx` holds no `https://`.
- `metro.config.cjs` (`.cjs` because it is CommonJS, written with `require`, and `package.json` sets `"type": "module"`, under which a `.js` file is read as ESM; Build note 9): `expo/metro-config` default plus `watchFolders: [../web/src/lib]`; Metro tries the exact file name first, so `./api.ts` imports resolve.

### 2. Reuse, not copy

Relative imports (`../../../web/src/lib/api.ts`); web's lib imports nothing outside itself. G9 refuses a mobile declaration named like a web lib export.

### 3. Token store

`store.ts` `loadStore(backend)`, `backend` being `{ get(k), set(k, v), delete(k) }` (all async): reads `TOKEN_KEY`, `USER_KEY` once, then is the sync `KeyValueStore` `createApi` needs. Writes change memory, then queue `backend.set`/`backend.delete` in order. `store.ts` never names expo-secure-store; the native calls exist only in `src/secure.ts`. `flush()` waits and rejects if a write failed. `src/secure.ts` (native only) binds expo-secure-store with `keychainAccessible: WHEN_UNLOCKED_THIS_DEVICE_ONLY`. That option is iOS only (`expo-secure-store/build/SecureStore.d.ts:79-86`); on Android the module encrypts each value with an Android Keystore key and keeps the ciphertext in app-private storage (`android/.../SecureStoreModule.kt:361-376`), and in an app build the `expo-secure-store` config plugin keeps it out of Android backups (`plugin/build/withSecureStore.js:28-42`; Expo Go does not run config plugins). Screen is `loading` until the store loads.

Sign out (and Leave demo) is `signOut(api, store)` in `account.ts`: `api.logout()` (revokes this token on the server when the gateway answers), then `flush()`; returns `"signed_out"` or `"phone_kept"` (flush rejected). `afterSignOut(result)`: `{ route: "#/login", notice }`; for `"phone_kept"` the notice is exactly "Signed out, but this phone could not erase its sign-in. Open the app again and sign out once more." (memory is already empty; at the next start the kept token is read again, and a second sign-out retries the delete).

Saving a sign-in: after each call that keeps a token (`login`, `verify`, `reset`, `demoStart`, `changePassword`), `App.tsx` awaits `saveSignIn(store)` (`account.ts`): `flush()`, then null, or on rejection exactly "This phone could not save your sign-in. You will need to sign in again next time." shown as a notice. When `onLoggedOut` fires (a 401 cleared the store), `App.tsx` awaits `flush()` and on rejection shows Design 3's `"phone_kept"` sentence.

### 4. Checks in make

- `mobile/scripts/lint.ts`: runs web's `findings` (its 4 rules: `localStorage`, `document.cookie`, `console.`, `dangerouslySetInnerHTML`, and outside URLs) on each line. For `src/lib/privacy.ts` only, a line's outside-URL findings are computed on the line with every exact `https://github.com/yoman321/sleep_recommendation` removed where it is followed by the line's end or a character that cannot be in a URL (a quote, a space, `)`, `<`, `>`), so that URL passes and any other outside URL on that line, a longer one such as `…/sleep_recommendation/issues` or `…sleep_recommendation-evil` included, still counts (a web `Finding` holds only the host, so the test is on the line text). It adds its own rules, none overlapping web's, each a separate regex: `\bAsyncStorage\b`, `/webview/i`, `\binnerHTML\b`, `\bsessionStorage\b`, `\btoLocale\w*String\b`, `\bhour12\b`, `\bh12\b`, `\bXMLHttpRequest\b`, `\benergy_kcal\b`, `\bavg_heart_rate\b`, `\bcalories\b`. Counts over the walked `.ts`/`.tsx` files, skipping comment lines (trimmed start `//`, `/*` or `*`), each off-count giving 1 finding: `fetch(` 1 (`src/ui/App.tsx`), `process.env` 1 (`src/config.ts`), `openURL(` 1 (`src/ui/Privacy.tsx`), `setItemAsync(` 1 (`src/secure.ts`, on a line holding `WHEN_UNLOCKED_THIS_DEVICE_ONLY`), files with an import of the package (`from "expo-secure-store"` or `require("expo-secure-store")`) 1 (`src/secure.ts`; `app.json`'s `plugins` entry is not an import and is not counted); and the copy check (G9). `src/node-shims.d.ts` declares `process` with an `env` property (`env: Record<string, string | undefined>`), never the text `process.env`. It walks `src`, `index.ts`, `app.json`; not `scripts/` (the ban list lives there) nor `tests/` (they hold banned samples). `web/src/lib` is linted by web's own lint only; the mobile bans do not apply to it (accepted: it imports nothing and touches no storage).
- `Makefile`: `MOBILE_TEST := cd mobile && node --test 'tests/*.test.ts'` in `test-unit`, `test-full`; `cd mobile && node_modules/.bin/tsc --noEmit -p .` in `vet`; `@node mobile/scripts/lint.ts` in `lint`; `mobile-setup` (`npm ci`); `mobile-dev` (Metro on `127.0.0.1:8091`; gateway via `HTTP_ADDR=127.0.0.1:8090 make run`, 8080 here is the LLM); `setup` calls `mobile-setup`.
- Docs, mobile parts only: `README.md`; `docs/project.md` (Commands: `mobile-setup`, `mobile-dev`, one mobile test file; Stack: web's "Node 25+" line stays; a new mobile line says "Node 26+ (Expo 58 `engines`); `make vet`, `lint`, `test-unit` and `test-full` run mobile, so they need Node 26" (A4; flagged in the PR body for the user's yes); Style; invariants I1 and I2 below); `docs/architecture.md` (new "Phone app" part, and `deleteUser`); `docs/gotchas.md` (one line: on this server verify runs in a Docker dev image with make, Go 1.25, Node 26 and Python 3.14); `BACKLOG.md`; `handoff.md`.
- `.claude/skills/test/SKILL.md` (this repo's own skill, owned by no other session): a "Mobile packages" step like its web step (`make mobile-setup` when `mobile/node_modules` is missing or `mobile/package-lock.json` is newer than `mobile/node_modules/.package-lock.json`); the description and the test counts name mobile.

### 5. Delete my account

- `web/src/lib/api.ts` (approved 2026-12-25; the only `web/` change, web's UI does not use it yet): `Api.deleteUser(me: User): Promise<void>` = `call("DELETE", base + "/v1/users/" + encodeURIComponent(me.id), { token: true })`, then `clear()`, as `logout` clears. An error throws before `clear()`, so the token stays (a 401 already clears in `call`). The route exists: `DELETE /v1/users/{userID}` (`server.go:322`, owner checked, 204, rows go by `ON DELETE CASCADE`).
- `account.ts`: `confirmDelete(typed)` true only for `DELETE` after trim, case kept; the button's `disabled` is `!confirmDelete(typed)`. `deleteAccount(api, me, store)`: `deleteUser`, then `flush()`; returns `"deleted"` or `"deleted_phone_kept"` (flush failed; the token no longer works anyway); a delete error throws, the person stays signed in and sees `message(e)`. `afterDelete(result)`: `{ route: "#/login", notice }`; notice null for `"deleted"`, and for `"deleted_phone_kept"` exactly "Your account is deleted, but this phone could not erase its sign-in. It no longer works."
- Settings card "Delete my account" (normal users only; demo users have no Settings): what goes, a text box, the button.

### 6. Privacy screen

`privacy.ts` `PRIVACY: { heading, lines: string[], cites: string[] }[]`, plain text, six sections; `Privacy.tsx` only shows it. Each `cites` entry is a phrase copied word for word from `docs/project.md` `## Invariants`; I2 is cited by its full sentence below; I1 by its two parts that back the lines (`I1_WHERE`, up to "an Android Keystore key", and `I1_DELETE`, "It stays across restarts; signing out or deleting the account deletes it"), since its middle names a word the lint bans (Build note 1). G13 holds both whole sentences fixed in `docs/project.md`. The lines, word for word (G13):

1. **What is kept.** "Your email address, and your password only as a salted PBKDF2 hash." "Your name, time zone, sleep need, morning prep time and settings." "From Oura: your sleep, readiness, activity and workouts, and Oura's answers as they were received." "From Google Calendar: only the start and end of busy times, never the title, people or place." "Your own logs, your nights and your plans." "A record of each sign-in mail sent to you, cleared once it is older than 24 hours, the next time the server sends a sign-in mail." Cites: `busy_blocks` hold start, end and `tz` only; Passwords are stored only as PBKDF2-HMAC-SHA256; `raw_payloads` is append-only. (Mail record: `auth_emails`, cleared lazily in `store/email_auth.go:273`.)
2. **Where.** "Everything above is kept in one database on the server that runs this app, not on your phone." "Your phone keeps only your sign-in (a token and your user id), encrypted in its keychain (iPhone) or keystore (Android)." Cites: I1.
3. **Who can see it.** "The app shows your data only to someone signed in as you." "Your Oura and Google keys are stored only encrypted and are never shown." "Server logs never hold your data: only the kind of request, its status and how long it took." "Sign-in codes reach you by email, through the server's mail service." "Whoever runs the server can read its database." Cites: needs a Bearer token; OAuth tokens are stored only AES-GCM encrypted; Request logs hold method, route pattern, status and duration.
4. **What is never sent.** "The app has no trackers, analytics or ads." "AI advice is on unless you turn it off in Settings." "With AI advice on, Claude (Anthropic) gets only the morning summary lines, never a table of your nights." "With AI advice off, nothing is sent to Claude." "A demo account is never sent to Claude." Cites: I2; is never sent to a model; never a per-night table; A demo user is never sent to a model.
5. **Delete everything.** "Settings, then Delete my account, removes your account and every row linked to it at once, Oura's raw answers and your sign-in mail records included." "Signing out deletes your sign-in from this phone." Cites: Deleting a user deletes every row they own, `raw_payloads` included; I1. (Every mail record of an account's address is linked to it: `Claim` at verify, `api/email_auth.go:296`; `SetEmail`, `store/email_auth.go:178`; so all cascade. Unlinked records exist only for addresses with no account.)
6. **Source code.** "The app's source code: https://github.com/yoman321/sleep_recommendation", built in `privacy.ts` as `"The app's source code: " + SOURCE_URL`, with `export const SOURCE_URL = "https://github.com/yoman321/sleep_recommendation"` its one literal. Cites: I2.

New invariants, added to `docs/project.md` `## Invariants` in this PR, word for word:

- **I1**: "The phone app keeps its token and user id only through expo-secure-store: on iOS in the keychain with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`, on Android encrypted with an Android Keystore key and, in an app build, kept out of backups by the `expo-secure-store` plugin. Never AsyncStorage, an unencrypted file, a URL or a log. It stays across restarts; signing out or deleting the account deletes it (`plans/mobile-app.md`)."
- **I2**: "The phone app sends data only to the gateway: no analytics, trackers or ads. The one outside page it opens is the source link, on a tap (`mobile/scripts/lint.ts`)."

### 7. App identity (A3-neutral)

`app.json`: `name` `Sleep planner`, `slug` `sleep-planner`, `version` `1.0.0`, `ios.bundleIdentifier` and `android.package` `io.github.yoman321.sleepplanner` (A8); `plugins` `["expo-secure-store"]` (Android backup rules, I1); no `extra.eas.projectId`, no `updates.url`. Expo Go runs it as is.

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

- G1 `config.test.ts`: ok and the same string for 6 of 6: `https://sleep.example.org`, `https://sleep.example.org:8443`, `http://127.0.0.1:8090`, `http://localhost:8090`, `http://localhost`, `http://[::1]:8090`; `http://127.0.0.1:8090` for unset and `""`; `ok:false` for 13 of 13: `http://192.168.1.5:8090`, `http://sleep.example.org`, `https://a.org/`, `https://a.org/v1`, `https://a.org?x=1`, `https://u@a.org`, `ftp://a.org`, `sleep.example.org`, `http://localhost.evil.org:8090`, `http://127.0.0.1.evil.org`, `http://127.0.0.1@evil.org`, `https://`, `HTTP://127.0.0.1:8090`.
- G2 `store.test.ts`, fake backend: 2 reads at load; token → `hasToken()`; login via `createApi` → ops `[set token, set user]`; logout → `[…, del token, del user]`, 0 keys; a 401 → 0 keys; a failing delete → `flush()` rejects.
- G3 `routes.test.ts`, `mobileScreen(route, state)` table (10 rows): no token with `""`, `#/signup`, `#/verify`, `#/forgot`, `#/reset` → login, signup, verify, forgot, reset; token, `me` null → loading; `onboarding_step` `sleep` → onboarding; done, `""` → dashboard; done, `#/settings` → settings; demo done, `#/settings` → dashboard. `#/privacy` → privacy for no token, loading, demo, normal (4 of 4). `backRoute`: signup, forgot → `#/login`; verify → `#/signup`; reset → `#/forgot`; settings → `#/`; dashboard, login → null; privacy from `#/login` → `#/login`, from `#/settings` → `#/settings`, from `#/` → `#/`. `mobileLinks`: normal `[today, settings]`, demo `[today, privacy, leave_demo]`. `privacyEntry`: login true, settings true, normal dashboard false, demo dashboard true, onboarding false.
- G4 `colors.test.ts`: `palette` key count = `themeVars` count, each `#RRGGBB`; `MOBILE_PAIRS` not in `TEXT_PAIRS`: 0; each ≥ 4.5:1 in 3 looks at every 15 minutes for the wake/bed pairs the gate parses from the `const DAYS` line of `web/tests/theme.test.ts` (6 pairs today: `[6.75, 22.75]`, `[5, 21]`, `[9.5, 1.5]`, `[7.5, 20.5]`, `[5.5, 0.5]`, `[14, 6]`; fewer than 6 parsed fails), and at every minute for `[6.75, 22.75]`.
- G5 `arc.test.ts`: `arcDots(10)` has 11; dot 0 `{0,132}`, dot 5 `{50,22}`, dot 10 `{100,132}`; for wake/bed `[6.75, 22.75]` and `[9.5, 1.5]`, `skyBody` at h = 0, 1.5, …, 22.5 (16 hours) is on the curve within 0.01.
- G6 `words.test.ts`: the gate reads `greeting`'s line in `web/src/ui/Dashboard.tsx` and parses its 3 hour bounds (5, 12, 18) and 4 words; mobile's `greeting("America/New_York", now)` at local 04:59, 05:00, 11:59, 12:00, 17:59, 18:00 gives the web word for each (6 of 6: `Good night`, `Good morning`, `Good morning`, `Good afternoon`, `Good afternoon`, `Good evening`); `longDay("2026-12-25")` = `Friday, December 25`, `longDay("2027-02-28")` = `Sunday, February 28`; the gate reads `web/src/ui/common.tsx`, takes the 6 string literals after `return ` in `message`, and asserts mobile's `message` gives exactly those 6 for `rate_limited`, Oura, Google Calendar, demo and email `not_configured`, and a non-`ApiError`; a lowercase `ApiError` message comes back capitalised; `zoneOk` `Europe/Paris` true, `Mars/Base` and `""` false.
- G7 `stats.test.ts`: labels in order `asleep`, `deep`, `REM`, `efficiency`, `lowest heart rate`, `sleep score`, `readiness` (7); all-null detail → 7 values, all `—`; a detail with total 27000 s, deep 5400 s, REM 2700 s, efficiency 91, lowest heart rate 48, sleep score 85, readiness 78 → `7 h 30 min`, `1 h 30 min`, `45 min`, `91%`, `48 bpm`, `85`, `78`; efficiency 0 → `0%`.
- G8 `lint.test.ts`: each banned sample (one per mobile rule, 11, and one per web rule, 4) gives exactly 1 finding; the source URL in `src/lib/privacy.ts` 0, in another file 1, `https://github.com/other` in privacy.ts 1, a privacy.ts line with the source URL and `https://evil.example` 1; the source URL plus `/issues` in privacy.ts 1; the source URL plus `-evil` in privacy.ts 1; a `Privacy.tsx` holding the source URL 1; a tree with 2 `openURL(` calls 1; a comment line naming `fetch(` adds 0 to the count; an `app.json` whose `plugins` holds `expo-secure-store` adds 0 importers; a `setItemAsync(` sample in `secure.ts` without `WHEN_UNLOCKED_THIS_DEVICE_ONLY` 1; an `expo-secure-store` import in another file 1; real tree 0; counts `fetch(` 1, `process.env` 1, `openURL(` 1, `setItemAsync(` 1, `expo-secure-store` importers 1.
- G9 `nocopy.test.ts`: web lib exports N > 0; mobile declarations with those names 0; files calling `createApi(` exactly 1 (`src/ui/App.tsx`), and it imports it from `web/src/lib/api.ts`.
- G10 `make_config.test.ts`: the Makefile has the line `MOBILE_TEST := cd mobile && node --test 'tests/*.test.ts'`, and the `test-unit` and `test-full` recipes each hold `$(MOBILE_TEST)` (as `WEB_TEST` is used); `vet` holds `cd mobile && node_modules/.bin/tsc --noEmit -p .`; `lint` holds `node mobile/scripts/lint.ts`; `mobile-dev` holds `8091` and binds localhost.
- G11 `delete_user.test.ts`, fake fetch and store: `deleteUser(me)` on 204 sends 1 request, method `DELETE`, URL `<base>/v1/users/<id>`, `Authorization: Bearer <token>`; then 0 keys. On 500: rejects with `ApiError` status 500; 2 keys left, token unchanged.
- G12 `account.test.ts`: `confirmDelete`: `DELETE`, ` DELETE ` true; `delete`, `DELET`, `""` false (5 of 5). `deleteAccount`: calls in order `[deleteUser, flush]`; flush failure → `"deleted_phone_kept"`; delete failure → throws, flush calls 0. `afterDelete`: route `#/login` for both results; notice null for `"deleted"`, Design 5's exact sentence for `"deleted_phone_kept"`. `signOut`, fake api and store: calls in order `[logout, flush]`; flush ok → `"signed_out"`, backend 0 keys; failing backend delete → `"phone_kept"`. `afterSignOut`: route `#/login` for both; notice null for `"signed_out"`, Design 3's exact sentence for `"phone_kept"`. `saveSignIn`: backend set ok → null; failing backend set → Design 3's exact "could not save" sentence.
- G13 `privacy.test.ts`: 6 sections, headings as in Design 6; the 21 lines equal Design 6's, word for word, in order; every section has ≥ 1 cite, and cites missing from the `## Invariants` part of `docs/project.md`: 0; that part holds the I1 and I2 sentences of Design 6 word for word (2 of 2); `SOURCE_URL` equals the source URL; `https://` count in the joined `PRIVACY` text 1, and in the source text of `src/lib/privacy.ts` 1.
- G14 `app_config.test.ts`: `app.json` `expo.version` `1.0.0`, `ios.bundleIdentifier` and `android.package` `io.github.yoman321.sleepplanner`; `plugins` holds `expo-secure-store`; `extra.eas` and `updates.url` absent.

## Assumptions

- A1 (approved 2026-12-25): exact pins `expo` 58.1.5, `react` 19.3.0, `react-native` 0.88.2, `expo-secure-store` 58.0.4, `react-native-safe-area-context` 5.11.1; dev `typescript` 7.0.2, `@types/react` 19.3.4. No svg, chart, navigation or state library.
- A2 (approved 2026-12-25; becomes I1 in `docs/project.md`): the phone keeps its token only in the OS keychain/keystore via expo-secure-store (`WHEN_UNLOCKED_THIS_DEVICE_ONLY`), never AsyncStorage, files, a URL or a log; it stays across restarts; signing out deletes it. Round 2: the installed source shows that option is iOS only and Android keeps the value Keystore-encrypted in app storage, so I1 states each platform as it really works; the choice approved is unchanged.
- A3 (answered by the user 2026-12-25: "APK + iPhone web app"): other people get a free Android APK (for example on GitHub Releases); iPhone users use the web app from a link, since iPhone has no free install for others. Building and hosting the APK is a follow-up (BACKLOG), as is hosting the web app (public-api). This PR tests through Expo Go only, on the user's own phones.
- A4: every verify run needs Node 26 (Expo 58's `engines`), which also meets web's "Node 25+"; `docs/project.md` keeps web's line and says so on the new mobile line. On this server, which has no Node, verify runs in a Docker dev image (make, Go 1.25, Node 26, Python 3.14) built from a Dockerfile in the session scratch area, not a repo file. The mobile steps in `make` never skip when `mobile/node_modules` is missing: verify must not pass without mobile.
- A5, after install, before gates: `expo start --help` (port, localhost flags), `registerRootComponent`, `expo/metro-config`, Babel on `watchFolders` files, RN types plus `DOM` lib on web's `RequestInit`/`Response`.
- A6, after install and on the phone: RN 0.88 `URLSearchParams(obj).toString()` (`readUrls`); Hermes `formatToParts` with `timeZone` and `hourCycle: "h23"` (`time.ts`). A failure → Q5.
- A7: unset API URL → `http://127.0.0.1:8090` (matches `mobile-dev`).
- A8: bundle id and package `io.github.yoman321.sleepplanner`.
- A9: the source link is this repo's `origin` (`.git/config`), and the repo is public (checked by the main session with `gh`, 2026-12-25).

## Out of scope

To `BACKLOG.md`: move `message` and `greeting` into `web/src/lib`; Delete my account on the web page; Oura/Google connect from the phone (needs public callbacks; I2 would then name those pages); APK and store builds (EAS, GitHub Releases); push notifications; `make build` exporting the mobile bundle; the after-merge phone check.

## Open questions

- Q4 (decided by the main session 2026-12-25, nothing in this PR opens a port): the API is reached only through public-api's HTTPS URL (`EXPO_PUBLIC_API_URL`), or a local URL on the same device; `baseCheck` refuses plain HTTP off the device, so no security rule changes. Metro on this server stays on `127.0.0.1:8091`. The README lists the user's own options to reach Metro from a phone, each run by the user: Metro on the Mac on home Wi-Fi, an `ssh -L` forward bound to the Mac's LAN address, or Android over USB with `adb reverse`. The `ssh -L` option puts the dev bundler (not the API) on the user's Wi-Fi: the README marks it as the user's call, and the PR body flags it for their yes. Until the public URL exists, the phone app can show only its sign-in screen's error, the Privacy screen and the error for an unreachable gateway.
- For the PR body, not Stop-and-ask: verify now needs Node 26 everywhere, because `make` runs mobile (A4); web's "Node 25+" line is unchanged. The user's yes is asked there.
- Q5 (Stop and ask, only if A6 fails): a small `web/src/lib` change (`readUrls` query building, or `Intl` in `time.ts`). Beyond `deleteUser`, `web/` is off-limits.
- public-api also edits `README.md`, `docs/project.md`, `handoff.md`: this work touches only their mobile parts and two new invariants; merge order may need a rebase.

## Review round 1

Three plan-graders, one per lens, cross-checked. Findings copied as written; SAME AS and DISPUTE lines kept next to the finding they name.

### invariants

1. **Medium.** Design 4 (lint counts) and G8/G2, against A2/I1. I1 says the token lives only in the keychain with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`. No gate asserts that option is passed on the call. G8 only counts `setItemAsync(` = 1 in `src/secure.ts`. A call without the option still gives count 1. Design 3 also says `store.ts` "queues `setItemAsync`/`deleteItemAsync`". If that text is a literal call, the count is 2 and G8 fails. If it goes through a backend interface, say so. Fix: G8 also asserts that the line holding `setItemAsync(` in `secure.ts` contains `WHEN_UNLOCKED_THIS_DEVICE_ONLY`. State that `store.ts` calls only `backend.set/delete`, so the native call exists only in `secure.ts`.

2. **Medium.** Design 6 section 5 ("removes every row ... at once") and section 1, G13. `auth_emails` (`db/migrations/0007_email_auth.up.sql`) keeps the address in `email` with `user_id` null for a pending sign-up or a notice. Those rows are not removed with the user and live up to 24 h. Section 1 does not list the sign-in mail ledger. The invariant "Deleting a user deletes every row they own" holds, but the screen's claim is wider than it. G13 only checks that the words `every row` appear, so it cannot catch a false claim. Fix: change the line to "every row you own at once; a sign-in mail record with your address, if one is pending, goes within 24 hours". Add the mail record to section 1.

3. **Low.** Design 6 section 4/I2 against Design 1 ("Connect Oura / Google Calendar: `Linking.openURL(authorize_url)`"). I2 says the phone app "reaches only the gateway" and that its one outside URL is the source link. The app also opens Oura and Google URLs from the gateway, and `Linking.openURL` on the source link. The invariant as written is false the day connect works. Fix: word I2 as "no analytics, trackers or ads; the app sends data only to the gateway; it opens an outside page only on a tap (source link, Oura or Google authorize URL)". Adjust the Privacy cites to match.

4. **Low.** Design 6 cites "I1"/"I2" for sections 2, 4, 5, 6. G13 checks cites against `## Invariants`, so each cite is a phrase the same PR adds. The privacy claim "phone keeps only your sign-in" is then checked only against a rule written to match it. The phone also keeps the API user id (`USER_KEY`) and, in memory, the API base. Fix: say "your sign-in (token and user id)". Cite the code-checked facts (the G8 counts) in the PR body, not as invariant text.

SAME AS gates #2 (finding 1). 
SAME AS gates #5 (finding 4, the circular cites). Added fix from gates: G13 should list the exact I1 and I2 sentences and assert `docs/project.md` holds them.

5. **Low.** Design 4, `mobile/scripts/lint.ts` "imports `findings` from `web/scripts/lint.ts`". `findings` flags every URL not in `OK_HOSTS`, so the allowed source URL is flagged by the import. The plan must say the mobile lint filters that one finding by file and exact string, or G8's "privacy.ts 0" cannot pass. Also web's lint covers `web/src` only. Nothing checks that `web/src/lib` (imported by the phone) stays free of `sessionStorage`-only assumptions. This is acceptable, but say it is accepted.

6. **Low.** Design 1 "Connect Oura / Google Calendar" against Out of scope, seen via scope #1. This also bears on I2 (finding 3): a connect link opens outside hosts. If scope #1 is applied (connect dropped), finding 3 shrinks to the source link only.

DISPUTE scope #5: the user asked for the Privacy screen and Delete my account on 2026-12-25, so the screen is in scope. Cutting the claims check would drop the only guard against a false trust promise (see finding 2: "every row" is already wider than the schema). Keep a claim-to-code check. Shrinking to fewer sections is fine.
DISPUTE scope #6: the repo is public (checked by the coordinator), so the source link is live and A9's doubt is settled. Keep the link and the single lint exception. Change A9 to say public.
DISPUTE scope #8: the `ssh -L` forward exposes Metro (dev bundler), not the gateway API. The "API reachable beyond localhost" Stop-and-ask and the invariant concern the gateway. Docs only, run by the user. Low risk. Flag it in the PR body at most.

### gates

1. **High** — Design 4 / G8. `mobile/scripts/lint.ts` is in the walked set ("Walks `src`, `scripts`, `index.ts`, `app.json`") and holds the ban list (`AsyncStorage`, `innerHTML`, `calories`, ...) as literals. The same goes for `process.env` and `fetch(` counts. The gate "real tree 0 findings, counts `fetch(` 1, `process.env` 1, `setItemAsync(` 1" cannot pass as written, or it passes only by an unstated exclusion. Fix: say the walk skips `scripts/lint.ts` itself (or builds the ban words from fragments), and state which files each count covers.

2. **High** — A2/I1 has no real gate. G8 counts `setItemAsync(` (1) but nothing asserts `WHEN_UNLOCKED_THIS_DEVICE_ONLY` in `src/secure.ts`, or that `secure.ts` is the only `expo-secure-store` importer. G2 uses a fake backend, so `secure.ts` is never run. Design 4 says the lint checks the option, but G8 does not list it. Fix: add to G8 that `src/secure.ts` holds `keychainAccessible: ...WHEN_UNLOCKED_THIS_DEVICE_ONLY` on that same call (a sample without it gives 1 finding), and that no other file imports `expo-secure-store`.

3. **Medium** — G3. `mobileScreen(routeFor(s)) = s` for "all 9 web screens" is not well defined. `loading`, `onboarding`, `dashboard` and `settings` come from `hasToken`/`me`/settings, not from a route (`web/src/lib/screens.ts`). `mobileScreen` takes `(route, s)`. The test could pass trivially or be unwritable. "Demo on `#/settings` → dashboard" sits under `backRoute`, but it is a `mobileScreen` case. Fix: give a table of (state, route) → screen, with 9 rows plus the 4 privacy rows, and move the demo case to `mobileScreen`.

4. **Medium** — G6. `message` "= web's strings" cannot be read from `web/src/ui/*.tsx` under `node --test`: it is a `.tsx` that imports React, and the plan copies it. The expected values are not in the plan, so the gate has no oracle and would only test the copy against itself. Fix: write the literal expected strings in the gate, or have the gate read the web file's text and compare the string literals. Same for `OURA_WORDS` and `GCAL_WORDS`, which have no gate at all. `skyBody` "at 15 hours" in G5 also gives no `wake`/`bed` values.

5. **Medium** — G13. The cites check is circular. "Cites" are free phrases chosen by the author, and the check is only that each appears in the Invariants text. It does not check that a claim is backed. The cites `I1` and `I2` are not phrases, and those invariants are added in this PR, so the gate has no fixed text to hold them to. Fix: in the gate, list the exact I1 and I2 sentences, and assert `docs/project.md` holds them. Also check that section 2's text says `keychain` and section 6's says the source URL.

6. **Medium** — Missing gates for stated behavior. Nothing checks: the Settings delete button enabled only when `confirmDelete` is true, and the route going to `#/login` after delete. Nothing checks that Privacy is reachable from sign-in and Settings (only the demo bar is in G3). Nothing checks that demo users have no Settings and so no delete card (only `mobileLinks`). Logic for these sits in thin UI that no test reaches. Fix: put them in `lib` as pure functions (`deleteEnabled`, `afterDelete(result) → route`, `linksFor(screen)`) and gate them, or move each to Out of scope.

7. **Low** — G10 greps Makefile text for `mobile` and `8091`. It fails first, but it asserts shape, not that the recipe runs mobile's tests, tsc and lint. `AGENTS.md` says to assert on actual output. Fix: also assert the exact command strings (`node --test 'tests/*.test.ts'` under `cd mobile`, `tsc --noEmit -p .`, `node mobile/scripts/lint.ts`).

8. **Low** — Done when: the `expo export` check for `Can't reach the sleep planner right now` is a manual step, not a gate, and needs Node 26 (A4), which this server lacks. Fix: say who runs it and paste its output into the PR. Note also that Design 4 ends its counts line with "the G9 check", but those checks are G8.

10. **Medium** (from invariants #5) — G8 "source URL in `privacy.ts` 0". `findings` imported from `web/scripts/lint.ts` flags every URL not in `OK_HOSTS`, so the URL is flagged unless mobile's lint filters that one finding by file and exact string. The plan does not say so. Fix: state the filter in Design 4, and gate it (G8 already lists the three cases: keep them).

11. **Low** (from invariants #2) — G13 "text holds `every row`" cannot catch a false claim. `auth_emails` rows with a null `user_id` survive a delete (`db/migrations/0007_email_auth.up.sql`). Fix: when the text is reworded, gate the exact wording (the mail-record sentence) and not only `every row`.

SAME AS invariants #1: my #2.
SAME AS invariants #2 (in part): my #5.
SAME AS scope #3 (in part): my #4; the fix is to read web's strings in the gate.
SAME AS scope #7 (in part): my #7 says G10 is a shape check.

DISPUTE scope #5: the user asked for the Privacy screen and Delete my account on 2026-12-25, so six sections are not scope creep. The gate-side risk is only the circular `cites` check (my #5). Keep `cites`, make it check exact I1/I2 text.
DISPUTE scope #6: `yoman321/sleep_recommendation` is public (checked with gh), so the link is live. The lint exception and its G8 cases stay. Drop only A9's "if the repo is public" hedge.
DISPUTE scope #7 (G14 part): G14 passes only once `app.json` exists and fails first for missing behavior. It guards identity that A3 (answered) makes load-bearing for the APK. Keep it. Drop it only if A8 is changed to something else.

9. **Low** — G4: "plus web G3's wake/bed days" is not exact. Fix: name the wake/bed pairs, or the exported constant, they come from. G9: "files importing `createApi` ≥ 1" passes with one stray import. Add that no `mobile/src` file imports `fetch` calls outside `App.tsx` (already counted in G8, so refer to it).

### scope

1. HIGH. Design 1 (Connect Oura / Google Calendar via `Linking.openURL`, `AppState` re-read) vs "Out of scope" (Oura/Google connect from the phone). The plan builds and lists the same feature. It also cannot be tested before public-api. Fix: delete the Design 1 bullet and the `OURA_WORDS`/`GCAL_WORDS` copies. Onboarding and Settings show the connection state read-only, or the connect step is skipped on the phone with one line of text.

2. HIGH. Goal / "Done when" ends with a phone check (sign in, demo, dashboard times, Delete) that Q4 says cannot run until public-api's URL exists. The PR cannot meet its own Done. Fix: split Done into (a) what this PR proves (G1-G14, make targets, `expo export`, Expo Go showing the sign-in error screen and Privacy), and (b) the phone check as a post-merge step in `handoff.md` and `BACKLOG.md`.

3. MEDIUM. Design 1 `words.ts` copies `greeting`, `longDay`, `message`, `OURA_WORDS`, `GCAL_WORDS` from `web/src/ui/`. This is the drift that Goal 2 forbids, and G9 only checks `web/src/lib` exports. G6 pins only a few of the strings. Fix: keep to the strings the phone shows. Drop `OURA_WORDS`/`GCAL_WORDS` (see #1). Add to G6 a check that reads the web source for the copied `message` strings, as web's G8 does for `focus.ts`.

4. MEDIUM. Design 4 `setup` calls `mobile-setup`, and `test-unit`/`test-full`/`vet`/`lint` all run mobile. A4 says mobile needs Node 26 while web needs Node 25, and the server has no Node. Every existing verify run and `make setup` now depends on a second Node version and a ~1 GB `npm ci`. Fix: make this a stated assumption. Make the mobile steps skip with a clear message when `mobile/node_modules` is missing, or state in the plan that all verify runs need Node 26.

5. MEDIUM (reworded after cross-check). The user asked for the Privacy screen and Delete my account, so the screen itself is in scope. What is too big is the `cites` field and a G13 that parses `docs/project.md`. That check is circular (gates #5, invariants #4), and the text already overclaims (invariants #2: `auth_emails` rows outlive the delete). Fix: drop `cites` and the doc-parsing gate. Have G13 check literal expected phrases only. Fix the "every row" claim as invariants #2 says. The user reads the text before release.

6. LOW (was MEDIUM, lowered after cross-check). Source link (Design 6 section 6, A9, lint exception). The repo is public, so the link is not dead and my first premise was wrong. What remains: A9 still says "others can open it only if the repo is public". That is now a settled fact. Fix: state in A9 that the repo is public (checked with gh). Note that the one lint exception is the only outside URL, and that `findings` from web's lint flags it first (see invariants #5).

7. LOW. G10 (`make_config.test.ts`) and G14 (`app_config.test.ts`) grep the Makefile and `app.json` for strings. They guard config, not an invariant, and G14 asserts the A8 naming guess. Fix: drop G14. Keep G10 only if the Makefile wiring is an invariant. Otherwise the verify run covers it.

8. LOW. Q4 puts in the README an `ssh -L` forward bound to the Mac's LAN address. That is advice that makes a port reachable beyond localhost, which is on the Stop-and-ask list (security). It is docs only and run by the user. Fix: drop that option from the README, or flag it for the user's yes in the PR body.

10. MEDIUM (added after cross-check). SAME AS invariants #3 for the contradiction in my #1. I2 ("reaches only the gateway") is false once connect works. This is one more reason to cut connect from this PR: then I2 stays true as written.

11. LOW (added after cross-check). DISPUTE gates #6, in part: its fix adds new lib functions (`deleteEnabled`, `afterDelete`, `linksFor`) for UI flow. That grows scope. Keep only `deleteEnabled` and `afterDelete`, because the user asked for delete. Move "Privacy reachable from sign-in and Settings" to a manual Expo Go check. DISPUTE gates #7 in part: asserting exact command strings in G10 is more config-grepping. My #7 (drop G10 and G14) stands.

9. LOW. Design 1 lists `Icons.tsx`, `ZoneField` with a text-box fallback, `arcDots` and `colors.ts` with `MOBILE_PAIRS`, and `BackHandler` back-route logic. Together they rebuild web's whole visual layer (the sky arc, the themes) on the phone. Fix: ship the plain dashboard first (stats, plan, times) with the theme colours. Move the sky arc and G5 to BACKLOG unless the user asked for it.

## Decisions round 1

### invariants

1. **Applied.** Design 3: `store.ts` calls only `backend.set/delete`; Design 4 and G8: the `setItemAsync(` line in `secure.ts` must hold `WHEN_UNLOCKED_THIS_DEVICE_ONLY`, and `secure.ts` is the only `expo-secure-store` importer.
2. **Applied another way.** I checked the code. `Claim` at verify (`api/email_auth.go:296`) and `SetEmail` (`store/email_auth.go:178`) link every mail row of an account's address to that account, so they all cascade; rows with a null `user_id` belong only to addresses with no account. "Every row" was true. Still reworded to "every row linked to it, … your sign-in mail records included", the mail record added to section 1 with its real clean-up (older than 24 h, at the next sign-in mail sent: `store/email_auth.go:273`, not a timer), and G13 now pins every line word for word.
3. **Applied.** Connect is off the phone (scope #1), so I2 now reads "sends data only to the gateway … the one outside page it opens is the source link, on a tap".
4. **Applied.** Section 2 says "a token and your user id". I1 and I2 are written word for word in Design 6 and G13 asserts both sentences in `docs/project.md`. Cites of existing invariants stay; they are phrases from fixed text.
5. **Applied.** Design 4 states the filter (that one URL, that one file); G8 keeps its three cases. Not linting `web/src/lib` with the mobile bans is accepted and stated.
6. **Applied.** Same fix as scope #1.

### gates

1. **Applied.** The lint walk skips `scripts/` and `tests/`; Design 4 names the file each count covers.
2. **Applied.** As invariants #1, plus two G8 samples (a call without the option, an import elsewhere), each 1 finding.
3. **Applied.** G3 is now a 10-row (state, route) table plus 4 privacy rows; the demo case moved into it.
4. **Applied.** G6 reads `web/src/ui/common.tsx` and compares `message`'s 6 return literals; `OURA_WORDS`/`GCAL_WORDS` are dropped (scope #1). G5 names wake/bed pairs and 16 hours.
5. **Applied.** With invariants #4.
6. **Applied another way.** `confirmDelete` already drives the button (stated); added `afterDelete` (G12) and `privacyEntry` (G3, 5 cases). Demo has no Settings: already in G3 (`#/settings` → dashboard). No `linksFor`.
7. **Applied.** G10 asserts the exact command strings.
8. **Applied.** Done when: the session runs `expo export` in Node 26 (Docker on this server) and pastes the output in the PR. "the G9 check" now reads "the copy check (G9)".
10. **Applied.** Same as invariants #5.
11. **Applied.** G13 pins the exact mail-record and delete sentences.
9. **Applied.** G4 lists web G3's `DAYS` pairs; G9 asserts exactly 1 file calls `createApi(`.

### scope

1. **Applied.** The phone shows connection state only, with "Connect it on the web page."; no authorize URL opens; `OURA_WORDS`/`GCAL_WORDS` dropped. Connect from the phone stays in Out of scope.
2. **Applied.** Done when holds only what this PR's session runs; the phone check moved to "After merge" (`handoff.md`, `BACKLOG.md`).
3. **Applied.** Copies cut to `greeting` and `message`; G6 reads web's `message` source; BACKLOG moves both to lib.
4. **Applied another way.** A4: every verify run needs Node 26 (Docker `node:26-bookworm` here). No skip when `mobile/node_modules` is missing: a skip would let verify pass without mobile.
5. **Applied another way.** The disputes hold: the user asked for the screen, and a claim check is the guard. `cites` stay but are no longer circular (exact I1/I2 sentences in G13), and every line is pinned word for word.
6. **Applied.** A9: the repo is public (checked with `gh`).
7. **Rejected.** G10 is how Goal 4 ("checked by `make`") and the Metro localhost bind are proven; G14 guards that the APK identity (A3 answered) carries no EAS id or updates URL, i.e. no hosted service. Both fail first.
8. **Applied another way.** Q4 is decided by the main session and opens no port here. The `ssh -L` option exposes only the dev bundler, run by the user: the README marks it as their call and the PR body flags it.
10. **Applied.** Same as scope #1.
11. **Applied another way.** Delete helpers kept and gated; `privacyEntry` is one pure function, so it is gated rather than left to a manual check. Its dispute of gates #7 is rejected (see scope #7).
9. **Rejected.** The brief asks for the option E main screen, whose hero is the sky arc; `arcDots` reuses web's formula and G5 pins it. The themes are web's own `themeFor`, reused.

## Review round 2

Three fresh plan-graders on the changed parts, one per lens, cross-checked. Findings copied as written.

### invariants

Round 1 fixes checked: invariants #1 to #6 landed in Design 3, 4, 6 and G8/G13. The mail-record claim matches the code (`store/email_auth.go:273` clears at the next `Add`; `Claim` at `api/email_auth.go:296` and `SetEmail` at `store/email_auth.go:178` link rows). New findings below.

1. **Medium.** I1 (Design 6, A2), Privacy section 2, G8. I1 says the token is kept "through expo-secure-store with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`". In `mobile/node_modules/expo-secure-store/build/SecureStore.d.ts:79-86`, `keychainAccessible` is marked `@platform ios`. On Android it does nothing. A3 says the shared build is an Android APK. So I1 is false on the platform the plan ships to others, and G8 only proves the option is on the call, not that it has any effect there. The Android backup-exclusion rules come from the `expo-secure-store` config plugin (`plugin/build/withSecureStore.js:30-41`), and `app.json` (Design 7, G14) does not list it. Fix: reword I1 to "on iOS `WHEN_UNLOCKED_THIS_DEVICE_ONLY`; on Android the Keystore-backed store", and add `expo-secure-store` to `app.json` `plugins` with a G14 case. Keep the G8 option check. Section 2 "in its keychain" can stay.

2. **Low.** I2 and Design 1 ("`Linking.openURL` is used once"). I2 says the one outside page is the source link. Lint counts `fetch(`, `process.env`, `setItemAsync(` and importers, but not `openURL(`. A second `Linking.openURL(someVar)` passes the URL ban, because the URL is not a literal. Fix: add to Design 4 and G8 a count of `openURL(` = 1 over the walked files, in `src/ui/Privacy.tsx`, with a sample of 2 giving 1 finding.

3. **Low.** Privacy section 4. "With AI advice on, Claude gets only the morning summary lines" does not say AI advice is on unless turned off. The Invariants rule is `settings.ai_advice` "not missing or `true`", so a new user is on by default when the server runs `PLANNER=claude`. A reader of the screen can think it is off. Fix: add the line "AI advice is on unless you turn it off in Settings." pinned in G13. If the phone Settings has no such toggle, say "on the web page" instead.

5. **Medium.** (From gates #2, bears on I2.) The one-URL exception in `mobile/scripts/lint.ts` works on a finding that holds only the host, so it cannot tell the allowed source URL from `https://github.com/other`, or from a line holding both the allowed URL and a second outside URL. I2 ("the one outside page") is then only as strong as a filter that the plan does not define. Fix: the filter tests the source line, with the exact URL removed, and drops the finding only if no other outside URL remains; gate the two-URL line in G8 (as gates #2). SAME AS gates #2.

SAME AS gates #1 is not mine; no dispute. DISPUTE: none of the gates or scope findings is wrong on the code I read.

4. **Low.** Privacy section 5, "Signing out deletes your sign-in from this phone", against Design 3. Design 3 says `flush()` rejects if a write failed, and Design 5 handles that for delete only (`deleted_phone_kept`). For sign-out, the failed-flush path is not defined, so the claim and I1 ("signing out deletes it") can be false with no notice. Fix: say in Design 3 what sign-out shows when `flush()` rejects (a notice that the phone kept its sign-in, and the token was revoked on the server), and gate it in G2.

### gates

Round 1 gates fixes checked against the plan body: #1 (walk skips `scripts/` and `tests/`), #2 (G8 option line and sole importer), #3 (G3 table, 10 rows counted), #4 (G6 reads web `message`, 6 literals match `web/src/ui/common.tsx` lines 9, 11-14, 18), #5 (G13 pins I1/I2), #7 (G10 exact strings), #9 (G4 `DAYS` pairs match `web/tests/theme.test.ts:84`, G9 exactly 1 `createApi(` file) all landed. G13 line count is 20 (6+2+5+4+2+1). Day names in G6 are right. The findings below are new.

1. **Medium.** Design 4 / G8 "each banned sample 1 finding". Web's `findings` already flags `dangerouslySetInnerHTML` (`web/scripts/lint.ts:18`), and the plan adds it to mobile's ban list again. A sample gives 2 findings (web rule plus mobile rule), so the gate cannot pass as written. The same applies to any later overlap with web's four rules (`localStorage`, `document.cookie`, `console.`). Fix: drop `dangerouslySetInnerHTML` from mobile's added list, or say findings are de-duplicated per line and gate that.

2. **Medium.** Design 4 / G8, the URL filter. A web `Finding` is `{file, line, what}` and `what` holds only the host (`outside URL (github.com)`). The path is not in it. "`https://github.com/other` in privacy.ts → 1" is the same finding as the allowed URL, so a filter on the finding cannot tell them apart. The filter has to test the line's text, and the plan does not say so. A line holding the allowed URL plus a second outside URL would also be dropped. Fix: state that the filter drops a finding only when its source line, with the exact URL removed, yields no other outside-URL finding. Add a G8 case: privacy.ts line with the allowed URL and `https://evil.example` → 1.

3. **Medium.** G1. `baseCheck` guards the "plain HTTP off the device" rule with string rules and no `new URL`. The cases miss the usual string-rule bypasses: `http://localhost.evil.org:8090`, `http://127.0.0.1.evil.org`, `http://127.0.0.1@evil.org`, `https://` (empty host), `http://localhost` with no port, upper-case `HTTP://`. A prefix-match implementation passes all 8 listed rejects. Fix: add at least the first three, and `https://`, to the `ok:false` list (count 12 of 12).

4. **Medium.** G7. "7 stats" is never named, and only 2 values are asserted. The all-null case checks count and `—` but not which stat is which; efficiency and heart rate are the only formats pinned. Oura sleep numbers like duration, HRV, resting rate and readiness have no expected strings, so a wrong label or unit passes. Fix: list the 7 labels in the plan and give one non-null detail with the 7 expected strings (use `duration` and `n` from `web/src/lib/format.ts`).

5. **Low.** G3 / Design 1 `backRoute`. The text says privacy goes back "to where it came from", but G3 lists no privacy `backRoute` case, and `backRoute(route)` as listed has no origin argument. The behavior has no gate, and the signature may not carry it. Fix: give `backRoute` the origin (or the route stack) and add cases: privacy from login → `#/login`, privacy from settings → `#/settings`, privacy from a demo dashboard → `#/`.

6. **Low.** G4. `DAYS` is a non-exported const in a web test file, so G4 has to copy the six pairs. A change in web's G3 then does not reach mobile's G4. Fix: have G4 read `web/tests/theme.test.ts` for the `DAYS` line and compare, as G6 does for `message`, or state the copy is accepted.

7. **Low.** G6 `greeting`. Web's `greeting` (`web/src/ui/Dashboard.tsx:30`) is not exported and G6 reads only `message` from the web source, so the copied thresholds (5, 12, 18) can drift. The 4 listed times have no zone, though the function takes `(tz, now)`. Fix: give the zone in the cases, and add a read of the `h < 5 … h < 12 … h < 18` line, or say the 4 cases are the whole guard.

8. **Low.** G12. `afterDelete` notice is asserted only as "non-null". The plan says the notice names that the phone could not remove its sign-in. Fix: assert the exact notice string, or that it contains `sign-in`. Also nothing checks that the Settings button's `disabled` uses `confirmDelete` (thin UI, round 1 gates #6). Fix: a G8 count, `confirmDelete(` appears in `src/ui/Settings.tsx` once, or accept it in the plan.

10. **Low.** (from invariants #2) G8 has no count for `openURL(`, so I2's "one outside page" is unguarded: a second `Linking.openURL(v)` passes. SAME AS invariants #2. Fix: G8 counts `openURL(` = 1 (`src/ui/Privacy.tsx`), a 2-call sample gives 1 finding.

11. **Medium.** (from invariants #4) G2 covers a failing delete only for `flush()`, and G12 covers delete. Sign-out with a failed `flush()` has no defined result and no gate, yet Privacy says "Signing out deletes your sign-in from this phone" and I1 says signing out deletes it. Fix: define the sign-out notice on a rejected `flush()` and add a G2 case (logout, failing delete → notice, token already revoked server side).

12. **Low.** (from invariants #1) G14 would pass with `app.json` lacking the `expo-secure-store` plugin, which the Android backup rules need. Fix: add `plugins` containing `expo-secure-store` to G14, if the invariants finding is applied.

DISPUTE scope #1 (in part): the Node 26 and `test` skill gap is a docs and scope matter, not a gate. No gate change needed beyond G10, which already pins the Makefile wiring.

9. **Low.** G10. The `test-unit` and `test-full` recipes call `$(MOBILE_TEST)`, so the recipe text holds the variable, not `cd mobile && node --test …`. "recipes hold the string (via MOBILE_TEST)" is unclear on which text is read. Fix: say G10 asserts the `MOBILE_TEST :=` line plus `$(MOBILE_TEST)` in both recipes, as `WEB_TEST` is used (`Makefile:19`, `:77`, `:84`).

### scope

#### Review round 2, lens scope

Round 1 scope fixes checked in the plan body: #1 (connect cut, read-only state, `OURA_WORDS`/`GCAL_WORDS` gone), #2 (Done split, After merge), #3 (copies cut to `greeting` and `message`; G6 reads `web/src/ui/common.tsx`, whose `message` has exactly 6 string literals after `return `, so the gate is right), #6 (A9 says public) all landed. #4, #5, #7, #9 were rejected or applied another way with reasons; not reopened.

1. **Medium.** Design 4 and A4 ("never skip", `setup`, `test-unit`, `test-full`, `vet`, `lint` all run mobile). This makes every future verify run in the repo need Node 26 and a ~1 GB mobile install, for worker-only and web-only tasks too. The "Docs" bullet does not say to change `docs/project.md` Stack, which still reads "Node 25+" for the whole repo. The repo's own `test` skill (`.claude/skills/test/`) "brings the worker and web packages up to date" and runs `make build`, `vet`, `lint`, `test-full`. It would fail on a fresh checkout without `mobile-setup`. That file is not in the allowed list. The plan keeps this choice, so only the missing pieces are findings. Smallest fix: add to the Docs bullet "`docs/project.md` Stack and Commands: Node 26 for the repo, `mobile-setup`". Name the `test` skill: either ask the user to add `.claude/skills/test/` to the allowed files, or state in `handoff.md` that the skill needs `mobile-setup`.

2. **Low.** A1 pins `react-native-safe-area-context` 5.11.1. No Design section uses it (`App.tsx` names only `StatusBar`, and the screens are plain Views). The user approved it by name, so approval is settled; the open point is that the design never uses it. Smallest fix: name the screen or wrapper that uses it (for example `App.tsx` insets), or note it is kept for notch padding.

#### Cross-check

3. **Low.** SAME AS gates #4. Design 1 `stats.ts` says "last night's 7 stats" and never names them. Which fields show is a product choice a user would notice, and "only data that can change sleep" (G8 bans) is the only limit. Smallest fix: list the 7 stats in Design 1 (the same list gates #4 asks for).

4. **Low.** Adds to invariants #2 (the `openURL(` count): in scope, it is one more lint count and one sample, small. No dispute.

DISPUTE gates #8 (second half): a G8 count of `confirmDelete(` in `src/ui/Settings.tsx` asserts the shape of thin UI, not behavior, and grows the lint with a one-off rule. Accept it as an open item in the plan instead.

DISPUTE invariants #1 (the `app.json` plugin part only): keep the I1 rewording, but a `plugins` entry plus a new G14 case grows config tests that round 1 scope #7 already questioned. Adding the plugin line is fine; gate it only if G14 stays.

## Decisions round 2

### invariants

1. **Applied.** Checked: `keychainAccessible` is `@platform ios` (`SecureStore.d.ts:79-86`); Android encrypts with an `AndroidKeyStore` key into private `SharedPreferences` (`SecureStoreModule.kt:361-376`); the plugin sets the backup rules (`withSecureStore.js:28-42`). I1 now states each platform; Privacy section 2 says "keychain (iPhone) or keystore (Android)"; `app.json` gets `plugins: ["expo-secure-store"]`, gated in G14 (G14 stays, round 1 scope #7). The G8 option check stays. A2's approved choice is unchanged; only its wording is made true.
2. **Applied.** Design 4 and G8 count `openURL(` = 1 in `src/ui/Privacy.tsx`; a 2-call tree gives 1 finding.
3. **Applied.** Section 4 gains "AI advice is on unless you turn it off in Settings." The phone's Settings has the AI advice card (now listed in Design 1). G13 pins 21 lines.
5. **Applied.** As gates #2.
4. **Applied another way.** Sign-out is `signOut` in `account.ts` with a defined `"phone_kept"` result and exact notice (Design 3), gated in G12 next to `deleteAccount` rather than in G2, since G2 tests the store alone.

### gates

1. **Applied.** Checked `web/scripts/lint.ts:15-18`: web already bans `dangerouslySetInnerHTML`, so it is out of mobile's list; `WebView` and `react-native-webview` merged into one `/webview/i` rule; every mobile rule is a separate regex with no overlap, and G8 has one sample per rule (11 mobile, 4 web), each exactly 1 finding.
2. **Applied.** Checked: a web `Finding.what` holds only the host. The privacy.ts exception now works on the line text with the exact URL removed; G8 adds the two-URL line → 1.
3. **Applied.** `baseCheck` uses anchored whole-string patterns; G1 rejects 13 of 13, with `http://localhost.evil.org:8090`, `http://127.0.0.1.evil.org`, `http://127.0.0.1@evil.org`, `https://`, `HTTP://127.0.0.1:8090`; `http://localhost` (no port) is accepted, 6 of 6.
4. **Applied.** Design 1 lists the 7 stats as web's `NightDetails` shows them; G7 pins labels and one full non-null detail, using `duration`/`num` outputs from `web/src/lib/format.ts`.
5. **Applied.** `backRoute(route, from)`; G3 adds privacy from `#/login`, `#/settings`, `#/`.
6. **Applied.** G4 parses the `DAYS` line from `web/tests/theme.test.ts` (fails if fewer than 6 pairs).
7. **Applied.** G6 parses web's `greeting` line for its 3 bounds and 4 words, with zone `America/New_York`, 6 cases around the bounds.
8. **Applied in part.** The `afterDelete` notice is now an exact sentence, asserted. **Rejected** the `confirmDelete(` count in `Settings.tsx` (scope's dispute holds): it asserts thin-UI shape; the after-merge phone check covers the button.
10. **Applied.** As invariants #2.
11. **Applied another way.** As invariants #4: `signOut`/`afterSignOut` in G12.
12. **Applied.** G14 checks `plugins` holds `expo-secure-store`.
9. **Applied.** G10 asserts the `MOBILE_TEST :=` line and `$(MOBILE_TEST)` in both recipes, as `WEB_TEST` is used (`Makefile:19`, `:77`, `:84`).

### scope

1. **Applied.** `docs/project.md` Stack's web line becomes "Node 26+" for the repo, Commands gain `mobile-setup`/`mobile-dev`; `.claude/skills/test/SKILL.md` (this repo's own, owned by no other session, allowed by the main session) gains a "Mobile packages" step like its web one; `docs/gotchas.md` gets the Docker dev image line. A4 records the environment.
2. **Applied.** `App.tsx` uses `SafeAreaProvider`, each screen root a `SafeAreaView` (exports checked in the installed `lib/typescript/src/`).
3. **Applied.** As gates #4.
4. **Applied.** As invariants #2.
DISPUTE gates #8: upheld (see gates #8).
DISPUTE invariants #1 (plugin gate): rejected, since G14 stays (round 1 scope #7); the plugin entry is gated.

## Review round 3

Three fresh plan-graders on the round 2 changes, one per lens, cross-checked. Findings copied as written.

### invariants

Round 2 invariants fixes checked in the plan body: #1 (I1 per platform, `plugins` in Design 7 and G14; matches `SecureStore.d.ts:79-86` and `withSecureStore.js:28-42`), #2 (`openURL(` count), #3 (AI advice line), #4 (`signOut`, `"phone_kept"`, G12), #5 (line-text URL filter, two-URL case in G8) all landed and are right.

1. **Medium.** Design 1 (source link on Privacy), Design 4 (URL exception), Design 6 section 6, G8, G13. The plan never says where `Privacy.tsx` gets the URL it passes to `Linking.openURL`. The URL exists as text in a line of `PRIVACY` ("The app's source code: https://..."). The one exception is for `src/lib/privacy.ts` only, and G8 requires the same URL in any other file to give 1 finding. So a literal in `Privacy.tsx` fails `make lint`, and cutting it out of the line text is not described. A builder will hit this, or break the word-for-word G13 line, or the `https://` count of 1. I2 ("the one outside page it opens is the source link") then rests on an undefined path. Fix: say `privacy.ts` exports `SOURCE_URL` (the one literal, the exempt line), the section 6 line is built as `"The app's source code: " + SOURCE_URL`, and `Privacy.tsx` calls `Linking.openURL(SOURCE_URL)`. G13 compares the joined line and counts `https://` in `privacy.ts` as 1.

2. SAME AS gates #1 (raised there as Medium; keep Medium). **Low.** Design 4, count "files importing `expo-secure-store` 1 (`src/secure.ts`)". The walk includes `app.json`, whose `plugins` holds the string `expo-secure-store` (Design 7), and Design 3 says `store.ts` "never names" it (a comment would match). A plain substring count gives 2 on the real tree, and G8 "real tree 0" fails. Fix: define the count as an import statement (`from "expo-secure-store"` or `require`) over `.ts`/`.tsx`, not `app.json`; add an `app.json` plugins sample to G8 giving 0.

3. **Low.** I1 and Privacy section 5 ("signing out deletes it", "stays across restarts") against Design 3. `store.ts` queues writes and only `flush()` reports a failed one. At login (`keep` writes token and user) nothing calls `flush()`, so a failed `set` leaves the token only in memory and the app signs the person out at the next start, silently. A 401 clear with a failed delete also has no notice. Smallest fix: state in Design 3 that `App.tsx` awaits `flush()` after login, verify, reset and demo start, and shows `message` text on rejection; or soften I1 to "signing out or deleting the account deletes it, and says so when the phone cannot".

#### Cross-check

4. **Low.** (from gates #3) The URL filter removes the exact source string, so `https://github.com/yoman321/sleep_recommendation/issues` or `...-evil` leaves plain text and passes. That is a second outside page past I2's "the one outside page". Fix as gates #3: remove only when followed by a non-URL character; add a G8 case. SAME AS gates #3.

SAME AS gates #1 is my #2 (above).

DISPUTE scope #2 (in part): the field-name bans (`energy_kcal`, `avg_heart_rate`, `calories`) are the only guard for the invariant "only data that can change sleep" on the phone screens; keep them. The `hour12`, `h12` and `toLocale*` bans guard the 24-hour rule; the cut is arguable, not an invariant break.

No view on scope #1 (Node 26 is a Stack line, not an invariant) or scope #3.

### gates

#### Review round 3, lens gates

Round 2 gates fixes checked in the plan body and against code: #1 (web bans `dangerouslySetInnerHTML` at `web/scripts/lint.ts:18`, mobile list has 11 non-overlapping rules), #2 (line-text filter), #3 (G1 13 rejects counted), #4 (G7 expected strings match `duration`/`num` in `web/src/lib/format.ts` and the labels at `Dashboard.tsx:423-426`), #5, #6 (`DAYS` at `web/tests/theme.test.ts:84`, 6 pairs), #7 (`greeting` at `Dashboard.tsx:32`), #8, #9, #12 all landed. G3 has 10 rows, G13 has 21 lines (6+2+5+5+2+1), G13 cites exist in `docs/project.md` Invariants. New findings:

1. **Medium.** Design 4 / G8 "files importing `expo-secure-store` 1". The walk includes `app.json` (Design 4 walks `src`, `index.ts`, `app.json`), and Design 7 puts `"expo-secure-store"` in its `plugins`. A count on the bare string gives 2 on the real tree, so "real tree 0" cannot pass. Only a pattern on an import (`from "expo-secure-store"`) avoids it, and the plan does not say which. Fix: state the pattern is an import statement (`from "expo-secure-store"` or `require(...)`), and add a G8 sample: `app.json` holding the plugin counts 0.

2. **Low.** Design 4 / G8 count rules. Counts of `process.env`, `fetch(`, `openURL(`, `setItemAsync(` run on raw text, comments included, so a "why" comment in `config.ts` or `Privacy.tsx` that names them gives 2 and fails the real tree. Also `src/node-shims.d.ts` "as web's" declares `process` with no `env` (`web/src/node-shims.d.ts:10-14`), so `config.ts` will not typecheck until `env` is added; that is fine if it is added as a property, but it must not be written as `process.env` text. Fix: say the counts skip comment lines, or that the files hold no such word in comments; say the shim declares `env` without the literal.

SAME AS invariants #2 (my #1).

4. **Medium.** (From invariants #1.) G8 gives the source URL in any file but `privacy.ts` 1 finding, and G13 pins the section 6 line word for word with 1 `https://`. The plan never says where `Privacy.tsx` gets the URL for `openURL`, so the builder cannot satisfy G8, G13 and the `openURL(` count together. Fix: `privacy.ts` exports `SOURCE_URL`; G13 compares the joined line; `Privacy.tsx` uses the constant; G8 asserts `Privacy.tsx` holds no `https://` (real tree 0).

5. **Low.** (From invariants #3.) No gate shows login or verify awaits `flush()`, so a failed token write is silent. Accept as an after-merge phone check, or fix as invariants #3 says; no new gate needed.

DISPUTE scope #2: G8's added rules each fail first and cost one regex plus one sample; the field-name bans are what G8 and "only data that can change sleep" rest on. Keep.
SAME AS scope #1 is not mine; no dispute.

3. **Low.** G8 URL filter. Removing the exact string `https://github.com/yoman321/sleep_recommendation` from a line leaves a suffix, so `https://github.com/yoman321/sleep_recommendation-evil` or `.../sleep_recommendation/issues` becomes plain text and yields 0 findings. The listed cases (other URL, two-URL line) do not catch it. Fix: remove the URL only when followed by a non-URL character (`["'\s]` or end), and add one G8 case: the source URL plus `/issues` in privacy.ts gives 1.

### scope

#### Review round 3, lens scope

Round 2 scope fixes checked in the plan body: #1 (Node 26 in Stack, `mobile-setup`/`mobile-dev` in Commands, `test` skill step, gotchas line), #2 (`SafeAreaProvider` and `SafeAreaView` in `App.tsx`), #3 (7 stats listed in `stats.ts`), #4 (`openURL(` count) all landed. G13 line count is 21 (6+2+5+5+2+1), as stated.

1. **Medium.** Design 4 Docs bullet and A4: Stack's web line "Node 25+" becomes "Node 26+" "for the whole repo". The allowed edit to `docs/project.md` is its mobile parts only. This line also fixes every web, worker and Go task to a Node 26 Docker image. No user decision covers that. Smallest fix: keep web's "Node 25+" and add to the new mobile line "Node 26+ (Expo 58 `engines`)". Say in the PR body that verify now needs Node 26 because `make` runs mobile, for the user's yes.

2. **Low.** Design 4 lint: 11 added regexes (`hour12`, `h12`, `energy_kcal`, `avg_heart_rate`, `calories`, `XMLHttpRequest`, and others) plus 5 counts, and G8 holds about 25 cases. The task needs the token, storage, outside-URL and one-URL-opened rules. Smallest fix: keep `AsyncStorage`, `/webview/`, `sessionStorage`, the 5 counts and the URL filter. Move the field-name and `toLocale`/`hour12` bans to BACKLOG, since web's own tests already guard the shared lib.

4. **Low.** Cross-check, added: invariants #1, #2 and gates #1, #2, #3 show the lint rules need more patching (import pattern, comment skipping, URL suffix, `SOURCE_URL`). That backs finding 2: a smaller lint has fewer such holes. Smallest fix is as finding 2.

SAME AS invariants #2 and gates #1 (the `expo-secure-store` count meets `app.json`): they are right, and the fix is theirs.
DISPUTE invariants #3: a `flush()` after login, verify, reset and demo start adds new App flow and tests. Accept the silent re-sign-in as an open item, or soften I1 as it says; do not add code.

3. **Low.** Design 1 `colors.ts` `MOBILE_PAIRS` with G4 at every 15 minutes in 3 looks, plus `arcDots` and G5. Kept by decision (round 1 scope #9), but it is the largest piece with no user ask. Smallest fix: if the first build runs over, ship `palette` only and move `arcDots`/G5 to BACKLOG. No change needed now.

## Decisions round 3

### invariants

1. **Applied.** `privacy.ts` exports `SOURCE_URL`, its one literal; section 6's line is `"The app's source code: " + SOURCE_URL`; `Privacy.tsx` calls `Linking.openURL(SOURCE_URL)` and holds no `https://`. G13 checks `SOURCE_URL`, 1 `https://` in the joined text and in `privacy.ts`'s source; G8 gives a `Privacy.tsx` with the URL 1 finding.
2. **Applied.** As gates #1.
3. **Applied.** `saveSignIn(store)` after every token-keeping call, with an exact notice on a failed write, and `onLoggedOut` flushes and shows the `"phone_kept"` sentence on failure (Design 3). One G12 case pair. I1 stays as worded: the failure is now never silent.
4. **Applied.** As gates #3.
DISPUTE scope #2: upheld (see scope #2).

### gates

1. **Applied.** The importer count matches only `from "expo-secure-store"` or `require("expo-secure-store")` in `.ts`/`.tsx`; G8 adds an `app.json` plugins sample counting 0.
2. **Applied.** Counts skip comment lines; G8 adds a comment line naming `fetch(` that adds 0. The shim declares `env` as a property, never the text `process.env`.
4. **Applied.** As invariants #1.
5. **Applied.** As invariants #3.
3. **Applied.** The exception removes the source URL only when followed by the line's end or a non-URL character; G8 adds `/issues` and `-evil` cases, each 1.
DISPUTE scope #2: upheld.

### scope

1. **Applied.** Web's "Node 25+" line stays; the new mobile Stack line says Node 26+ and that `make` verify needs it. Flagged in the PR body for the user's yes (Open questions); a Stack fact, not an invariant, so not Stop-and-ask.
2. **Rejected.** The field-name bans are the only check of "only data that can change sleep" on the phone, and `toLocale*`/`hour12`/`h12` guard the 24-hour rule; each is one regex and one sample that fails first. The invariants and gates lenses both dispute this cut.
4. **Rejected.** Same reason as scope #2; the holes found this round are fixed above.
3. **Rejected.** No conditional scope in a frozen plan: `arcDots` and G5 stay, as decided in round 1 (scope #9).
DISPUTE invariants #3: rejected. The fix is one awaited call, one small function and one gate pair, and it makes I1's promise hold.

Round 3 is the last. Nothing high or medium is left open; Q5 is conditional on A6 and blocks nothing now. Status set to frozen.

## Build notes

Choices made while building, after the freeze. The first is a plan defect, fixed and sent to the build review to grade (`AGENTS.md`: "the fix is graded again and logged"). The rest settle details the plan left open.

1. **Plan defect: the I1 cite.** Design 6 cites I1 by its full sentence. That sentence holds the word `AsyncStorage`, which Design 4's lint refuses in any file under `mobile/src`. So `src/lib/privacy.ts` cites I1 by its two parts that back the lines (`I1_WHERE`: up to "an Android Keystore key"; `I1_DELETE`: "It stays across restarts; signing out or deleting the account deletes it"). G13 still checks each cite is in `docs/project.md` `## Invariants` word for word, and still checks I1 and I2 there whole. The lint rule is not relaxed.
2. **`backRoute(screen, from)`** takes the screen name from `mobileScreen`, not the route. Screens like onboarding and dashboard have no route of their own; G3's cases are unchanged.
3. **Privacy headings** are stored without the trailing period Design 6 prints in bold (`"Where"`, not `"Where."`). The 21 lines are word for word.
4. **G4** also asserts `MOBILE_PAIRS.length >= 1`, so an empty list cannot pass "every pair is in `TEXT_PAIRS`".
5. **G5** also asserts `arcDots(4)` has 5 dots, so the count is n + 1 at a second size, not only at 10.
6. **G9's first test** ("no mobile declaration is named like a web lib export") passed before the work existed. It is a guard: with no code, there is nothing to clash. Its pair, "exactly one file calls `createApi(`", failed red as it should. Kept as is.
7. **`Button` gets `selected`.** Settings' Look buttons set `accessibilityState.selected`, so a screen reader says which look is on. No colour change.
8. **Dashboard, things a plain View cannot draw:** no stars on the dark sky (decoration), the moon is a `☾` glyph, the in-bed chip is an outline so its words stay on `#4338CA`, and the your-nights reason pill uses `chipStrong` on `chipBg` (a `MOBILE_PAIRS` pair) in place of web's `chipHiInk`/`chipHiBg`. With no timeline, the step list shows open under a plain label. A return to the front re-reads the four reads (`active`), but does not start a new Oura refresh: `oneRefresh` runs once per sign-in, as web.
9. **`metro.config.cjs`, not `.js`.** The config is CommonJS (`require`), and `package.json` sets `"type": "module"`, so a `.js` file would be read as ESM and fail. Metro's `loadConfig` reads either kind (`metro-config/src/loadConfig.js:333,343`).
10. **Build review round 1 fixes** (`plans/mobile-app.impl-review.md`): the lint counts each pinned name, not only `name(`, so an alias is a second hit; `openURL` must have `SOURCE_URL` on its line; a dynamic `import("expo-secure-store")` counts as an importer; `globalThis` is banned and `Linking` is allowed only in `src/ui/Privacy.tsx`. New test `mobile/tests/lint_dodge.test.ts` (fails 2 of 3 on the old lint). The sign-up password leaves App state when the route leaves Verify or Reset. The frozen gates are unchanged.
