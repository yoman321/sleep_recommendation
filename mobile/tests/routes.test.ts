// G3 (plans/mobile-app.md, Design 1): which screen shows, where Back goes,
// and where the Privacy link is. The route holds web's hash strings, so web's
// chooseScreen still decides every screen but Privacy.
import { test } from "node:test";
import assert from "node:assert/strict";
import { backRoute, mobileLinks, mobileScreen, privacyEntry } from "../src/lib/routes.ts";

const done = { settings: { onboarding_step: "done" } };
const demo = { settings: { onboarding_step: "done" }, is_demo: true };

test("G3 mobileScreen: the 10-row table", () => {
  const rows: [string, { hasToken: boolean; me: { settings: unknown; is_demo?: boolean } | null }, string][] = [
    ["", { hasToken: false, me: null }, "login"],
    ["#/signup", { hasToken: false, me: null }, "signup"],
    ["#/verify", { hasToken: false, me: null }, "verify"],
    ["#/forgot", { hasToken: false, me: null }, "forgot"],
    ["#/reset", { hasToken: false, me: null }, "reset"],
    ["", { hasToken: true, me: null }, "loading"],
    ["", { hasToken: true, me: { settings: { onboarding_step: "sleep" } } }, "onboarding"],
    ["", { hasToken: true, me: done }, "dashboard"],
    ["#/settings", { hasToken: true, me: done }, "settings"],
    ["#/settings", { hasToken: true, me: demo }, "dashboard"],
  ];
  let n = 0;
  for (const [route, s, want] of rows) {
    assert.equal(mobileScreen(route, s), want, `${route} ${JSON.stringify(s)}`);
    n++;
  }
  assert.equal(n, 10);
});

test("G3 #/privacy shows Privacy in 4 of 4 states", () => {
  const states = [
    { hasToken: false, me: null },
    { hasToken: true, me: null },
    { hasToken: true, me: demo },
    { hasToken: true, me: done },
  ];
  assert.equal(states.filter((s) => mobileScreen("#/privacy", s) === "privacy").length, 4);
});

test("G3 backRoute", () => {
  assert.equal(backRoute("signup", null), "#/login");
  assert.equal(backRoute("forgot", null), "#/login");
  assert.equal(backRoute("verify", null), "#/signup");
  assert.equal(backRoute("reset", null), "#/forgot");
  assert.equal(backRoute("settings", null), "#/");
  assert.equal(backRoute("dashboard", null), null);
  assert.equal(backRoute("login", null), null);
  assert.equal(backRoute("privacy", "#/login"), "#/login");
  assert.equal(backRoute("privacy", "#/settings"), "#/settings");
  assert.equal(backRoute("privacy", "#/"), "#/");
});

test("G3 mobileLinks: a demo user gets Privacy and Leave demo, never Settings", () => {
  assert.deepEqual(mobileLinks({}), ["today", "settings"]);
  assert.deepEqual(mobileLinks({ is_demo: true }), ["today", "privacy", "leave_demo"]);
});

test("G3 privacyEntry", () => {
  assert.equal(privacyEntry("login", null), true);
  assert.equal(privacyEntry("settings", {}), true);
  assert.equal(privacyEntry("dashboard", {}), false);
  assert.equal(privacyEntry("dashboard", { is_demo: true }), true);
  assert.equal(privacyEntry("onboarding", {}), false);
});
