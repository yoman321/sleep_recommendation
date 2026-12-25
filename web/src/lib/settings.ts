// The person's AI advice switch, in users.settings.ai_advice (plans/recap-advice.md, Design 4).
// The worker reads it the same way: missing or true is on; anything else is off.

import type { Plan } from "./plan.ts";

type Settings = Record<string, unknown> | null | undefined;

export function aiAdviceOn(settings: Settings): boolean {
  return !settings || !("ai_advice" in settings) || settings.ai_advice === true;
}

// withAiAdvice keeps every other key: PUT /v1/users replaces settings whole.
export function withAiAdvice(settings: Settings, on: boolean): Record<string, unknown> {
  return { ...(settings ?? {}), ai_advice: on };
}

// adviceShown hides a stored plan's model text for the day, advice and older
// tips, at once when the switch is off, so the code-made day items show until
// the next plan (A10).
export function adviceShown(plan: Plan, settings: Settings): Plan {
  return aiAdviceOn(settings) ? plan : { ...plan, advice: [], tips: [] };
}

// The Look setting, in users.settings.look (plans/option-e-screen.md, Design 4):
// follows the time, always light or always dark. Only the three exact words
// count; anything else follows the time. The stored value is never shown.
export type Look = "time" | "light" | "dark";

export function lookFrom(settings: Settings): Look {
  const v = settings && typeof settings === "object" ? settings.look : undefined;
  return v === "light" || v === "dark" || v === "time" ? v : "time";
}

// withLook keeps every other key: PUT /v1/users replaces settings whole.
export function withLook(settings: Settings, look: Look): Record<string, unknown> {
  return { ...(settings ?? {}), look };
}
