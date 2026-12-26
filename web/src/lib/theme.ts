// The time-of-day colours for every screen (plans/option-e-screen.md, Design 2
// and 3): very bright at noon, very dark at midnight, sunrise colours at the
// person's wake and sunset colours before their bed, fading in between. The
// helpers and the 12 stops are ported from the chosen mockup
// (plans/option-e-screen.mockup.html). Every text colour is pulled until it
// reads at 4.5:1 on its background; G3 checks each pair in TEXT_PAIRS at every
// minute, in every look.

import type { Recommendation } from "./plan.ts";
import type { User } from "./api.ts";
import { stepFrom } from "./onboarding.ts";
import { lookFrom } from "./settings.ts";
import type { Look } from "./settings.ts";
import { hourIn, skyTimes, themeHour } from "./sky.ts";

export interface Stops {
  top: string;
  page: string;
  card: string;
  accent: string;
}

// One text/background pair the page uses. fg and bg are theme tokens (a
// --t-<name> variable) or, for the in-bed block, literal colours.
// selectors set `color: var(--t-<fg>)`; bgSelector is the rule that paints bg.
export interface TextPair {
  fg: string;
  bg: string;
  selectors: string[];
  bgSelector: string;
}

export interface Theme {
  vars: Record<string, string>;
  scheme: "light" | "dark";
  wake: number;
  bed: number;
  fromPlan: boolean;
  look: Look;
}

const LIGHT_INK = "#F8FAFC";
const DARK_INK = "#12151F";

// Colours: hex in, hex out, mixed in plain RGB.
function rgb(c: string): number[] {
  const n = parseInt(c.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function hex(a: number[]): string {
  return "#" + a.map((v) => Math.round(Math.max(0, Math.min(255, v))).toString(16).padStart(2, "0")).join("").toUpperCase();
}

export function mix(a: string, b: string, t: number): string {
  const x = rgb(a);
  const y = rgb(b);
  return hex(x.map((v, i) => v + (y[i] - v) * t));
}

export function lum(c: string): number {
  const [r, g, b] = rgb(c).map((v) => {
    v /= 255;
    return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

export function contrast(a: string, b: string): number {
  const x = lum(a);
  const y = lum(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

// readable pulls a colour toward the ink until it reads on bg (WCAG 4.5:1).
export function readable(fg: string, bg: string, ink: string): string {
  let c = fg;
  for (let i = 0; i < 10 && contrast(c, bg) < 4.5; i++) c = mix(c, ink, 0.2);
  return contrast(c, bg) < 4.5 ? ink : c;
}

export function inkFor(bg: string): string {
  return contrast(LIGHT_INK, bg) >= contrast(DARK_INK, bg) ? LIGHT_INK : DARK_INK;
}

// settle pushes a background off the middle, where neither ink reads well.
export function settle(bg: string): string {
  let c = bg;
  for (let i = 0; i < 12; i++) {
    const ink = inkFor(c);
    if (contrast(ink, c) >= 5) break;
    c = mix(c, ink === LIGHT_INK ? "#000000" : "#FFFFFF", 0.12);
  }
  return c;
}

// The day's colour stops: sky top, page, card, accent. 06:45 is sunrise and
// 22:45 is night; themeHour maps the person's own day onto these.
const STOPS: [number, string, string, string, string][] = [
  [0, "#02040C", "#070A17", "#10152B", "#A5B4FC"],
  [4.5, "#050818", "#0A0E22", "#131A36", "#A5B4FC"],
  [5.75, "#3B2A5E", "#1E1B40", "#2A2654", "#C4B5FD"],
  [6.75, "#F59E7A", "#FAD3BC", "#FFF1E8", "#C2410C"],
  [8.5, "#CFE5FB", "#EEF5FC", "#FFFFFF", "#3B5BDB"],
  [12.5, "#E3F2FF", "#FBFDFF", "#FFFFFF", "#4F46E5"],
  [16.5, "#FCE3BF", "#FBF3E8", "#FFFDF9", "#B45309"],
  [19, "#F08A5D", "#F6C3A6", "#FFF0E7", "#C2410C"],
  [20.25, "#7C4D8E", "#4F3768", "#62467C", "#FBCFE8"],
  [21.75, "#241B47", "#1A1739", "#26224D", "#C4B5FD"],
  [22.75, "#0A0E26", "#0C1027", "#151A36", "#A5B4FC"],
  [24, "#02040C", "#070A17", "#10152B", "#A5B4FC"],
];

export function themeAt(h: number): Stops {
  let i = 0;
  while (i < STOPS.length - 2 && h >= STOPS[i + 1][0]) i++;
  let t = (h - STOPS[i][0]) / (STOPS[i + 1][0] - STOPS[i][0]);
  t = t * t * (3 - 2 * t); // smoothstep: no hard edge at a stop
  const k = (j: number) => mix(STOPS[i][j] as string, STOPS[i + 1][j] as string, t);
  return { top: settle(k(1)), page: settle(k(2)), card: settle(k(3)), accent: k(4) };
}

// themeVars is every colour token, as the --t-<name> CSS variables the page
// uses. Light is noon's stop and dark is midnight's, as in the mockup.
export function themeVars(look: Look, h: number, wake: number, bed: number): Record<string, string> {
  const th = themeAt(look === "light" ? 12.5 : look === "dark" ? 0 : themeHour(h, wake, bed));
  const { top, page, card, accent } = th;
  const ink = inkFor(card);
  const dark = ink === LIGHT_INK;
  const sub = readable(mix(ink, card, 0.32), card, ink);
  // Text on the bare page (top bar, footer, sign-in panel).
  const footInk = inkFor(page);
  const footSub = readable(mix(footInk, page, 0.32), page, footInk);
  const pageLabel = readable(accent, page, footInk);
  // The hero's sky fades into the card through heroMid, pulled toward the
  // card until the card's ink reads on it.
  let heroMid = mix(top, card, 0.6);
  for (let i = 0; i < 10 && contrast(ink, heroMid) < 5; i++) heroMid = mix(heroMid, card, 0.25);
  if (contrast(ink, heroMid) < 4.5) heroMid = card;
  const heroInk = inkFor(heroMid);
  // Checked on the card too: G3 samples every heroMid pair down to the card.
  const heroSub = readable(readable(mix(heroInk, heroMid, 0.32), heroMid, heroInk), card, heroInk);
  const label = readable(readable(accent, card, ink), heroMid, ink);
  // settle: at dusk a lifted card lands mid-tone, where no ink reads.
  const coachBg = settle(dark ? mix(card, "#FFFFFF", 0.08) : mix(card, accent, 0.08));
  const chipBg = settle(mix(ink, card, 0.92));
  const chipHiBg = settle(mix(accent, card, 0.82));
  const btnBg = settle(accent);
  // A tint near a mid-tone card can land mid-tone itself: settle it, and read
  // it with its own ink.
  const tint = (base: string, darkT: number, lightT: number) => settle(mix(base, card, dark ? darkT : lightT));
  const coffeeBg = tint("#FB923C", 0.8, 0.86);
  const workBg = tint("#14B8A6", 0.8, 0.88);
  const windBg = tint("#8B5CF6", 0.72, 0.86);
  const badBg = tint("#EF4444", 0.8, 0.9);
  const okBg = tint("#10B981", 0.8, 0.9);
  const t: Record<string, string> = {
    top, page, card, accent, ink, sub, footInk, footSub, pageLabel,
    heroMid, heroInk, heroSub, label,
    arcLabel: readable(sub, heroMid, ink),
    arc: mix(ink, top, 0.65),
    horizon: mix(ink, heroMid, 0.82),
    line: mix(ink, card, 0.86),
    pageLine: mix(footInk, page, 0.86),
    coachBg, coachLabel: readable(accent, coachBg, inkFor(coachBg)), coachInk: readable(ink, coachBg, inkFor(coachBg)),
    chipBg, chipInk: readable(sub, chipBg, inkFor(chipBg)), chipStrong: readable(ink, chipBg, inkFor(chipBg)),
    chipHiBg, chipHiInk: readable(accent, chipHiBg, inkFor(chipHiBg)),
    btnBg, btnInk: inkFor(btnBg),
    warn: readable(dark ? "#FCA5A5" : "#B42318", card, ink),
    coffeeBg, coffeeInk: readable(dark ? "#FED7AA" : "#7A3E08", coffeeBg, inkFor(coffeeBg)),
    workBg, workInk: readable(dark ? "#99F6E4" : "#0B5A54", workBg, inkFor(workBg)),
    windBg, windInk: readable(dark ? "#EDE9FE" : "#4C1D95", windBg, inkFor(windBg)),
    badBg, badInk: readable(dark ? "#FECACA" : "#9F1D1D", badBg, inkFor(badBg)),
    okBg, okInk: readable(dark ? "#A7F3D0" : "#065F46", okBg, inkFor(okBg)),
  };
  const vars: Record<string, string> = {};
  for (const [k, v] of Object.entries(t)) vars["--t-" + k] = v;
  return vars;
}

// themeFor holds every choice of which colours a screen gets, so App.tsx only
// applies the answer. A demo user has no Settings, so always follows the time.
export function themeFor(me: User | null, shown: Recommendation | null, now: Date, browserTz: string): Theme {
  let tz = browserTz;
  let look: Look = "time";
  if (me) {
    tz = me.timezone;
    // The same guess as Onboarding.tsx Profile: a user made by the CLI starts
    // in UTC, so until the profile step saves a zone, the browser's is better.
    // Keep the two together.
    const step = stepFrom(me.settings);
    if (me.timezone === "UTC" && (step === "welcome" || step === "profile")) tz = browserTz;
    look = me.is_demo === true ? "time" : lookFrom(me.settings);
  }
  const times = skyTimes(shown, tz);
  const vars = themeVars(look, hourIn(tz, now), times.wake, times.bed);
  return { vars, scheme: inkFor(vars["--t-card"]) === LIGHT_INK ? "dark" : "light", ...times, look };
}

// TEXT_PAIRS is every text/background pair styles.css paints (G3, G4).
// Selectors are written as in styles.css; an entry's bgSelector is the rule
// that paints its bg. Text inside a rule with no colour of its own inherits
// its parent's pair.
const PAGE = ":root";
export const TEXT_PAIRS: TextPair[] = [
  // The bare page: top bar, sign-in panel, onboarding head, footer.
  { fg: "footInk", bg: "page", selectors: [":root", ".topbar", ".step-now"], bgSelector: PAGE },
  { fg: "footSub", bg: "page", selectors: [".auth-panel .muted", ".auth-panel .lead", ".auth-panel .field-hint", ".auth-links", ".steps li", ".topbar-links a", ".topbar-links button", ".loading > p", ".dash-head .eyebrow", ".dash-foot", ".tab"], bgSelector: PAGE },
  { fg: "pageLabel", bg: "page", selectors: [".auth-links a"], bgSelector: PAGE },
  // Cards.
  { fg: "ink", bg: "card", selectors: [".card", ".field input", ".field select", ".step-dot", ".head-chip strong", ".stat-icon"], bgSelector: ".card" },
  { fg: "sub", bg: "card", selectors: ["h3", ".muted", ".lead", ".eyebrow", ".field-hint", ".head-chip", ".dl-label", ".schedule th", ".facts dt"], bgSelector: ".card" },
  { fg: "label", bg: "card", selectors: ["a", ".see-night summary", ".steps-all summary"], bgSelector: ".card" },
  { fg: "warn", bg: "card", selectors: [".debt-up"], bgSelector: ".card" },
  { fg: "btnInk", bg: "btnBg", selectors: [".btn-primary", ".step-now .step-dot", ".ob-done-icon", '.topbar-links a[aria-current="page"]', ".strip li.next", '.tab[aria-selected="true"]'], bgSelector: ".btn-primary" },
  { fg: "badInk", bg: "badBg", selectors: [".notice-error", ".hero-warnings li", ".focus-lines li.warn"], bgSelector: ".notice-error" },
  { fg: "okInk", bg: "okBg", selectors: [".notice-ok", ".step-done .step-dot"], bgSelector: ".notice-ok" },
  { fg: "chipStrong", bg: "chipBg", selectors: [".notice-info", ".chip", ".ob-points li", ".src", ".strip li", ".stat", ".focus-lines li"], bgSelector: ".chip" },
  { fg: "chipInk", bg: "chipBg", selectors: [".strip li.passed", ".stat-label"], bgSelector: ".chip" },
  { fg: "chipHiInk", bg: "chipHiBg", selectors: [".src-your_nights"], bgSelector: ".src-your_nights" },
  // The sign-in sky. Its text sits at the bottom, where the sky has faded to
  // heroMid (styles.css .auth-hero), never on the raw top colour.
  { fg: "heroInk", bg: "heroMid", selectors: [".auth-hero"], bgSelector: ".auth-hero" },
  { fg: "heroSub", bg: "heroMid", selectors: [".auth-hero-text p"], bgSelector: ".auth-hero" },
  // The "Right now" card: sky, then card.
  { fg: "ink", bg: "heroMid", selectors: [".hero"], bgSelector: ".hero" },
  { fg: "arcLabel", bg: "heroMid", selectors: [".arc-labels", ".hero-detail", ".hero-why ul"], bgSelector: ".hero" },
  { fg: "label", bg: "heroMid", selectors: [".hero-label", ".hero-why summary"], bgSelector: ".hero" },
  { fg: "coachInk", bg: "coachBg", selectors: [".coach", ".tips"], bgSelector: ".coach" },
  { fg: "coachLabel", bg: "coachBg", selectors: [".coach-label", ".tips h3"], bgSelector: ".coach" },
  // Rest of today.
  { fg: "card", bg: "ink", selectors: [".dl-now-tag"], bgSelector: ".dl-now-tag" },
  { fg: "coffeeInk", bg: "coffeeBg", selectors: [".dl-coffee"], bgSelector: ".dl-coffee" },
  { fg: "workInk", bg: "workBg", selectors: [".dl-work"], bgSelector: ".dl-work" },
  { fg: "windInk", bg: "windBg", selectors: [".dl-wind"], bgSelector: ".dl-wind" },
  // The in-bed block is the same blue at every hour.
  { fg: "#FFFFFF", bg: "#4338CA", selectors: [".dl-sleep"], bgSelector: ".dl-sleep" },
  { fg: "#FFFFFF", bg: "#6960D5", selectors: [".dl-sleep .chip"], bgSelector: ".dl-sleep .chip" },
];
