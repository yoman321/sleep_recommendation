// G4 (plans/mobile-app.md, Design 1): the phone takes web's time-of-day
// colours as plain values, and uses only text/background pairs web already
// checks. Contrast uses the test's own WCAG formula, as web's G3 does.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { TEXT_PAIRS, themeVars } from "../../web/src/lib/theme.ts";
import type { Look } from "../../web/src/lib/settings.ts";
import { MOBILE_PAIRS, palette } from "../src/lib/colors.ts";

function lum(c: string): number {
  const n = parseInt(c.slice(1), 16);
  const [r, g, b] = [(n >> 16) & 255, (n >> 8) & 255, n & 255].map((v) => {
    v /= 255;
    return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function wcag(a: string, b: string): number {
  const x = lum(a);
  const y = lum(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

const LOOKS: Look[] = ["time", "light", "dark"];

// DAYS comes from web's own G3, so the two gates check the same days.
function webDays(): [number, number][] {
  const src = readFileSync(join(import.meta.dirname, "../../web/tests/theme.test.ts"), "utf8");
  const line = src.split("\n").find((l) => l.startsWith("const DAYS"));
  assert.ok(line, "web/tests/theme.test.ts has a const DAYS line");
  const pairs = [...line.matchAll(/\[(\d+(?:\.\d+)?), (\d+(?:\.\d+)?)\]/g)].map((m) => [Number(m[1]), Number(m[2])] as [number, number]);
  assert.ok(pairs.length >= 6, `parsed ${pairs.length} wake/bed pairs, want at least 6`);
  return pairs;
}

function colour(name: string, p: Record<string, string>): string {
  return name.startsWith("#") ? name : p[name];
}

test("G4 palette: one plain #RRGGBB value per theme variable", () => {
  const vars = themeVars("time", 12, 6.75, 22.75);
  const p = palette(vars);
  assert.equal(Object.keys(p).length, Object.keys(vars).length);
  for (const [k, v] of Object.entries(vars)) {
    assert.equal(p[k.slice(4)], v, k);
    assert.match(p[k.slice(4)], /^#[0-9A-Fa-f]{6}$/, k);
  }
});

test("G4 every MOBILE_PAIRS pair is one of web's TEXT_PAIRS", () => {
  assert.ok(MOBILE_PAIRS.length >= 1, "the phone names its text/background pairs");
  const strays = MOBILE_PAIRS.filter((m) => !TEXT_PAIRS.some((t) => t.fg === m.fg && t.bg === m.bg));
  assert.deepEqual(strays, []);
});

test("G4 every MOBILE_PAIRS pair reads at 4.5:1 in 3 looks, every 15 minutes on web's days, every minute on the default day", () => {
  assert.ok(MOBILE_PAIRS.length >= 1, "the phone names its text/background pairs");
  const days = webDays();
  let checked = 0;
  for (const look of LOOKS) {
    for (const [wake, bed] of days) {
      const step = wake === 6.75 && bed === 22.75 ? 1 : 15;
      for (let m = 0; m < 1440; m += step) {
        const p = palette(themeVars(look, m / 60, wake, bed));
        for (const pair of MOBILE_PAIRS) {
          const r = wcag(colour(pair.fg, p), colour(pair.bg, p));
          assert.ok(r >= 4.5, `${pair.fg} on ${pair.bg}, ${look}, day ${wake}-${bed}, minute ${m}: ${r.toFixed(2)}`);
          checked++;
        }
      }
    }
  }
  assert.ok(checked > 0);
});
