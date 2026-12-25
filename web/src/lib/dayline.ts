// The "Rest of today" timeline in px (plans/option-e-screen.md, Design 8).
// stub for the option-e-screen gates

import type { Plan } from "./plan.ts";

export interface Dayline {
  height: number;
  labels: { top: number; text: string }[];
  coffee: { top: number } | null;
  workout: { top: number } | null;
  wind: { top: number; height: number };
  sleep: { top: number; height: number };
  now: number;
}

export function dayline(_plan: Plan, _now: Date, _tz: string): Dayline | null {
  return { height: 0, labels: [], coffee: null, workout: null, wind: { top: 0, height: 0 }, sleep: { top: 0, height: 0 }, now: 0 };
}
