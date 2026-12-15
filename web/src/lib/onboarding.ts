// The first-run setup, one step at a time. The step is kept in the user's
// settings (settings.onboarding_step), so a reload comes back to it.

export const STEPS = ["welcome", "profile", "sleep", "oura", "done"] as const;
export type Step = (typeof STEPS)[number];

// stub for the web-app gates
export function stepFrom(_settings: unknown): Step {
  return "done";
}

// stub for the web-app gates
export function next(step: Step): Step {
  return step;
}

// stub for the web-app gates
export function withStep(_settings: unknown, _step: Step): Record<string, unknown> {
  return {};
}

export type SleepCheck =
  | { ok: true; needMinutes: number; prepMinutes: number }
  | { ok: false; field: "default_sleep_need_minutes" | "prep_minutes"; message: string };

// stub for the web-app gates
export function checkSleep(_needHours: number, _prepMinutes: number): SleepCheck {
  return { ok: true, needMinutes: 0, prepMinutes: 0 };
}

// stub for the web-app gates
export function ouraReturn(_search: string): string | null {
  return null;
}
