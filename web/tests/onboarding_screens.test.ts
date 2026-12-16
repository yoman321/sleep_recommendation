// W4 (plans/web-app.md): the setup steps and which screen shows.
import { test } from "node:test";
import assert from "node:assert/strict";
import { STEPS, checkSleep, next, ouraReturn, stepFrom, withStep } from "../src/lib/onboarding.ts";
import { SCREENS, chooseScreen } from "../src/lib/screens.ts";

test("five steps, in order", () => {
  assert.deepEqual([...STEPS], ["welcome", "profile", "sleep", "oura", "done"]);
  assert.equal(next("welcome"), "profile");
  assert.equal(next("oura"), "done");
  assert.equal(next("done"), "done");
});

test("the step comes from settings", () => {
  assert.equal(stepFrom({}), "welcome");
  assert.equal(stepFrom(null), "welcome");
  assert.equal(stepFrom({ onboarding_step: "oura" }), "oura");
  assert.equal(stepFrom({ onboarding_step: "done" }), "done");
  assert.equal(stepFrom({ onboarding_step: "x" }), "welcome");
  assert.deepEqual(withStep({ a: 1, onboarding_step: "welcome" }, "sleep"), { a: 1, onboarding_step: "sleep" });
});

test("sleep need and prep use the gateway's bounds", () => {
  for (const h of [174 / 60, 906 / 60]) {
    const c = checkSleep(h, 60);
    assert.equal(c.ok, false);
    if (!c.ok) assert.equal(c.field, "default_sleep_need_minutes");
  }
  assert.deepEqual(checkSleep(7.5, 45), { ok: true, needMinutes: 450, prepMinutes: 45 });
  const p = checkSleep(8, 601);
  assert.equal(p.ok, false);
  if (!p.ok) assert.equal(p.field, "prep_minutes");
});

test("the Oura return word", () => {
  assert.equal(ouraReturn("?oura=connected"), "connected");
  assert.equal(ouraReturn("?oura=oauth_denied"), "oauth_denied");
  assert.equal(ouraReturn("?oura=<script>"), null);
  assert.equal(ouraReturn(""), null);
});

test("which screen", () => {
  const done = { settings: { onboarding_step: "done" } };
  const fresh = { settings: {} };
  assert.equal(chooseScreen({ hasToken: false, me: null, hash: "#/settings" }), "login");
  assert.equal(chooseScreen({ hasToken: false, me: null, hash: "#/signup" }), "signup");
  assert.equal(chooseScreen({ hasToken: false, me: null, hash: "#/verify" }), "verify");
  assert.equal(chooseScreen({ hasToken: false, me: null, hash: "#/forgot" }), "forgot");
  assert.equal(chooseScreen({ hasToken: false, me: null, hash: "#/reset" }), "reset");
  assert.equal(chooseScreen({ hasToken: true, me: null, hash: "" }), "loading");
  assert.equal(chooseScreen({ hasToken: true, me: fresh, hash: "#/settings" }), "onboarding");
  assert.equal(chooseScreen({ hasToken: true, me: done, hash: "#/settings" }), "settings");
  assert.equal(chooseScreen({ hasToken: true, me: done, hash: "#/x" }), "dashboard");
  assert.equal(SCREENS.length, 9);
});
