// W3 (plans/web-app.md): tonight's plan. The plan is
// a real worker plan (fixtures/plan.json; W5 checks its shape).
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pickTonight, timeline, warningText } from "../src/lib/plan.ts";
import type { Plan, Recommendation } from "../src/lib/plan.ts";

const plan: Plan = JSON.parse(readFileSync(join(import.meta.dirname, "fixtures", "plan.json"), "utf8"));

test("the timeline: five times, in time order, with their local clock", () => {
  const items = timeline(plan, new Date("2026-12-14T12:00:00Z"));
  assert.deepEqual(
    items.map((i) => [i.key, i.hhmm]),
    [
      ["caffeine_cutoff", "15:30"],
      ["workout_cutoff", "20:30"],
      ["wind_down_start", "23:30"],
      ["bedtime_target", "00:30"],
      ["wake_time", "08:40"],
    ],
  );
  assert.equal(items.filter((i) => i.passed).length, 0);
  // Between wind-down (04:30Z) and bed (05:30Z): caffeine, workout and wind-down have passed.
  assert.equal(timeline(plan, new Date("2026-12-15T05:00:00Z")).filter((i) => i.passed).length, 3);
});

const row = (id: string, night: string, created: string): Recommendation => ({
  id, night, plan, confidence: "low", explanation: "x", explanation_source: "template", created_at: created,
});

test("tonight's plan is that night's newest row", () => {
  const rows = [row("old", "2026-12-15", "2026-12-14T20:00:00Z"), row("other", "2026-12-14", "2026-12-14T23:00:00Z"), row("new", "2026-12-15", "2026-12-14T22:00:00Z")];
  for (const order of [rows, [...rows].reverse(), [rows[2], rows[0], rows[1]]]) {
    assert.equal(pickTonight(order, "2026-12-15").plan?.id, "new");
  }
  const none = pickTonight(rows, "2026-12-16");
  assert.equal(none.plan, null);
  assert.equal(none.latest?.id, "new");
  assert.deepEqual(pickTonight([], "2026-12-16"), { plan: null, latest: null });
});

test("each warning code has its own text", () => {
  const codes = ["caffeine_cutoff_already_passed", "workout_cutoff_already_passed", "wind_down_already_passed", "bedtime_already_passed"];
  const texts = codes.map(warningText);
  assert.equal(new Set(texts).size, 4);
  for (const t of texts) assert.ok(t.length > 10);
});
