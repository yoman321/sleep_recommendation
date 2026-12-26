// G10 (plans/mobile-app.md, Design 4): make's verify steps run the phone's
// tests, typecheck and lint, and its dev server binds this machine only.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const mk = readFileSync(join(import.meta.dirname, "../../Makefile"), "utf8");

// recipe is a target's lines, up to the next blank line.
function recipe(name: string): string {
  const start = mk.search(new RegExp(`^${name}:`, "m"));
  assert.ok(start >= 0, `Makefile has ${name}`);
  const rest = mk.slice(start);
  const end = rest.search(/\n\s*\n/);
  return end < 0 ? rest : rest.slice(0, end);
}

test("G10 MOBILE_TEST runs the phone's tests in test-unit and test-full", () => {
  assert.ok(mk.split("\n").includes("MOBILE_TEST := cd mobile && node --test 'tests/*.test.ts'"));
  assert.ok(recipe("test-unit").includes("$(MOBILE_TEST)"));
  assert.ok(recipe("test-full").includes("$(MOBILE_TEST)"));
});

test("G10 vet typechecks and lint lints the phone app", () => {
  assert.ok(recipe("vet").includes("cd mobile && node_modules/.bin/tsc --noEmit -p ."));
  assert.ok(recipe("lint").includes("node mobile/scripts/lint.ts"));
});

test("G10 mobile-dev runs Metro on 8091, on this machine only", () => {
  const r = recipe("mobile-dev");
  assert.ok(r.includes("8091"));
  assert.ok(r.includes("--localhost"));
});
