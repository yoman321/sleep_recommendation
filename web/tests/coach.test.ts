// G8, G11 (plans/option-e-screen.md): the bedtime chip against last night's
// plan, and the code-made Coach line. A missing value gives no chip or no line.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { bedChange, bedChip, coachLine } from "../src/lib/coach.ts";
import type { Plan, Recommendation } from "../src/lib/plan.ts";

const TZ = "Europe/Paris"; // UTC+1 in December
const base: Plan = JSON.parse(readFileSync(join(import.meta.dirname, "fixtures", "plan.json"), "utf8"));
const row = (night: string, bedUtc: string): Recommendation => ({
  id: night, night, plan: { ...base, night, bedtime_target_utc: bedUtc },
  confidence: "low", explanation: null, explanation_source: null, created_at: "2026-12-14T20:00:00Z",
});

test("G8 bedChange: tonight's planned bedtime minus last night's, in minutes", () => {
  const last2300 = row("2026-12-15", "2026-12-14T22:00:00Z"); // 23:00 Paris
  assert.equal(bedChange(row("2026-12-16", "2026-12-15T21:45:00Z"), last2300, TZ), -15); // 22:45
  assert.equal(bedChange(row("2026-12-16", "2026-12-15T23:10:00Z"), row("2026-12-15", "2026-12-14T22:50:00Z"), TZ), 20); // 23:50 → 00:10
  assert.equal(bedChange(row("2026-12-16", "2026-12-15T22:00:00Z"), last2300, TZ), 0);
  assert.equal(bedChange(row("2026-12-16", "2026-12-15T21:45:00Z"), null, TZ), null);
  assert.equal(bedChange(row("2026-12-16", "2026-12-15T21:45:00Z"), row("2026-12-15", ""), TZ), null);
  assert.equal(bedChange(row("2026-12-16", ""), last2300, TZ), null);
});

test("G8 bedChip: the three chip texts, none when unknown", () => {
  assert.equal(bedChip(-15), "15 min earlier than last night's plan");
  assert.equal(bedChip(20), "20 min later than last night's plan");
  assert.equal(bedChip(0), "Same as last night's plan");
  assert.equal(bedChip(null), null);
});

const MIN = 60;
const SUFFIX: [number | null, string][] = [
  [null, ""],
  [-15, " Tonight's bedtime is 15 min earlier than last night's plan."],
  [20, " Tonight's bedtime is 20 min later than last night's plan."],
  [0, " Tonight's bedtime is the same as last night's plan."],
];

test("G11 coachLine: last night against the need, then tonight's change", () => {
  const first: [number | null, string][] = [
    [432 * MIN, "You were 48 min short of your 8 h need last night."],
    [500 * MIN, "You slept 20 min more than your 8 h need last night."],
    [480 * MIN, "You met your 8 h need last night."],
    [null, "No sleep recorded for last night yet."],
  ];
  for (const [slept, line] of first) {
    for (const [change, tail] of SUFFIX) {
      assert.equal(coachLine(slept, 8, change), line + tail, `slept ${slept}, change ${change}`);
    }
  }
  assert.equal(coachLine(432 * MIN, null, null), "You slept 7 h 12 min last night.");
  assert.equal(coachLine(null, null, null), null);
});
