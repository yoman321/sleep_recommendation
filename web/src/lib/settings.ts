// The person's AI advice switch, in users.settings.ai_advice (plans/recap-advice.md, Design 4).

import type { Plan } from "./plan.ts";

export function aiAdviceOn(settings: Record<string, unknown> | null | undefined): boolean {
  void settings;
  return false; // stub for the recap-advice gates
}

export function withAiAdvice(settings: Record<string, unknown> | null | undefined, on: boolean): Record<string, unknown> {
  void on;
  return { ...(settings ?? {}) }; // stub for the recap-advice gates
}

export function adviceShown(plan: Plan, settings: Record<string, unknown> | null | undefined): Plan {
  void settings;
  return plan; // stub for the recap-advice gates
}
