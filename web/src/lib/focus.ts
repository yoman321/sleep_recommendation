// Stubs for the gates (plans/sleep-focus-page.md). Replaced by the build.

import type { ManualLog, NightDetail, NightRow, SleepSession, Workout } from "./api.ts";
import type { Plan } from "./plan.ts";

export interface Line {
  text: string;
  warn: boolean;
}

export interface Section {
  heading: string | null;
  lines: Line[];
}

export interface ScheduleRow {
  label: string;
  last: string;
  usual: string;
  diff: string;
}

export interface OffRule {
  key: string;
  metric: string;
  usual: "median" | "window";
  op: "<=" | ">=";
  add: number;
  factor: number;
}

export const WORST_ORDER: string[] = [];
export const OFF_RULES: OffRule[] = [];
export const RESTED_OFF_AT = 0;
export const READINESS_WINDOW_DAYS = 0;
export const READINESS_MIN_NIGHTS = 0;
export const NAP_CUTOFF_HOURS = 0;

export function workoutLines(_workouts: Workout[], _plan: Plan | null): Line[] {
  return [];
}

export function napLines(_naps: SleepSession[], _plan: Plan | null): Line[] {
  return [];
}

export function scheduleRows(_labels: Record<string, unknown>): ScheduleRow[] {
  return [];
}

export function offLines(_labels: Record<string, unknown>, _readinessUsual: number | null, _rested: number | null): { lines: string[]; compared: number; known: boolean } {
  return { lines: [], compared: 0, known: false };
}

export function readinessUsual(_rows: NightRow[], _today: string): number | null {
  return null;
}

export function restedToday(_logs: ManualLog[], _today: string): number | null {
  return null;
}

export function sleepDebt(_rows: NightRow[], _today: string, _needHours: number | null): { debt: number; extra: number; k: number; n: number } | null {
  return null;
}

export function debtLines(_rows: NightRow[], _today: string, _needHours: number | null): string[] {
  return [];
}

export function todayView(_plan: Plan | null, _workouts: Workout[], _naps: SleepSession[], _today: string): Section[] {
  return [];
}

export function lastNightView(_detail: NightDetail | null, _rows: NightRow[] | null, _logs: ManualLog[] | null, _needHours: number | null, _today: string): { schedule: ScheduleRow[] | null; sections: Section[] } {
  return { schedule: null, sections: [] };
}
