// Tonight's plan, as the worker writes it (worker/sleepworker/rule_plan.py,
// planner.py). The page reads it; it never changes it.

import { duration } from "./format.ts";
import { clock, hhmm } from "./time.ts";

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

// The calendar warnings in plain words (plans/short-night-warning.md). Clocks
// are in plan.timezone, the zone of the plan's own local times, so every time
// in a line agrees. Only a block's start and end are read, never more.
const LATE_CODES = ["busy_past_bedtime", "busy_into_wind_down"];

const seconds = (from: string, to: string) => (Date.parse(to) - Date.parse(from)) / 1000;

export function lateBusyText(plan: Plan): string | null {
  const b = plan.late_busy;
  if (!b || !LATE_CODES.includes(b.warning)) return null;
  const busy = `You are busy ${clock(b.start_utc, plan.timezone)}–${clock(b.end_utc, plan.timezone)}.`;
  const bed = hhmm(plan.bedtime_target_local);
  const wake = hhmm(plan.wake_time_local);
  // A wake before 04:00 can come before the block ends: no gap to count then.
  if (seconds(plan.wake_time_utc, b.end_utc) >= 0) {
    return `${busy} That is past your bedtime (${bed}) and your alarm at ${wake}.`;
  }
  if (b.warning === "busy_past_bedtime") {
    const gap = duration(seconds(b.end_utc, plan.wake_time_utc));
    return `${busy} That is past your bedtime (${bed}). Only ${gap} are left until your alarm at ${wake}.`;
  }
  return `${busy} That runs into your wind-down (${hhmm(plan.wind_down_start_local)}). Keep a few calm minutes before bed at ${bed}.`;
}

export function earlyStartText(plan: Plan): string | null {
  const e = plan.early_start;
  if (!e) return null;
  const start = `Your first thing tomorrow starts at ${clock(e.start_utc, plan.timezone)}.`;
  const wake = hhmm(plan.wake_time_local);
  const gap = seconds(plan.wake_time_utc, e.start_utc);
  if (gap <= 0) return `${start} Your alarm is at ${wake}, so set an earlier one.`;
  return `${start} Your alarm at ${wake} leaves ${duration(gap)} to get ready, not the ${duration(e.prep_minutes * 60)} you set.`;
}

// warningLines is what TonightCard lists: today's codes, then the late line, then the early line.
export function warningLines(plan: Plan): string[] {
  const lines = plan.warnings.map((w) => warningText(w) || w);
  for (const line of [lateBusyText(plan), earlyStartText(plan)]) {
    if (line !== null) lines.push(line);
  }
  return lines;
}

// heroWarnings is the warning list under the Coach (plans/option-e-screen.md,
// Design 5): only for tonight's plan, not an older one shown as the latest.
// Code-made, so it does not depend on ai_advice.
export function heroWarnings(tonight: { plan: Recommendation | null; latest: Recommendation | null }): string[] {
  return tonight.plan ? warningLines(tonight.plan.plan) : [];
}
