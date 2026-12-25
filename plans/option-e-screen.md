# option-e-screen: the "Coach and day timeline" screen, coloured by time of day

_Status: change 1 draft 2026-12-25 (frozen 2026-12-25 before it). Risk: high._ Asked by the user, 2026-12-25: "go with option E, but I also want to the whole feel of the app to change color depending on the time of the day, (e.g noon is very bright app scree, and midnight is like very dark, dawn is rising sun vibes, dusk is setting sun vibes, and etc)", then "Yes, start the plan". Design: `plans/option-e-screen.mockup.html` (artboard "Option E"). Its markup is the layout; its script logic is ported, not its sample numbers or times.

## Goal

1. The dashboard becomes option E: a "Right now" hero with a sky (sun wake→bed, moon bed→wake), title, detail and a Coach line; a sleep-debt card; a "How we picked these times" card; a "Rest of today" timeline. Why: the user chose it.
2. Every screen (sign-in, onboarding, dashboard, settings) is coloured by the time of day, following the person's own wake and bed, not real sunrise. Why: the user asked; sunrise needs a location we do not store.
3. Every text stays readable at every minute, in every look. Why: colours move all day; one bad minute is unreadable text.
4. A Look setting: Follows the time / Always light / Always dark. Why: in the design.
5. Nothing the page shows today is removed: some of it moves one click away, behind `<details>`, on purpose. The page still shows only what can change sleep. Why: `plans/sleep-focus-page.md`.

**Done when** G1–G13 pass after failing first (the reduced-motion guard in G4's file is exempt), `make test-full`, `vet`, `lint`, `build` exit 0, and `docs/architecture.md` (Web app) and `docs/project.md` (Style) say how the theme works.

One plan, one pull request: the user asked for option E and the colours in one request. Both rewrite the same `styles.css` and `Dashboard.tsx`, so a theme-only pull request would recolour the old layout just for the next one to replace it.

## Design

### 1. Plan times, and no plan

- Shown plan = `tonight.plan ?? tonight.latest` (as `TonightCard` today). Its times come from `*_utc`, shown with `clock(…, me.timezone)` (person's zone, 24-hour).
- New `web/src/lib/sky.ts`: `skyTimes(row: Recommendation | null, tz)` → `{ wake, bed, fromPlan }` in hours from `wake_time_utc`/`bedtime_target_utc`. No plan, or wake = bed → `DEFAULT_WAKE = 6.75`, `DEFAULT_BED = 22.75` (the hours the mockup's stops are tuned for), `fromPlan: false`. `hourIn(tz, now)` is the clock in hours.
- The `tonight` read moves from `Dashboard.tsx` to `App.tsx` (same `readDeps("tonight", …)`), run only on the dashboard and settings screens, and is passed to `Dashboard` as a prop. One read feeds the theme and the page. `useLoad`/`useNow` move to `web/src/ui/common.tsx`.

### 2. Colours follow wake and bed

- New `web/src/lib/theme.ts`: `mix`, `lum`, `contrast`, `readable`, `settle`, `inkFor`, `themeAt` (the 12 stops, smoothstep), ported as is.
- `themeHour(h, wake, bed)` in `sky.ts` warps the clock onto the stops' 06:45/22:45 day. Day length `d = (bed − wake) mod 24`, `x = (h − wake) mod 24`. Day (`x < d`): `t = x/d`, hour `6.75 + 16t`. Night: `t = (x − d)/(24 − d)`, hour `(22.75 + 8t) mod 24`. So wake is always sunrise and bed always night, for any times, bed after midnight included. The same `t` places the sun or moon: `skyBody(h, wake, bed)` → `{ kind: "sun"|"moon", left: t×100 (%), top: 132 − 440·t·(1−t) (px), low }` (`low` = sun within 1.5 h of wake or 3.5 h of bed).
- `themeVars(look, h, wake, bed)` → every colour token as a CSS variable (`--t-page`, `--t-card`, `--t-ink`, `--t-sub`, `--t-label`, …), derived as in the mockup's `renderVals`. Additions for the real page: `badBg`/`badInk` (error notices), `heroMid` mixed toward `card` until `ink` reads on it, `footInk` (text on the bare page).
- Because colours depend only on the warped hour, checking every minute of it covers every wake/bed (G3).
- Arc labels: `arcLabels(times, kind)` in `sky.ts` → day `["06:45 wake", "22:45 bed"]`, night swapped, from the shown plan (A2). `fromPlan: false` → null: no labels, so a default time never shows as the person's.

### 3. One place, every screen

- Every choice sits in one lib function: `themeFor(me: User | null, shown: Recommendation | null, now, browserTz)` in `theme.ts` → `{ vars, scheme, wake, bed, fromPlan, look }`. Signed in (onboarding included): `me.timezone`, look `lookFrom(me.settings)`, except a demo user (`me.is_demo`) always gets `"time"`. One exception for the zone: before the profile step has saved a zone (`stepFrom(me.settings)` is `"welcome"` or `"profile"`) and `me.timezone` is `"UTC"`, use `browserTz`. This is the same guess `Onboarding.tsx` `Profile` makes (a user made by the CLI starts in UTC). The two are a pair: a comment in `themeFor` names `Profile`, and `Onboarding.tsx` is not edited. From step `"sleep"` on, a chosen `"UTC"` is the person's zone. Signed out: `browserTz` (`browserZone()`), look `"time"`. No shown plan: default wake/bed (A1).
- `App.tsx` only applies it, in one effect: `document.documentElement.style.setProperty` for each `vars` entry, plus `color-scheme` = `scheme`. All screens (Auth, Onboarding, loading, Settings, dashboard) inherit it.
- `styles.css`: every text colour and every background that text sits on is a `var(--t-…)`. Fixed colours remain only for decoration with no text (`.stars`, sun, moon, skeleton) and the in-bed block (`#4338CA`, white text; its pairs are in the list).
- `TEXT_PAIRS` in `theme.ts` is data: `{ fg, bg, selectors: string[], bgSelector: string }[]`, one entry per text/background pair the page uses; `bgSelector` is the rule that paints `bg`. A gradient background is one entry per stop (`top`, `heroMid`, `card`), and G3 also samples the `heroMid`→`card` mix at 5 points. G4 holds every CSS selector that sets `color: var(--t-…)` to some entry, and each entry's `bgSelector` rule to its `bg`. The in-bed block is the one fixed-colour text area: entries `#FFFFFF` on `#4338CA` (`bgSelector` `.dl-sleep`) and `#FFFFFF` on `mix("#4338CA", "#FFFFFF", 0.2)` (`bgSelector` `.dl-sleep .chip`, which paints `rgba(255,255,255,0.2)`). Both selectors are named exactly in G4's allow-list.
- Auth and Onboarding keep their layout and are recoloured only: the auth panel's text uses page pairs (`footInk`, `footSub`, new `pageLabel` = `readable(accent, page, footInk)` for links, on `page`); the auth hero's fixed navy gradient becomes the sky (`top`→`heroMid`, text `heroInk` = `inkFor(heroMid)`) (A8). Passed items lose `opacity`; they use `sub` and line-through (A9).
- Colours step once a minute (`useNow(60_000)`, the mockup's rate). A 1 s `transition` on colours and the sun is removed by the existing `prefers-reduced-motion` rule (`animation`/`transition: none !important`), so Reduce Motion gets no animation.

### 4. Look setting

- `settings.ts`: `lookFrom(settings)` → `"time" | "light" | "dark"`; missing or anything else (a string not exactly one of the three, null, an object) is `"time"`. It never throws, and the stored value itself is never shown. `withLook(settings, look)` keeps every other key (PUT replaces settings whole, as `withAiAdvice`). Light = `themeAt(12.5)`, dark = `themeAt(0)`, as the mockup.
- `Settings.tsx`: a `LookCard` with three buttons (`aria-pressed`), saved through `api.updateUser`. Never `localStorage` or a cookie.
- Gateway: `UserInput.Normalize` runs `jsonObject` (any object) and `jsonBoolKey` for `ai_advice` only, so `look` passes. No gateway check is added, on purpose: a bad value has no effect beyond "time" (the read side is strict), and a Go rule would add a second copy of the three names (A7).
- Demo users have no Settings tab: `themeFor` gives them `"time"` whatever their settings hold (G13). Nothing else changes for them.

### 5. Hero: right now, Coach

- Title: `nowCard(plan, now).text` (existing, advice text included). New `nowDetail(plan, key, now, tz)` in `now.ts`: "In 1 h 20 min." for an item ahead, then the first `whyLines` line if any; after bed, "Wake at 06:45, in 7 h 10 min." The mockup's research sentences are not copied (A10). "Why now" details stay.
- No plan: the sky (defaults) and "Your first plan is on its way" (today's text).
- New `web/src/lib/coach.ts`: `coachLine(sleptSeconds, needHours, bedChangeMin)`, code-made only: "You were 48 min short of your 8 h need last night." / "…slept 20 min more than…" / "You met your 8 h need last night." / "No sleep recorded for last night yet."; need null with sleep known → "You slept 7 h 12 min last night."; then " Tonight's bedtime is 15 min earlier than last night's plan." / "…20 min later than…" / " Tonight's bedtime is the same as last night's plan." when known. Nothing known → null, no Coach box. Plan text shows as plain text only.
- Warnings show under the Coach: `heroWarnings(tonight)` in `plan.ts` = `warningLines(plan)` when `tonight.plan` is not null, else `[]` (today's `isTonight` rule, now gated). They are code-made, so they do not depend on `ai_advice` (as `Dashboard.tsx` today).

### 6. Sleep debt, 14 nights

- `focus.ts`: `sleepDebt(rows, today, need, days = 7)` and `debtLines(rows, today, need, days = 7)` gain `days` ("Last ${days} nights", "of ${days}"); same rules (shortfall and extra never netted, a missing night not counted). The page calls them only with 14; the `days = 7` default is kept for the existing G9 asserts (`web/tests/focus.test.ts` lines 222–237), unchanged on purpose: do not remove it or flip it to 14. New `debtCard(rows, today, need)` → `{ debt, change, note, extra }` strings for `days = 14`: `change` = debt(today) − debt(today − 1), both with today's need, as "+42 min" / "−12 min" / "no change"; DASH when last night (today) has no sleep, since then the window only loses a night. `note` = "(13 of 14 nights recorded)" when short. `extra` = `debtLines(…, 14)[1]` when there is one.
- `recentNights` already reads D−28..D: enough for D−14..D. No new route, no worker change.
- The 7-night line goes: `lastNightView` no longer returns a "Sleep debt" section (A4). Five existing asserts in `web/tests/focus.test.ts` move to the new spec in the build commit: line 280 → `[far(FOUR)]`; 287 → `[far([FOUR[0], "Readiness 60; usual 74", ...FOUR.slice(1)])]`; 300 → `[]`; 302 → `{ schedule: null, sections: [] }`; 305 → `noNeed` deep-equals `[far(FOUR)]`. Line 298 is unchanged.
- The card's "Last night": `duration(main_sleep.total_sleep_seconds)`, "23:10 to 06:52 · need 8 h" (`clock` in `me.timezone`); DASH for each missing part, need included ("need —").

### 7. "15 min earlier than last night"

- The `tonight` read covers nights D and D+1 (`to` is exclusive in `store.go`). When the shown plan is night D+1, night D's plan is in the rows. `api.tonight` adds `previous`: the newest row of the night before the shown one, or null.
- It compares planned bedtimes, the thing the 15-minute rule moves. `bedChange(row, previous, tz)` in `coach.ts` = minutes after 18:00 of each bedtime in `tz`, tonight minus last. Chip: "15 min earlier than last night's plan" / "20 min later…" / "Same as last night's plan". No previous → no chip (A3). A bedtime on either row that does not parse (`Date.parse` NaN; the type says string and the worker always writes it, but old rows are not trusted) → null, no chip.

### 8. Rest of today, and kept content

- New `web/src/lib/dayline.ts`: `dayline(plan, now, tz)` → px for a window from 12:00 to `ceil(wake + 1 h)`, 28 px an hour; hour labels every 6 h at `k·168 − 8`; coffee and workout pills at `hours·28 − 10`, 38 px tall; a later pill starts at least 4 px below the bottom of the one before, and a pill ends at least 4 px above the wind block (pushed up if needed); an item before 12:00 pinned at 0; wind block from wind-down to bed, at least 28 px (it then starts 28 px above bed); sleep block bed to wake; "Now" at `rel·28 − 7`, `rel` = hours since 12:00, −7 when past the window's end (the morning before 12:00). Every px is rounded to 1 decimal. Bed between 08:00 and 12:00 → null: the list only.
- Under the axis, `<details>` "Every step today" lists `dayStrip` (day items and advice), so the morning items stay (A6).
- Kept, placed in option E (A6): the confidence chip, explanation, tips, reasons with chips (Your nights / Research / Rule) and "Latest plan, night of…" in "How we picked these times"; `TodayCard` (workouts, naps) under it; `LastNightCard` stats, bed-and-wake table and "far from usual" behind "See the night" (native `<details>`: one click away, on purpose, as the design shows); "Times are in …" as the footer.

## Invariants this keeps

- A missing value stays null: DASH, no line, or no chip; never 0 (G7, G11).
- Token only in `sessionStorage`; the look lives in `users.settings` through `createApi` (G5: the PUT body, and no storage write; `make lint` and `web/tests/lint_config.test.ts` ban `localStorage` and cookies).
- Plan and model text show as plain text only.
- Times in the person's zone, 24-hour.
- The page shows only what can change sleep; no data is dropped (Design 8).
- No outside URL (system fonts); no new dependency; plans read, never written.
- New, stated in the PR and `docs/project.md` Style: every text/background pair is at least 4.5:1 at every minute, in every look.

## Gates

The gates commit adds a stub for each new lib file and for each new export in an existing file (`lookFrom`/`withLook` in `settings.ts`, `debtCard` in `focus.ts`, `nowDetail` in `now.ts`, `heroWarnings` in `plan.ts`, `previous` on `api.tonight`): each returns null, `[]`, `"time"`, `{}` or the old behaviour. `sleepDebt`/`debtLines` take `days` and ignore it in the stub. So every gate fails on numbers, not on a missing import, and the old tests in those files still run. All unit, `node --test`.

- **G1** `web/tests/theme.test.ts`: `mix("#000000","#FFFFFF",0.5)` = `#808080`; `contrast("#FFFFFF","#000000")` = 21; `contrast("#767676","#FFFFFF")` = 4.54 (2 dp); `inkFor("#FFFFFF")` = `#12151F`, `inkFor("#000000")` = `#F8FAFC`; `readable` result ≥ 4.5 on 3 sample pairs; each of the 12 `themeAt` stops gives, at its hour, hex values written as literals in the test (computed once by the mockup's own script, the reference, never by our port); among them 12.5 → page `#FBFDFF`, card `#FFFFFF`, and 0 → page `#070A17`, card `#10152B`.
- **G2** `web/tests/sky.test.ts`: `themeHour` = 6.75 at wake, 22.75 at bed, 14.75 mid-day, 2.75 mid-night, for (06:45, 22:45), (05:00, 21:00), (09:30, 01:30), (07:30, 20:30) (day 13 h: mid-day 14:00, mid-night 02:00) and (05:30, 00:30) (day 19 h: mid-day 15:00, mid-night 03:00). `skyBody` at every mid point: left 50.00 %, top 22.0 px; at wake: sun, left 0, top 132. For (06:45, 22:45): `low` true at 07:45 and 19:45, false at 12:00.
- **G3** `web/tests/theme.test.ts`: min WCAG ratio ≥ 4.5 over every `TEXT_PAIRS` entry (plus the `heroMid`→`card` mix at 5 points) × 3 looks × (a) every 15 min of the day for wake/bed (06:45, 22:45), (05:00, 21:00), (09:30, 01:30), (07:30, 20:30), (05:30, 00:30), (14:00, 06:00); (b) every minute of the warped hour (1440). Also: P ≥ 24 entries, each with at least 1 selector; an entry `#FFFFFF` on `#4338CA` exists (ratio about 7.9) and one `#FFFFFF` on `mix("#4338CA", "#FFFFFF", 0.2)` (about 5.0), both ≥ 4.5.
- **G4** `web/tests/theme_css.test.ts` reads `styles.css`: 0 `color`/`background` declarations with a literal colour outside the allow-list, matched by exact selector text (`.stars`, `.sky-sun`, `.sky-moon`, `.skeleton`, `.dl-sleep`, `.dl-sleep .chip`); 0 `opacity` below 1 outside `:disabled` and `.stars`; 0 selectors setting `color: var(--t-…)` that are in no `TEXT_PAIRS` entry's `selectors`, and each such entry's `fg` is that token; for every entry, the rule for its `bgSelector` has a `background`/`background-color` that names `var(--t-<bg>)` (for a gradient, as one of its stops), or for the two in-bed entries the literal `#4338CA` / `rgba(255,255,255,0.2)`: 0 mismatches; every `--t-` name used is a `themeVars` key. Guard, not a gate (it passes today), in its own `test("guard: reduced motion …")`, so failing first is read per test and this one is exempt: `styles.css` has a `prefers-reduced-motion: reduce` block with `transition: none !important`, so the new 1 s transition cannot outlive it.
- **G5** `web/tests/settings.test.ts`: `lookFrom` of `undefined`, `{}`, `{look:"x"}`, `{look:null}`, `{look:{a:1}}`, `{look:"Dark"}` = `"time"`; `{look:"dark"}` = `"dark"`, `{look:"light"}` = `"light"`. `withLook({ai_advice:false, onboarding_step:"done"}, "light")` deep-equals the 3 keys. `themeVars("light", h, …)` at h = 0, 12, 18.5: `--t-card` `#FFFFFF`, `--t-page` `#FBFDFF`, `--t-ink` `#12151F`; dark: `--t-card` `#10152B`, `--t-page` `#070A17`, `--t-ink` `#F8FAFC`. The test builds its own small counting store, holding the token from the start, and calls `createApi` directly with a fake fetch; `api.test.ts` is not touched. `api.updateUser(me, { settings: withLook(me.settings, "dark") })` sends 1 PUT whose body `settings` deep-equals `{ ai_advice: false, onboarding_step: "done", look: "dark" }`, and the store counts 0 `setItem` calls.
- **G6** `web/tests/sky.test.ts`: `skyTimes(null)` = {6.75, 22.75, fromPlan: false}; a plan on 2026-12-15 with wake 05:30Z, bed 21:45Z in `Europe/Paris` → {6.5, 22.75, true}; the same UTC times on 2026-07-15 → {7.5, 23.75, true}; wake = bed → defaults, false. `arcLabels` → `["06:45 wake", "22:45 bed"]` by day, swapped by night, null when `fromPlan` is false.
- **G7** `web/tests/focus.test.ts`: need 8 h, D−14 = 480, D−13..D−1 = 450, D = 438 min → debt "7 h 12 min", change "+42 min"; D missing → change DASH, note "(13 of 14 nights recorded)"; need null → DASH; `debtLines(…, 14)` starts "Last 14 nights:". `lastNightView` returns 0 "Sleep debt" sections; the five asserts named in Design 6 move to this spec in the build commit, logged.
- **G8** `web/tests/coach.test.ts`: `bedChange` 23:00 → 22:45 = −15; 23:50 → 00:10 = +20; 23:00 → 23:00 = 0; no previous → null; `bedtime_target_utc` `""` on the previous row → null, and on the shown row → null; the three chip texts.
- **G9** `web/tests/api.test.ts`: fake fetch with rows for D (2 rows) and D+1 → `previous` = newest D row; only D+1 rows → null.
- **G10** `web/tests/dayline.test.ts`: mockup times → coffee 46, workout 186, wind 273/28, sleep 301/224, height 560, labels [−8, 160, 328, 496], Now at 12:40 = 11.7, at 02:00 = 385.0, at 09:00 = −7; workout 21:15 → top 231; caffeine 14:00 with workout 15:00 → 46 and 88; wind-down 22:30, bed 22:45 → wind 273/28; wake 10:00 → height 644; caffeine 11:00 → top 0; bed 09:00 → null.
- **G11** `web/tests/coach.test.ts`: `coachLine` for 432/500/480 min and null sleep, each with no change, −15, +20 and 0, gives the exact strings in Design 5; 432 min with need null → "You slept 7 h 12 min last night."; all unknown → null.
- **G12** `web/tests/now.test.ts`, fixture `DETAIL_PLAN`: night 2026-12-15, `Europe/Paris`, caffeine 14:00, workout 19:00, wind 21:45, bed 22:45 (all 2026-12-14), wake 06:45, no day items, no advice, one reason `{about: "caffeine_cutoff_local", source: "research", text: "Caffeine lasts hours."}`. At 12:40: "In 1 h 20 min. Caffeine lasts hours."; with no reason: "In 1 h 20 min."; at 23:35: "Wake at 06:45, in 7 h 10 min."
- **G13** `web/tests/theme.test.ts`: at 2026-12-15T03:30:00Z (12:30 in `Asia/Tokyo`, warped 12.5 with defaults): `themeFor(null, null, now, "Asia/Tokyo")` → wake 6.75, bed 22.75, fromPlan false, look "time", `--t-card` `#FFFFFF`, scheme "light". A user in `Asia/Tokyo` with `look: "dark"` → look "dark", `--t-card` `#10152B`, scheme "dark"; the same user with `is_demo: true` → look "time", `--t-card` `#FFFFFF`. A user with `timezone: "UTC"` and `onboarding_step: "profile"`, browser zone `Asia/Tokyo` → the Tokyo clock: `--t-card` `#FFFFFF`, scheme "light"; the same user with `onboarding_step: "sleep"` or `"done"` → the UTC clock (03:30): scheme "dark". `heroWarnings`: `tonight.plan` with `warnings: ["bedtime_already_passed"]` → `["Your bedtime has passed. Head to bed when you can."]`; `plan` null and the same row as `latest` → `[]`.

Reduce Motion is held by the existing CSS rule and by the guard in G4's file. It is not a gate, because it passes today.

## Assumptions

- A1 Signed out, onboarding, or no plan: default wake 06:45, bed 22:45 for the colours and the sun, with no arc labels. Signed out, and onboarding before the profile step with the `"UTC"` placeholder zone, use the browser's zone.
- A2 The sun follows the shown plan's wake and bed, and the arc labels show those times. On the day, that wake may be tomorrow's alarm, not this morning's.
- A3 "Last night" in the chip means last night's planned bedtime, worded "than last night's plan". Hidden when that plan is not in the read (after midnight, before last night's bed).
- A4 The 14-night debt replaces the 7-night line; the extra-sleep line stays, over 14 nights. This follows the user's choice of option E, whose debt card shows 14 nights.
- A5 The Coach is code-made; the plan's explanation stays in "How we picked these times".
- A6 All current content is kept, placed as in Design 8; "far from usual" and the last-night stats are one click away behind "See the night".
- A7 `settings.look` is not checked by the gateway; a bad value reads as "time".
- A8 Sign-in and onboarding keep their layout; only colours change. The sign-in hero's fixed navy gradient becomes the sky.
- A9 Passed items are no longer faded with opacity (it breaks 4.5:1).
- A10 Health claims in the mockup's detail text are not copied.

## Out of scope

Real sunrise and sunset (needs location: a privacy stop-and-ask). Gateway or worker changes, new routes. Web fonts. The OS dark-mode preference.

## Review round 1

Three lenses (risk high), each cross-checked. Findings copied as written; a repeat across lenses is marked `SAME AS` where the grader saw it, and disputes stay next to the finding they dispute.

### invariants

1. MEDIUM. Design 2 "Arc labels", Design 5 "No plan", A1. A missing value stays null. With no plan the sky uses the default 06:45 / 22:45, but the arc labels are only said to come "from the shown plan". If the labels print the defaults, the page shows a guessed wake and bed as the person's times. Fix: with no plan (or wake = bed) the arc shows no time labels, or DASH. Add a case to G6 or G10: `skyTimes(null)` also reports `fromPlan: false`, and the label function returns null for it.

2. MEDIUM. Design 5 / 6, G11. A missing value stays null. `coachLine(sleptSeconds, needHours, bedChangeMin)` has strings that print "your 8 h need", but `needHours` can be null (the existing `debtLines` and G7 handle null need). G11 covers null sleep and all-unknown, not null need with known sleep. Without a rule the code can print "0 h need" or "NaN". Fix: state that null need gives the sleep part with no need ("You slept 7 h 12 min last night.") or no sentence, and add that case to G11. Same for the card's "need 8 h" text: DASH when need is null.

3. MEDIUM. Goal 3, Invariants "New", G3/G4. The new invariant (every text/background pair at least 4.5:1) is only as strong as `TEXT_PAIRS`, and G4 checks it only for rules that set both `color` and `background` in one declaration block. Most text sits on an ancestor's background (a `color: var(--t-sub)` inside a `.card` or `.hero`), so a new or changed selector can use a pair that is not in the list and every gate stays green. Fix: make each `TEXT_PAIRS` entry carry its selectors as data (not only a comment), and have G4 assert that every selector in `styles.css` with a `color: var(--t-…)` appears in some entry, and that its `bg` is the entry's.

4. LOW. Invariants this keeps: "Token only in `sessionStorage`; the look lives in `users.settings` through `createApi` (G5)". G5 tests `lookFrom`, `withLook` and `themeVars`, not storage or `createApi`. The keeping is held by `make lint` (it bans `localStorage` and `document.cookie`), not by G5. Fix: cite `make lint` (and `web/tests/lint_config.test.ts`) there, not G5, or add to G5 an assert that the look reaches the PUT body through a fake fetch and nothing is written to the storage double.

5. LOW. Invariants this keeps, last bullet; Done when. The 4.5:1 rule is a new invariant, but the plan puts it in `docs/project.md` "Style". It is a rule that must not be dropped later, which is what "Invariants" is for. Fix: write it under "Invariants" (adding one needs no ask, AGENTS.md) and keep the lint/theme note under Style.

6. LOW. Design 4, A7. `settings.look` is not checked by the gateway, so any JSON object stored as `look` (long string, object) is accepted and then shown as "time". This is safe (read side is strict) but the plan should say that `lookFrom` never throws and never renders the stored value. Fix: add one sentence, and a G5 case `{look: {a: 1}}` and `{look: null}` give `"time"`.

Cross-check (round 1)

SAME AS gates #4 on my #3 (selector list as data, G4 checks every `color: var(--t-…)` selector). Gates adds that gradient backgrounds name 2-3 vars; fold that in: each gradient stop is its own pair.

SAME AS gates #8 on my #2 (coachLine with sleep known and need null has no stated result).

7. MEDIUM. SAME AS gates #1 (in part). Design 4 and 3: "Demo users get `time`", "signed out uses the browser zone and default wake/bed" are invariants-adjacent rules (demo users have no Settings tab; the missing look reads as time) that no gate holds, because the wiring is in `App.tsx`. Fix: as gates #1, move the choice into a lib function (`themeFor`) and gate the demo and signed-out cases with numbers.

DISPUTE scope #6 (partly): a gateway check for `look` would be a Go change and a new Normalize rule; the plan's "no gateway change" keeps invariants simple because the read side (`lookFrom`) is already strict. Not adding the check is right; only the explicit sentence in my #6 is needed.

No violation found of: UTC and zone display, token storage, plan text as plain text, request logs, demo users (no Settings tab, never sent to a model), `ai_advice`, the five-route and `s.handle` rules, or lint bans (new files add none).

### gates

1. **High.** Gates, "Done when" and Design 3/4/5/7. The wiring is ungated. Nothing tests that `App.tsx` applies the vars and `color-scheme`, that signed-out and onboarding use the browser zone and the defaults, that a demo user gets `"time"`, that `LookCard` saves through `api.updateUser` with `withLook`, or that warnings show under the Coach only for tonight's plan. Goal 2 ("every screen") and Goal 4 have no gate beyond pure helpers, and they would pass with `App.tsx` unchanged. Fix: move the decision into a lib function, e.g. `themeFor(me | null, shown, now, browserZone)` returning `{ vars, scheme }`. Add G13 with numbers: signed out gives wake 6.75 and bed 22.75 and the browser zone; a demo user with `settings.look = "dark"` gives the time look; a user with `look = "dark"` gives `--t-card` = the dark card colour. Do the same for the warnings rule (`showWarnings(plan, today)`).

2. **Medium.** G2. All three wake/bed pairs have a 16 h day (06:45–22:45, 05:00–21:00, 09:30–01:30), the same length as the stops' day. The `d ≠ 16` branch of `themeHour` (`x/d`, `(x−d)/(24−d)`) is never checked. A version that only shifts the clock would pass G2. G3 only checks contrast, not the mapping. Fix: add (07:30, 20:30), d = 13, and (05:30, 00:30), d = 19. Assert wake → 6.75, bed → 22.75, mid-day → 14.75, mid-night → 2.75, and `skyBody` top 22.0 / left 50 at both mid points. Also gate `low` (true at wake + 1 h and bed − 3 h, false at 12:00), which no gate covers.

3. **Medium.** G5. "`themeVars("light", h, …)` equal at h = 0, 12, 18.5" passes if the stub returns `{}` or any constant. The "failing for missing behavior" check gets weak. Fix: also assert literals. Light: `--t-card` = `#FFFFFF`, `--t-page` = `settle("#FBFDFF")`. Dark: `--t-card` = `settle("#10152B")`. In both, `--t-ink` = `inkFor` of the card. Likewise, G1's "each of the 12 stops gives its own colours" must use hard-coded expected hex values, not a call to `themeAt`.

4. **Medium.** G4. It only checks rules that set both `color: var(--a)` and `background: var(--b)`. Most text sits on a background set by a parent rule (hero title on the hero gradient, pills in cards). A text colour on a pair that is not in `TEXT_PAIRS` therefore escapes G3 and G4 together. Gradient backgrounds name 2–3 vars, so "has `[a, b]` in `TEXT_PAIRS`" is also undefined for them. Fix: give each `TEXT_PAIRS` entry its selector list, and have G4 assert that every `color: var(--t-…)` selector in `styles.css` appears in some entry's selectors. State the rule for gradients (each stop is a separate pair, or the 5-point sample).

5. **Medium.** G7 and the "Done when" line. "Two old asserts move" is wrong. `web/tests/focus.test.ts` has five `debt(...)` section asserts (lines 280, 287, 300, 302, 305) that break once `lastNightView` returns no "Sleep debt" section. Lines 222–237 test `debtLines` with 7-night wording; the plan does not say whether `debtLines` stays. A wrong count means an unlogged edit of existing gates, which the "never relax" rule forbids. Fix: name all five asserts, say that `debtLines` and its tests stay (or go), and log it.

6. **Low.** G6. The expected `{6.5, 22.75}` for `Europe/Paris` holds only in winter (UTC+1). Summer gives 7.5. No date is given. Fix: state the dates (2026-12-15) in the gate. Add a summer case so the zone is used and not a fixed offset.

7. **Low.** G10. Specified rules with no gate: coffee and workout pills overlapping each other (e.g. caffeine 14:00 and workout 15:00 must be pushed apart), the wind block's 28 px minimum, "Now" after midnight and before 12:00 (the mockup sets `rel = 0` when `rel > 20`; the plan says only "−7 when outside"), and whether "Now = 11.7" is rounded or compared with a tolerance. Fix: add those cases with exact numbers. Say that "Now" is rounded to 1 decimal.

8. **Low.** G11 and G12. `coachLine` with sleep known and need null has no stated result. The +20 and "same" bedtime suffixes are not gated. G12's "(+ reason text when the plan has one)" has no exact string and no named fixture, so the cutoff 14:00 and wake 06:45 cases depend on a fixture that is not named. Fix: state the null-need string or make it null, gate both suffixes, name the fixture, and assert the full detail string with a reason.

4a. SAME AS invariants #3 (my #4).
5a. DISPUTE scope #3: it says two existing asserts (lines 302, 305) change. `web/tests/focus.test.ts` has five `debt(...)` section asserts (lines 280, 287, 300, 302, 305). See my #5.
8a. SAME AS invariants #2 (null need in `coachLine`, my #8).

9. **Low.** G3. The count assertion `96·6·3·P + 1440·3·P` copies the loop, so it proves only that the loops ran. `P ≥ 24` is the real guard. Fix: drop the formula, keep `P ≥ 24` and a check that every `TEXT_PAIRS` entry has at least one selector.

10. **Medium.** Seen from invariants #1. Arc labels with no plan: no gate says what they show. G6 covers `skyTimes(null)` numbers only, so labels could print the default "06:45 wake" as if it were the person's time. Fix: add to G6 that `skyTimes` returns `fromPlan: false` for null and wake = bed, and that the label function returns null (no labels) then. Gate it with exact values.

11. **Low.** Seen from invariants #6 and #4. G5 has no bad-value cases for `lookFrom` (`{look:{a:1}}`, `{look:null}`, `{look:"Dark"}` must give `"time"`). It also does not check that the look reaches the PUT body through a fake fetch with nothing written to the storage double. Fix: add both to G5. The "token only in sessionStorage" line then has a gate and does not rest on `make lint` alone.

### scope

Findings by severity (scope lens): 0 high, 3 medium, 3 low.

1. MEDIUM, "Done when" and the whole plan. The plan bundles four separable pieces: the time-of-day theme, the Look setting, the new layout and 14-night debt, and the "earlier than last night" chip with its `api.tonight` change. Together that is 6 new lib files (`sky`, `theme`, `coach`, `dayline`, plus changes to `focus`, `now`, `settings` and `api`), 12 gates, a rewrite of `styles.css`, and a move of the `tonight` read into `App.tsx`. The user asked for option E plus time-of-day colour. The plan says "Risk: high" and then builds all of it in one pull request. Smallest fix: split into two plans or pull requests. First the theme (G1–G6, `styles.css`, `App.tsx` effect). Then the layout (G7–G12, `dayline`, `coach`, debt). If it stays one plan, say why in the plan.

2. MEDIUM, Design 7 and G9. `api.tonight` gains a `previous` field and the Coach gets a "15 min earlier than last night's plan" chip. The mockup shows this text, but the user did not ask for it. It adds a new return shape and a new comparison (`bedChange`), and per A3 it is often hidden. Smallest fix: drop Design 7 and G9 for now and move the chip to `BACKLOG.md` under "Found while working". Keep the Coach line from `coachLine` without the bedtime part.

3. MEDIUM, Design 6 and A4. The 7-night debt becomes 14 nights. `lastNightView` stops returning "Sleep debt". `sleepDebt` and `debtLines` change, and two existing asserts in `web/tests/focus.test.ts` (lines 302 and 305) are rewritten. That is a visible product change, and the plan settles it with an assumption. AGENTS.md says "Product direction: a choice … a user would notice" goes to the user. The user picked option E, which shows 14 nights, so this is probably covered. State that link in A4. Also, editing existing gate asserts in the build commit is close to "never relax a gate". Fix: put the exact replacement asserts in the plan now, and log the change under `## Decisions`.

4. LOW, Design 3 and A8. The sign-in form moves into a card and the auth hero becomes the sky. The user asked for colour by time of day, not a redesign of Auth. Smallest fix: recolour Auth and Onboarding through the tokens only, and keep their layout. Drop A8 unless a text-contrast pair forces the card.

5. LOW, Design 8 and A6. The plan moves existing content behind `<details>` ("See the night" and "Every step today"). It also adds a 28 px-an-hour timeline with pixel arithmetic, including a "bed between 08:00 and 12:00 → null" branch. That is a lot of spec for a visual. Fix: keep the pixel maths as a build detail, not plan text. A smaller `dayline` would cut G10. Also state that hiding "far from usual" behind a click is intended and not a loss of content (Goal 5 says "Nothing … is lost").

6. LOW, Design 4. The Look setting (3 buttons, `withLook`, `lookFrom`, G5) is not in the user's request. It is in the mockup. `Normalize` does not validate `look`, so a bad value only reads as "time", which A7 states. Smallest fix: confirm the setting is wanted, or defer it. If kept, `jsonBoolKey` already shows how the repo checks one setting key at the gateway. Choose explicitly not to add a matching check, and say why. Demo users have no Settings tab, so they get "time" only, which is fine.

**Cross-check**

7. MEDIUM. Gates #1 asks for a new `themeFor(...)` lib function and a G13, and gates #7 and #8 ask for more G10 cases. Invariants #1 and #2 ask for `fromPlan` and label functions. Each one adds scope on top of finding 1. Fix: take these only if the plan is split as in finding 1, and put the wiring gate (gates #1) in the theme part. Do not add `fromPlan` and label code to the layout part beyond what DASH needs.

DISPUTE gates #5: the line count is right, but the fix "name all five asserts and decide `debtLines`" should also follow my finding 3. If the 7-night line goes, `debtLines` and its tests (lines 222–237) become dead code. The plan should delete them or keep them on purpose. Say which, and log it.

DISPUTE invariants #5: a 4.5:1 contrast rule is a style rule, not a data or safety rule. Moving it under "Invariants" makes it a Stop-and-ask item to change later. The plan's "Style" placement is fine. Keep it there.

SAME AS invariants #3 and gates #4 (both name the `TEXT_PAIRS` selector gap). Not a scope finding, no change to mine.

Checked and fine: no new dependency, no gateway or worker change, no outside URL, no `localStorage`. The research sentences from the mockup are not copied. The `docs/project.md` and `docs/architecture.md` updates are in scope.

## Decisions round 1

- invariants #1 (medium): **Applied.** `skyTimes` returns `fromPlan`; `arcLabels` returns null when it is false (Design 2, A1, G6).
- invariants #2 (medium): **Applied.** Need null with sleep known → "You slept 7 h 12 min last night."; the card prints "need —" (Design 5, 6, G11).
- invariants #3 (medium): **Applied.** `TEXT_PAIRS` entries carry `selectors`; G4 fails on any `color: var(--t-…)` selector in no entry; a gradient is one entry per stop (Design 3, G3, G4). Ancestor backgrounds cannot be read from CSS alone, so G4 holds selector coverage and `fg`; `bg` stays reviewed in the entry.
- invariants #4 (low): **Applied.** The line cites G5 (PUT body, 0 storage writes) and `make lint` / `lint_config.test.ts`.
- invariants #5 (low): **Rejected.** Resolves the DISPUTE with scope: the rule stays in Style. Under Invariants, any later tweak would become a Stop-and-ask item the user never asked for.
- invariants #6 (low): **Applied.** `lookFrom` never throws and never shows the stored value; G5 adds `{look:null}`, `{look:{a:1}}`, `{look:"Dark"}`.
- invariants #7 (medium): **Applied** with gates #1: `themeFor` holds the demo and signed-out rules, gated in G13.
- invariants DISPUTE of scope #6: **Resolved: no gateway check**, with the reason now in Design 4.
- gates #1 (high): **Applied.** `themeFor` in `theme.ts` and `heroWarnings` in `plan.ts`; `App.tsx` only applies the result; G13 has exact values. LookCard's save is gated through `createApi` in G5. Onboarding now uses `me.timezone`, since `me` exists there.
- gates #2 (medium): **Applied.** G2 adds day lengths 13 h and 19 h, and `low` at 07:45, 19:45 (true) and 12:00 (false).
- gates #3 (medium): **Applied.** G5 and G13 assert literal hex; G1's stop values are literals from the mockup's own script, never from our port.
- gates #4 (medium): **Applied**, same as invariants #3.
- gates #5 (medium): **Applied.** Checked: `web/tests/focus.test.ts` has five `debt(...)` section asserts (lines 280, 287, 300, 302, 305). Design 6 names each replacement. `debtLines` stays with `days = 7` as the default, so lines 222–237 stay unchanged.
- gates #6 (low): **Applied.** G6 dates 2026-12-15 (6.5) and a summer case 2026-07-15 (7.5, 23.75).
- gates #7 (low): **Applied.** G10 adds pills 14:00/15:00 → 46/88, a 15-min wind-down → 273/28, Now at 02:00 = 385.0 and at 09:00 = −7; px rounded to 1 decimal.
- gates #8 (low): **Applied.** G11 adds null need and the +20 and same-time suffixes; G12 names fixture `DETAIL_PLAN` and the full string with a reason.
- gates #9 (low): **Applied.** The count formula is dropped; P ≥ 24 and ≥ 1 selector per entry are kept.
- gates #10 (medium): **Applied**, same as invariants #1.
- gates #11 (low): **Applied.** Bad-value cases and the PUT body/storage check are in G5.
- gates DISPUTE of scope #3: **Resolved for gates.** Five asserts, not two (checked in the file).
- scope #1 (medium): **Applied another way.** Kept as one plan; the reason is now under "Done when": the user asked for both in one request, and both rewrite `styles.css` and `Dashboard.tsx`.
- scope #2 (medium): **Rejected.** The brief asked for a build-or-drop call. The data is already in the `tonight` read (no new route), the cost is one field and one pure function (G8, G9), and the chip is in the design the user picked.
- scope #3 (medium): **Applied.** A4 now links to the user's choice of option E; the exact replacement asserts are in Design 6.
- scope #4 (low): **Applied.** The auth form stays where it is; Auth and Onboarding are recoloured through tokens (`pageLabel`, `heroInk`); A8 rewritten.
- scope #5 (low): **Applied another way.** The px rules stay in the plan, because G10 asserts them and the gates lens asked for more of them. Goal 5 and A6 now say "one click away, on purpose".
- scope #6 (low): **Rejected** (no deferral): the brief asked to settle the Look setting, and it is in the chosen design. The choice not to add a gateway check is stated, with its reason, in Design 4.
- scope #7 (medium): **Rejected.** The plan is not split (scope #1). `themeFor` and `fromPlan` are what make the demo, signed-out and missing-value rules hold, and each is a few lines.
- scope DISPUTE of gates #5: **Resolved.** `debtLines` is kept on purpose: the debt card uses `debtLines(…, 14)`, so it is not dead code.
- scope DISPUTE of invariants #5: **Resolved: kept in Style** (invariants #5 rejected).

No finding hits a Stop-and-ask item.

## Review round 2

Changed parts only, three lenses (risk high), each cross-checked. Findings copied as written; `SAME AS` and `DISPUTE` marks are the graders'.

### invariants

Checked: each round-1 invariants decision (1, 2, 3, 4, 6, 7 applied; 5 rejected) against the plan text. All applied ones landed (fromPlan and arcLabels null in Design 2 and G6; null need in Design 5, 6 and G11; `TEXT_PAIRS` selectors in Design 3 and G4; G5 PUT body and storage double; `lookFrom` never throws, G5 bad values; `themeFor` and G13). Decision 5 (4.5:1 rule stays in Style) is accepted: G3 holds it, and the reason given is sound.

1. MEDIUM. Design 3 `themeFor`, A1, G13. Onboarding uses `me.timezone`, but a new user's zone is the placeholder `"UTC"` until the profile step saves (`web/src/ui/Onboarding.tsx:77` treats `"UTC"` as unset and falls back to `browserZone()`). So during onboarding the colours and sun follow the UTC clock, not the person's. That is the wrong time of day for most people, and it breaks "Times in the person's zone". G13 has no onboarding case. Fix: in `themeFor`, use `browserTz` when `me` is null or `me.timezone` is `"UTC"` and onboarding is not done; add a G13 case (user `timezone: "UTC"`, onboarding step not `done`, browser zone `Asia/Tokyo`, 03:30Z → warped 12.5, `--t-card` `#FFFFFF`).

2. LOW. Design 7, G8. A missing value stays null. `bedChange` gives null for "no previous", but a previous or shown row whose `bedtime_target_utc` is null is not stated or gated; it could compute against 0 or NaN and print a chip. Fix: say that a null bedtime on either row gives null (no chip), and add that case to G8.

4. LOW. SAME AS gates #4 (seen after reading it). The new 4.5:1 invariant has a hole: `.dl-sleep` is on G4's literal allow-list, so nothing makes sure its pairs (white on `#4338CA`, the chip on `rgba(255,255,255,0.2)`) are in `TEXT_PAIRS`. Fix as gates #4: G3 asserts an entry `#FFFFFF` on `#4338CA` exists.

Cross-check (round 2): SAME AS gates #3 in part (G4 does not hold `bg`; a selector under a wrong `bg` entry passes), which weakens the same 4.5:1 invariant as my round-1 #3; take its `bgSelector` fix. No DISPUTE: gates #1, #2, #5, #6 and scope #1, #2 do not touch my invariants and are right (scope #2: the stray "Built." is in Design 7).

3. LOW. Design 5, `heroWarnings(tonight, settings)`. The signature takes `settings`, but the rule and G13 do not use it. An unused parameter invites a later gate on `ai_advice` that the rule does not state (warnings are code-made and show with advice off, `Dashboard.tsx:205`). Fix: drop `settings`, or say warnings do not depend on it.

### gates

Round 1 gate fixes checked in the plan text: `themeFor`/G13, G2 day lengths 13 h and 19 h, G5/G13 literal hex, `TEXT_PAIRS` selectors (G3/G4), five focus asserts named (lines 280, 287, 300, 302, 305; line 298 and 222-237 unchanged: checked in `web/tests/focus.test.ts`), G6 dates, G10 extra cases, G11/G12 strings, G3 formula dropped, G5 bad values and PUT body. All landed.

Numbers checked and right: G1 (`mix` 127.5 rounds to 80; 4.54; `inkFor`; 12.5 and 0 stops from the mockup's `themeAt`), G2 (all five mid points, top 132 - 440/4 = 22.0, `low` at 07:45 and 19:45), G6 (Paris +1 / +2), G7 (432 min, +42, 13 of 14), G8, G9, G10 (46, 186, 273/28, 301/224, 560, labels, Now 11.7 / 385.0 / -7, 231, 46 and 88, 644), G12 (80 min, 7 h 10 min), G13 (03:30Z is 12:30 in Tokyo; warp is the identity with defaults).

1. MEDIUM. Gates intro ("Each new lib file starts as a stub"). The stub rule covers new files only. G5, G7, G12, G13, G9 also import new exports from existing files: `lookFrom`/`withLook` (`settings.ts`), `debtCard` and the `days` parameter (`focus.ts`), `nowDetail` (`now.ts`), `heroWarnings` (`plan.ts`), `previous` on `api.tonight` (`api.ts`). A named import that does not exist is a link error, so the whole file fails, including the old tests in `focus.test.ts`, `now.test.ts`, `settings.test.ts`. That is "fails for a missing import", which `AGENTS.md` (Tests first) forbids as the failure reason. Fix: say that the gates commit also adds a stub for each new export in existing files (returns null/`[]`/the old behaviour), and that `sleepDebt`/`debtLines` get the `days` parameter ignored in the stub so G7 fails on numbers.

2. LOW. G10 and Design 8: "a later pill starts at least 4 px below the one before". Read as start-to-start, caffeine 14:00 and workout 15:00 give 50, not 88. G10's 88 only holds if the 4 px is measured from the earlier pill's bottom (46 + 38 + 4). Fix: write "4 px below the bottom of the one before".

3. LOW. G4 and Design 3. G4 holds selector coverage and `fg` but not `bg` (Decisions round 1 says so). A selector listed under a wrong `bg` entry passes G3 and G4 and can be unreadable. Smallest fix: each `TEXT_PAIRS` entry also names its `bgSelector` (the ancestor that paints `bg`), and G4 asserts that selector's rule in `styles.css` sets `background` to `var(--t-<bg>)` (for gradients, the stops' vars).

4. LOW. Design 3 vs G4. The text says the in-bed block's pairs are in `TEXT_PAIRS`, but G4 only covers `color: var(--t-…)` selectors, and `.dl-sleep` is on the literal allow-list, so nothing makes sure its pairs (white on `#4338CA`, the chip on `rgba(255,255,255,0.2)`) are listed. Fix: G3 asserts that an entry with `fg` `#FFFFFF` on `#4338CA` exists (ratio 8.6), and say the chip's background is inside `.dl-sleep`'s allow-list.

5. LOW. G5 storage check. The existing `MemStore` in `web/tests/api.test.ts` has no call counter and `setup()` itself calls `setItem` for the token. "0 `setItem` calls" needs a counting double that is reset after setup. Fix: say "0 `setItem` calls after setup (counter reset)".

7. MEDIUM. G13 has no onboarding case (seen from invariants #1). `themeFor` uses `me.timezone` during onboarding, but a new user holds the placeholder `"UTC"` (`web/src/ui/Onboarding.tsx` treats it as unset). Without a gate the colours follow the UTC clock and every gate stays green. SAME AS invariants #1. Fix: as invariants #1, with the G13 case user `timezone: "UTC"`, step not `done`, browser zone `Asia/Tokyo`, 03:30Z gives `--t-card` `#FFFFFF`.

8. LOW. G8 has no null-bedtime case (seen from invariants #2). SAME AS invariants #2. Fix: a row with null `bedtime_target_utc` on either side gives null.

No DISPUTE on invariants #3 or on scope #1, #2: they do not touch a gate.

6. LOW. Reduce Motion (line 102). The new 1 s `transition` is only safe while the rule at `styles.css` line 249 stays. Checked by hand only. Fix: one assert in `theme_css.test.ts` that `styles.css` contains `prefers-reduced-motion` with `transition: none !important`.

### scope

Checked each round 1 decision against the plan text and the code. All landed: one-plan reason under "Done when", the five `focus.test.ts` asserts (lines 280, 287, 300, 302, 305, each replacement matches what `lastNightView` will return), A4 link to option E, Auth and Onboarding recoloured only (A8), "one click away, on purpose" in Goal 5 and A6, no gateway check with its reason in Design 4. The reduced-motion rule the plan relies on exists (`styles.css` line 249). No new Stop-and-ask item.

1. LOW. Design 6, `sleepDebt`/`debtLines` `days = 7` default. After "Last 7 nights" leaves the page, the 7-night path has no caller but the old G9 asserts (lines 222-237). The plan calls `debtLines` "not dead code" because the card uses it with 14, but the 7 default is kept only so old tests pass. Smallest fix: say so in Design 6 ("default kept for G9, unchanged on purpose"), so a later reader does not remove it or flip the default to 14 and rewrite G9.

2. LOW. Design 7, last line: the stray word "Built." after "(A3)" is left over text. Fix: delete it.

Cross-check (round 2)

3. LOW. SAME AS invariants #3. `heroWarnings(tonight, settings)` takes a `settings` it does not use: an unneeded parameter. Fix: drop it.

DISPUTE gates #3: a `bgSelector` per `TEXT_PAIRS` entry and a G4 parse of ancestor backgrounds is new test machinery, and round 1 already decided `bg` stays reviewed by hand (Decisions, invariants #3). The plan has 13 gates and a CSS-parsing test already. Keep the decision.

DISPUTE gates #6: a gate for a rule that "passes today" is the thing AGENTS.md calls not a gate, and the plan states it is checked by hand. Not needed; one line in the PR checklist is enough.

No scope objection: invariants #1 (small `themeFor` branch, fixes a real wrong-zone case), gates #1 (stubs in the gates commit, no product scope), gates #2, #4, #5 (wording only).

## Decisions round 2

- invariants #1 (medium): **Applied.** Checked `Onboarding.tsx:76-77`: a user made by the CLI starts in `"UTC"`, and `Profile` guesses `browserZone()`. `themeFor` makes the same guess while onboarding is not done (Design 3, A1). G13 adds the step `"profile"` case (Tokyo, `#FFFFFF`, light) and the `"done"` case (UTC 03:30, dark).
- invariants #2 (low): **Applied.** `plan.ts` types `bedtime_target_utc` as `string`, and the worker always writes it (`rule_plan.py`), so null does not happen today. Still, a bedtime that does not parse on either row → null, no chip (Design 7). G8 adds `""` on each side.
- invariants #3 (low): **Applied.** `heroWarnings(tonight)` drops `settings`; Design 5 says warnings do not depend on `ai_advice`.
- invariants #4 (low): **Applied**, same as gates #4.
- gates #1 (medium): **Applied.** The gates intro now stubs every new export in an existing file, and `days` is ignored in the stub, so gates fail on numbers and the old tests still run.
- gates #2 (low): **Applied.** "4 px below the bottom of the one before" (Design 8); 46 + 38 + 4 = 88 holds.
- gates #3 (low): **Applied.** Resolves the scope DISPUTE in favour of the fix: the cost is one field per entry and one loop in a test that already parses `styles.css`, and it closes the one hole left in the 4.5:1 rule the user asked to keep. Each entry has a `bgSelector`; G4 counts 0 mismatches.
- gates #4 (low): **Applied.** G3 asserts the entries `#FFFFFF` on `#4338CA` and on its chip mix exist and are ≥ 4.5. The grader's "8.6" is corrected: I compute about 7.9. The test asserts ≥ 4.5, not the exact ratio.
- gates #5 (low): **Applied.** Checked: `MemStore` has no counter, and `setup()` calls `setItem` twice. G5 uses a counter reset after `setup()`.
- gates #6 (low): **Applied another way.** Resolves the scope DISPUTE: it passes today, so it is not a gate (AGENTS.md). It goes into `theme_css.test.ts` as a named guard, so the new transition cannot outlive the rule.
- gates #7 (medium): **Applied**, same as invariants #1.
- gates #8 (low): **Applied**, same as invariants #2.
- scope #1 (low): **Applied.** Design 6 says the `days = 7` default is kept for G9 on purpose, and must not be removed or flipped.
- scope #2 (low): **Applied.** "Built." is replaced by the null-bedtime rule.
- scope #3 (low): **Applied**, same as invariants #3.
- scope DISPUTE of gates #3: **Resolved: the fix is applied** (see gates #3).
- scope DISPUTE of gates #6: **Resolved: kept as a guard, not a gate** (see gates #6).

No finding hits a Stop-and-ask item.

## Review round 3

Changed parts of round 2 only, three lenses (risk high), each cross-checked. Findings copied as written.

### invariants

Checked the round 2 fixes against the plan text and `Onboarding.tsx:76-77`, `onboarding.ts` (`stepFrom`), `styles.css`. Landed: onboarding zone guess (Design 3, A1, G13 both cases; `stepFrom` and `browserZone` exist), null-bedtime rule (Design 7, G8), `heroWarnings(tonight)` with no `settings` (Design 5), in-bed entries in G3, `bgSelector` per entry (Design 3, G4).

1. LOW. SAME AS gates #2. Design 3 `themeFor`, G4. The chip entry (`#FFFFFF` on `mix("#4338CA","#FFFFFF",0.2)`) has a `bgSelector` that is the chip's own rule, because the chip paints `rgba(255,255,255,0.2)` itself. G4's allow-list names only `.dl-sleep`, so the chip's rule is either flagged as a stray literal colour, or the allow-list is read as "any descendant of `.dl-sleep`", which G4 cannot know from CSS. Fix: name the chip's selector (for example `.dl-sleep .chip`) in the allow-list and in that entry's `bgSelector`.

2. LOW. Design 3 `themeFor`, A1. The onboarding rule treats `me.timezone === "UTC"` as unset until step `done`. A person who really lives in UTC and picks it in the profile step still gets the browser's zone for colours until onboarding ends. Colours then show the wrong clock for that person for a few minutes. No data is stored wrongly. Fix: say so in A1 (accepted edge), or stop using the guess once the profile step is past (`stepFrom` is later than `"profile"`).

Cross-check (round 3)

3. LOW. Seen from scope #1. The "UTC means unset" rule is now in `Onboarding.tsx:77` and in `themeFor`, with nothing tying them. Combined with my #2, a later change to one leaves the colours on a different clock than the form. Fix as scope #1: a comment in `themeFor` naming `Profile`, and one line in Design 3 saying the two are a pair.

No DISPUTE. gates #1 (G5 storage double cannot be built from `MemStore` in `api.test.ts`) bears on the "token only in sessionStorage" invariant: as written the 0-`setItem` assert has no buildable gate, so I agree with its fix. scope #2 (guard cannot fail first) does not touch an invariant.

### gates

**Review round 3, lens gates**

Checked: each Decisions round 2 gate fix landed in the plan text (stubs for new exports in existing files; "4 px below the bottom of the one before"; `bgSelector` in G3/G4; the two in-bed entries; counter reset after `setup()`; `""` bedtime in G8; the G13 onboarding cases; the reduced-motion guard; `heroWarnings(tonight)`; the `days = 7` note). Numbers rechecked against `plans/option-e-screen.mockup.html` (`themeAt`, `settle`, `inkFor`, `renderVals`) and the code: G13 (03:30Z is 12:30 in Tokyo, warp is the identity with defaults, themeAt(12.5) card `#FFFFFF`, themeAt(3.5) is dark, themeAt(0) card `#10152B`), G5 (ink `#12151F` / `#F8FAFC`, `settle` leaves `#FBFDFF` and `#070A17` unchanged), G10 (46, 88 = 46+38+4, 231 = 273−4−38, 273/28, 301/224, 560, 644, 385.0, 11.7, −7), G3 (`#FFFFFF` on `#4338CA` 7.9; on the chip mix `#69 60 D5` about 4.96, so "about 5.0" is right), G7 (432 min, +42). All right. The stubs make each changed gate fail on a value, not on an import. The reduced-motion guard is named a guard, not a gate (it passes today), which is allowed.

1. LOW. G5, last sentence ("a counting storage double (the test's `MemStore` plus a `setItem` counter, reset to 0 after `setup()`)"). G5 lives in `web/tests/settings.test.ts`, but `MemStore` and `setup()` are local to `web/tests/api.test.ts` (lines 13 and 35, not exported), and `setup()` builds its own `MemStore` with no way to pass one in. Importing `api.test.ts` would re-run its tests. As written the test cannot be built as described. Fix: put the PUT-body and 0-`setItem` assert in `api.test.ts`, using a `MemStore` subclass with a counter that `setup()` is given or that the test resets after calling it, or say the test makes its own counting store and calls `createApi` directly (then the reset is not needed).

2. LOW. Design 3 (`TEXT_PAIRS`, in-bed entries) and G4. The chip entry's `bgSelector` is a rule for the chip, but the G4 allow-list names only `.dl-sleep`, and the plan says the chip is "inside `.dl-sleep`'s allow-list". If the allow-list matches the selector text exactly, the chip rule's `rgba(255,255,255,0.2)` is flagged as a literal outside the list, or the chip is never checked. Fix: say the allow-list matches `.dl-sleep` and any selector that starts with `.dl-sleep ` (descendants), and that the chip entry's `bgSelector` is that descendant selector (named in the entry).

3. LOW. G4 guard (from scope #2). The guard passes today inside a gate that "must fail first". Fix: it is its own `test("guard: ...")`, so fail-first is read per test.

Cross-check (round 3)

SAME AS invariants #1 on my #2 (chip selector in the allow-list and `bgSelector`).
SAME AS scope #2 on my #3 (guard is one assert exempt from fail-first; I add that it must be a separate named test).
No finding of mine from invariants #2 (the UTC-resident edge is product wording, not a gate) or scope #1 (not a gate; a comment only).
No DISPUTE.

Findings: 0 high, 0 medium, 3 low.

### scope

Checked each round-2 decision that touched scope against the plan text and code. Landed: `heroWarnings(tonight)` with no `settings` (Design 5); "Built." replaced by the null-bedtime rule (Design 7); `days = 7` kept on purpose, with the do-not-remove note (Design 6); stubs for new exports in existing files (Gates intro); "4 px below the bottom" (Design 8); `bgSelector` per entry (Design 3, G4); in-bed entries (G3); counter reset after `setup()` (G5). The reduced-motion rule exists at `web/src/styles.css:249`. `stepFrom` exists (`web/src/lib/onboarding.ts:16`). `Onboarding.tsx:77` has the same `"UTC"` guess the plan copies. No Stop-and-ask item is hit and no new dependency or gateway change appears.

1. LOW. Design 3 `themeFor` UTC exception. The rule `me.timezone === "UTC"` now lives in two places (`web/src/ui/Onboarding.tsx:77` and the new `theme.ts`). The plan says "the same guess" but nothing keeps the two together. Smallest fix: do not edit `Onboarding.tsx` (that would be a drive-by); add one line to Design 3 that the two are a pair, and a short comment in `themeFor` naming `Onboarding.tsx` `Profile`.

2. LOW. G4 "Guard, not a gate". The guard (reduced-motion block exists) sits inside G4's test file and G4's text, but "Done when" says G1-G13 pass after failing first. The guard cannot fail first. Smallest fix: say in "Done when" or G4 that the guard is the one assert in G4 exempt from the fail-first check, or put it in its own `test(...)` named `guard:`, so the failing-first run is read per test, not per gate.

Cross-check (round 3): read the invariants and gates files.

3. LOW. Seen from gates #1: G5 needs a counting store, and `MemStore` and `setup()` are local to `web/tests/api.test.ts`. The smallest fix for scope is the gates one: the test builds its own tiny counting store and calls `createApi` directly. Do not export `MemStore` or edit `api.test.ts` helpers for this (a drive-by).

No scope objection to gates #2 and invariants #1 (the chip's allow-list entry; naming the selector is wording only, same hole). No scope objection to invariants #2 (an accepted edge in A1 is enough; do not add logic).

## Decisions round 3

- invariants #1 (low): **Applied.** The chip entry's `bgSelector` is `.dl-sleep .chip`. G4's allow-list matches exact selector text and names both `.dl-sleep` and `.dl-sleep .chip` (Design 3, G4).
- invariants #2 (low): **Applied** (the grader's second option). The browser-zone guess now holds only while the step is `"welcome"` or `"profile"`, before the profile step saves a zone. From `"sleep"` on, a chosen `"UTC"` is used. The condition is no bigger than before, so no logic is added. G13's UTC-clock case now covers `"sleep"` and `"done"`. A1 is updated.
- invariants #3 (low): **Applied.** Design 3 says `themeFor` and `Onboarding.tsx` `Profile` are a pair, with a comment in `themeFor` naming `Profile`; `Onboarding.tsx` is not edited.
- gates #1 (low): **Applied** (the grader's second option, also scope #3). G5 builds its own counting store and calls `createApi` directly, with no reset needed. `MemStore` and `api.test.ts` are untouched.
- gates #2 (low): **Applied**, same as invariants #1.
- gates #3 (low): **Applied.** The reduced-motion guard is its own `test("guard: …")`. Failing first is read per test, and "Done when" exempts it.
- scope #1 (low): **Applied**, same as invariants #3.
- scope #2 (low): **Applied**, same as gates #3.
- scope #3 (low): **Applied**, same as gates #1.

No finding hits a Stop-and-ask item. No round leaves a high or medium open, so the plan is frozen.

## Build notes

Small choices made while building, inside the frozen plan:

- `coach.ts`: the chip text function is named `bedChip` (the plan named only its three texts).
- `dayline.ts`: a wake at or after 12:00 also gives null (no line), like a bed in [08:00, 12:00): the line starts at 12:00 and could not show the morning.
- `nowDetail` (`now.ts`): when the next item is a plain step, the line is "Next: <label> at HH:MM, in X." (the plan gave the wake and in-progress texts only).
- The old `focus.test.ts` asserts on the sleep-debt section moved to the new spec in the lib commit, as Design 6 says (debt left `lastNightView` for `debtCard`); none was relaxed.
- `theme.ts`, to pass G3 at every minute: `heroSub` is also pulled to read on the card (G3 samples heroMid pairs down to the card); `coachBg`, `chipBg` and the five tints go through `settle`, and their inks are read against their own `inkFor`, because at dusk a mid-tone card lifted by 8% lands where no ink reads (worst before the fix: 4.28:1 at 19:56).
- The sign-in sky's text sits at the bottom, where the gradient has reached heroMid (30% on a phone, 55% wider); TEXT_PAIRS lists heroInk and heroSub on heroMid only. heroInk on the raw top colour was 2.94:1 at dawn, so no text is placed there.

- Build review round 1 (`plans/option-e-screen.impl-review.md`): the `.hero` heroMid stop moved from 140 px to 132 px (the sky box's bottom), so no hero text sits above heroMid; the low sun's inline orange is named in `docs/project.md` Style as decoration.

## Change 1: defects from the browser check (2026-12-25)

### Who asked

The user, 2026-12-25, through the top session: "make a plan for any issues that isn't ui desing feels". The defects come from a browser check by the top session: the branch's web app against a fake API, with a fake clock, at 1280x900 unless stated. Plan night 2026-12-16 = `web/tests/fixtures/day-plan.json` (Toronto: wind-down 22:35, bed 23:35, wake 07:45); night 2026-12-15 had bed 23:50. Only these three defects. Look-and-feel findings are under Out of scope.

### Goal

1. From last night's bedtime until its wake, the page shows last night's plan, not "on its way". **Done when** at 00:30 on 12-16 the hero says "Time to sleep. Lights out." / "Wake at 07:45, in 7 h 15 min.", as it does at 23:50. "Rest of today" shows the timeline. The Today card names last night's plan (G14, G15).
2. The bedtime-change chip fits inside the in-bed block at every width the layout allows. **Done when** G16 passes.
3. The "Now" marker never covers text in a block on the "Rest of today" line. **Done when** G17 passes.

Plus G14–G17 fail first, then `make test-full`, `vet`, `lint` and `build` exit 0. `docs/architecture.md` (line 26 and Web app) states the new `pickCurrent` rule, the chip wrap and the Now rule.

### Design

**Defect 1: midnight to wake.** Cause: `pickCurrent` (`web/src/lib/now.ts`) keeps night T only until its bedtime. After that it wants night T+1. The worker makes T+1 only in the morning, so `plan` is null. Then the hero, `RestOfToday` and `todayView` all show their no-plan text.

- Fix in `pickCurrent`, one new step. T is today in the person's zone. First, night T's newest row before its bedtime. Else night T+1's newest row. Else, new: night T's newest row while `now` < its `wake_time_utc`. Else null. The new step runs only when both that row's bedtime and its wake parse (`Date.parse` not NaN). If either does not parse, the result is null, never a guess. So a row reaches the page with a bedtime that parses on both paths: the first step needs `now` < the bedtime, and the new step checks it.
- Why `pickCurrent` and not the screen: `api.tonight`'s `plan` feeds the hero, `heroWarnings`, `PickedCard`, `bedChange` and `TodayCard`. A screen-only fix would need four copies of the fallback. `latest` and `previous` stay the same: `shown` is already this row.
- T+1 still wins whenever it exists, so N1's switch at bed (00:50 → n17) holds.
- `todayView` (`web/src/lib/focus.ts`): the `plan.night === today` line now has to be true both before and after bed. The old line is `Last night's plan runs until its ${bed} bedtime. Today's workouts and naps show here after that.` (`focus.ts:318`). After bed, both of its sentences point at a bedtime that has passed. It becomes `Last night's plan is still on: in bed ${bed}, wake ${wake}. Today's workouts and naps show here with tonight's plan.` Both times use `clock(…, plan.timezone)`. The first step never parses the wake, so `todayView` checks it. When `wake_time_utc` does not parse, the line drops the wake clause: `Last night's plan is still on: in bed ${bed}. Today's workouts and naps show here with tonight's plan.` `clock` gets only times that parse, so it never throws and never shows a made-up time.
- Existing asserts, checked one by one against the new rule:
  - `web/tests/now.test.ts` N1 line 32 (00:30 → n16) is unchanged.
  - Line 33 (00:50 → n17) is unchanged: T+1 exists.
  - Line 36 (23:20 → n16) is unchanged.
  - Line 38 (`[]` → null) is unchanged.
  - Line 37 (`[n15]` at 23:20 on 12-15 → null) keeps null, but its data must change. The `row` helper copies the fixture's wake (2026-12-16T12:45Z) onto every row, so this night-12-15 row would wake on 12-16. That row cannot exist, and under the new rule it would give n15. The helper gains a 5th parameter `wakeUtc` (default: the fixture's). The n15 row on line 35 gets `"2026-12-15T12:45:00Z"`. This is logged as a data fix: the expected value does not change.
  - `web/tests/api.test.ts` N4, G9 and "falls back to the latest" are unchanged. Their rows have no `wake_time_utc`, and T+1 is present or the rows are empty.
  - `web/tests/focus.test.ts` line 253 → `"Last night's plan is still on: in bed 00:30, wake 08:40. Today's workouts and naps show here with tonight's plan."` (`plan.json`: bed 05:30Z, wake 13:40Z, Toronto).

**Defect 2: the chip is cut off.** `.chip` sets `white-space: nowrap`, and `.dl-sleep` hides what overflows. At 1280 px the block's inner width is about 168 px, and the chip is about 230 px.

- `styles.css`: `.dl-sleep .chip` gains `white-space: normal`, and nothing else. The chip is a column flex item with `align-self: flex-start`, so it is sized to fit its content but never wider than the block's inner width. With wrapping on, it wraps at spaces inside the block. That makes `max-width` redundant. The radius is a look choice (A14). The colours stay, so G3 and G4 are unchanged.
- The text stays as it is (`bedChip`, Design 7 wording, A3).

**Defect 3: Now covers "In bed".** `.dl-now` is 22 px tall: the tag is 0.75rem × 1.5 + 2 × 2 px. It spans the line's full width, with the tag at the right. Its top is `rel·28 − 7`. At 23:50 that is 324.3, the same as `sleep.top`, so the tag sits on "In bed 23:35".

- Rule: when the Now box `[now, now + 22]` overlaps any block on the line, the marker is the dot only, on the axis. The blocks are each pill `[top, top + 38]`, the wind block and the in-bed block. Overlap means `now < bottom && now + 22 > top`. The test runs on integer tenths of the rounded px that `dayline` returns (`Math.round(px * 10)`). So a box that only touches an edge does not overlap. One example: at 15:50, Now is 1003 tenths and the coffee pill's bottom is 623 + 380 = 1003 tenths. The dot spans x −6..8 px. Every block starts at x 16 px, so the dot never touches a block.
- `dayline.ts`: export `NOW_BOX = 22`. `Dayline` gains `nowTag: boolean`, true when the box overlaps no block. When `now` is −7 (outside the axis, so nothing is drawn), `nowTag` is true. `now` keeps its formula, so the G10 values 11.7, 385 and −7 are unchanged.
- `Dashboard.tsx` `RestOfToday` draws `.dl-now-line` and `.dl-now-tag` only when `d.nowTag` is true. The dot is always drawn when `d.now >= 0`, as today.
- Why this rule: pushing the in-bed text below Now would need up to about 70 px more height. That clips the Wake row on short nights. Moving the tag left would collide with the hour labels (00:00 sits at 328). The same overlap happens over pills and the wind block, and one rule covers all of them at no extra cost.

### Invariants this keeps

- A missing value stays null. A bedtime or wake that does not parse gives no fallback (G14). The Today card leaves out a wake that does not parse (G15).
- Plans are never overwritten. Nothing is written: `pickCurrent` only picks.
- Times show in the person's zone, 24-hour. Plan text shows as plain text.
- Every text/background pair stays at 4.5:1 or more: no new pair, no new literal colour (G3 and G4 unchanged).
- No new dependency, and no browser in the tests. The px gates come from `dayline.ts`, `bedChip` and numbers read from `styles.css`.

### Gates

The gates commit adds the stub `nowTag: true` (and `NOW_BOX`) to `dayline.ts`, so G17 fails on values. G14–G16 need no stub. All gates are `node --test`.

- **G14** `web/tests/now.test.ts`. Rows in Toronto:
  - n15: night 12-15, bed 2026-12-15T04:50Z, wake 2026-12-15T12:45Z.
  - n16-old and n16: the fixture (bed 04:35Z, wake 12:45Z on 12-16), created 10:00Z and 12:00Z on 12-15.
  - n17: night 12-17, bed 2026-12-17T04:35Z, wake 2026-12-17T12:45Z.

  Asserts on `pickCurrent([n15, n16-old, n16])`:
  - 00:30 on 12-16 → "n16" (null today).
  - 07:44 → "n16" (null today).
  - 07:45 → null.
  - 23:50 on 12-15 → "n16".

  Other asserts:
  - `[n15, n16, n17]` at 00:30 → "n17".
  - n16 with `wake_time_utc: ""` alone at 00:30 → null.
  - n16 with `bedtime_target_utc: ""` alone at 00:30 → null.
  - `nowCard(n16.plan, 00:30)` = `{ key: "bedtime_target", text: "Time to sleep. Lights out." }`.
  - `nowDetail(n16.plan, "bedtime_target", 00:30, TZ)` = "Wake at 07:45, in 7 h 15 min."

  Plus the N1 data fix in Design.
- **G15** `web/tests/focus.test.ts`:
  - Line 253: the exact new string in Design. It fails today on the old one.
  - New assert: `todayView({ ...plan, wake_time_utc: "" }, workouts, naps, "2026-12-15")` does not throw, and deep-equals `[{ heading: null, lines: lines(["Last night's plan is still on: in bed 00:30. Today's workouts and naps show here with tonight's plan."]) }]`. It fails today on the old string.
- **G16** new `web/tests/rest_fit.test.ts`. It reads `styles.css` (exact selector text, as `theme_css.test.ts` does), with a root of 16 px:
  - From the CSS: `:root` line-height 1.5. `.chip` font 0.75rem = 12 px, padding x 2 × 0.8em = 19.2, y 2 × 0.3em = 7.2. Its effective `white-space` is the declaration on `.dl-sleep .chip` if there is one, else `.chip`'s.
  - The narrowest inner width = min(320 − 2·28 − 52 − 16 − 2·14, (320 − 2·16) − 2·18 − 52 − 16 − 2·14) = min(168, 156) = **156**. Each number is read from the CSS: `.rest` basis 320, the `.card` clamp max 28 and min 18, the `.content` clamp min 16, `.dl` margin-left 52, `.dl-sleep` left 16 and padding-x 14. The second term is a 320 px phone.
  - All arithmetic is in integer tenths of a px, so no float lands at 156.00000000000003. The values: 72 per character (0.6em), 120 per character for the longest word (1.0em), 192 padding, 1560 limit.
  - For every `bedChip(c)`, c = −1439..1439: lines = the text if `nowrap`, else a greedy wrap at `Math.floor((1560 − 192) / 72)` = 19 characters.
  - Assert: max (longest line × 72 + 192) ≤ 1560. Today it is 42 × 72 + 192 = 3216, so it fails. After the fix it is 1560, from "23 h 59 min earlier" with 3 lines at most.
  - Assert: longest word × 120 + 192 = 7 × 120 + 192 = 1032 ≤ 1560.
  - Guard (passes today, its own `test("guard: …")`, in tenths): 200 + 2·336 + (3·180 + 72) + 212 + 3·40 = 1816 ≤ 1960, a 7 h block (7 × 280). The need line is 211.2, rounded up to 212 so the guard errs on the safe side.
- **G17** `web/tests/dayline.test.ts`, fixture `day-plan.json`, Toronto. First the block px, which pass today: sleep {324.3, 228.7}, wind {296.3, 28}, coffee 62.3, workout 202.3, height 588.

  `nowTag` by time (12-15 unless stated):

  | Time | Now px | `nowTag` | Why |
  |---|---|---|---|
  | 12:40 | 11.7 | true | |
  | 14:30 | 63 | false | coffee |
  | 15:50 | 100.3 | true | touches the coffee pill's bottom (100.3) |
  | 16:00 | 105 | true | |
  | 19:30 | 203 | false | workout |
  | 22:00 | 273 | true | |
  | 22:35 | 289.3 | false | wind |
  | 23:50 | 324.3 | false | in bed |
  | 00:30 on 12-16 | 343 | false | |
  | 03:00 on 12-16 | 413 | false | |
  | 08:00 on 12-16 | 553 | true | touches the in-bed block's bottom (553.0) |
  | 08:30 on 12-16 | 567 | true | |
  | 09:30 on 12-16 | −7 | true | off the axis, nothing drawn |

  Then a sweep of every minute from 12:00 on 12-15 to 08:59 on 12-16: `nowTag` = no overlap of `[now, now + 22]` with any returned block. The oracle compares integer tenths (`Math.round(px * 10)`), as the code does. The sweep skips minutes where `now` is −7. From the CSS: `.dl-now-tag` 0.75rem × 16 × 1.5 + 2 × 2 = 22 = `NOW_BOX`, and `.dl-now` left −6 plus `.dl-now-dot` width 14 = 8 < 16 (the left of `.dl-sleep` and of `.dl-pill, .dl-wind`).

  The screen wiring, read as text from `web/src/ui/Dashboard.tsx` (as `focus.test.ts` reads source files):
  - `className="dl-now-line"` and `className="dl-now-tag` each appear exactly once.
  - The text from the first `{d.nowTag && ` up to the next `</div>` holds both of them.
  - `className="dl-now-dot"` is outside that text and comes before it, so the dot stays under `d.now >= 0` alone.

  This part fails today: there is no `d.nowTag`. It is a deliberate text check, the only way to gate the wiring without a browser. A JSX refactor of the Now marker rewrites it in the same commit, and the rewrite is logged.

### Assumptions

- A11 Between last night's bed and its wake, with tonight's plan not made yet, last night's plan stays shown. Tonight's plan wins as soon as it exists (Q1).
- A12 The root font is 16 px. System sans bold averages at most 0.6em per character on the chip text: the browser check measured about 0.49em (230 px for 36 characters plus padding). No glyph is wider than 1.0em. The narrowest viewport supported is 320 px.
- A13 Inside any block, the Now marker is the dot only. The hero ("Right now · 23:50") and the page head still show the time. This goes beyond the report on purpose: only the in-bed block was reported. The pills and the wind block have the same overlap, and one rule covers all of them with no special case.
- A14 The wrapped chip keeps `.chip`'s 999 px radius. How a two-line pill looks is a look question, which the user left out of this change. Its text stays white on `#4338CA` either way (about 7.9:1).
- A15 The Today card leaves out a wake that does not parse, and the new `pickCurrent` step needs both times to parse. These go a little past the three reported defects on purpose. The old code had the same gap (`clock` on a bad wake), and the new line would hit it after bed. A missing value stays out; it is never guessed.

### Out of scope

- Look and feel, per the user's words: the sign-in panel's hard edge and missing sun, the "Bedtime in" head chip being faint at noon, and where the morning "Now" dot sits.
- On a night under about 6.5 h, the in-bed block's content can be taller than the block (181.5 px with a 3-line chip; 145.5 px with no wrap, as today), so the Wake row clips. This was not reported; it goes to `BACKLOG.md`.
- Playwright or any other browser test package (a dependency change).
- The shape of a wrapped chip: its radius, or a different chip design (A14).

### Open questions

- **Q1 (Stop and ask: it changes a rule `plans/day-plan.md` settled, Design phase 3 line 46 and gate N1, also in `docs/architecture.md` line 26).** Should `pickCurrent` keep last night's plan after its bedtime until its wake time, when tonight's plan does not exist yet, instead of returning nothing ("Tonight's plan is on its way")? **Recommended: yes**, with tonight's plan still winning as soon as it exists, so N1's own asserts keep their values. The design above is written for this answer. If the answer is no, defect 1 is not fixed, and G14 and G15 are dropped.
  - Change 1 stays unfrozen until the user answers Q1. No Change 1 gate is committed before then. The answer is logged under `## Decisions`.

## Review round 4

Change 1 only. Three lenses (risk high), each cross-checked. Findings copied as written; a repeat is kept once and marked; disputes sit under the finding they dispute.

### invariants

1. **medium** — Design, defect 1, `todayView` text. The new line calls `clock(plan.wake_time_utc, plan.timezone)`. In the before-bed path `pickCurrent` returns the row without ever parsing `wake_time_utc`. `clock` (`web/src/lib/time.ts` line 59) passes `Date.parse(at)` straight to `Intl`, so a missing or unparseable wake gives NaN. That either throws a RangeError in the Today card or shows a made-up time. This breaks "a missing value stays null; never fill it with a guess". The plan guards the wake only inside the new `pickCurrent` step (G14). Smallest fix: when the wake does not parse, `todayView` leaves out the wake clause (`Last night's plan is still on: in bed 00:30.`) or shows DASH. Add one G15 assert for it.

2. **low** — Q1 and Goal 1 / G14 / G15. Q1 is a Stop-and-ask item (product direction, and it changes a rule `plans/day-plan.md` settled). The Goal, Design and Gates are written as if the answer were already yes. This is fine as a draft, but the plan must not freeze, and no gate may be committed, until the user answers. Smallest fix: add a line under Q1, "Plan stays unfrozen until answered", and log the answer under `## Decisions`.

3. low. SAME AS gates #3 (kept there).

### gates

1. **Medium.** Gates, G17 and Defect 3. G17 tests only `dayline().nowTag`. Nothing checks that `RestOfToday` in `web/src/ui/Dashboard.tsx` uses it. Today the `.dl-now-line` and `.dl-now-tag` spans (lines 308-310) are drawn whenever `d.now >= 0`. An implementer can add `nowTag` to `dayline.ts`, pass G17 and leave the screen unchanged, and the defect stays. The plan says "no browser in the tests", so this needs a text gate. Smallest fix: add to G17 a read of `Dashboard.tsx` (the repo already does this in `focus.test.ts` and `theme_css.test.ts`). Assert that `dl-now-tag` and `dl-now-line` appear only inside a `d.nowTag &&` guard, and that `dl-now-dot` stays under `d.now >= 0` alone. It fails today.

2. **Low.** G16 float comparisons. "Longest line x 7.2 + 19.2 <= 156" is an equality case: 19 x 7.2 + 19.2 is exactly 156.0 on paper. In doubles it can land at 156.00000000000003 and fail after a correct fix. `floor((156 - 19.2) / 7.2)` can likewise give 18 instead of 19. Smallest fix: do the arithmetic in tenths of a px as integers (72 per char, 192 padding, 1560 limit), or compare with a 1e-9 tolerance and compute the wrap width with `Math.floor(x + 1e-9)`.

3. **Low.** G17 and Design 3: `nowTag` is unspecified when `d.now` is -7 (now outside the axis, as in G10's 09:00 case). A pill pinned at top 0 can overlap [-7, 15], so `nowTag` would read false, but nothing is drawn. The sweep starts at 12:00 and the table has no such row. Smallest fix: state that `nowTag` is meaningful only when `now >= 0`, and have the gate skip it for -7 (or fix it to true).

4. **Low.** G16 and A14: the 10 px radius and `max-width: 100%` are in the CSS fix but not gated. Only the effective `white-space` and the width model are. A dropped radius would pass. Smallest fix: either assert the two declarations on `.dl-sleep .chip` in G16, or drop them from the plan as untested decoration (`max-width` is redundant for a `flex-start` flex item that wraps).

5. **Medium** (from invariants #1). G15 covers only the happy string. No gate covers `todayView` with a wake that does not parse, where `clock` gets NaN. The fix there (leave out the wake clause or show DASH) needs its own G15 assert, with `wake_time_utc: ""`, that expects no throw and no invented time. It fails today only once the new string exists, so it must be written against the new design. SAME AS invariants #1 for the plan defect; this is its gate.

### scope

1. **Low** — Gates, G16 guard. The "guard" test (181.52 ≤ 196, a 7 h block) passes today and guards a case nobody reported. The plan's own Out of scope says nobody reported short-night clipping. Smallest fix: drop the guard. Log the short-night case in BACKLOG.md only.

2. **Low** — Gates, G16. The gate re-derives layout from CSS: the 156 px width from five CSS values, a greedy wrap model, and 2879 chip values. The fix is one CSS line. A smaller gate would assert that `.dl-sleep .chip` sets `white-space: normal` and `max-width: 100%`, then check the longest word (103.2) against 156. The wrap simulation is the part that goes beyond the task. Smallest fix: cut the greedy-wrap sweep. Keep the CSS-declaration assert and the longest-word assert.

   - gates: DISPUTE scope #2: asserting only `white-space: normal` and `max-width: 100%` is a shape check. AGENTS.md says to assert the invariant (the chip fits, in px), not the shape. The wrap sweep is what fails today for the right reason (321.6 > 156). Keep it. Finding 2 above (integer tenths) is the smaller fix for its fragility.

3. **Low** — Design, defect 1, `todayView`. The new string adds a sentence ("Today's workouts and naps show here with tonight's plan.") that the old string may already carry. The change is only needed to make the first half true after bed. Smallest fix: change only the part that is now wrong, and keep the rest of the old text word for word. The G15 string then changes less.

4. **Low** — Design, defect 3 and A13. Hiding the line and the time tag whenever the box overlaps any block (pills, wind, in-bed) is a bigger behavior change than the reported case, which is the in-bed block only. The pill and wind overlaps were not reported. The plan says it chose one rule to cover them, so it is a deliberate extension. Smallest fix: either say in the plan that this goes beyond the report and log it as an assumption, or limit the rule to the in-bed block. Limiting it makes the G17 table smaller (the coffee, workout and wind rows become true).

   - gates: DISPUTE scope #4: it does not make the gate smaller in a way that helps. G17's sweep already covers every block with one oracle, and the rule is one loop in `dayline.ts`. Limiting it to the in-bed block adds a special case to both code and gate. Keep the rule and log it as an assumption (A13 already does).
   - invariants: DISPUTE scope #4: the wider hide rule keeps the invariants. The page head and hero still show the time (A13), so no data is dropped. I do not dispute that it exceeds the report. That is a scope call, not an invariant one.

5. **Low** — Design, defect 2 and A14 (added after cross-check; SAME AS gates #4 in part). `max-width: 100%` is redundant for a wrapping flex item, and `border-radius: 10px` is a look choice, which the user ruled out of this change. Smallest fix: keep only `white-space: normal`. If the radius stays, keep it as a logged assumption and gate the declaration, as gates #4 says.

## Decisions round 4

- invariants #1 (medium): **Applied.** Checked: `clock` (`web/src/lib/time.ts:59`) passes `Date.parse(at)` straight to `parts`, and the before-bed step of `pickCurrent` never parses the wake. `todayView` now drops the wake clause when it does not parse. Also closed a second hole I found while checking: the new step could hand back a row whose bedtime does not parse, so that step now needs both times to parse (Design, Invariants, G14 adds a `bedtime_target_utc: ""` assert).
- invariants #2 (low): **Applied.** Under Q1: Change 1 stays unfrozen, and no Change 1 gate is committed until the user answers. The status line stays a draft.
- invariants #3 (low): **Applied**, same as gates #3.
- gates #1 (medium): **Applied.** Checked: `Dashboard.tsx:306-311` draws the line and the tag whenever `d.now >= 0`, and `focus.test.ts:37` already reads source files. G17 now reads `Dashboard.tsx`: the line and tag each appear once, after `{d.nowTag && `, and the dot comes before that guard. It fails today.
- gates #2 (low): **Applied.** G16 does all its arithmetic in integer tenths of a px (72, 120, 192, 1560), so it cannot fail on float noise. The guard rounds the 211.2 need line up to 212.
- gates #3 (low): **Applied.** Checked: `dayline.ts:73` gives −7 past the window, and a pill pinned at 0 would overlap `[−7, 15]`. `nowTag` is true when `now` is −7. G17 adds a 09:30 row (−7, true), and the sweep skips −7.
- gates #4 (low): **Applied** (the grader's second option, also scope #5). `max-width` and the 10 px radius are dropped from the fix, so there is nothing ungated left. A14 now keeps `.chip`'s radius as a look question, and Out of scope names it.
- gates #5 (medium): **Applied.** G15 adds `todayView` with `wake_time_utc: ""`: no throw, and the exact string with no wake clause.
- scope #1 (low): **Rejected.** The guard covers a risk this fix creates: wrapping makes the chip up to 2 lines (36 px) taller than today's single line. Without the guard, the fix could clip the Wake row on an ordinary 7 h night with no gate going red. Nights under 6.5 h stay in BACKLOG, as planned.
- scope #2 (low): **Rejected.** Resolves the dispute for gates. Checking only the declarations is a shape check (`AGENTS.md`: assert numbers, not shape). The wrap sweep is the part that fails today for the right reason: 3216 > 1560 tenths. Its float weakness is fixed by gates #2. The `max-width` assert the finding proposes is moot: `max-width` is no longer in the fix.
- scope #3 (low): **Rejected.** Both halves of the old line are wrong after bed. "Runs until its 23:35 bedtime" names a time that has passed. "Show here after that" points at that same past bedtime. Keeping either part word for word would keep a false line.
- scope #4 (low): **Applied another way.** Resolves the dispute in favour of the gates and invariants view: the rule stays for every block. A13 now says plainly that it goes beyond the report, and why. Limiting it to the in-bed block would add a special case to `dayline.ts` and to G17, and would leave the same overlap over the pills and the wind block.
- scope #5 (low): **Applied**, same as gates #4: only `white-space: normal` stays.

Q1 hits Stop-and-ask: it changes a rule `plans/day-plan.md` settled. It stays open under Open questions for the user. Change 1 freezes only after Q1 is answered and the answer is logged here. No other finding hits a Stop-and-ask item.

## Review round 5

Change 1, the parts changed after round 4. Three lenses (risk high), each cross-checked. Every round 4 fix was checked and landed (invariants and gates lenses re-derived the numbers). Findings copied as written; disputes sit under the finding they dispute.

### invariants

No findings.

### gates

1. **medium** — Gates, G17 sweep. The sweep compares `now` with block edges in floats, and some minutes land exactly on an edge, where "no overlap" is the right answer. Examples: 15:50 gives now 100.3 and the coffee bottom is 62.3 + 38; 20:50 gives 240.3 and the workout bottom is 202.3 + 38; 08:00 on 12-16 gives 553.0 and the sleep bottom is 324.3 + 228.7. `now < bottom` on doubles can read true there when the decimals say equal, so a correct fix can fail the gate (the same float trap round 4 closed for G16). Smallest fix: say in G17 and in the `dayline.ts` rule that the overlap test runs on integer tenths (`Math.round(px * 10)`), in both the code and the sweep oracle. Add 15:50 (`nowTag` true) as a table row to pin the edge.

2. **low** — Gates, G17 screen wiring. "Both come after the first `{d.nowTag && `" is an order check only. An unrelated earlier `{d.nowTag && …}` (or one wrapping the dot) satisfies it. Smallest fix: also assert that the text from the first `{d.nowTag && ` up to the next `</div>` holds both `dl-now-line` and `dl-now-tag`, and that `className="dl-now-dot"` is outside it.

   - scope: SAME AS gates #2 (topic); DISPUTE gates #2 (fix direction): a stricter text check makes it more brittle, and the "guard outside the dot" rule is already pinned by the order check.

### scope

1. **Low** — Design defect 1, `todayView` wake-less branch, and G15 second assert. The round-4 fix added a second string variant and a gate for a wake that does not parse. That path is only reachable if the first step of `pickCurrent` returns a row before bed with a bad wake. This is a hole the old code had too (`clock` on a bad wake). It goes past the three reported defects. Smallest fix: keep it, since it is a few lines and stops a throw in the new line, but log it as an assumption (A15) so the PR names it. Or drop the clause and show `DASH` for the wake, which is one string, not two.

   - invariants: scope #1: DISPUTE scope #1 (in part): the wake-less branch is not extra. It enforces "a missing value stays null; never fill it with a guess", and without it `clock` on a bad wake throws in the Today card. Keep it. Naming it as an assumption in the plan is fine and does not conflict.

2. **Low** — Gates, G17 screen-wiring text asserts ("each appears exactly once", "comes after the first `{d.nowTag && `", "dot before the guard"). These pin JSX layout, not behavior. A harmless reformat (a `d.nowTag ? … : null`, or a small helper component) fails the gate. Smallest fix: assert only that `Dashboard.tsx` contains `d.nowTag` and that `dl-now-tag` is not outside it, or say in the plan that the gate is a deliberate text check to be rewritten if the JSX is refactored.

   - gates: DISPUTE scope #2: without a text gate on `Dashboard.tsx`, G17 can pass with `nowTag` computed and the screen unchanged (round 4 gates #1, medium). A text check is the only no-browser way to gate the wiring. Rewriting it after a JSX refactor is a fair cost. My #2 below tightens the check and does not loosen it. Keep a text gate, and add one line to the plan that it is a deliberate text check.

3. **Low** — Design defect 1, `todayView`. The new line also rewrites the second sentence ("Today's workouts and naps show here with tonight's plan."). Decision scope #3 says both halves of the old line were wrong. The plan does not show the old line, so this cannot be checked from the plan alone. Smallest fix: quote the old string once in Design, so the reader can see that the second sentence had to change.

   - gates: DISPUTE scope #3: the old string is in the code (`web/src/lib/focus.ts:318`, `web/tests/focus.test.ts:253`: "Last night's plan runs until its 00:30 bedtime. Today's workouts and naps show here after that."). G15 pins the new string, so the gate is exact either way. No gate effect.

## Decisions round 5

- gates #1 (medium): **Applied.** I checked the numbers: at 15:50, Now is `r1(107.33 − 7)` = 100.3. The coffee bottom is 62.3 + 38, and in doubles that sum may not equal 100.3. 20:50 and 08:00 on 12-16 hit the same kind of edge. The overlap test now runs on integer tenths (`Math.round(px * 10)`), in `dayline.ts` and in the sweep oracle alike. G17 adds 15:50 (100.3, true) and 08:00 on 12-16 (553, true), to pin both edges.
- gates #2 (low): **Applied.** The wiring check now also needs the text from the first `{d.nowTag && ` to the next `</div>` to hold the line and the tag, with the dot outside it. Before, any unrelated earlier guard would have passed.
- scope #1 (low): **Applied** (the grader's first option). The wake-less branch stays, and A15 names it, so the pull request lists it. This resolves the invariants dispute in the same direction: the branch keeps "a missing value stays null", so it is not cut and not replaced by DASH.
- scope #2 (low): **Applied another way.** This resolves the dispute with gates #2 for the gates lens: a text gate stays, because it is the only way without a browser to catch an unchanged screen (round 4 gates #1). The tighter form from gates #2 is used. Per this finding's second option, G17 now says it is a deliberate text check: a JSX refactor of the Now marker rewrites it in the same commit, and the rewrite is logged.
- scope #3 (low): **Applied.** Design now quotes the old line (`focus.ts:318`) and why both of its sentences are wrong after bed. This resolves the dispute: the gates lens is right that this has no effect on any gate. Still, quoting one line lets a reader check the decision from the plan alone.

Q1 stays open under Open questions for the user, and the status stays a draft. Change 1 freezes only after Q1 is answered and the answer is logged. No finding in this round hits a Stop-and-ask item.

## Review round 6

Change 1, the parts changed after round 5. Three lenses (risk high). Each checked that the round 5 fixes landed: the gates lens re-derived the G17 table in tenths (15:50: 1003 = 623 + 380; 08:00 on 12-16: 5530 = 3243 + 2287) and the Dashboard.tsx text check. No lens found anything, so there was nothing to cross-check.

### invariants

No findings.

### gates

No findings.

### scope

No findings.

## Decisions round 6

Nothing to decide. Every finding of rounds 4 to 6 is decided. Change 1 freezes as soon as Q1 is answered and the answer is logged here; until then no Change 1 gate is committed.
