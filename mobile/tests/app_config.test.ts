// G14 (plans/mobile-app.md, Design 7): the app's identity for an Android APK
// later, with the keychain plugin, and no tie to Expo's cloud.
import { test } from "node:test";
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

const path = join(import.meta.dirname, "../app.json");

test("G14 app.json: version, ids, keychain plugin; no EAS project, no updates URL", () => {
  assert.ok(existsSync(path), "mobile/app.json exists");
  const e = JSON.parse(readFileSync(path, "utf8")).expo;
  assert.equal(e.name, "Sleep planner");
  assert.equal(e.slug, "sleep-planner");
  assert.equal(e.version, "1.0.0");
  assert.equal(e.ios.bundleIdentifier, "io.github.yoman321.sleepplanner");
  assert.equal(e.android.package, "io.github.yoman321.sleepplanner");
  assert.ok(Array.isArray(e.plugins) && e.plugins.includes("expo-secure-store"));
  assert.equal(e.extra?.eas, undefined);
  assert.equal(e.updates?.url, undefined);
});
