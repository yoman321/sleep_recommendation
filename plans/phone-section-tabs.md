# phone-section-tabs: a bottom tab bar on phones and tablets, and two layout bugs

_Status: frozen 2026-12-26. Risk: high._ Asked by the user, 2026-12-26, through the top session, after seeing the main screen at phone size: "we shouldn't need to scroll, make bottom sections icons to click which navigates to the corresponding section".

**Decided by the user (D-user, 2026-12-26):** 5 tabs: Now (hero: sky, Right now, Why now, Coach, warnings), Sleep (debt + last night, "See the night"), Day (Rest of today + Every step), Today (Today, before bed), Why (How we picked these times). A tap switches the view; only that section shows; a tall section scrolls in its own box; the document never scrolls vertically. Now is selected on open, always. Tabs at viewport width ≤ 1024 px; wider keeps today's layout.

## Goal

1. At ≤ 1024 px the main screen is a long page. Why: the user does not want to scroll to reach a section.
2. With "See the night" open, the page is 415 px wide on 360–390 px phones. Why: sideways scroll; `.stats` is `1fr 1fr` at ≤ 480 px and `.stat-value` is `nowrap`, so a column needs ~177 px.
3. The day line's "Now" tag covers the wind-down or in-bed time (about 22:35–00:30). Why: it hides the time the person needs most then.
4. The page must clear the iPhone notch and home bar once it draws edge to edge. Why: the tab bar sits at the bottom edge.

**Done when** G1–G5 fail first, then pass; `make test-full`, `vet`, `lint`, `build` exit 0; the browser check (Design 5) shows its numbers in the PR; `docs/architecture.md` (Web app) and `handoff.md` are updated.

## Design

### 1. Tabs at ≤ 1024 px

- New `web/src/lib/tabs.ts`, no React: `TABS` = `[{id:"now",label:"Now",icon:"alarm"}, {id:"sleep",label:"Sleep",icon:"moon"}, {id:"day",label:"Day",icon:"calendar"}, {id:"today",label:"Today",icon:"bolt"}, {id:"why",label:"Why",icon:"info"}]`; `FIRST_TAB = "now"`; `TAB_MAX = 1024`; `TAB_QUERY = "(max-width: 1024px)"`, built from `TAB_MAX`; `nextTab(id, key)`: `ArrowRight`/`ArrowLeft` move one, wrapping; `Home` gives the first tab, `End` the last; any other key gives null. `PANELS`, the D-user map of tab to the screen's components: `{now:["Hero"], sleep:["DebtCard"], day:["RestOfToday"], today:["TodayCard"], why:["PickedCard"]}`. G1 and G5 read it; `Dashboard.tsx` does not import it, since it writes the panels out by hand and `noUnusedLocals` (`web/tsconfig.json:9`) would fail `make vet` on an unused import.
- `Dashboard.tsx`: a local `useTabbed()`. Its `useState` starts from `window.matchMedia(TAB_QUERY).matches`, and a `change` listener keeps it current (DOM lib, in `tsconfig.json`). It lives here, not in `common.tsx`, which is on the Auto-merge list and needs no edit. `const [tab, setTab] = useState(FIRST_TAB)`: React state only. No storage (lint bans `localStorage`), no hash (`screens.ts` owns the hash). It starts at Now on every mount.
- Not tabbed: today's JSX, unchanged. Tabbed: `<div className="dash dash-tabbed">` holds `.dash-head`, then five panels written out one by one as `<TabPanel id="<id>" tab={tab}>…</TabPanel>`, then `<div role="tablist" aria-label="Sections" className="tabbar">` with one `<button role="tab" className="tab" id="tab-<id>" aria-selected aria-controls="panel-<id>" tabIndex={selected ? 0 : -1} onClick={() => setTab(id)} onKeyDown={…}>` per tab: icon, then a `<span>` label. `onKeyDown` calls `nextTab(id, e.key)`; on a non-null result it calls `setTab` with it and `.focus()` on the button `tab-<next>`. `TabPanel`, local to `Dashboard.tsx`, renders `<div role="tabpanel" id={"panel-" + id} aria-labelledby={"tab-" + id} tabIndex={0} className="tab-panel" hidden={tab !== id}>{children}</div>`. Panels: Now `Hero`; Sleep `DebtCard`; Day `RestOfToday`, then the `.dash-foot` zone line; Today `TodayCard`; Why branches on `tonight`, since `PickedCard` leaves loading and errors to the hero, which is on another tab: loading shows `<div className="skeleton" />`; an error shows `<Notice kind="error">{message(tonight.error)}</Notice>`; no `plan` and no `latest` shows `<section className="card"><p className="muted">How the times were picked shows here once a plan is made.</p></section>` (A5); otherwise `PickedCard`. The line sits in a card so it paints the listed `sub`/`card` pair; bare on the page `.muted` would be an unlisted pair, about 3.2:1 near dusk.
- Why tabs, not `aria-pressed` buttons: the bar picks which one region shows; readers say "Sleep, tab 2 of 5, selected". Arrow keys select and focus (`nextTab`, then `.focus()`). Panels stay mounted and `hidden`, so "See the night" and each panel's scroll survive a switch.
- `Icons.tsx`: new `Info` (circle, "i"). The screen maps the lib's icon names to `Alarm`, `Moon`, `Calendar`, `Bolt`, `Info`.
- `styles.css`, with no media query. `.dash-tabbed` exists only when `TAB_QUERY` matches, so the number lives once, in `tabs.ts`:
  - `body:has(.dash-tabbed) { min-height: 0 }`. On iOS, `100vh` is taller than the visible area, so the body would scroll.
  - `.shell:has(.dash-tabbed) { display: flex; flex-direction: column; height: 100vh; height: 100dvh; overflow: hidden }`. `.content` there (`.shell:has(.dash-tabbed) .content`): `flex: 1; min-height: 0; display: flex; flex-direction: column; width: 100%; padding-top: 12px; padding-bottom: 0`. `.shell:has(.dash-tabbed) .banner-wrap`: `width: 100%`. Why the width: both have auto side margins (`styles.css:129-130`), which turn off stretch in a column flexbox, so a short panel would give a narrow, centred column and a tab bar whose width changes per tab. `.dash-tabbed`: `flex: 1; min-height: 0; display: flex; flex-direction: column`. Every box from `.shell` to `.tab-panel` passes down a bounded height, or the panel cannot scroll and its bottom and the tab bar are cut off.
  - `.tab-panel { flex: 1; min-height: 0; overflow-y: auto; overscroll-behavior: contain; padding-bottom: 12px }`; `.tab-panel[hidden] { display: none }`.
  - `.tabbar`: `display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); column-gap: 4px; padding-left: 8px; padding-right: 8px; padding-top: 6px; padding-bottom: max(6px, env(safe-area-inset-bottom))`; `margin: 0 calc(-1 * clamp(16px, 4vw, 40px))`, so it runs edge to edge; `background: var(--t-page)`; `border-top: 1px solid var(--t-pageLine)`.
  - `.tab`: a column of icon and label; `min-height: 56px; min-width: 44px`; `background: transparent; color: var(--t-footSub)`; 0.75rem, weight 700, radius 14px. `.tab[aria-selected="true"] { background: var(--t-btnBg); color: var(--t-btnInk) }`, the top bar's current-page look.
- Colours: no new pair. In `web/src/lib/theme.ts` `TEXT_PAIRS`, `.tab` joins the footSub/page entry and `.tab[aria-selected="true"]` joins the btnInk/btnBg entry: two selector strings, no colour change (A8). G3 and G4 of `plans/option-e-screen.md` then cover them. Every other new text sits in a card (the Why line) or uses an already listed pair (`Notice`, the skeleton has no text).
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

The harness already exists, in the session scratch area, not the repo: a one-off that needs a browser CI lacks. `playwright-core@1.66.1` is installed in a scratch folder (not in `web/package.json`; no new dependency). It runs in `mcr.microsoft.com/playwright:v1.66.1-noble`, which holds the browsers. `make build` with `VITE_API_URL=http://127.0.0.1:5180`. A Node fake gateway serves `web/dist` and fixture JSON for every route `App`/`Dashboard` call (per `src/lib/api.ts`) on 127.0.0.1:5180 inside the container; never 8080, the LLM's port. It puts a token in `sessionStorage` before load. The plan is `web/tests/fixtures/plan.json` (wind 23:30, bed 00:30, Toronto). The clock is fixed with Playwright's `page.clock.setFixedTime` at 15:00, 23:00, 23:45 and 00:20, Toronto time. Read the installed `playwright-core` source before calling any API. Sizes 360×800, 390×844, 430×932, 844×390, 1280×800.

At each time and size, on each tab, with "See the night" open too, record:

- `scrollWidth ≤ innerWidth`, and for the shown panel `panel.scrollWidth ≤ panel.clientWidth` (a panel with `overflow-y: auto` scrolls sideways inside itself, so the document check alone misses bug 1);
- `scrollHeight ≤ innerHeight` (≤ 1024), the `.tabbar` bottom ≤ `innerHeight`, and the shown panel's bottom ≤ the `.tabbar` top (`.shell` hides overflow, so `scrollHeight` alone passes a cut-off bar);
- each tab box ≥ 44×44;
- the Now tag's box against the wind and in-bed time boxes: no overlap;
- no `.tabbar` at 1280.

Baseline, measured on main with this harness: with "See the night" open the page is 415 px wide at 360 and 390 px. The Now tag overlaps the wind time at 23:45, and both the wind and bed times at 00:20, at every size. After the change all of these must clear. A failure (for example the `.schedule` table at 360) is a plan defect: fix, re-grade, log.

## Invariants this keeps

- Token only in `sessionStorage`. The tab lives in React state: no storage, cookie or URL (`make lint`).
- Plan and model text shows as plain text. Times are in the person's zone, 24-hour. A missing value shows as DASH.
- The page shows only what can change sleep. Nothing is dropped: every section is in a tab.
- Every text and background pair comes from `--t-` and is at least 4.5:1 (G3/G4 of option-e; no new pair). No literal colour is added.
- No new dependency, no outside URL. No gateway, worker or database change. The harness binds 127.0.0.1 inside its container.

## Gates

All unit tests under `node --test`. Stubs first: `tabs.ts` with `TABS = []`, `FIRST_TAB = ""`, `TAB_QUERY = ""`, `TAB_MAX = 0`, `PANELS = {}`, and `nextTab` giving null. `Dashboard.tsx` is not touched before the gates run. `dayline` returns `nowTag = now − 4` (today's spot) and exports the constants. Each gate then fails on numbers.

- **G1** `web/tests/tabs.test.ts`: `TABS` ids are `["now","sleep","day","today","why"]` and labels `["Now","Sleep","Day","Today","Why"]`; 5 unique ids. `FIRST_TAB` is `"now"`. `TAB_MAX` is 1024 and `TAB_QUERY` is `"(max-width: 1024px)"`. `nextTab`: ("now","ArrowRight") gives "sleep"; ("why","ArrowRight") gives "now"; ("now","ArrowLeft") gives "why"; ("day","Home") gives "now"; ("day","End") gives "why"; ("day","Enter") and ("day","a") give null. `PANELS` equals `{now:["Hero"], sleep:["DebtCard"], day:["RestOfToday"], today:["TodayCard"], why:["PickedCard"]}`, its keys are the `TABS` ids, and no component is in two tabs.
- **G2** `web/tests/tabs_css.test.ts` reads `styles.css` and `index.html`:
  - The viewport meta contains `viewport-fit=cover`.
  - `.tab` has `min-height` ≥ 44 and `min-width` ≥ 44 (px).
  - `.tabbar` has `grid-template-columns` `repeat(5, minmax(0, 1fr))`, and (360 − padding-left − padding-right − 4·column-gap)/5 ≥ 44.
  - `.tabbar` `padding-bottom` contains `env(safe-area-inset-bottom)`, and `.topbar` `padding-top` contains `env(safe-area-inset-top)`.
  - `body` `padding-left` and `padding-right` contain the left and right insets.
  - `.shell:has(.dash-tabbed)` has `display: flex`, `flex-direction: column`, its last `height` equal to `100dvh`, and `overflow: hidden`. `body:has(.dash-tabbed)` has `min-height: 0`. `.tab-panel` has `flex: 1`, `overflow-y: auto` and `min-height: 0`.
  - The flex chain: `.shell:has(.dash-tabbed) .content` and `.dash-tabbed` each have `flex: 1`, `min-height: 0`, `display: flex` and `flex-direction: column`. `.shell:has(.dash-tabbed) .content` and `.shell:has(.dash-tabbed) .banner-wrap` have `width: 100%`.
- **G5** `web/tests/tabs_screen.test.ts` reads `Dashboard.tsx` as text, the way `focus.test.ts` reads other files (`node --test` cannot render `.tsx`):
  - The test file imports `PANELS` itself, from `../src/lib/tabs.ts`. `Dashboard.tsx` imports `TAB_QUERY` and `FIRST_TAB` from `../lib/tabs.ts` (not `PANELS`), and contains `matchMedia(TAB_QUERY)` and `useState` called with `FIRST_TAB` (an optional type argument allowed).
  - It contains `role="tablist"`, `role="tab"`, `role="tabpanel"`, `aria-selected`, `aria-controls` and `hidden={tab !== id}`.
  - It contains the class names the CSS hangs on: `className="dash dash-tabbed"`, `className="tab-panel"`, `className="tabbar"` and `className="tab"`.
  - The opening tag holding `role="tab"` contains `onClick` with `setTab(` and an `onKeyDown`. The file calls `nextTab(` and `.focus()`.
  - For each tab id, the body of `<TabPanel id="<id>" …>…</TabPanel>` occurs exactly once, contains `<X` for each component X in `PANELS[id]`, and no component of another tab.
  - The Why panel body contains `tonight.loading`, `tonight.error`, `<Notice` and `className="card"`. The Day panel body contains `dash-foot`.
  - It contains none of `location.hash`, `history.`, `sessionStorage`, `localStorage` (the tab is React state only).
  - Today `Dashboard.tsx` has none of this, so G5 fails.
- **G3** `web/tests/stats_fit.test.ts`, for every W from 360 to 1024 px (rem = 16). `avail = W − 2·clamp(16, 0.04W, 40) − 2·clamp(18, 0.024W, 28)`, with those numbers read from `.content` and `.card`.
  - The `.stats` columns are taken from the last rule whose `max-width` media holds. For `repeat(auto-fit, minmax(Apx, 1fr))`, N = ⌊(avail + gap)/(A + gap)⌋. For `repeat(K, …)` or K plain `1fr`, N = K. Any other form fails. Column = (avail − (N−1)·gap)/N.
  - statMin = 2·`.stat` padding + `.stat-icon` width + `.stat` column-gap + text. Text is 1 em of `.stat-value` (20.8 px) when both value and label have `overflow-wrap: anywhere`, neither has `nowrap`, and `.stat`'s second track is `minmax(0, 1fr)`. Otherwise it is 11 × 0.6 em = 137.28 px, the unbroken "10 h 30 min".
  - Assert column ≥ statMin at every W. Today at 360 that is 141 against 213.28, so it fails. After the fix it is 141 against 96.8.
- **G4** `web/tests/dayline.test.ts`, new tests. The old G10 asserts are unchanged.
  - Fixtures: (a) wind 22:00, bed 23:00; (b) wind 23:30, bed 00:30; (c) wind 22:30, bed 22:45 (forced to 28 px); (d) workout 21:15 (pill pushed against the wind block). Wake 06:45, every minute from 12:00 to 06:45.
  - Where `d.now ≥ 0`: `nowTag` is finite; `0 ≤ nowTag ≤ height − TAG_H`; and `[nowTag, nowTag+22]` is at least `TAG_GAP − 0.05` px from every time row (Design 3, built by the test from `d`'s px and the constants), so touching a row or sitting above the top fails.
  - A brute force over t = 0 … height−22 in 0.1 px steps (clear = ≥ 2 px from every row) gives `best`. Assert |nowTag − (now−4)| ≤ best + 0.1.
  - At 12:40 on the mockup plan, `nowTag` is 7.7.
  - `styles.css`: `.dl-now-tag` height is `TAG_H`px, `.dl-pill` height is `PILL`px, `.dl-pill, .dl-wind` line-height is `ROW_H`px, `.dl-sleep-row` height is `SLEEP_ROW`px, `.dl-sleep` top padding is `SLEEP_PAD`px, and `.dl-now-tag` has `position: absolute`.
  - `Dashboard.tsx`, read as text: the opening tag that holds `dl-now-tag` also holds `d.nowTag` (its `top`), and the element with class `dl-now` no longer holds `dl-now-tag`. Today both fail.

Existing guards stay green: G4 of option-e (`theme_css.test.ts`) holds that `.tab` and `.tab[aria-selected="true"]` are in `TEXT_PAIRS`, and G3 (`theme.test.ts`) checks their contrast.

## Assumptions

- A1 1 rem is 16 px. G3 counts 0.6 em per character for unbroken text, and G2 and G3 approximate the real layout. The browser check measures the real one.
- A2 The narrowest phone is 360 px. 320 px is out of scope.
- A3 Bugs 1 and 2 are fixed at every width, desktop included. Apart from them, desktop is unchanged.
- A4 Landscape phones (height ≤ 500 px) hide the greeting line.
- A5 The Why panel's empty line is new copy. It sits in a `.card`, and shows only when the read finished with no `plan` and no `latest`; loading and errors show the skeleton and the `Notice` there too, as the hero does.
- A6 Tab icons: Alarm, Moon, Calendar, Bolt, and the new Info.
- A7 "When the page opens" means each time `Dashboard` mounts: a load, or coming back from Settings.
- A8 `web/src/lib/theme.ts` gets two selector strings. It is not in the brief's owned list, and no running task in `handoff.md` owns it.
- A10 `web/src/lib/dayline.ts` and `web/tests/dayline.test.ts` are edited (bug 2's px maths). Not in the brief's owned list (only new lib files are); no running task owns them.
- A9 In the blue block the tag avoids the in-bed and wake rows, not the chip or the "of sleep" line, whose spot only the browser knows. Both are left-aligned.
- A11 G5 checks the screen as text, not as rendered: that the tabbed layout shows at ≤ 1024 px and the old one above is left to `matchMedia(TAB_QUERY)` and the browser check.
- A12 The browser check's `playwright-core@1.66.1` lives in a scratch folder, outside the repo; it is a tool run once, not a project dependency.

## Out of scope

To `BACKLOG.md`: phone layout for Settings, Auth and Onboarding; the now line crossing a pill's text; the tag over a long bed-change chip; 320 px phones; remembering the tab or putting it in the URL; tablets wider than 1024 px in landscape (desktop layout).

Auto-merge will be off. This plan edits `web/index.html`, which is on the `## Auto-merge` list, and product-direction questions came up in this session. `web/src/ui/common.tsx` is not edited.

## Build notes

1. G5's "no URL or storage" check and G4's "12:40 tag is 7.7" check held before the work (they guard what must not change). They were folded into a G5 and a G4 test that fail first, so no gate test passed before the work; nothing was relaxed.
2. After the gates commit, two test-file lines changed for `tsc` only: `assert.fail` and `assert.doesNotMatch` are not in `web/src/node-shims.d.ts`, so they became a `throw` and `assert.ok(!re.test(...))`. Same checks.
3. Visible desktop change (A3): with `nowrap` gone, a stat value too wide for its tile ("6 h 52 min" in a ~168 px tile at 1280 px) now wraps at a space instead of running into the tile's padding. Phones look the same way. Kept: the alternative (wider tiles) changes desktop's column count.
4. Browser check, after the build (harness of Design 5): 360x800, 390x844, 430x932 and 844x390 at 15:00, 23:00, 23:45 and 00:20: page width = screen width and page height = screen height on every tab with every `details` open; every panel's `scrollWidth` = `clientWidth`; tab buttons 66/72/80/162 x 56 px; the bar's bottom = screen bottom and each panel ends at the bar's top; the Now tag overlaps neither the wind nor the bed time. 1280x800: no tab bar, page width 1280 with all open, no tag overlap. The Now tab scrolls inside its panel on 390x844 in the evening (679 px of hero in 589 px) and in landscape: allowed by D-user, noted in BACKLOG.

## Review round 1

### invariants

1. **High** — Design 1, the Why panel's empty line (`<p className="muted">` directly in the tab panel); also "Colours: no new pair". Breaks `docs/project.md` Style: a new text/background pair goes in `TEXT_PAIRS` and must be 4.5:1 at every minute. The paragraph is not in a card, so `.muted` (`--t-sub`, `web/src/styles.css:34`) is painted on `--t-page`. `TEXT_PAIRS` lists `.muted` only as `sub` on `card` (`web/src/lib/theme.ts:212`), and `themeVars` makes `sub` readable against `card` alone (`theme.ts:130`). At about 19:38 on the default day, `themeAt` gives page about `#A37D87` and card about `#B19BB2`, so `sub` (about `#3B3744`) is about 3.2:1 on the page (worked by hand from `theme.ts`, not run). No gate sees it: G3 checks only the listed pairs, and G4 matches selectors, not where an element sits. Smallest fix: wrap the line in a card, `<section className="card"><p className="muted">…</p></section>`, so the listed `sub`/`card` pair covers it.

Cross-check:

No new findings, no disputes, and no finding of another lens repeats mine. One link: `scope #2` rewrites the same Why-panel branch. If it is applied, its "new line" still needs the card from #1. Its skeleton has no text, and its `Notice` paints its own listed pair, so neither needs one.

### gates

1. **High.** Gates G1-G4 and Design 1; `web/src/ui/Dashboard.tsx`.
   Why: no gate reads the screen. G1 checks a list in `tabs.ts`, G2 checks CSS text, G3 and G4 check the bugs. With `tabs.ts` and `styles.css` written and `Dashboard.tsx` untouched, all of G1, G2 and G3 pass: no tab bar, no panels. It also passes if a section is left out or put in the wrong tab, Now is not selected on open, the old layout shows at 1024 px or less, or the tab is kept in the URL. These are the D-user decision and the "Nothing is dropped" invariant. The browser check is manual and "not a gate".
   Smallest fix: add a gate that reads `Dashboard.tsx` as text, the way `focus.test.ts` reads other files (`node --test` cannot render `.tsx`). Put the tab-to-section map in `tabs.ts` and assert it in G1. In the new test assert that the screen uses `matchMedia(TAB_QUERY)`, `useState(FIRST_TAB)`, `role="tablist"`, `role="tab"`, `hidden={tab !== ...}`, and that each of `Hero`, `DebtCard`, `RestOfToday`, `TodayCard`, `PickedCard` sits in its own panel.

2. **High.** G4; Design 3, the `Dashboard.tsx` and `.dl-now-tag` change.
   Why: G4 tests the number `nowTag`, not that the page uses it. If the tag stays in the `.dl-now` row and `d.nowTag` is never read, G4 passes and bug 2 is still there. The CSS asserts check only heights, line-heights and padding, so a tag without `position: absolute` also passes.
   Smallest fix: in G4, assert `.dl-now-tag` has `position: absolute`, and that `Dashboard.tsx` sets the tag's `top` from `d.nowTag` and no longer has the tag inside the `.dl-now` element.

3. **Medium.** G2; Design 1, `styles.css` flex chain.
   Why: a panel scrolls only if every box above it passes down a bounded height. G2 checks `.shell`, `body` and `.tab-panel`, not `.content` or `.dash-tabbed`. Leave out `flex: 1; min-height: 0; display: flex; flex-direction: column` on either one and G2 passes. `.shell` has `overflow: hidden`, so the bottom of a tall section and the tab bar are cut off and cannot be reached. The same hole lets through `.content`'s existing `margin: 0 auto` (`styles.css:129`), which stops a column flex child from stretching to full width; the plan does not reset it.
   Smallest fix: G2 also asserts those four declarations on `.content` (under `.shell:has(.dash-tabbed)`) and on `.dash-tabbed`, plus `width: 100%` on that `.content` rule (and add it to Design 1).
   SAME AS scope #1 (the `margin: 0 auto` and `width: 100%` part only; the ungated flex chain is not in it). `.banner-wrap`, named there, needs the same `width: 100%`.

4. **Medium.** G4, the overlap and brute-force asserts.
   Why: Design 3 says a clear spot is inside `[0, height-22]` and at least `TAG_GAP` (2 px) from every row. G4 only asserts no overlap (within 0.05 px) and "no farther from the default than `best`". A tag touching a row, with 0 px gap, passes both, because it is nearer than `best`. So does a tag above the top of the timeline: with `d.now` between 0 and 4, the default `now - 4` is negative and overlaps no row.
   Smallest fix: for every checked minute also assert `0 <= nowTag <= height - 22` and a gap to every row of at least `TAG_GAP - 0.05`.

5. **Low.** Design 5, the height and tab-box records (added at cross-check, prompted by scope #3).
   Why: `.shell` is `100dvh` with `overflow: hidden`, so `scrollHeight <= innerHeight` holds even when the bottom of a panel or the tab bar is cut off. A cut-off tab still measures 44x44. So the listed numbers pass with the broken layout of finding 3.
   Smallest fix: also record, on each tab, that the `.tabbar` bottom is `<= innerHeight` and the shown panel's bottom is `<=` the `.tabbar` top.

### scope

1. **High.** Design 1, `styles.css` bullets (`.shell:has(.dash-tabbed)` becomes a column flexbox).
   Why it breaks: `.content` has `margin: 0 auto` (`web/src/styles.css:129`). In a column flexbox, auto side margins turn off stretch, so `.content` is only as wide as what is in it. The plan's override for `.content` sets no width. A tab with little content (the Why empty line, a loading skeleton) gives a narrow, centred column. The tab bar inside it is then narrow too, not edge to edge, and its width changes from tab to tab. `.banner-wrap` (`margin: 16px auto 0`, line 130) shrinks the same way.
   Smallest fix: add `width: 100%` to `.content` and `.banner-wrap` under `.shell:has(.dash-tabbed)`, and have G2 assert it for `.content`.
   SAME AS gates #3 (its width part).

2. **Medium.** Design 1, the Why panel: "`PickedCard`, or, when it renders nothing, ... shows here once a plan is made".
   Why it breaks: `PickedCard` returns null in three cases: loading, read error, and no row (`web/src/ui/Dashboard.tsx:242`). It leaves loading and errors to the hero, which is now on another, hidden tab. So on the Why tab a failed or unfinished read would say no plan has been made, which may be false. The plan also does not say how `Dashboard` learns that the card rendered nothing (the element itself is always truthy).
   Smallest fix: in the Why panel, branch on `tonight`: loading shows a skeleton; error shows `<Notice kind="error">{message(tonight.error)}</Notice>`; only no `plan` and no `latest` shows the new line. Put that line inside `<section className="card">`, as invariants #1 asks: bare on the page, `.muted` is an unlisted colour pair.

3. **Medium.** Design 5 (browser check), with Design 1 `.tab-panel { overflow-y: auto }`; goal 2.
   Why it breaks: with `overflow-y: auto`, `overflow-x` also computes to `auto`. Anything too wide inside a panel (stats, the `.schedule` table) then scrolls sideways inside the panel, and the document's `scrollWidth` stays equal to `innerWidth`. The only width check listed passes while bug 1 is still on screen.
   Smallest fix: also record, for each tab with "See the night" open, `panel.scrollWidth <= panel.clientWidth`.

4. **Low.** Design 5, "In `mcr.microsoft.com/playwright:v1.66.1-noble`, a Node script ...".
   Why it breaks: per Playwright's Docker docs, the image holds the browsers and system libraries, not the `playwright` npm package. The script as described has nothing to import, and the plan does not say where the package comes from. The numbers this check gives are part of "Done when".
   Smallest fix: say that `playwright@1.66.1` is installed into a scratch folder inside the container (not into `web/package.json`).

## Decisions round 1

- invariants 1: **Applied.** Checked: `.muted` is `--t-sub` (`styles.css:34`), listed only on `card` (`theme.ts:212`), and `sub` is made readable against `card` alone (`theme.ts:130`). The Why line now sits in `<section className="card">` (Design 1, Colours, A5).
- gates 1: **Applied.** Checked: `Dashboard.tsx` has no tab code, so G1–G3 pass with it untouched. `PANELS` added to `tabs.ts` and asserted in G1; new G5 reads `Dashboard.tsx` as text (as `focus.test.ts` reads files): `matchMedia(TAB_QUERY)`, `useState(FIRST_TAB)`, tab roles, `hidden={tab !== id}`, each `PANELS` component in its own `TabPanel`, no hash, history or storage. Panels are written out as `<TabPanel id="…">` so the test can find each one.
- gates 2: **Applied.** Checked: the tag is inside `.dl-now` today (`Dashboard.tsx:307-311`) and `.dl-now-tag` is not positioned (`styles.css:198`). G4 now asserts `position: absolute` on `.dl-now-tag`, `d.nowTag` on the tag's opening tag, and no tag inside `.dl-now`.
- gates 3: **Applied.** Checked: `.content` has `margin: 0 auto` (`styles.css:129`). Design 1 adds `width: 100%` to `.content` and `.banner-wrap` under `.shell:has(.dash-tabbed)`; G2 asserts the four flex declarations on that `.content` and on `.dash-tabbed`, and `width: 100%` on both rules.
- gates 4: **Applied.** G4 asserts `0 ≤ nowTag ≤ height − TAG_H` and a gap of at least `TAG_GAP − 0.05` px to every row, every minute.
- gates 5: **Applied.** Design 5 records `.tabbar` bottom ≤ `innerHeight` and the shown panel's bottom ≤ the `.tabbar` top.
- scope 1: **Applied.** Same fix as gates 3, `.banner-wrap` included (it sits in `.shell`, `App.tsx:152`).
- scope 2: **Applied.** Checked: `PickedCard` returns null on loading, error and no row (`Dashboard.tsx:242`). The Why panel branches on `tonight`: skeleton, `Notice`, the carded line only with no `plan` and no `latest`, else `PickedCard` (Design 1, A5).
- scope 3: **Applied.** Design 5 records `panel.scrollWidth ≤ panel.clientWidth` for the shown panel.
- scope 4: **Applied another way.** The harness already exists: it uses `playwright-core@1.66.1` (not `playwright`) in a scratch folder, outside `web/package.json`. Design 5 now says so, with the real port (5180), fixture, `page.clock.setFixedTime` times and the baseline measured on main (A12).

## Review round 2

### invariants

1. **High.** G5, first bullet ("imports `TAB_QUERY`, `FIRST_TAB` and `PANELS` from `../lib/tabs.ts`"), against Design 1 ("five panels written out one by one").
   Why it breaks: `Dashboard.tsx` has no use for `PANELS`, because Design 1 writes each panel by hand and only G1 and G5 need the map. `web/tsconfig.json` sets `noUnusedLocals: true` and includes `src`, so the import G5 demands fails `tsc` (TS6133) and `make vet`, one of the Verify commands. The build could pass both only with a dummy use of `PANELS` or by changing the gate after it is committed.
   Smallest fix: in G5, require the import of `TAB_QUERY` and `FIRST_TAB` only, and have the test file import `PANELS` itself (its third bullet already compares each `TabPanel` body with it). Design 1's "G1 and G5 read it" then stays true.
   SAME AS gates #5.
   SAME AS scope #1.

Cross-check: no new findings, no disputes.

### gates

1. **Medium.** G2, "`.shell:has(.dash-tabbed)` ..." and "The flex chain" (round 1 gates #3 landed only in part).
   Why: G2 asserts only `height` and `overflow: hidden` on `.shell:has(.dash-tabbed)`, not its `display: flex` and `flex-direction: column`, which Design 1 sets. `.shell` is the parent of `.content` (`web/src/ui/App.tsx:128,161`). Leave those two out and `flex: 1` on `.content` does nothing: the panel gets no bounded height, the tab bar is cut off by `overflow: hidden`, and G2 passes. G2 also misses `flex: 1` on `.tab-panel` (without it a short panel leaves the tab bar mid-screen).
   Smallest fix: G2 also asserts `display: flex` and `flex-direction: column` on `.shell:has(.dash-tabbed)`, and `flex: 1` on `.tab-panel`.

2. **Medium.** G5 against Design 1 `styles.css`.
   Why: every layout rule hangs on the class names `dash-tabbed`, `tab-panel`, `tabbar` and `tab`. G2 reads them in the CSS; G5 never reads them in `Dashboard.tsx`. A screen with the right roles and `hidden` but without these classes passes G1-G5, and none of the tabbed CSS applies: the document scrolls and there is no bottom bar.
   Smallest fix: G5 asserts that `Dashboard.tsx` has `dash dash-tabbed`, `className="tab-panel"`, `className="tabbar"` and `className="tab"`.

3. **Medium.** G5 and G1; Design 1, tab buttons and arrow keys.
   Why: nothing checks that the buttons do anything. A screen with `useState(FIRST_TAB)` and the tab roles, but no `setTab` on click, passes all gates, and Now is the only tab that can ever show (D-user: "A tap switches the view"). `nextTab` is tested in G1, but the screen need not call it.
   Smallest fix: G5 asserts that the `role="tab"` button's opening tag has `onClick` calling `setTab` and an `onKeyDown`, and that `Dashboard.tsx` calls `nextTab(` and `.focus()`.

4. **Low.** G5; Design 1, the Why panel branches and the Day panel's zone line (A5).
   Why: G5 asks only for `<PickedCard` in the Why panel. A bare `<PickedCard/>` passes, leaving the tab blank while loading, on a read error and with no plan. Dropping `.dash-foot` from the tabbed layout also passes, though "Nothing is dropped".
   Smallest fix: G5 asserts the Why panel body has `tonight.loading`, `tonight.error`, `<Notice` and `className="card"`, and the Day panel body has `dash-foot`.

5. **Medium** (was Low: `make vet` is part of "Done when"). G5, first bullet: "It imports `TAB_QUERY`, `FIRST_TAB` and `PANELS` from `../lib/tabs.ts`".
   Why: "It" reads as `Dashboard.tsx`, as in the bullets after it. Design 1 writes the panels out one by one, so the screen has no use for `PANELS`, and `noUnusedLocals` (`web/tsconfig.json:9`) then fails `make vet`.
   Smallest fix: say `Dashboard.tsx` imports `TAB_QUERY` and `FIRST_TAB`; only the test imports `PANELS`.
   SAME AS invariants #1. SAME AS scope #1.

### scope

1. **Medium.** SAME AS invariants #1. SAME AS gates #5. Gates, G5, first bullet ("It imports `TAB_QUERY`, `FIRST_TAB` and `PANELS` from `../lib/tabs.ts`", where "It" is `Dashboard.tsx`), with Design 1 ("five panels written out one by one").
   Why it breaks: the screen has no use for `PANELS`, which only the tests read. `web/tsconfig.json:9` sets `noUnusedLocals: true` and includes `src`, so the import G5 demands fails `tsc` in `make vet`. G5 and the verify commands cannot both pass without a dummy use.
   Smallest fix: G5 requires `Dashboard.tsx` to import only `TAB_QUERY` and `FIRST_TAB`; the test file imports `PANELS` itself from `../src/lib/tabs.ts`.

## Decisions round 2

- invariants 1, SAME AS gates 5 and scope 1: **Applied.** Checked: `web/tsconfig.json:9` sets `noUnusedLocals: true` and `include` has `src` (and `tests`). G5 now has the test file import `PANELS` from `../src/lib/tabs.ts`; `Dashboard.tsx` imports only `TAB_QUERY` and `FIRST_TAB` from tabs for the gate. Design 1 says why the screen does not import `PANELS`.
- gates 1: **Applied.** Checked: `.shell` is the parent of `.content` (`App.tsx:128,161`) and Design 1 sets `display: flex; flex-direction: column` on `.shell:has(.dash-tabbed)` and `flex: 1` on `.tab-panel`. G2 now asserts all three.
- gates 2: **Applied.** G5 asserts `className="dash dash-tabbed"`, `className="tab-panel"`, `className="tabbar"` and `className="tab"`. Design 1's tab button now names `className="tab"`, which it left out.
- gates 3: **Applied.** Design 1 now spells out `onClick={() => setTab(id)}` and an `onKeyDown` that calls `nextTab`, `setTab` and `.focus()`. G5 asserts `onClick` with `setTab(` and `onKeyDown` on the `role="tab"` opening tag, and `nextTab(` and `.focus()` in the file.
- gates 4: **Applied.** Checked: today the hero shows `tonight.loading`/`tonight.error`/`Notice` (`Dashboard.tsx:153-154`) and the zone line is `.dash-foot` (`Dashboard.tsx:93`). G5 asserts `tonight.loading`, `tonight.error`, `<Notice` and `className="card"` in the Why panel body, and `dash-foot` in the Day panel body.

## Review round 3

### invariants

No findings.

Limit: this grader had no shell, so `git diff` was not run. The changed parts were taken from `## Decisions round 2` and read in the current plan (Design 1, G2, G5). A change that no decision names was not isolated.

### gates

No findings. All round 2 fixes are in the plan text (G2, G5, Design 1).

Limit: no shell in this session, so no `git log` or diff was run. The changed parts were taken from `## Decisions round 2`.

### scope

No findings.

Round 2 fixes, checked in the plan text: all landed (invariants 1 / gates 5 / scope 1: Design 1 and G5; gates 1: G2; gates 2: G5 and Design 1; gates 3: Design 1 and G5; gates 4: G5).

Limit: this session had no shell, so `git log` and the diff were not run. The changed parts were taken from `## Decisions round 2`; a change not listed there was not looked for.

## Decisions round 3

No findings in any lens, so nothing to decide and no cross-check. The plan freezes here (no high or medium finding left, no open question).
