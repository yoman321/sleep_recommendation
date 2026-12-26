// G5 (plans/mobile-app.md, Design 1): the sky arc's dots sit on web's curve,
// the same one skyBody moves the sun and moon on.
import { test } from "node:test";
import assert from "node:assert/strict";
import { skyBody } from "../../web/src/lib/sky.ts";
import { arcDots } from "../src/lib/colors.ts";

const curve = (left: number) => {
  const t = left / 100;
  return 132 - 440 * t * (1 - t);
};

test("G5 arcDots(10): 11 dots, ends and middle exact", () => {
  const d = arcDots(10);
  assert.equal(d.length, 11);
  assert.deepEqual(d[0], { left: 0, top: 132 });
  assert.deepEqual(d[5], { left: 50, top: 22 });
  assert.deepEqual(d[10], { left: 100, top: 132 });
  for (const p of d) assert.ok(Math.abs(p.top - curve(p.left)) < 1e-9);
});

test("G5 skyBody lands on the dots' curve at 16 hours on 2 days", () => {
  let n = 0;
  for (const [wake, bed] of [[6.75, 22.75], [9.5, 1.5]]) {
    for (let h = 0; h <= 22.5; h += 1.5) {
      const b = skyBody(h, wake, bed);
      assert.ok(Math.abs(b.top - curve(b.left)) < 0.01, `h ${h}, day ${wake}-${bed}`);
      n++;
    }
  }
  assert.equal(n, 32);
  assert.equal(arcDots(4).length, 5);
});
