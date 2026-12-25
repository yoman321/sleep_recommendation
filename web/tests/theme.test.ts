// G1, G3, G13 (plans/option-e-screen.md): the time-of-day colours. Contrast is
// checked with the test's own WCAG formula, not the port's, so a wrong port
// cannot pass its own check.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { TEXT_PAIRS, contrast, inkFor, mix, readable, themeAt, themeFor, themeVars } from "../src/lib/theme.ts";
import { heroWarnings } from "../src/lib/plan.ts";
import type { Plan, Recommendation } from "../src/lib/plan.ts";
import type { User } from "../src/lib/api.ts";
import type { Look } from "../src/lib/settings.ts";

// Reference helpers ---------------------------------------------------------------

function rgb(c: string): number[] {
  const n = parseInt(c.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function refLum(c: string): number {
  const [r, g, b] = rgb(c).map((v) => {
    v /= 255;
    return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function wcag(a: string, b: string): number {
  const x = refLum(a);
  const y = refLum(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

function refMix(a: string, b: string, t: number): string {
  const x = rgb(a);
  const y = rgb(b);
  return "#" + x.map((v, i) => Math.round(Math.max(0, Math.min(255, v + (y[i] - v) * t))).toString(16).padStart(2, "0")).join("").toUpperCase();
}

const HEX = /^#[0-9A-F]{6}$/;

// G1 ------------------------------------------------------------------------------

test("G1 colour helpers: mix, contrast, inkFor, readable", () => {
  assert.equal(mix("#000000", "#FFFFFF", 0.5), "#808080");
  assert.equal(contrast("#FFFFFF", "#000000"), 21);
  assert.equal(Math.round(contrast("#767676", "#FFFFFF") * 100) / 100, 4.54);
  assert.equal(inkFor("#FFFFFF"), "#12151F");
  assert.equal(inkFor("#000000"), "#F8FAFC");
  for (const [fg, bg, ink] of [["#777777", "#FFFFFF", "#12151F"], ["#A5B4FC", "#FFFFFF", "#12151F"], ["#64748B", "#10152B", "#F8FAFC"]]) {
    const c = readable(fg, bg, ink);
    assert.match(c, HEX, `readable(${fg}, ${bg}) = ${c}`);
    assert.ok(wcag(c, bg) >= 4.5, `readable(${fg}, ${bg}) = ${c}: ${wcag(c, bg).toFixed(2)}`);
  }
});

// Computed once by the mockup's own script (plans/option-e-screen.mockup.html,
// themeAt), the reference. Never computed by our port.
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

test("G1 each of the 12 themeAt stops gives the mockup's colours at its hour", () => {
  for (const [h, top, page, card, accent] of STOPS) {
    assert.deepEqual(themeAt(h), { top, page, card, accent }, `stop ${h}`);
  }
});

// G3 ------------------------------------------------------------------------------

const LOOKS: Look[] = ["time", "light", "dark"];
const DAYS: [number, number][] = [[6.75, 22.75], [5, 21], [9.5, 1.5], [7.5, 20.5], [5.5, 0.5], [14, 6]];
const BED_BLUE = "#4338CA";

// colour is a pair's side: a literal hex, or a theme token read from vars.
function colour(name: string, vars: Record<string, string>): string {
  return name.startsWith("#") ? name : vars["--t-" + name];
}

test("G3 every text/background pair is at least 4.5:1 at every minute, in every look", () => {
  assert.ok(TEXT_PAIRS.length >= 24, `TEXT_PAIRS has ${TEXT_PAIRS.length} entries, want at least 24`);
  for (const p of TEXT_PAIRS) assert.ok(p.selectors.length >= 1, `${p.fg} on ${p.bg} has no selector`);
  const white = TEXT_PAIRS.filter((p) => p.fg.toUpperCase() === "#FFFFFF");
  assert.ok(white.some((p) => p.bg.toUpperCase() === BED_BLUE), "no entry for white on the in-bed blue");
  const chip = refMix(BED_BLUE, "#FFFFFF", 0.2);
  assert.ok(white.some((p) => p.bg.toUpperCase() === chip), `no entry for white on the in-bed chip (${chip})`);
  assert.ok(wcag("#FFFFFF", BED_BLUE) >= 4.5 && wcag("#FFFFFF", chip) >= 4.5);

  let worst = { ratio: Infinity, where: "" };
  const check = (look: Look, h: number, wake: number, bed: number) => {
    const vars = themeVars(look, h, wake, bed);
    for (const p of TEXT_PAIRS) {
      const fg = colour(p.fg, vars);
      const bgs = [colour(p.bg, vars)];
      // On the hero gradient, the heroMid→card stretch is sampled at 5 points.
      if (p.bg === "heroMid") for (let k = 0; k <= 4; k++) bgs.push(refMix(vars["--t-heroMid"], vars["--t-card"], k / 4));
      for (const bg of bgs) {
        assert.match(fg ?? "", HEX, `${p.fg} is not a colour (${look}, ${h}, ${wake}/${bed})`);
        assert.match(bg ?? "", HEX, `${p.bg} is not a colour (${look}, ${h}, ${wake}/${bed})`);
        const r = wcag(fg, bg);
        if (r < worst.ratio) worst = { ratio: r, where: `${p.fg} on ${p.bg} (${fg} on ${bg}), look ${look}, ${h.toFixed(2)} h, wake ${wake} bed ${bed}` };
      }
    }
  };
  for (const look of LOOKS) {
    for (const [wake, bed] of DAYS) for (let m = 0; m < 1440; m += 15) check(look, m / 60, wake, bed);
    // Every minute of the warped hour: with the default day the warp is the identity.
    for (let m = 0; m < 1440; m++) check(look, m / 60, 6.75, 22.75);
  }
  assert.ok(worst.ratio >= 4.5, `worst pair ${worst.ratio.toFixed(2)}:1, ${worst.where}`);
});

// G13 -----------------------------------------------------------------------------

const NOW = new Date("2026-12-15T03:30:00Z"); // 12:30 in Tokyo, 03:30 in UTC

const user = (timezone: string, settings: Record<string, unknown>, extra: Partial<User> = {}): User => ({
  id: "u1", display_name: "Pat", timezone, prep_minutes: 45, default_sleep_need_minutes: 480, settings, ...extra,
});

test("G13 themeFor: signed out, the Look setting, demo users, onboarding's UTC placeholder", () => {
  const out = themeFor(null, null, NOW, "Asia/Tokyo");
  assert.equal(out.wake, 6.75);
  assert.equal(out.bed, 22.75);
  assert.equal(out.fromPlan, false);
  assert.equal(out.look, "time");
  assert.equal(out.vars["--t-card"], "#FFFFFF");
  assert.equal(out.scheme, "light");

  const dark = themeFor(user("Asia/Tokyo", { onboarding_step: "done", look: "dark" }), null, NOW, "Asia/Tokyo");
  assert.equal(dark.look, "dark");
  assert.equal(dark.vars["--t-card"], "#10152B");
  assert.equal(dark.scheme, "dark");

  const demo = themeFor(user("Asia/Tokyo", { onboarding_step: "done", look: "dark" }, { is_demo: true }), null, NOW, "Asia/Tokyo");
  assert.equal(demo.look, "time");
  assert.equal(demo.vars["--t-card"], "#FFFFFF");

  // Before the profile step saves a zone, "UTC" is the CLI's placeholder: the browser's zone is used.
  const profile = themeFor(user("UTC", { onboarding_step: "profile" }), null, NOW, "Asia/Tokyo");
  assert.equal(profile.vars["--t-card"], "#FFFFFF");
  assert.equal(profile.scheme, "light");
  for (const step of ["sleep", "done"]) {
    const utc = themeFor(user("UTC", { onboarding_step: step }), null, NOW, "Asia/Tokyo");
    assert.equal(utc.scheme, "dark", `step ${step}: 03:30 in UTC is night`);
  }
});

test("G13 heroWarnings: tonight's plan only", () => {
  const base: Plan = JSON.parse(readFileSync(join(import.meta.dirname, "fixtures", "plan.json"), "utf8"));
  const plan: Plan = { ...base, warnings: ["bedtime_already_passed"], late_busy: null, early_start: null };
  const row: Recommendation = { id: "r1", night: plan.night, plan, confidence: "low", explanation: null, explanation_source: null, created_at: "2026-12-14T20:00:00Z" };
  assert.deepEqual(heroWarnings({ plan: row, latest: row }), ["Your bedtime has passed. Head to bed when you can."]);
  assert.deepEqual(heroWarnings({ plan: null, latest: row }), []);
});
