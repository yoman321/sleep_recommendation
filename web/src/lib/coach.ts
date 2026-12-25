// The Coach line and the bedtime chip (plans/option-e-screen.md, Design 5 and
// 7). Code-made only, from last night's sleep, the plan's need and how tonight's
// planned bedtime moved. A missing value gives no line or no chip, never 0.

import { duration } from "./format.ts";
import type { Recommendation } from "./plan.ts";
import { clock } from "./time.ts";

// coachLine is last night against the need, then tonight's change.
export function coachLine(sleptSeconds: number | null, needHours: number | null, bedChangeMin: number | null): string | null {
  if (sleptSeconds === null && needHours === null && bedChangeMin === null) return null;
  let line: string;
  if (sleptSeconds === null) line = "No sleep recorded for last night yet.";
  else if (needHours === null) line = `You slept ${duration(sleptSeconds)} last night.`;
  else {
    const need = duration(needHours * 3600);
    const diff = Math.round(sleptSeconds / 60) - Math.round(needHours * 60);
    if (diff < 0) line = `You were ${duration(-diff * 60)} short of your ${need} need last night.`;
    else if (diff > 0) line = `You slept ${duration(diff * 60)} more than your ${need} need last night.`;
    else line = `You met your ${need} need last night.`;
  }
  if (bedChangeMin === null) return line;
  if (bedChangeMin === 0) return `${line} Tonight's bedtime is the same as last night's plan.`;
  const word = bedChangeMin < 0 ? "earlier" : "later";
  return `${line} Tonight's bedtime is ${duration(Math.abs(bedChangeMin) * 60)} ${word} than last night's plan.`;
}

// minutesAfter6pm is a bedtime's wall clock in tz, counted from 18:00, so a
// bed after midnight still comes after one before it.
function minutesAfter6pm(at: string, tz: string): number | null {
  if (!Number.isFinite(Date.parse(at))) return null;
  const [h, m] = clock(at, tz).split(":").map(Number);
  return (h * 60 + m - 18 * 60 + 1440) % 1440;
}

// bedChange is tonight's planned bedtime minus last night's, in minutes.
export function bedChange(row: Recommendation | null, previous: Recommendation | null, tz: string): number | null {
  if (!row || !previous) return null;
  const now = minutesAfter6pm(row.plan.bedtime_target_utc, tz);
  const last = minutesAfter6pm(previous.plan.bedtime_target_utc, tz);
  return now === null || last === null ? null : now - last;
}

export function bedChip(change: number | null): string | null {
  if (change === null) return null;
  if (change === 0) return "Same as last night's plan";
  return `${duration(Math.abs(change) * 60)} ${change < 0 ? "earlier" : "later"} than last night's plan`;
}
