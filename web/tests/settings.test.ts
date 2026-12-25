// G9's switch part (plans/recap-advice.md): users.settings.ai_advice, missing = on, anything but true = off.
import { test } from "node:test";
import assert from "node:assert/strict";
import { aiAdviceOn, lookFrom, withAiAdvice, withLook } from "../src/lib/settings.ts";
import { themeVars } from "../src/lib/theme.ts";
import { TOKEN_KEY, USER_KEY, createApi } from "../src/lib/api.ts";
import type { KeyValueStore, User } from "../src/lib/api.ts";

test("G9 aiAdviceOn: missing or true is on; anything else is off", () => {
  assert.equal(aiAdviceOn({}), true);
  assert.equal(aiAdviceOn({ ai_advice: true }), true);
  assert.equal(aiAdviceOn(undefined), true);
  assert.equal(aiAdviceOn({ ai_advice: false }), false);
  assert.equal(aiAdviceOn({ ai_advice: "no" }), false);
  assert.equal(aiAdviceOn({ ai_advice: null }), false);
});

test("G9 withAiAdvice keeps the other settings", () => {
  assert.deepEqual(withAiAdvice({ onboarding_step: "done" }, false), { onboarding_step: "done", ai_advice: false });
  assert.deepEqual(withAiAdvice({ onboarding_step: "done", ai_advice: false }, true), {
    onboarding_step: "done", ai_advice: true,
  });
});

// G5 (plans/option-e-screen.md, Design 4): the Look setting -----------------------

test("G5 lookFrom: only the three exact words; anything else follows the time", () => {
  for (const s of [undefined, {}, { look: "x" }, { look: null }, { look: { a: 1 } }, { look: "Dark" }]) {
    assert.equal(lookFrom(s as Record<string, unknown> | undefined), "time", JSON.stringify(s));
  }
  assert.equal(lookFrom({ look: "dark" }), "dark");
  assert.equal(lookFrom({ look: "light" }), "light");
});

test("G5 withLook keeps the other settings", () => {
  assert.deepEqual(withLook({ ai_advice: false, onboarding_step: "done" }, "light"), { ai_advice: false, onboarding_step: "done", look: "light" });
});

test("G5 always light and always dark do not move with the clock", () => {
  for (const h of [0, 12, 18.5]) {
    const light = themeVars("light", h, 6.75, 22.75);
    assert.equal(light["--t-card"], "#FFFFFF", `light at ${h}`);
    assert.equal(light["--t-page"], "#FBFDFF", `light at ${h}`);
    assert.equal(light["--t-ink"], "#12151F", `light at ${h}`);
    const dark = themeVars("dark", h, 6.75, 22.75);
    assert.equal(dark["--t-card"], "#10152B", `dark at ${h}`);
    assert.equal(dark["--t-page"], "#070A17", `dark at ${h}`);
    assert.equal(dark["--t-ink"], "#F8FAFC", `dark at ${h}`);
  }
});

// A store that counts writes, holding the token from the start.
class CountingStore implements KeyValueStore {
  m = new Map<string, string>([[TOKEN_KEY, "slp_" + "a".repeat(43)], [USER_KEY, "u1"]]);
  writes = 0;
  getItem(k: string) {
    return this.m.get(k) ?? null;
  }
  setItem(k: string, v: string) {
    this.writes++;
    this.m.set(k, v);
  }
  removeItem(k: string) {
    this.m.delete(k);
  }
}

test("G5 the look is saved in users.settings through the API, never in storage", async () => {
  const storage = new CountingStore();
  const sent: { method: string; body: string | null }[] = [];
  const me: User = { id: "u1", display_name: "Pat", timezone: "Europe/Paris", prep_minutes: 45, default_sleep_need_minutes: 480, settings: { ai_advice: false, onboarding_step: "done" } };
  const api = createApi({
    base: "http://127.0.0.1:8080", storage, onLoggedOut: () => {},
    fetch: async (_url, init) => {
      sent.push({ method: init.method ?? "GET", body: typeof init.body === "string" ? init.body : null });
      return new Response(JSON.stringify(me), { status: 200, headers: { "Content-Type": "application/json" } });
    },
  });
  await api.updateUser(me, { settings: withLook(me.settings, "dark") });
  assert.equal(sent.length, 1);
  assert.equal(sent[0].method, "PUT");
  assert.deepEqual(JSON.parse(sent[0].body ?? "{}").settings, { ai_advice: false, onboarding_step: "done", look: "dark" });
  assert.equal(storage.writes, 0);
});
