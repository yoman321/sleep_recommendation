// The sky on the "Right now" card (plans/option-e-screen.md, Design 1 and 2).
// stub for the option-e-screen gates

import type { Recommendation } from "./plan.ts";

export const DEFAULT_WAKE = 6.75;
export const DEFAULT_BED = 22.75;

export interface SkyTimes {
  wake: number;
  bed: number;
  fromPlan: boolean;
}

export interface SkyBody {
  kind: "sun" | "moon";
  left: number;
  top: number;
  low: boolean;
}

export function skyTimes(_row: Recommendation | null, _tz: string): SkyTimes {
  return { wake: 0, bed: 0, fromPlan: false };
}

export function hourIn(_tz: string, _now: Date): number {
  return 0;
}

export function themeHour(_h: number, _wake: number, _bed: number): number {
  return 0;
}

export function skyBody(_h: number, _wake: number, _bed: number): SkyBody {
  return { kind: "sun", left: 0, top: 0, low: false };
}

export function arcLabels(_times: SkyTimes, _kind: "sun" | "moon"): [string, string] | null {
  return null;
}
