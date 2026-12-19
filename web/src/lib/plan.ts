// Tonight's plan, as the worker writes it (worker/sleepworker/rule_plan.py,
// planner.py). The page reads it; it never changes it.

import { hhmm } from "./time.ts";

export interface Reason {
  about: string;
  source: string;
  text: string;
}

export interface Tip {
  finding_id: string;
  text: string;
  evidence: { day: string; column: string; value: number }[];
}

// A reason for a day item (worker/sleepworker/day_plan.py): a fact, a
// finding, or a busy block's start and end. A block never has a title.
export interface Why {
  source: string;
  fact?: string;
  value?: number;
  finding_id?: string;
  text?: string | null;
  start_utc?: string;
  end_utc?: string;
}

export interface DayItem {
  key: string;
  at_local: string;
  at_utc: string;
  why: Why[];
}

// An advice item (plans/recap-advice.md): Claude's, checked by the worker,
// which adds at_utc and each why's text.
export interface Advice {
  category: string;
  at_local: string;
  at_utc: string;
  text: string;
  why: { source: string; line?: string; finding_id?: string; text: string }[];
}

export interface Day {
  date: string;
  items: DayItem[];
}

// Calendar warnings the worker adds (plans/short-night-warning.md): a block's
// start and end only, never its title.
export interface LateBusy {
  warning: string;
  start_utc: string;
  end_utc: string;
}

export interface EarlyStart {
  start_utc: string;
  prep_minutes: number;
}

export interface Plan {
  night: string;
  timezone: string;
  wake_time_local: string;
  bedtime_target_local: string;
  wind_down_start_local: string;
  caffeine_cutoff_local: string;
  workout_cutoff_local: string;
  wake_time_utc: string;
  bedtime_target_utc: string;
  wind_down_start_utc: string;
  caffeine_cutoff_utc: string;
  workout_cutoff_utc: string;
  sleep_need_hours: number;
  reasons: Reason[];
  warnings: string[];
  explanation: string;
  tips: Tip[];
  day?: Day | null; // plans/day-plan.md: rows from before phase 2 have none
  advice?: Advice[]; // plans/recap-advice.md: rows from before it have none
  late_busy?: LateBusy | null; // plans/short-night-warning.md: rows from before it have none
  early_start?: EarlyStart | null;
}

export interface Recommendation {
  id: string;
  night: string;
  plan: Plan;
  confidence: string | null;
  explanation: string | null;
  explanation_source: string | null;
  created_at: string;
}

export interface TimelineItem {
  key: string;
  label: string;
  hhmm: string;
  utc: string;
  passed: boolean;
}

// newest orders rows by night, then by when they were made: the newest row
// for a night is its current plan (docs/project.md).
function newest(a: Recommendation, b: Recommendation): number {
  return b.night.localeCompare(a.night) || Date.parse(b.created_at) - Date.parse(a.created_at);
}

export function newestFirst(items: Recommendation[]): Recommendation[] {
  return [...items].sort(newest);
}

export function pickTonight(items: Recommendation[], night: string): { plan: Recommendation | null; latest: Recommendation | null } {
  const sorted = newestFirst(items);
  return { plan: sorted.find((r) => r.night === night) ?? null, latest: sorted[0] ?? null };
}

const TIMES: [key: string, label: string][] = [
  ["caffeine_cutoff", "Last caffeine"],
  ["workout_cutoff", "Finish hard workouts"],
  ["wind_down_start", "Start winding down"],
  ["bedtime_target", "In bed"],
  ["wake_time", "Wake up"],
];

export function timeline(plan: Plan, now: Date): TimelineItem[] {
  const p = plan as unknown as Record<string, string>;
  return TIMES.map(([key, label]) => {
    const at = p[key + "_utc"];
    return { key, label, hhmm: hhmm(p[key + "_local"]), utc: at, passed: Date.parse(at) <= now.getTime() };
  }).sort((a, b) => Date.parse(a.utc) - Date.parse(b.utc));
}

const WARNINGS: Record<string, string> = {
  caffeine_cutoff_already_passed: "Your caffeine cutoff has already passed today. Skip coffee from here on.",
  workout_cutoff_already_passed: "Your workout cutoff has passed. Keep any movement light tonight.",
  wind_down_already_passed: "It is already wind-down time. Dim the lights and put the screens away.",
  bedtime_already_passed: "Your bedtime has passed. Head to bed when you can.",
};

export function warningText(code: string): string {
  return WARNINGS[code] ?? "";
}

// stub for the short-night-warning gates
export function lateBusyText(_plan: Plan): string | null {
  return null;
}

// stub for the short-night-warning gates
export function earlyStartText(_plan: Plan): string | null {
  return null;
}

// stub for the short-night-warning gates
export function warningLines(plan: Plan): string[] {
  return plan.warnings.map((w) => warningText(w) || w);
}
