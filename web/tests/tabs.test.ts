// G1 (plans/phone-section-tabs.md): the five tabs the user chose, Now first,
// the 1024 px breakpoint, the arrow keys, and which section each tab shows.
import { test } from "node:test";
import assert from "node:assert/strict";
import { FIRST_TAB, PANELS, TABS, TAB_MAX, TAB_QUERY, nextTab } from "../src/lib/tabs.ts";

test("G1 five tabs in order, Now first, breakpoint 1024 px", () => {
  assert.deepEqual(TABS.map((t) => t.id), ["now", "sleep", "day", "today", "why"]);
  assert.deepEqual(TABS.map((t) => t.label), ["Now", "Sleep", "Day", "Today", "Why"]);
  assert.equal(new Set(TABS.map((t) => t.id)).size, 5);
  assert.equal(FIRST_TAB, "now");
  assert.equal(TAB_MAX, 1024);
  assert.equal(TAB_QUERY, "(max-width: 1024px)");
});

test("G1 nextTab: arrows wrap, Home and End, other keys null", () => {
  assert.equal(nextTab("now", "ArrowRight"), "sleep");
  assert.equal(nextTab("why", "ArrowRight"), "now");
  assert.equal(nextTab("now", "ArrowLeft"), "why");
  assert.equal(nextTab("day", "Home"), "now");
  assert.equal(nextTab("day", "End"), "why");
  assert.equal(nextTab("day", "Enter"), null);
  assert.equal(nextTab("day", "a"), null);
});

test("G1 PANELS: each tab's section, every tab once, no section twice", () => {
  assert.deepEqual(PANELS, { now: ["Hero"], sleep: ["DebtCard"], day: ["RestOfToday"], today: ["TodayCard"], why: ["PickedCard"] });
  assert.deepEqual(Object.keys(PANELS).sort(), TABS.map((t) => t.id).sort());
  const all = Object.values(PANELS).flat();
  assert.equal(new Set(all).size, all.length);
  assert.equal(all.length, 5);
});
