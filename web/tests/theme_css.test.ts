// G4 (plans/option-e-screen.md): styles.css takes every text colour, and every
// background text sits on, from the theme, and lists each pair in TEXT_PAIRS,
// so G3's contrast check covers what the page really paints.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { TEXT_PAIRS, themeVars } from "../src/lib/theme.ts";

const CSS = readFileSync(join(import.meta.dirname, "..", "src", "styles.css"), "utf8");

interface Rule {
  selectors: string[];
  decls: [string, string][];
  at: string | null; // the enclosing at-rule, e.g. "@media (prefers-reduced-motion: reduce)"
}

// rules reads plain CSS: rules, and rules nested one level in an at-rule.
// @keyframes bodies are skipped: their selectors are steps, not elements.
function rules(css: string): Rule[] {
  const src = css.replace(/\/\*[\s\S]*?\*\//g, "");
  const out: Rule[] = [];
  const walk = (text: string, at: string | null) => {
    let i = 0;
    while (i < text.length) {
      const open = text.indexOf("{", i);
      if (open < 0) break;
      const head = text.slice(i, open).trim();
      let depth = 1;
      let j = open + 1;
      while (j < text.length && depth > 0) {
        if (text[j] === "{") depth++;
        else if (text[j] === "}") depth--;
        j++;
      }
      const body = text.slice(open + 1, j - 1);
      if (head.startsWith("@")) {
        if (!head.startsWith("@keyframes")) walk(body, head);
      } else {
        const decls = body.split(";").map((d) => d.trim()).filter(Boolean).map((d): [string, string] => {
          const k = d.indexOf(":");
          return [d.slice(0, k).trim().toLowerCase(), d.slice(k + 1).trim()];
        });
        out.push({ selectors: head.split(",").map((s) => s.trim().replace(/\s+/g, " ")), decls, at });
      }
      i = j;
    }
  };
  walk(src, null);
  return out;
}

const ALL = rules(CSS);
const COLOUR_PROPS = new Set(["color", "background", "background-color", "background-image"]);
const LITERAL = /#[0-9a-f]{3,8}\b|\brgba?\(|\bhsla?\(|\b(white|black)\b/i;
const KEYWORDS = new Set(["inherit", "currentcolor", "transparent", "none", "initial", "unset"]);
const ALLOW = new Set([".stars", ".sky-sun", ".sky-moon", ".skeleton", ".dl-sleep", ".dl-sleep .chip"]);
const BED_BLUE = "#4338CA";
const CHIP_PAINT = "rgba(255,255,255,0.2)";

const varsIn = (v: string) => [...v.matchAll(/var\(\s*(--[\w-]+)/g)].map((m) => m[1]);
const squash = (v: string) => v.replace(/\s+/g, "").toLowerCase();

test("G4 styles.css paints text only with theme colours, and TEXT_PAIRS lists every pair", () => {
  const problems: string[] = [];
  const keys = new Set(Object.keys(themeVars("time", 12, 6.75, 22.75)));

  for (const r of ALL) {
    const allowed = r.selectors.every((s) => ALLOW.has(s));
    for (const [prop, value] of r.decls) {
      // Every colour or background is a theme variable, a keyword, or an allowed literal.
      if (COLOUR_PROPS.has(prop)) {
        const names = varsIn(value);
        if (LITERAL.test(value) && !allowed) problems.push(`literal colour: ${r.selectors.join(", ")} { ${prop}: ${value} }`);
        if (names.some((n) => !n.startsWith("--t-"))) problems.push(`non-theme variable: ${r.selectors.join(", ")} { ${prop}: ${value} }`);
        if (!names.length && !LITERAL.test(value) && !KEYWORDS.has(value.toLowerCase()) && !/gradient|url\(/i.test(value)) {
          problems.push(`colour not from the theme: ${r.selectors.join(", ")} { ${prop}: ${value} }`);
        }
      }
      // Faded text breaks 4.5:1 (A9).
      if (prop === "opacity" && Number(value) < 1 && !r.selectors.every((s) => s.includes(":disabled") || s === ".stars")) {
        problems.push(`opacity below 1: ${r.selectors.join(", ")} { opacity: ${value} }`);
      }
      // Every --t- name is a themeVars key.
      for (const n of varsIn(value)) if (n.startsWith("--t-") && !keys.has(n)) problems.push(`unknown theme variable ${n} in ${r.selectors.join(", ")}`);
    }
    // Every selector with a theme text colour is listed, under an entry with that fg.
    const color = r.decls.find(([p]) => p === "color");
    const fgVar = color ? varsIn(color[1]).find((n) => n.startsWith("--t-")) : undefined;
    if (fgVar) {
      const fg = fgVar.slice("--t-".length);
      for (const s of r.selectors) {
        const entries = TEXT_PAIRS.filter((p) => p.selectors.includes(s));
        if (entries.length === 0) problems.push(`selector ${s} sets color ${fgVar} but is in no TEXT_PAIRS entry`);
        else if (entries.some((p) => p.fg !== fg)) problems.push(`selector ${s} sets color ${fgVar} but its TEXT_PAIRS entry says ${entries.map((p) => p.fg).join("/")}`);
      }
    }
  }

  // Each entry's bgSelector rule paints that entry's bg.
  const chip = TEXT_PAIRS.find((p) => p.bgSelector === ".dl-sleep .chip")?.bg;
  for (const p of TEXT_PAIRS) {
    const paints = ALL.filter((r) => r.selectors.includes(p.bgSelector))
      .flatMap((r) => r.decls.filter(([k]) => k === "background" || k === "background-color" || k === "background-image").map(([, v]) => v));
    const want = p.bg.toUpperCase() === BED_BLUE ? (v: string) => squash(v).includes(BED_BLUE.toLowerCase())
      : p.bg === chip && p.bgSelector === ".dl-sleep .chip" ? (v: string) => squash(v).includes(CHIP_PAINT)
      : (v: string) => varsIn(v).includes("--t-" + p.bg);
    if (!paints.some(want)) problems.push(`entry ${p.fg} on ${p.bg}: ${p.bgSelector} does not paint ${p.bg}`);
  }

  assert.ok(TEXT_PAIRS.length > 0, "TEXT_PAIRS is empty");
  assert.deepEqual(problems, []);
});

test("guard: reduced motion turns every transition off, so the 1 s colour fade cannot outlive it", () => {
  const reduced = ALL.filter((r) => r.at !== null && /prefers-reduced-motion:\s*reduce/.test(r.at));
  assert.ok(reduced.some((r) => r.decls.some(([k, v]) => k === "transition" && squash(v) === "none!important")));
});
