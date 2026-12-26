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

**Done when** (all run by this PR's session, under Node 26, A4): G1–G14 seen failing first, then pass; `make test-full`, `vet`, `lint`, `build` exit 0 with mobile in them; `expo export` for android and ios holds `Can't reach the sleep planner right now` (from `web/src/lib/api.ts`), its output pasted in the PR.

**After merge** (the user, written to `handoff.md` and `BACKLOG.md`, not part of Done): on a phone in Expo Go, once public-api's URL exists: sign in, the demo, dashboard times match the web page's, Privacy opens from sign-in and Settings, Delete my account ends on sign-in.

## Design

### 1. App (`mobile/`)

- `package.json` (A1), `package-lock.json`, `app.json` (Design 7), `index.ts` (`registerRootComponent`), `tsconfig.json`, `metro.config.js`, `.gitignore` (`node_modules`, `.expo`, `dist`), `src/node-shims.d.ts` (as web's).
- `src/ui/`: `App.tsx`, `Auth.tsx`, `Dashboard.tsx`, `Onboarding.tsx`, `Settings.tsx`, `Privacy.tsx`, `common.tsx` (`Field`, `Notice`, `Button`, `Fold` for `<details>`, `ZoneField`, `useSubmit`, `useLoad`, `useNow`), `Icons.tsx` (Views/Text). Thin: they place what lib returns.
- `src/lib/` (no React or native import, so `node --test` runs it):
  - `config.ts` `baseCheck(v)`: unset → `http://127.0.0.1:8090`; `https://<host>[:port]` ok; `http://` only for `localhost`, `127.0.0.1`, `[::1]`; a path, query, user or other scheme → `{ok:false, message}`. String rules, no `new URL` (RN's lacks getters). Only `src/config.ts` reads `process.env.EXPO_PUBLIC_API_URL`; a bad value shows an error screen.
  - `routes.ts`: the route is a state value holding web's hash strings, so `chooseScreen` is reused. `mobileScreen(route, s)`: `"#/privacy"` → `privacy` in any state, else `chooseScreen`. `backRoute` (Android `BackHandler`; privacy goes back to where it came from). `mobileLinks(me)`: `topLinks(me)`, plus `privacy` before `leave_demo` for a demo user. `privacyEntry(screen, me)`: whether a screen shows the Privacy link (login, settings, a demo user's dashboard).
  - `colors.ts`: `palette(vars)` strips `--t-` from `themeFor(...).vars`; `MOBILE_PAIRS`, the fg/bg pairs the screens use; `arcDots(n)` on web's sky curve (`top = 132 − 440·t(1−t)`, as `skyBody`).
  - `words.ts`: `greeting`, `longDay` (fixed English names, no `toLocale*`), `message`, `zoneOk`. `greeting` and `message` are copied from `web/src/ui/` (not lib); G6 reads web's `message` source so the copy cannot drift (BACKLOG: move both to lib).
  - `stats.ts` `nightStats(detail)`: last night's 7 stats, `DASH` for null.
  - `store.ts` (Design 3), `account.ts` (Design 5), `privacy.ts` (Design 6).
- `App.tsx`: `createApi({ base, fetch: (u, i) => fetch(u, i), storage, onLoggedOut })`; colours from `themeFor` each minute and on `AppState` `active`; `StatusBar` from `theme.scheme`; times via `clock` in the person's zone.
- Zone field: Hermes may lack `Intl.supportedValuesOf`: the phone's zone plus a text box checked by `zoneOk`.
- Oura and Google Calendar: the phone shows connection state only (`api.connections`, `isConnected`), with one line: "Connect it on the web page." The onboarding ring step shows the same, with Next / Skip for now. No authorize URL is opened from the phone (Out of scope).
- `Linking.openURL` is used once: the source link on the Privacy screen, on a tap.
- `metro.config.js`: `expo/metro-config` default plus `watchFolders: [../web/src/lib]`; Metro tries the exact file name first, so `./api.ts` imports resolve.

### 2. Reuse, not copy

Relative imports (`../../../web/src/lib/api.ts`); web's lib imports nothing outside itself. G9 refuses a mobile declaration named like a web lib export.

### 3. Token store

`store.ts` `loadStore(backend)`, `backend` being `{ get(k), set(k, v), delete(k) }` (all async): reads `TOKEN_KEY`, `USER_KEY` once, then is the sync `KeyValueStore` `createApi` needs. Writes change memory, then queue `backend.set`/`backend.delete` in order. `store.ts` never names expo-secure-store; the native calls exist only in `src/secure.ts`. `flush()` waits and rejects if a write failed. `src/secure.ts` (native only) binds expo-secure-store with `keychainAccessible: WHEN_UNLOCKED_THIS_DEVICE_ONLY`. Screen is `loading` until the store loads. Sign out: `api.logout()`, then `flush()`.

### 4. Checks in make

- `mobile/scripts/lint.ts`: runs `findings` from `web/scripts/lint.ts`, then drops exactly one kind of finding: the outside-URL finding for exactly `https://github.com/yoman321/sleep_recommendation` in `src/lib/privacy.ts`. It adds bans: `AsyncStorage`, `WebView`, `react-native-webview`, `innerHTML`, `dangerouslySetInnerHTML`, `sessionStorage`, `toLocaleTimeString`, `toLocaleDateString`, `hour12`, `h12`, `XMLHttpRequest`, `energy_kcal`, `avg_heart_rate`, `calories`. Counts over the walked files: `fetch(` 1 (`src/ui/App.tsx`), `process.env` 1 (`src/config.ts`), `setItemAsync(` 1 (`src/secure.ts`, on a line holding `WHEN_UNLOCKED_THIS_DEVICE_ONLY`), files importing `expo-secure-store` 1 (`src/secure.ts`); and the copy check (G9). It walks `src`, `index.ts`, `app.json`; not `scripts/` (the ban list lives there) nor `tests/` (they hold banned samples). `web/src/lib` is linted by web's own lint only; the mobile bans do not apply to it (accepted: it imports nothing and touches no storage).
- `Makefile`: `MOBILE_TEST := cd mobile && node --test 'tests/*.test.ts'` in `test-unit`, `test-full`; `cd mobile && node_modules/.bin/tsc --noEmit -p .` in `vet`; `@node mobile/scripts/lint.ts` in `lint`; `mobile-setup` (`npm ci`); `mobile-dev` (Metro on `127.0.0.1:8091`; gateway via `HTTP_ADDR=127.0.0.1:8090 make run`, 8080 here is the LLM); `setup` calls `mobile-setup`.
- Docs, mobile parts only: `README.md`; `docs/project.md` (commands, Stack, Style, invariants I1 and I2 below); `docs/architecture.md` (new "Phone app" part, and `deleteUser`); `BACKLOG.md`; `handoff.md`.

### 5. Delete my account

- `web/src/lib/api.ts` (approved 2026-12-25; the only `web/` change, web's UI does not use it yet): `Api.deleteUser(me: User): Promise<void>` = `call("DELETE", base + "/v1/users/" + encodeURIComponent(me.id), { token: true })`, then `clear()`, as `logout` clears. An error throws before `clear()`, so the token stays (a 401 already clears in `call`). The route exists: `DELETE /v1/users/{userID}` (`server.go:322`, owner checked, 204, rows go by `ON DELETE CASCADE`).
- `account.ts`: `confirmDelete(typed)` true only for `DELETE` after trim, case kept; the button's `disabled` is `!confirmDelete(typed)`. `deleteAccount(api, me, store)`: `deleteUser`, then `flush()`; returns `"deleted"` or `"deleted_phone_kept"` (flush failed; the token no longer works anyway); a delete error throws, the person stays signed in and sees `message(e)`. `afterDelete(result)`: `{ route: "#/login", notice }`, the notice saying the phone could not remove its sign-in only for `"deleted_phone_kept"`.
- Settings card "Delete my account" (normal users only; demo users have no Settings): what goes, a text box, the button.

### 6. Privacy screen

`privacy.ts` `PRIVACY: { heading, lines: string[], cites: string[] }[]`, plain text, six sections; `Privacy.tsx` only shows it. Each `cites` entry is a phrase copied word for word from `docs/project.md` `## Invariants`; I1 and I2 are cited by their full sentences below, which G13 holds fixed. The lines, word for word (G13):

1. **What is kept.** "Your email address, and your password only as a salted PBKDF2 hash." "Your name, time zone, sleep need, morning prep time and settings." "From Oura: your sleep, readiness, activity and workouts, and Oura's answers as they were received." "From Google Calendar: only the start and end of busy times, never the title, people or place." "Your own logs, your nights and your plans." "A record of each sign-in mail sent to you, cleared once it is older than 24 hours, the next time the server sends a sign-in mail." Cites: `busy_blocks` hold start, end and `tz` only; Passwords are stored only as PBKDF2-HMAC-SHA256; `raw_payloads` is append-only. (Mail record: `auth_emails`, cleared lazily in `store/email_auth.go:273`.)
2. **Where.** "Everything above is kept in one database on the server that runs this app, not on your phone." "Your phone keeps only your sign-in (a token and your user id), in its keychain." Cites: I1.
3. **Who can see it.** "The app shows your data only to someone signed in as you." "Your Oura and Google keys are stored only encrypted and are never shown." "Server logs never hold your data: only the kind of request, its status and how long it took." "Sign-in codes reach you by email, through the server's mail service." "Whoever runs the server can read its database." Cites: needs a Bearer token; OAuth tokens are stored only AES-GCM encrypted; Request logs hold method, route pattern, status and duration.
4. **What is never sent.** "The app has no trackers, analytics or ads." "With AI advice on, Claude (Anthropic) gets only the morning summary lines, never a table of your nights." "With AI advice off, nothing is sent to Claude." "A demo account is never sent to Claude." Cites: I2; is never sent to a model; never a per-night table; A demo user is never sent to a model.
5. **Delete everything.** "Settings, then Delete my account, removes your account and every row linked to it at once, Oura's raw answers and your sign-in mail records included." "Signing out deletes your sign-in from this phone." Cites: Deleting a user deletes every row they own, `raw_payloads` included; I1. (Every mail record of an account's address is linked to it: `Claim` at verify, `api/email_auth.go:296`; `SetEmail`, `store/email_auth.go:178`; so all cascade. Unlinked records exist only for addresses with no account.)
6. **Source code.** "The app's source code: https://github.com/yoman321/sleep_recommendation" Cites: I2.

New invariants, added to `docs/project.md` `## Invariants` in this PR, word for word:

- **I1**: "The phone app keeps its token and user id only in the OS keychain or keystore, through expo-secure-store with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`: never AsyncStorage, a file, a URL or a log. It stays across restarts; signing out or deleting the account deletes it (`plans/mobile-app.md`)."
- **I2**: "The phone app sends data only to the gateway: no analytics, trackers or ads. The one outside page it opens is the source link, on a tap (`mobile/scripts/lint.ts`)."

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
- G3 `routes.test.ts`, `mobileScreen(route, state)` table (10 rows): no token with `""`, `#/signup`, `#/verify`, `#/forgot`, `#/reset` → login, signup, verify, forgot, reset; token, `me` null → loading; `onboarding_step` `sleep` → onboarding; done, `""` → dashboard; done, `#/settings` → settings; demo done, `#/settings` → dashboard. `#/privacy` → privacy for no token, loading, demo, normal (4 of 4). `backRoute`: signup, forgot → `#/login`; verify → `#/signup`; reset → `#/forgot`; settings → `#/`; dashboard, login → null. `mobileLinks`: normal `[today, settings]`, demo `[today, privacy, leave_demo]`. `privacyEntry`: login true, settings true, normal dashboard false, demo dashboard true, onboarding false.
- G4 `colors.test.ts`: `palette` key count = `themeVars` count, each `#RRGGBB`; `MOBILE_PAIRS` not in `TEXT_PAIRS`: 0; each ≥ 4.5:1 in 3 looks at every 15 minutes for wake/bed `[6.75, 22.75]`, `[5, 21]`, `[9.5, 1.5]`, `[7.5, 20.5]`, `[5.5, 0.5]`, `[14, 6]` (web G3's `DAYS`), and at every minute for `[6.75, 22.75]`.
- G5 `arc.test.ts`: `arcDots(10)` has 11; dot 0 `{0,132}`, dot 5 `{50,22}`, dot 10 `{100,132}`; for wake/bed `[6.75, 22.75]` and `[9.5, 1.5]`, `skyBody` at h = 0, 1.5, …, 22.5 (16 hours) is on the curve within 0.01.
- G6 `words.test.ts`: `greeting` 04:59, 05:00, 12:00, 18:00 → `Good night`, `Good morning`, `Good afternoon`, `Good evening`; `longDay("2026-12-25")` = `Friday, December 25`, `longDay("2027-02-28")` = `Sunday, February 28`; the gate reads `web/src/ui/common.tsx`, takes the 6 string literals after `return ` in `message`, and asserts mobile's `message` gives exactly those 6 for `rate_limited`, Oura, Google Calendar, demo and email `not_configured`, and a non-`ApiError`; a lowercase `ApiError` message comes back capitalised; `zoneOk` `Europe/Paris` true, `Mars/Base` and `""` false.
- G7 `stats.test.ts`: all-null → 7 values, all `—`; efficiency 0 → `0%`; lowest heart rate 48 → `48 bpm`.
- G8 `lint.test.ts`: each banned sample 1 finding; the source URL in `src/lib/privacy.ts` 0, in another file 1, `https://github.com/other` in privacy.ts 1; a `setItemAsync(` sample in `secure.ts` without `WHEN_UNLOCKED_THIS_DEVICE_ONLY` 1; an `expo-secure-store` import in another file 1; real tree 0; counts `fetch(` 1, `process.env` 1, `setItemAsync(` 1, `expo-secure-store` importers 1.
- G9 `nocopy.test.ts`: web lib exports N > 0; mobile declarations with those names 0; files calling `createApi(` exactly 1 (`src/ui/App.tsx`), and it imports it from `web/src/lib/api.ts`.
- G10 `make_config.test.ts`: the `test-unit` and `test-full` recipes hold `cd mobile && node --test 'tests/*.test.ts'` (via `MOBILE_TEST`); `vet` holds `cd mobile && node_modules/.bin/tsc --noEmit -p .`; `lint` holds `node mobile/scripts/lint.ts`; `mobile-dev` holds `8091` and binds localhost.
- G11 `delete_user.test.ts`, fake fetch and store: `deleteUser(me)` on 204 sends 1 request, method `DELETE`, URL `<base>/v1/users/<id>`, `Authorization: Bearer <token>`; then 0 keys. On 500: rejects with `ApiError` status 500; 2 keys left, token unchanged.
- G12 `account.test.ts`: `confirmDelete`: `DELETE`, ` DELETE ` true; `delete`, `DELET`, `""` false (5 of 5). `deleteAccount`: calls in order `[deleteUser, flush]`; flush failure → `"deleted_phone_kept"`; delete failure → throws, flush calls 0. `afterDelete`: route `#/login` for both results; notice null for `"deleted"`, non-null for `"deleted_phone_kept"`.
- G13 `privacy.test.ts`: 6 sections, headings as in Design 6; the 20 lines equal Design 6's, word for word, in order; every section has ≥ 1 cite, and cites missing from the `## Invariants` part of `docs/project.md`: 0; that part holds the I1 and I2 sentences of Design 6 word for word (2 of 2); `https://` count in `PRIVACY` 1, equal to the source URL.
- G14 `app_config.test.ts`: `app.json` `expo.version` `1.0.0`, `ios.bundleIdentifier` and `android.package` `io.github.yoman321.sleepplanner`; `extra.eas` and `updates.url` absent.

## Assumptions

- A1 (approved 2026-12-25): exact pins `expo` 58.1.5, `react` 19.3.0, `react-native` 0.88.2, `expo-secure-store` 58.0.4, `react-native-safe-area-context` 5.11.1; dev `typescript` 7.0.2, `@types/react` 19.3.4. No svg, chart, navigation or state library.
- A2 (approved 2026-12-25; becomes I1 in `docs/project.md`): the phone keeps its token only in the OS keychain/keystore via expo-secure-store (`WHEN_UNLOCKED_THIS_DEVICE_ONLY`), never AsyncStorage, files, a URL or a log; it stays across restarts; signing out deletes it.
- A3 (answered by the user 2026-12-25: "APK + iPhone web app"): other people get a free Android APK (for example on GitHub Releases); iPhone users use the web app from a link, since iPhone has no free install for others. Building and hosting the APK is a follow-up (BACKLOG), as is hosting the web app (public-api). This PR tests through Expo Go only, on the user's own phones.
- A4: every verify run needs Node 26 (Expo 58's `engines`), which also meets web's "Node 25+". On this server, which has no Node, the tools run in Docker (`node:26-bookworm`). The mobile steps in `make` never skip when `mobile/node_modules` is missing: verify must not pass without mobile.
- A5, after install, before gates: `expo start --help` (port, localhost flags), `registerRootComponent`, `expo/metro-config`, Babel on `watchFolders` files, RN types plus `DOM` lib on web's `RequestInit`/`Response`.
- A6, after install and on the phone: RN 0.88 `URLSearchParams(obj).toString()` (`readUrls`); Hermes `formatToParts` with `timeZone` and `hourCycle: "h23"` (`time.ts`). A failure → Q5.
- A7: unset API URL → `http://127.0.0.1:8090` (matches `mobile-dev`).
- A8: bundle id and package `io.github.yoman321.sleepplanner`.
- A9: the source link is this repo's `origin` (`.git/config`), and the repo is public (checked by the main session with `gh`, 2026-12-25).

## Out of scope

To `BACKLOG.md`: move `message` and `greeting` into `web/src/lib`; Delete my account on the web page; Oura/Google connect from the phone (needs public callbacks; I2 would then name those pages); APK and store builds (EAS, GitHub Releases); push notifications; `make build` exporting the mobile bundle; the after-merge phone check.

## Open questions

- Q4 (decided by the main session 2026-12-25, nothing in this PR opens a port): the API is reached only through public-api's HTTPS URL (`EXPO_PUBLIC_API_URL`), or a local URL on the same device; `baseCheck` refuses plain HTTP off the device, so no security rule changes. Metro on this server stays on `127.0.0.1:8091`. The README lists the user's own options to reach Metro from a phone, each run by the user: Metro on the Mac on home Wi-Fi, an `ssh -L` forward bound to the Mac's LAN address, or Android over USB with `adb reverse`. The `ssh -L` option puts the dev bundler (not the API) on the user's Wi-Fi: the README marks it as the user's call, and the PR body flags it for their yes. Until the public URL exists, the phone app can show only its sign-in screen's error, the Privacy screen and the error for an unreachable gateway.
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

## Review round 2, lens scope

Round 1 scope fixes checked in the plan body: #1 (connect cut, read-only state, `OURA_WORDS`/`GCAL_WORDS` gone), #2 (Done split, After merge), #3 (copies cut to `greeting` and `message`; G6 reads `web/src/ui/common.tsx`, whose `message` has exactly 6 string literals after `return `, so the gate is right), #6 (A9 says public) all landed. #4, #5, #7, #9 were rejected or applied another way with reasons; not reopened.

1. **Medium.** Design 4 and A4 ("never skip", `setup`, `test-unit`, `test-full`, `vet`, `lint` all run mobile). This makes every future verify run in the repo need Node 26 and a ~1 GB mobile install, for worker-only and web-only tasks too. The "Docs" bullet does not say to change `docs/project.md` Stack, which still reads "Node 25+" for the whole repo. The repo's own `test` skill (`.claude/skills/test/`) "brings the worker and web packages up to date" and runs `make build`, `vet`, `lint`, `test-full`. It would fail on a fresh checkout without `mobile-setup`. That file is not in the allowed list. The plan keeps this choice, so only the missing pieces are findings. Smallest fix: add to the Docs bullet "`docs/project.md` Stack and Commands: Node 26 for the repo, `mobile-setup`". Name the `test` skill: either ask the user to add `.claude/skills/test/` to the allowed files, or state in `handoff.md` that the skill needs `mobile-setup`.

2. **Low.** A1 pins `react-native-safe-area-context` 5.11.1. No Design section uses it (`App.tsx` names only `StatusBar`, and the screens are plain Views). The user approved it by name, so approval is settled; the open point is that the design never uses it. Smallest fix: name the screen or wrapper that uses it (for example `App.tsx` insets), or note it is kept for notch padding.

## Cross-check

3. **Low.** SAME AS gates #4. Design 1 `stats.ts` says "last night's 7 stats" and never names them. Which fields show is a product choice a user would notice, and "only data that can change sleep" (G8 bans) is the only limit. Smallest fix: list the 7 stats in Design 1 (the same list gates #4 asks for).

4. **Low.** Adds to invariants #2 (the `openURL(` count): in scope, it is one more lint count and one sample, small. No dispute.

DISPUTE gates #8 (second half): a G8 count of `confirmDelete(` in `src/ui/Settings.tsx` asserts the shape of thin UI, not behavior, and grows the lint with a one-off rule. Accept it as an open item in the plan instead.

DISPUTE invariants #1 (the `app.json` plugin part only): keep the I1 rewording, but a `plugins` entry plus a new G14 case grows config tests that round 1 scope #7 already questioned. Adding the plugin line is fine; gate it only if G14 stays.
