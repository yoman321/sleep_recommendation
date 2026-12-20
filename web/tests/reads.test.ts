// G2 (plans/sleep-focus-page.md; was G12 of plans/oura-fewer-calls.md): which
// dashboard reads run again after a kept Oura refresh. Tonight's plan and the
// manual logs do not (neither comes from Oura); workouts, last night and the
// nights list do.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readDeps } from "../src/lib/reads.ts";
import type { Read } from "../src/lib/reads.ts";

const D = "2026-12-15";
const repeat: Read[] = ["workouts", "last", "nights"];

test("G2 tonight and logs do not depend on fresh", () => {
  for (const r of ["tonight", "logs"] as Read[]) {
    const deps = readDeps(r, "u1", D, 3);
    assert.equal(deps.length, 2, r);
    assert.equal(deps.includes(3), false, r);
  }
});

test("G2 workouts, last and nights end with fresh", () => {
  for (const r of repeat) {
    const deps = readDeps(r, "u1", D, 3);
    assert.equal(deps.length, 3, r);
    assert.equal(deps[2], 3, r);
  }
});

test("G2 a new fresh changes exactly the 3 reads, not tonight or logs", () => {
  const all: Read[] = ["tonight", "workouts", "last", "nights", "logs"];
  const changed = all.filter((r) => JSON.stringify(readDeps(r, "u1", D, 3)) !== JSON.stringify(readDeps(r, "u1", D, 4)));
  assert.deepEqual(changed, repeat);
  assert.equal(changed.length, 3);
});
