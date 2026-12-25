// The Coach line and the bedtime chip (plans/option-e-screen.md, Design 5 and 7).
// stub for the option-e-screen gates

import type { Recommendation } from "./plan.ts";

export function coachLine(_sleptSeconds: number | null, _needHours: number | null, _bedChangeMin: number | null): string | null {
  return null;
}

export function bedChange(_row: Recommendation | null, _previous: Recommendation | null, _tz: string): number | null {
  return null;
}

export function bedChip(_change: number | null): string | null {
  return null;
}
