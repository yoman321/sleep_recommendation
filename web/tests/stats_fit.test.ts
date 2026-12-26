// G3 (plans/phone-section-tabs.md, Design 2): with "See the night" open, the
// last-night stats fit the card at every width from 360 to 1024 px, so the
// page never scrolls sideways. Computed from the numbers in styles.css; the
// browser check measures the real layout (A1).
import { test } from "node:test";
import assert from "node:assert/strict";
import { ALL, last, px, squash, values } from "./css_rules.ts";

const REM = 16;

// clampAt reads "clamp(16px, 4vw, 40px)" at width w.
function clampAt(v: string, w: number): number {
  const m = v.match(/clamp\(\s*([\d.]+)px\s*,\s*([\d.]+)vw\s*,\s*([\d.]+)px\s*\)/);
  assert.ok(m, `not a clamp: ${v}`);
  return Math.min(Number(m[3]), Math.max(Number(m[1]), (Number(m[2]) / 100) * w));
}

// sidePad is the left padding of a padding shorthand: its 2nd part, or its only part.
function sidePad(v: string): string {
  const parts = v.match(/clamp\([^)]*\)|\S+/g) ?? [];
  return parts.length === 1 ? parts[0] : parts[1];
}

function remOrPx(v: string | null): number {
  const s = (v ?? "").trim();
  if (s.endsWith("rem")) return Number(s.slice(0, -3)) * REM;
  return px(s);
}

// columns is the .stats grid-template-columns that holds at width w: the last
// rule, top level or in a max-width media query that w meets.
function columns(w: number): string {
  let v: string | null = null;
  for (const r of ALL) {
    if (!r.selectors.includes(".stats")) continue;
    if (r.at !== null) {
      const m = r.at.match(/^@media\s*\(max-width:\s*(\d+)px\)$/);
      if (!m || w > Number(m[1])) continue;
    }
    for (const [p, val] of r.decls) if (p === "grid-template-columns") v = val;
  }
  assert.ok(v, ".stats has grid-template-columns");
  return v;
}

function count(cols: string, avail: number, gap: number): number {
  const s = squash(cols);
  const auto = s.match(/^repeat\(auto-fit,minmax\(([\d.]+)px,1fr\)\)$/);
  if (auto) return Math.floor((avail + gap) / (Number(auto[1]) + gap));
  const rep = s.match(/^repeat\((\d+),/);
  if (rep) return Number(rep[1]);
  const plain = cols.trim().split(/\s+/);
  if (plain.every((p) => p === "1fr")) return plain.length;
  throw new Error(`unknown .stats columns: ${cols}`);
}

// statMin is the narrowest a stat can get: padding, icon, gap, and its text.
function statMin(): number {
  const pad = px(last(".stat", "padding", null));
  const icon = px(last(".stat-icon", "width", null));
  const gap = px(last(".stat", "column-gap", null));
  const em = remOrPx(last(".stat-value", "font-size", null));
  const wraps = last(".stat-value", "overflow-wrap") === "anywhere" && last(".stat-label", "overflow-wrap") === "anywhere";
  const nowrap = [...values(".stat-value", "white-space"), ...values(".stat-label", "white-space")].includes("nowrap");
  const track = squash(last(".stat", "grid-template-columns", null)).endsWith("minmax(0,1fr)");
  const text = wraps && !nowrap && track ? em : 11 * 0.6 * em;
  return 2 * pad + icon + gap + text;
}

test("G3 the last-night stats fit the card at every width 360..1024", () => {
  const contentPad = sidePad(last(".content", "padding", null) ?? "");
  const cardPad = last(".card", "padding", null) ?? "";
  const gap = px(last(".stats", "gap", null));
  const min = statMin();
  const bad: string[] = [];
  for (let w = 360; w <= 1024; w++) {
    const avail = w - 2 * clampAt(contentPad, w) - 2 * clampAt(cardPad, w);
    const n = count(columns(w), avail, gap);
    const col = (avail - (n - 1) * gap) / n;
    if (col < min) bad.push(`${w}px: column ${col.toFixed(2)} < ${min.toFixed(2)}`);
  }
  assert.deepEqual(bad.slice(0, 5), [], `${bad.length} widths do not fit`);
});
