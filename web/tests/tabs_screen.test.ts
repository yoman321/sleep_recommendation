// G5 (plans/phone-section-tabs.md, Design 1): the screen really has the tabs.
// node --test cannot render .tsx, so this reads Dashboard.tsx as text, the
// way focus.test.ts reads other files (A11).
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { PANELS, TABS } from "../src/lib/tabs.ts";

const SRC = readFileSync(join(import.meta.dirname, "..", "src", "ui", "Dashboard.tsx"), "utf8");

// openTag is the JSX opening tag around index i, braces skipped (an arrow's
// ">" inside {} does not end the tag).
function openTag(i: number): string {
  const start = SRC.lastIndexOf("<", i);
  let depth = 0;
  for (let j = start; j < SRC.length; j++) {
    if (SRC[j] === "{") depth++;
    else if (SRC[j] === "}") depth--;
    else if (SRC[j] === ">" && depth === 0) return SRC.slice(start, j + 1);
  }
  return SRC.slice(start);
}

function panelBodies(id: string): string[] {
  const out: string[] = [];
  const open = new RegExp(`<TabPanel id="${id}"[^>]*>`, "g");
  for (const m of SRC.matchAll(open)) {
    const from = m.index + m[0].length;
    out.push(SRC.slice(from, SRC.indexOf("</TabPanel>", from)));
  }
  return out;
}

test("G5 the screen imports the tab rules and starts at the first tab", () => {
  const imp = SRC.match(/import\s*\{([^}]*)\}\s*from\s*"\.\.\/lib\/tabs\.ts"/);
  assert.ok(imp, "Dashboard.tsx imports ../lib/tabs.ts");
  const names = imp[1].split(",").map((s) => s.trim());
  assert.ok(names.includes("TAB_QUERY") && names.includes("FIRST_TAB"), imp[1]);
  assert.ok(!names.includes("PANELS"), "PANELS is for the tests only");
  assert.match(SRC, /matchMedia\(TAB_QUERY\)/);
  assert.match(SRC, /useState(<[^>]*>)?\(FIRST_TAB\)/);
  // The tab is React state only: no URL, history or storage.
  for (const s of ["location.hash", "history.", "sessionStorage", "localStorage"]) assert.ok(!SRC.includes(s), `Dashboard.tsx must not use ${s}`);
});

test("G5 real tabs, and the class names the CSS hangs on", () => {
  for (const s of ['role="tablist"', 'role="tab"', 'role="tabpanel"', "aria-selected", "aria-controls", "hidden={tab !== id}",
    'className="dash dash-tabbed"', 'className="tab-panel"', 'className="tabbar"', 'className="tab"']) {
    assert.ok(SRC.includes(s), `Dashboard.tsx has ${s}`);
  }
});

test("G5 a tap and the arrow keys switch the tab", () => {
  const i = SRC.indexOf('role="tab"');
  assert.ok(i > 0, 'role="tab" is on the screen');
  const tag = openTag(i);
  assert.match(tag, /onClick=\{[^}]*setTab\(/);
  assert.match(tag, /onKeyDown=/);
  assert.match(SRC, /nextTab\(/);
  assert.match(SRC, /\.focus\(\)/);
});

test("G5 each tab's panel holds its section, once, and no other tab's", () => {
  for (const t of TABS) {
    const bodies = panelBodies(t.id);
    assert.equal(bodies.length, 1, `one panel for ${t.id}`);
    for (const c of PANELS[t.id] ?? []) assert.match(bodies[0], new RegExp(`<${c}\\b`), `${t.id} holds ${c}`);
    for (const [other, cs] of Object.entries(PANELS)) {
      if (other === t.id) continue;
      for (const c of cs ?? []) assert.doesNotMatch(bodies[0], new RegExp(`<${c}\\b`), `${t.id} must not hold ${c}`);
    }
  }
  assert.equal(TABS.length, 5);
});

test("G5 the Why panel covers loading, errors and no plan; the Day panel has the zone line", () => {
  const why = panelBodies("why")[0] ?? "";
  for (const s of ["tonight.loading", "tonight.error", "<Notice", 'className="card"']) assert.ok(why.includes(s), `Why panel has ${s}`);
  assert.ok((panelBodies("day")[0] ?? "").includes("dash-foot"), "Day panel has the zone line");
});
