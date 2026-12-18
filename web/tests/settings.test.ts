// G9's switch part (plans/recap-advice.md): users.settings.ai_advice, missing = on, anything but true = off.
import { test } from "node:test";
import assert from "node:assert/strict";
import { aiAdviceOn, withAiAdvice } from "../src/lib/settings.ts";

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
