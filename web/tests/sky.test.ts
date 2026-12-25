// G2, G6 (plans/option-e-screen.md): the person's day warped onto the colour
// stops' 06:45–22:45 day, the sun and moon, and the times the sky uses.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { arcLabels, skyBody, skyTimes, themeHour } from "../src/lib/sky.ts";
import type { Plan, Recommendation } from "../src/lib/plan.ts";

const near = (got: number, want: number, what: string) => assert.ok(Math.abs(got - want) < 1e-6, `${what}: got ${got}, want ${want}`);

// [wake, bed, mid-day, mid-night], in hours.
const DAYS: [number, number, number, number][] = [
  [6.75, 22.75, 14.75, 2.75],
  [5, 21, 13, 1],
  [9.5, 1.5, 17.5, 5.5],
  [7.5, 20.5, 14, 2], // a 13 h day
  [5.5, 0.5, 15, 3], // a 19 h day, bed after midnight
];

test("G2 themeHour: wake is sunrise, bed is night, for any day length", () => {
  for (const [wake, bed, midDay, midNight] of DAYS) {
    const at = `(${wake}, ${bed})`;
    near(themeHour(wake, wake, bed), 6.75, `wake ${at}`);
    near(themeHour(bed, wake, bed), 22.75, `bed ${at}`);
    near(themeHour(midDay, wake, bed), 14.75, `mid-day ${at}`);
    near(themeHour(midNight, wake, bed), 2.75, `mid-night ${at}`);
  }
});

test("G2 skyBody: the sun and moon on the arc", () => {
  for (const [wake, bed, midDay, midNight] of DAYS) {
    const at = `(${wake}, ${bed})`;
    const sun = skyBody(midDay, wake, bed);
    assert.equal(sun.kind, "sun", at);
    near(sun.left, 50, `sun left ${at}`);
    near(sun.top, 22, `sun top ${at}`);
    const moon = skyBody(midNight, wake, bed);
    assert.equal(moon.kind, "moon", at);
    near(moon.left, 50, `moon left ${at}`);
    near(moon.top, 22, `moon top ${at}`);
  }
  const rise = skyBody(6.75, 6.75, 22.75);
  assert.equal(rise.kind, "sun");
  near(rise.left, 0, "left at wake");
  near(rise.top, 132, "top at wake");
  assert.equal(skyBody(7.75, 6.75, 22.75).low, true, "07:45 is a low sun");
  assert.equal(skyBody(19.75, 6.75, 22.75).low, true, "19:45 is a low sun");
  assert.equal(skyBody(12, 6.75, 22.75).low, false, "12:00 is a high sun");
});

const base: Plan = JSON.parse(readFileSync(join(import.meta.dirname, "fixtures", "plan.json"), "utf8"));
const row = (wakeUtc: string, bedUtc: string): Recommendation => ({
  id: "r1", night: base.night, plan: { ...base, wake_time_utc: wakeUtc, bedtime_target_utc: bedUtc },
  confidence: "low", explanation: null, explanation_source: null, created_at: "2026-12-14T20:00:00Z",
});

test("G6 skyTimes: the shown plan's wake and bed in the person's zone, else the defaults", () => {
  assert.deepEqual(skyTimes(null, "Europe/Paris"), { wake: 6.75, bed: 22.75, fromPlan: false });
  assert.deepEqual(skyTimes(row("2026-12-15T05:30:00Z", "2026-12-15T21:45:00Z"), "Europe/Paris"), { wake: 6.5, bed: 22.75, fromPlan: true });
  assert.deepEqual(skyTimes(row("2026-07-15T05:30:00Z", "2026-07-15T21:45:00Z"), "Europe/Paris"), { wake: 7.5, bed: 23.75, fromPlan: true });
  assert.deepEqual(skyTimes(row("2026-12-15T05:30:00Z", "2026-12-15T05:30:00Z"), "Europe/Paris"), { wake: 6.75, bed: 22.75, fromPlan: false });
});

test("G6 arcLabels: the plan's times by day, swapped by night, none without a plan", () => {
  const plan = { wake: 6.75, bed: 22.75, fromPlan: true };
  assert.deepEqual(arcLabels(plan, "sun"), ["06:45 wake", "22:45 bed"]);
  assert.deepEqual(arcLabels(plan, "moon"), ["22:45 bed", "06:45 wake"]);
  assert.equal(arcLabels({ ...plan, fromPlan: false }, "sun"), null);
});
