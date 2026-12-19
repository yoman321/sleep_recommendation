// G12 (plans/oura-fewer-calls.md): which dashboard reads run again after a
// kept Oura refresh. Tonight's plan does not; the activity reads and last
// night do.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readDeps } from "../src/lib/reads.ts";
import type { Read } from "../src/lib/reads.ts";

const D = "2026-12-15";
const repeat: Read[] = ["steps", "workouts", "hr", "last"];

test("G12 tonight does not depend on fresh", () => {
  const deps = readDeps("tonight", "u1", D, 3);
  assert.equal(deps.length, 2);
  assert.equal(deps.includes(3), false);
});

test("G12 steps, workouts, hr and last end with fresh", () => {
  for (const r of repeat) {
    const deps = readDeps(r, "u1", D, 3);
    assert.equal(deps.length, 3, r);
    assert.equal(deps[2], 3, r);
  }
});

test("G12 a new fresh changes exactly the 4 lists, not tonight", () => {
  const all: Read[] = ["tonight", ...repeat];
  const changed = all.filter((r) => JSON.stringify(readDeps(r, "u1", D, 3)) !== JSON.stringify(readDeps(r, "u1", D, 4)));
  assert.deepEqual(changed, repeat);
  assert.equal(changed.length, 4);
});
