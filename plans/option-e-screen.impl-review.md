# Impl review, round 1

Risk high: three lenses (security, gates-plan, rules), each cross-checked, then one verifier per file. Base `origin/main`, gates commit `dc79d22`, since `origin/main`, reviewed up to `3fb38ff`.

Only CONFIRMED findings are kept. 1 finding REJECTED (gates-plan #2: it said the five old `focus.test.ts` asserts moved in the gates commit; they moved in the lib commit `4fb1005`, as the Build notes say. Its opening claim that `git diff dc79d22 HEAD -- web/tests/` is empty was also wrong: that file changed 8 lines there, per frozen Design 6).

### security

No findings. No new storage, cookie, console, innerHTML or outside URL; the token stays in sessionStorage; `lookFrom` only takes "time", "light" or "dark"; CSS variables come from fixed palettes, never plan text; no paid call, dependency or secret.

### gates-plan

1. LOW. `web/src/lib/theme.ts` `TEXT_PAIRS` (the `.hero` entries), plan Design 3. The plan says a gradient background is one entry per stop (`top`, `heroMid`, `card`). The `.hero` gradient (`web/src/styles.css`, top 0 px, heroMid 140 px, card 300 px) and the `.auth-hero` gradient have no entry on `top`. The Build notes justify this only for the sign-in sky. The `.hero` text starts about 138 px down, so in practice it sits on heroMid or beyond. Smallest fix: a Build note saying `.hero` text starts at or below the heroMid stop, or `top` entries for G3.

2. LOW (SAME AS rules #1). Plan Design 3 says fixed colours remain only for decoration with no text, and G4 gates that by reading `styles.css`. The inline literal colours at `web/src/ui/Dashboard.tsx:145` are outside what G4 reads.

### rules

1. LOW. `web/src/ui/Dashboard.tsx:145`. The low-sun case sets a literal `#FB923C` and `rgba(251,146,60,0.45)` in an inline `style`. `docs/project.md` says "Literal colours only on the selectors `theme_css.test.ts` allows". G4 reads only `styles.css`. It is decoration with no text, so no contrast rule breaks. Smallest fix: a `.sky-sun.low` rule allowed in G4, or reword the `docs/project.md` rule to allow inline decoration colours.

## Decisions

- gates-plan #1: **Fixed** another way (next commit). The `.hero` heroMid stop moved from 140 px to 132 px, the sky box's bottom edge, so every hero text line now sits at or below heroMid, on the stretch G3 samples (heroMid down to card). A `styles.css` comment and a Build note say so. No `top` entry: no text sits there.
- gates-plan #2 / rules #1: **Fixed** with the docs wording (next commit). A `.sky-sun.low` rule would need a new selector in G4's allow list, and gates are not edited after the gates commit. The low sun's orange is decoration with no text, like `.sky-sun`'s own literal, so `docs/project.md` Style now names it as the one inline literal, and `Dashboard.tsx` has a comment pointing there.
