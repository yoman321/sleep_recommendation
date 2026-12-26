# phone-section-tabs: a bottom tab bar on phones and tablets, and two layout bugs

_Status: draft 2026-12-26. Risk: high._ Asked by the user, 2026-12-26, through the top session, after seeing the main screen at phone size: "we shouldn't need to scroll, make bottom sections icons to click which navigates to the corresponding section".

**Decided by the user (D-user, 2026-12-26):** 5 tabs: Now (hero: sky, Right now, Why now, Coach, warnings), Sleep (debt + last night, "See the night"), Day (Rest of today + Every step), Today (Today, before bed), Why (How we picked these times). A tap switches the view; only that section shows; a tall section scrolls in its own box; the document never scrolls vertically. Now is selected on open, always. Tabs at viewport width ≤ 1024 px; wider keeps today's layout.

## Goal

1. At ≤ 1024 px the main screen is a long page. Why: the user does not want to scroll to reach a section.
2. With "See the night" open, the page is 415 px wide on 360–390 px phones. Why: sideways scroll; `.stats` is `1fr 1fr` at ≤ 480 px and `.stat-value` is `nowrap`, so a column needs ~177 px.
3. The day line's "Now" tag covers the wind-down or in-bed time (about 22:35–00:30). Why: it hides the time the person needs most then.
4. The page must clear the iPhone notch and home bar once it draws edge to edge. Why: the tab bar sits at the bottom edge.

**Done when** G1–G4 fail first, then pass; `make test-full`, `vet`, `lint`, `build` exit 0; the browser check (Design 5) shows its numbers in the PR; `docs/architecture.md` (Web app) and `handoff.md` are updated.

## Design

### 1. Tabs at ≤ 1024 px

- New `web/src/lib/tabs.ts`, no React: `TABS` = `[{id:"now",label:"Now",icon:"alarm"}, {id:"sleep",label:"Sleep",icon:"moon"}, {id:"day",label:"Day",icon:"calendar"}, {id:"today",label:"Today",icon:"bolt"}, {id:"why",label:"Why",icon:"info"}]`; `FIRST_TAB = "now"`; `TAB_MAX = 1024`; `TAB_QUERY = "(max-width: 1024px)"`, built from `TAB_MAX`; `nextTab(id, key)`: `ArrowRight`/`ArrowLeft` move one, wrapping; `Home` gives the first tab, `End` the last; any other key gives null.
- `Dashboard.tsx`: a local `useTabbed()`. Its `useState` starts from `window.matchMedia(TAB_QUERY).matches`, and a `change` listener keeps it current (DOM lib, in `tsconfig.json`). It lives here, not in `common.tsx`, which is on the Auto-merge list and needs no edit. `const [tab, setTab] = useState(FIRST_TAB)`: React state only. No storage (lint bans `localStorage`), no hash (`screens.ts` owns the hash). It starts at Now on every mount.
- Not tabbed: today's JSX, unchanged. Tabbed: `<div className="dash dash-tabbed">` holds `.dash-head`, then five `<div role="tabpanel" id="panel-<id>" aria-labelledby="tab-<id>" tabIndex={0} className="tab-panel" hidden={tab !== id}>`, then `<div role="tablist" aria-label="Sections" className="tabbar">` with one `<button role="tab" id="tab-<id>" aria-selected aria-controls="panel-<id>" tabIndex={selected ? 0 : -1}>` per tab: icon, then a `<span>` label. Panels: Now `Hero`; Sleep `DebtCard`; Day `RestOfToday`, then the `.dash-foot` zone line; Today `TodayCard`; Why `PickedCard`, or, when it renders nothing, `<p className="muted">How the times were picked shows here once a plan is made.</p>` (A5).
- Why tabs, not `aria-pressed` buttons: the bar picks which one region shows; readers say "Sleep, tab 2 of 5, selected". Arrow keys select and focus (`nextTab`, then `.focus()`). Panels stay mounted and `hidden`, so "See the night" and each panel's scroll survive a switch.
- `Icons.tsx`: new `Info` (circle, "i"). The screen maps the lib's icon names to `Alarm`, `Moon`, `Calendar`, `Bolt`, `Info`.
- `styles.css`, with no media query. `.dash-tabbed` exists only when `TAB_QUERY` matches, so the number lives once, in `tabs.ts`:
  - `body:has(.dash-tabbed) { min-height: 0 }`. On iOS, `100vh` is taller than the visible area, so the body would scroll.
  - `.shell:has(.dash-tabbed) { display: flex; flex-direction: column; height: 100vh; height: 100dvh; overflow: hidden }`. `.content` there: `flex: 1; min-height: 0; display: flex; flex-direction: column; padding-top: 12px; padding-bottom: 0`. `.dash-tabbed`: `flex: 1; min-height: 0; display: flex; flex-direction: column`.
  - `.tab-panel { flex: 1; min-height: 0; overflow-y: auto; overscroll-behavior: contain; padding-bottom: 12px }`; `.tab-panel[hidden] { display: none }`.
  - `.tabbar`: `display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); column-gap: 4px; padding-left: 8px; padding-right: 8px; padding-top: 6px; padding-bottom: max(6px, env(safe-area-inset-bottom))`; `margin: 0 calc(-1 * clamp(16px, 4vw, 40px))`, so it runs edge to edge; `background: var(--t-page)`; `border-top: 1px solid var(--t-pageLine)`.
  - `.tab`: a column of icon and label; `min-height: 56px; min-width: 44px`; `background: transparent; color: var(--t-footSub)`; 0.75rem, weight 700, radius 14px. `.tab[aria-selected="true"] { background: var(--t-btnBg); color: var(--t-btnInk) }`, the top bar's current-page look.
- Colours: no new pair. In `web/src/lib/theme.ts` `TEXT_PAIRS`, `.tab` joins the footSub/page entry and `.tab[aria-selected="true"]` joins the btnInk/btnBg entry: two selector strings, no colour change (A8). G3 and G4 of `plans/option-e-screen.md` then cover them.
- Header: `.dash-head` stays above the panel, compact. `.dash-tabbed .dash-head` has `margin-bottom: 8px`, and its h1 is 1.2rem with `margin: 0`. In `@media (max-height: 500px)` (landscape phones) the h1 greeting is hidden. The date, the time and the "Bedtime in" chip stay (A4). The "Times are in" line moves to the end of the Day panel.

### 2. Stats fit (bug 1)

`.stats` at ≤ 480 px becomes `repeat(2, minmax(0, 1fr))`. `.stat` becomes `grid-template-columns: auto minmax(0, 1fr)`. `.stat-value` loses `white-space: nowrap`, and it and `.stat-label` get `overflow-wrap: anywhere`. A column's min-content is then padding + icon + gap + one character, about 97 px, and each column at 360 px is 141 px. Why CSS only: the cause is CSS. Wrapping only happens where the text would not fit anyway. This applies at every width (A3), and it also fixes the same overflow at about 600 px, where `auto-fit` makes 160 px columns.

### 3. Now tag clear of times (bug 2)

- `dayline.ts` exports what the CSS sets: `TAG_H = 22`, `ROW_H = 22`, `SLEEP_PAD = 10`, `SLEEP_ROW = 34`, `TAG_GAP = 2`, and `PILL` (38, now exported). `Dayline` gains `nowTag`: the tag's top in px.
- Time rows, from the returned px: pill `[top+8, top+30]`; wind `[top+(h−22)/2, +22]`; in-bed `[sleep.top+10, +44]`; wake `[sleep.top+sleep.height−44, −10]`. The tag's default is centred on the line, at `now − 4`. A spot is clear when it lies inside `[0, height−TAG_H]` and is at least `TAG_GAP` from every row. `nowTag` is the default when that is clear. Otherwise it is the clear candidate nearest to the default, ties going up. The candidates are each row's `bottom+2` and `top−2−22`, plus `0` and `height−22`. Rounded to 1 decimal.
- `Dashboard.tsx`: the tag leaves the `.dl-now` row and becomes a child of `.dl` at `top: d.nowTag`. `styles.css`: `.dl-now-tag` adds `position: absolute; right: 0; z-index: 3; height: 22px; line-height: 18px`; `.dl-pill, .dl-wind` get `line-height: 22px`; `.dl-sleep-row` gets `height: 34px`. Why move it up or down: the times and the tag are both right-aligned. On the left it would cover "Wind down" or "In bed", and the 52 px gutter is too narrow. Why in the lib: it is px maths, tested without a browser.

### 4. Safe areas

- `web/index.html`: viewport `width=device-width, initial-scale=1, viewport-fit=cover`.
- `styles.css`: `body` gets `padding-left: env(safe-area-inset-left); padding-right: env(safe-area-inset-right)`. This covers every screen in landscape, Auth and Onboarding included; the page colour fills behind. `.topbar` gets `padding-top: calc(14px + env(safe-area-inset-top))`. `.onboarding` gets `padding-top: calc(28px + env(safe-area-inset-top))`. The tab bar covers the bottom (Design 1). Every `env()` is 0 on desktop, so desktop does not move. `App.tsx` is not edited.

### 5. Browser check (manual, not a gate)

The harness lives in the session scratch area, not the repo: a one-off that would need a browser CI lacks. `make build` with `VITE_API_URL=http://127.0.0.1:5199`. In `mcr.microsoft.com/playwright:v1.66.1-noble`, a Node script serves `web/dist` and a fake API (fixture JSON for every route `App`/`Dashboard` call, per `src/lib/api.ts`) on 127.0.0.1:5199 inside the container, never 8080. It puts a token in `sessionStorage` before load and fixes the clock at 22:40 with wind 22:00 and bed 23:00. Read the image's Playwright API first. Sizes 360×800, 390×844, 430×932, 844×390, 1280×800. On each tab, with "See the night" open too, record: `scrollWidth ≤ innerWidth`; `scrollHeight ≤ innerHeight` (≤ 1024); each tab box ≥ 44×44; the tag box against the wind and in-bed time boxes; no `.tabbar` at 1280. A failure (for example the `.schedule` table at 360) is a plan defect: fix, re-grade, log.

## Invariants this keeps

- Token only in `sessionStorage`. The tab lives in React state: no storage, cookie or URL (`make lint`).
- Plan and model text shows as plain text. Times are in the person's zone, 24-hour. A missing value shows as DASH.
- The page shows only what can change sleep. Nothing is dropped: every section is in a tab.
- Every text and background pair comes from `--t-` and is at least 4.5:1 (G3/G4 of option-e; no new pair). No literal colour is added.
- No new dependency, no outside URL. No gateway, worker or database change. The harness binds 127.0.0.1 inside its container.

## Gates

All unit tests under `node --test`. Stubs first: `tabs.ts` with `TABS = []`, `FIRST_TAB = ""`, `TAB_QUERY = ""`, `TAB_MAX = 0`, and `nextTab` giving null. `dayline` returns `nowTag = now − 4` (today's spot) and exports the constants. Each gate then fails on numbers.

- **G1** `web/tests/tabs.test.ts`: `TABS` ids are `["now","sleep","day","today","why"]` and labels `["Now","Sleep","Day","Today","Why"]`; 5 unique ids. `FIRST_TAB` is `"now"`. `TAB_MAX` is 1024 and `TAB_QUERY` is `"(max-width: 1024px)"`. `nextTab`: ("now","ArrowRight") gives "sleep"; ("why","ArrowRight") gives "now"; ("now","ArrowLeft") gives "why"; ("day","Home") gives "now"; ("day","End") gives "why"; ("day","Enter") and ("day","a") give null.
- **G2** `web/tests/tabs_css.test.ts` reads `styles.css` and `index.html`:
  - The viewport meta contains `viewport-fit=cover`.
  - `.tab` has `min-height` ≥ 44 and `min-width` ≥ 44 (px).
  - `.tabbar` has `grid-template-columns` `repeat(5, minmax(0, 1fr))`, and (360 − padding-left − padding-right − 4·column-gap)/5 ≥ 44.
  - `.tabbar` `padding-bottom` contains `env(safe-area-inset-bottom)`, and `.topbar` `padding-top` contains `env(safe-area-inset-top)`.
  - `body` `padding-left` and `padding-right` contain the left and right insets.
  - `.shell:has(.dash-tabbed)` has its last `height` equal to `100dvh` and `overflow: hidden`. `body:has(.dash-tabbed)` has `min-height: 0`. `.tab-panel` has `overflow-y: auto` and `min-height: 0`.
- **G3** `web/tests/stats_fit.test.ts`, for every W from 360 to 1024 px (rem = 16). `avail = W − 2·clamp(16, 0.04W, 40) − 2·clamp(18, 0.024W, 28)`, with those numbers read from `.content` and `.card`.
  - The `.stats` columns are taken from the last rule whose `max-width` media holds. For `repeat(auto-fit, minmax(Apx, 1fr))`, N = ⌊(avail + gap)/(A + gap)⌋. For `repeat(K, …)` or K plain `1fr`, N = K. Any other form fails. Column = (avail − (N−1)·gap)/N.
  - statMin = 2·`.stat` padding + `.stat-icon` width + `.stat` column-gap + text. Text is 1 em of `.stat-value` (20.8 px) when both value and label have `overflow-wrap: anywhere`, neither has `nowrap`, and `.stat`'s second track is `minmax(0, 1fr)`. Otherwise it is 11 × 0.6 em = 137.28 px, the unbroken "10 h 30 min".
  - Assert column ≥ statMin at every W. Today at 360 that is 141 against 213.28, so it fails. After the fix it is 141 against 96.8.
- **G4** `web/tests/dayline.test.ts`, new tests. The old G10 asserts are unchanged.
  - Fixtures: (a) wind 22:00, bed 23:00; (b) wind 23:30, bed 00:30; (c) wind 22:30, bed 22:45 (forced to 28 px); (d) workout 21:15 (pill pushed against the wind block). Wake 06:45, every minute from 12:00 to 06:45.
  - Where `d.now ≥ 0`: `nowTag` is finite, and `[nowTag, nowTag+22]` overlaps no time row (Design 3, built by the test from `d`'s px and the constants) by more than 0.05 px.
  - A brute force over t = 0 … height−22 in 0.1 px steps (clear = ≥ 2 px from every row) gives `best`. Assert |nowTag − (now−4)| ≤ best + 0.1.
  - At 12:40 on the mockup plan, `nowTag` is 7.7.
  - `styles.css`: `.dl-now-tag` height is `TAG_H`px, `.dl-pill` height is `PILL`px, `.dl-pill, .dl-wind` line-height is `ROW_H`px, `.dl-sleep-row` height is `SLEEP_ROW`px, and `.dl-sleep` top padding is `SLEEP_PAD`px.

Existing guards stay green: G4 of option-e (`theme_css.test.ts`) holds that `.tab` and `.tab[aria-selected="true"]` are in `TEXT_PAIRS`, and G3 (`theme.test.ts`) checks their contrast.

## Assumptions

- A1 1 rem is 16 px. G3 counts 0.6 em per character for unbroken text, and G2 and G3 approximate the real layout. The browser check measures the real one.
- A2 The narrowest phone is 360 px. 320 px is out of scope.
- A3 Bugs 1 and 2 are fixed at every width, desktop included. Apart from them, desktop is unchanged.
- A4 Landscape phones (height ≤ 500 px) hide the greeting line.
- A5 The Why panel's empty line is new copy.
- A6 Tab icons: Alarm, Moon, Calendar, Bolt, and the new Info.
- A7 "When the page opens" means each time `Dashboard` mounts: a load, or coming back from Settings.
- A8 `web/src/lib/theme.ts` gets two selector strings. It is not in the brief's owned list, and no running task in `handoff.md` owns it.
- A10 `web/src/lib/dayline.ts` and `web/tests/dayline.test.ts` are edited (bug 2's px maths). Not in the brief's owned list (only new lib files are); no running task owns them.
- A9 In the blue block the tag avoids the in-bed and wake rows, not the chip or the "of sleep" line, whose spot only the browser knows. Both are left-aligned.

## Out of scope

To `BACKLOG.md`: phone layout for Settings, Auth and Onboarding; the now line crossing a pill's text; the tag over a long bed-change chip; 320 px phones; remembering the tab or putting it in the URL; tablets wider than 1024 px in landscape (desktop layout).

Auto-merge will be off. This plan edits `web/index.html`, which is on the `## Auto-merge` list, and product-direction questions came up in this session. `web/src/ui/common.tsx` is not edited.
