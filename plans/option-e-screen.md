# option-e-screen: the "Coach and day timeline" screen, coloured by time of day

_Status: draft 2026-12-25. Risk: high._ Asked by the user, 2026-12-25: "go with option E, but I also want to the whole feel of the app to change color depending on the time of the day, (e.g noon is very bright app scree, and midnight is like very dark, dawn is rising sun vibes, dusk is setting sun vibes, and etc)", then "Yes, start the plan". Design: `plans/option-e-screen.mockup.html` (artboard "Option E"). Its markup is the layout; its script logic is ported, not its sample numbers or times.

## Goal

1. The dashboard becomes option E: a "Right now" hero with a sky (sun wake→bed, moon bed→wake), title, detail and a Coach line; a sleep-debt card; a "How we picked these times" card; a "Rest of today" timeline. Why: the user chose it.
2. Every screen (sign-in, onboarding, dashboard, settings) is coloured by the time of day, following the person's own wake and bed, not real sunrise. Why: the user asked; sunrise needs a location we do not store.
3. Every text stays readable at every minute, in every look. Why: colours move all day; one bad minute is unreadable text.
4. A Look setting: Follows the time / Always light / Always dark. Why: in the design.
5. Nothing the page shows today is lost; the page still shows only what can change sleep. Why: `plans/sleep-focus-page.md`.

**Done when** G1–G12 pass after failing first, `make test-full`, `vet`, `lint`, `build` exit 0, and `docs/architecture.md` (Web app) and `docs/project.md` (Style) say how the theme works.

## Design

### 1. Plan times, and no plan

- Shown plan = `tonight.plan ?? tonight.latest` (as `TonightCard` today). Its times come from `*_utc`, shown with `clock(…, me.timezone)` (person's zone, 24-hour).
- New `web/src/lib/sky.ts`: `skyTimes(row: Recommendation | null, tz)` → `{ wake, bed }` in hours from `wake_time_utc`/`bedtime_target_utc`. No plan, or wake = bed → `DEFAULT_WAKE = 6.75`, `DEFAULT_BED = 22.75` (the hours the mockup's stops are tuned for). `hourIn(tz, now)` is the clock in hours.
- The `tonight` read moves from `Dashboard.tsx` to `App.tsx` (same `readDeps("tonight", …)`), run only on the dashboard and settings screens, and is passed to `Dashboard` as a prop. One read feeds the theme and the page. `useLoad`/`useNow` move to `web/src/ui/common.tsx`.

### 2. Colours follow wake and bed

- New `web/src/lib/theme.ts`: `mix`, `lum`, `contrast`, `readable`, `settle`, `inkFor`, `themeAt` (the 12 stops, smoothstep), ported as is.
- `themeHour(h, wake, bed)` in `sky.ts` warps the clock onto the stops' 06:45/22:45 day. Day length `d = (bed − wake) mod 24`, `x = (h − wake) mod 24`. Day (`x < d`): `t = x/d`, hour `6.75 + 16t`. Night: `t = (x − d)/(24 − d)`, hour `(22.75 + 8t) mod 24`. So wake is always sunrise and bed always night, for any times, bed after midnight included. The same `t` places the sun or moon: `skyBody(h, wake, bed)` → `{ kind: "sun"|"moon", left: t×100 (%), top: 132 − 440·t·(1−t) (px), low }` (`low` = sun within 1.5 h of wake or 3.5 h of bed).
- `themeVars(look, h, wake, bed)` → every colour token as a CSS variable (`--t-page`, `--t-card`, `--t-ink`, `--t-sub`, `--t-label`, …), derived as in the mockup's `renderVals`. Additions for the real page: `badBg`/`badInk` (error notices), `heroMid` mixed toward `card` until `ink` reads on it, `footInk` (text on the bare page).
- Because colours depend only on the warped hour, checking every minute of it covers every wake/bed (G3).
- Arc labels: day "06:45 wake" / "22:45 bed", night swapped, from the shown plan (A2).

### 3. One place, every screen

- `App.tsx` runs one effect: `document.documentElement.style.setProperty` for each `themeVars` entry, plus `color-scheme` light or dark. All screens (Auth, Onboarding, loading, Settings, dashboard) inherit it.
- Signed out or onboarding: browser zone (`browserZone()`), default wake/bed (A1).
- `styles.css`: every text colour and every background that text sits on is a `var(--t-…)`. Fixed colours remain only for decoration with no text (`.stars`, sun, moon, skeleton) and the in-bed block (`#4338CA`, white text; its pairs are in the list). `TEXT_PAIRS` in `theme.ts` lists every text/background pair the page uses, each with its CSS selectors in a comment. The auth form sits in a `card`; the auth hero becomes the sky (`top`→`heroMid`) (A8). Passed items lose `opacity`; they use `sub` and line-through (A9).
- Colours step once a minute (`useNow(60_000)`, the mockup's rate). A 1 s `transition` on colours and the sun is removed by the existing `prefers-reduced-motion` rule (`animation`/`transition: none !important`), so Reduce Motion gets no animation.

### 4. Look setting

- `settings.ts`: `lookFrom(settings)` → `"time" | "light" | "dark"`; missing or anything else is `"time"`. `withLook(settings, look)` keeps every other key (PUT replaces settings whole, as `withAiAdvice`). Light = `themeAt(12.5)`, dark = `themeAt(0)`, as the mockup.
- `Settings.tsx`: a `LookCard` with three buttons (`aria-pressed`), saved through `api.updateUser`. Never `localStorage` or a cookie.
- Gateway: `UserInput.Normalize` runs `jsonObject` (any object) and `jsonBoolKey` for `ai_advice` only, so `look` passes. No gateway change (A7).
- Demo users have no Settings tab: they get `"time"`. Nothing else changes for them.

### 5. Hero: right now, Coach

- Title: `nowCard(plan, now).text` (existing, advice text included). New `nowDetail(plan, key, now, tz)` in `now.ts`: "In 1 h 20 min." for an item ahead, then the first `whyLines` line if any; after bed, "Wake at 06:45, in 7 h 10 min." The mockup's research sentences are not copied (A10). "Why now" details stay.
- No plan: the sky (defaults) and "Your first plan is on its way" (today's text).
- New `web/src/lib/coach.ts`: `coachLine(sleptSeconds, needHours, bedChangeMin)`, code-made only: "You were 48 min short of your 8 h need last night." / "…slept 20 min more than…" / "You met your 8 h need last night." / "No sleep recorded for last night yet.", then " Tonight's bedtime is 15 min earlier than last night's plan." when known. Nothing known → null, no Coach box. Plan text shows as plain text only.
- Warnings (`warningLines`) show under the Coach when the plan is tonight's.

### 6. Sleep debt, 14 nights

- `focus.ts`: `sleepDebt(rows, today, need, days = 7)` gains `days`; same rules (shortfall and extra never netted, a missing night not counted). New `debtCard(rows, today, need)` → `{ debt, change, note, extra }` strings for `days = 14`: `change` = debt(today) − debt(today − 1), both with today's need, as "+42 min" / "−12 min" / "no change"; DASH when last night (today) has no sleep, since then the window only loses a night. `note` = "(13 of 14 nights recorded)" when short. `extra` = the extra-sleep line over 14 nights.
- `recentNights` already reads D−28..D: enough for D−14..D. No new route, no worker change.
- The 7-night line goes: `lastNightView` no longer returns a "Sleep debt" section (A4).
- The card's "Last night": `duration(main_sleep.total_sleep_seconds)`, "23:10 to 06:52 · need 8 h" (`clock` in `me.timezone`); DASH for each missing part.

### 7. "15 min earlier than last night"

- The `tonight` read covers nights D and D+1 (`to` is exclusive in `store.go`). When the shown plan is night D+1, night D's plan is in the rows. `api.tonight` adds `previous`: the newest row of the night before the shown one, or null.
- It compares planned bedtimes, the thing the 15-minute rule moves. `bedChange(row, previous, tz)` in `coach.ts` = minutes after 18:00 of each bedtime in `tz`, tonight minus last. Chip: "15 min earlier than last night's plan" / "20 min later…" / "Same as last night's plan". No previous → no chip (A3). Built.

### 8. Rest of today, and kept content

- New `web/src/lib/dayline.ts`: `dayline(plan, now, tz)` → px for a window from 12:00 to `ceil(wake + 1 h)`, 28 px an hour; hour labels every 6 h at `k·168 − 8`; coffee and workout pills at `hours·28 − 10`, 38 px tall, pushed so none overlaps (min 4 px gap above the wind block), an item before 12:00 pinned at 0; wind block from wind-down to bed (min 28 px); sleep block bed to wake; "Now" at `rel·28 − 7`, `rel` = hours since 12:00, −7 when outside the window. Bed between 08:00 and 12:00 → null: the list only.
- Under the axis, `<details>` "Every step today" lists `dayStrip` (day items and advice), so the morning items stay (A6).
- Kept, placed in option E (A6): the confidence chip, explanation, tips, reasons with chips (Your nights / Research / Rule) and "Latest plan, night of…" in "How we picked these times"; `TodayCard` (workouts, naps) under it; `LastNightCard` stats, bed-and-wake table and "far from usual" behind "See the night" (native `<details>`); "Times are in …" as the footer.

## Invariants this keeps

- A missing value stays null: DASH, no line, or no chip; never 0 (G7, G11).
- Token only in `sessionStorage`; the look lives in `users.settings` through `createApi` (G5).
- Plan and model text show as plain text only.
- Times in the person's zone, 24-hour.
- The page shows only what can change sleep; no data is dropped (Design 8).
- No outside URL (system fonts); no new dependency; plans read, never written.
- New, stated in the PR and `docs/project.md` Style: every text/background pair is at least 4.5:1 at every minute, in every look.

## Gates

Each new lib file starts as a stub in the gates commit, so gates fail on numbers, not imports. All unit, `node --test`.

- **G1** `web/tests/theme.test.ts`: `mix("#000000","#FFFFFF",0.5)` = `#808080`; `contrast("#FFFFFF","#000000")` = 21; `contrast("#767676","#FFFFFF")` = 4.54 (2 dp); `inkFor("#FFFFFF")` = `#12151F`, `inkFor("#000000")` = `#F8FAFC`; `readable` result ≥ 4.5 on 3 sample pairs; each of the 12 `themeAt` stops gives its own colours (after `settle`) at its hour.
- **G2** `web/tests/sky.test.ts`: `themeHour` = 6.75 at wake, 22.75 at bed, 14.75 mid-day, 2.75 mid-night, for (06:45, 22:45), (05:00, 21:00), (09:30, 01:30). `skyBody` at those mid points: left 50.00 %, top 22.0 px; at wake: sun, left 0, top 132.
- **G3** `web/tests/theme.test.ts`: min WCAG ratio ≥ 4.5 over every `TEXT_PAIRS` pair (heroMid→card gradient at 5 points) × 3 looks × (a) every 15 min of the day for wake/bed (06:45, 22:45), (05:00, 21:00), (09:30, 01:30), (07:30, 20:30), (05:30, 00:30), (14:00, 06:00); (b) every minute of the warped hour (1440). Asserts the check count = 96·6·3·P + 1440·3·P and P ≥ 24.
- **G4** `web/tests/theme_css.test.ts` reads `styles.css`: 0 `color`/`background` declarations with a literal colour outside the allow-list (`.stars`, `.sky-sun`, `.sky-moon`, `.skeleton`, `.dl-sleep`); 0 `opacity` below 1 outside `:disabled` and `.stars`; every rule setting both `color: var(--a)` and `background: var(--b)` has `[a, b]` in `TEXT_PAIRS`; every `--t-` name used is a `themeVars` key.
- **G5** `web/tests/settings.test.ts`: `lookFrom` of `undefined`, `{}`, `{look:"x"}` = `"time"`, `{look:"dark"}` = `"dark"`; `withLook({ai_advice:false, onboarding_step:"done"}, "light")` deep-equals the 3 keys; `themeVars("light", h, …)` equal at h = 0, 12, 18.5; same for dark.
- **G6** `web/tests/sky.test.ts`: `skyTimes(null)` = {6.75, 22.75}; a plan with wake 05:30Z, bed 21:45Z in `Europe/Paris` → {6.5, 22.75}; wake = bed → defaults.
- **G7** `web/tests/focus.test.ts`: need 8 h, D−14 = 480, D−13..D−1 = 450, D = 438 min → debt "7 h 12 min", change "+42 min"; D missing → change DASH, note "(13 of 14 nights recorded)"; need null → DASH; `lastNightView` returns 0 "Sleep debt" sections (two old asserts move to this spec in the build commit, logged).
- **G8** `web/tests/coach.test.ts`: `bedChange` 23:00 → 22:45 = −15; 23:50 → 00:10 = +20; no previous → null; the three chip texts.
- **G9** `web/tests/api.test.ts`: fake fetch with rows for D (2 rows) and D+1 → `previous` = newest D row; only D+1 rows → null.
- **G10** `web/tests/dayline.test.ts`: mockup times → coffee 46, workout 186, wind 273/28, sleep 301/224, height 560, labels [−8, 160, 328, 496], Now at 12:40 = 11.7; workout 21:15 → top 231; wake 10:00 → height 644; caffeine 11:00 → top 0; bed 09:00 → null.
- **G11** `web/tests/coach.test.ts`: `coachLine` for 432/500/480 min and null sleep, with and without −15, gives the exact strings above; all unknown → null.
- **G12** `web/tests/now.test.ts`: `nowDetail` at 12:40 before a 14:00 cutoff = "In 1 h 20 min." (+ reason text when the plan has one); at 23:35 after a 22:45 bed, wake 06:45 = "Wake at 06:45, in 7 h 10 min."

Reduce Motion is held by the existing CSS rule; checked by hand, not gated (it passes today).

## Assumptions

- A1 Signed out, onboarding, or no plan: default wake 06:45, bed 22:45; signed out uses the browser's zone.
- A2 The sun follows the shown plan's wake and bed, and the arc labels show those times. On the day, that wake may be tomorrow's alarm, not this morning's.
- A3 "Last night" in the chip means last night's planned bedtime, worded "than last night's plan". Hidden when that plan is not in the read (after midnight, before last night's bed).
- A4 The 14-night debt replaces the 7-night line; the extra-sleep line stays, over 14 nights.
- A5 The Coach is code-made; the plan's explanation stays in "How we picked these times".
- A6 All current content is kept, placed as in Design 8.
- A7 `settings.look` is not checked by the gateway; a bad value reads as "time".
- A8 The sign-in form moves into a card; its hero becomes the sky.
- A9 Passed items are no longer faded with opacity (it breaks 4.5:1).
- A10 Health claims in the mockup's detail text are not copied.

## Out of scope

Real sunrise and sunset (needs location: a privacy stop-and-ask). Gateway or worker changes, new routes. Web fonts. The OS dark-mode preference.
