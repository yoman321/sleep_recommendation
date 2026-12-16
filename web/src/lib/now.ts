// Stubs for the day-plan-3 gates.
import type { Plan, Recommendation } from "./plan.ts";

export interface StripItem {
  key: string;
  label: string;
  hhmm: string;
  utc: string;
  passed: boolean;
  next: boolean;
}

export function pickCurrent(_items: Recommendation[], _tz: string, _now: Date): Recommendation | null {
  return null; // stub for the day-plan-3 gates
}

export function dayStrip(_plan: Plan, _now: Date): StripItem[] {
  return []; // stub for the day-plan-3 gates
}

export function nowCard(_plan: Plan, _now: Date): { key: string; text: string } | null {
  return null; // stub for the day-plan-3 gates
}

export function whyLines(_plan: Plan, _key: string, _tz: string): string[] {
  return []; // stub for the day-plan-3 gates
}
