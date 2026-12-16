// The first-run setup, one step at a time. The step is kept in the user's
// settings (settings.onboarding_step), so a reload comes back to it.

export const STEPS = ["welcome", "profile", "sleep", "oura", "done"] as const;
export type Step = (typeof STEPS)[number];

function isStep(v: unknown): v is Step {
  return typeof v === "string" && (STEPS as readonly string[]).includes(v);
}

function asObject(v: unknown): Record<string, unknown> {
  return v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {};
}

// stepFrom is where setup stands; anything unknown starts it again.
export function stepFrom(settings: unknown): Step {
  const s = asObject(settings).onboarding_step;
  return isStep(s) ? s : "welcome";
}

export function next(step: Step): Step {
  return STEPS[Math.min(STEPS.indexOf(step) + 1, STEPS.length - 1)];
}

// withStep keeps every other setting: PUT replaces the whole settings object.
export function withStep(settings: unknown, step: Step): Record<string, unknown> {
  return { ...asObject(settings), onboarding_step: step };
}

export type SleepCheck =
  | { ok: true; needMinutes: number; prepMinutes: number }
  | { ok: false; field: "default_sleep_need_minutes" | "prep_minutes"; message: string };

// checkSleep uses the gateway's own bounds (store.UserInput): need 180 to
// 900 minutes, prep 0 to 600.
export function checkSleep(needHours: number, prepMinutes: number): SleepCheck {
  const need = Math.round(needHours * 60);
  if (!Number.isFinite(need) || need < 180 || need > 900) {
    return { ok: false, field: "default_sleep_need_minutes", message: "Pick a sleep need between 3 and 15 hours." };
  }
  if (!Number.isInteger(prepMinutes) || prepMinutes < 0 || prepMinutes > 600) {
    return { ok: false, field: "prep_minutes", message: "Pick a morning prep time between 0 and 600 minutes." };
  }
  return { ok: true, needMinutes: need, prepMinutes };
}

// The words the Oura callback may send back (gateway ouraReturn).
const OURA_WORDS = ["connected", "not_configured", "invalid_state", "oauth_denied", "invalid", "oauth_exchange_failed", "not_found", "internal"];

export function ouraReturn(search: string): string | null {
  const w = new URLSearchParams(search).get("oura");
  return w !== null && OURA_WORDS.includes(w) ? w : null;
}

// The words the Google Calendar callback may send back (gateway gcalReturn).
const GCAL_WORDS = ["connected", "not_configured", "invalid_state", "oauth_denied", "invalid", "oauth_exchange_failed", "not_found", "internal"];

export function gcalReturn(search: string): string | null {
  const w = new URLSearchParams(search).get("gcal");
  return w !== null && GCAL_WORDS.includes(w) ? w : null;
}
