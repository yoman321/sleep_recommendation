// A small reader for styles.css, shared by the phone-section-tabs gates (G2,
// G3, G4). Same parse as theme_css.test.ts: rules, and rules nested one level
// in an at-rule; @keyframes bodies skipped.
import { readFileSync } from "node:fs";
import { join } from "node:path";

export const WEB = join(import.meta.dirname, "..");
export const CSS = readFileSync(join(WEB, "src", "styles.css"), "utf8");

export interface Rule {
  selectors: string[];
  decls: [string, string][];
  at: string | null;
}

export function rules(css: string): Rule[] {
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

export const ALL = rules(CSS);

// values gives every value of prop on rules naming selector, in file order.
// at: null for top-level rules only; a string for rules inside that at-rule;
// undefined for any.
export function values(selector: string, prop: string, at?: string | null): string[] {
  const out: string[] = [];
  for (const r of ALL) {
    if (at !== undefined && r.at !== at) continue;
    if (!r.selectors.includes(selector)) continue;
    for (const [p, v] of r.decls) if (p === prop) out.push(v);
  }
  return out;
}

// last is the value that wins (the last one), or null.
export function last(selector: string, prop: string, at?: string | null): string | null {
  const v = values(selector, prop, at);
  return v.length ? v[v.length - 1] : null;
}

// px reads "44px" as 44; anything else is NaN.
export function px(v: string | null): number {
  const m = v?.trim().match(/^(-?\d+(?:\.\d+)?)px$/);
  return m ? Number(m[1]) : NaN;
}

export const squash = (v: string | null) => (v ?? "").replace(/\s+/g, "").toLowerCase();
