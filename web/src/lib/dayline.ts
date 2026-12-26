// The "Rest of today" timeline in px (plans/option-e-screen.md, Design 8):
// 12:00 at the top, 28 px an hour, down to the hour after wake. The screen
// only places what this returns. Every px is rounded to 1 decimal.

import type { Plan } from "./plan.ts";
import { clock } from "./time.ts";

export interface Dayline {
  height: number;
  labels: { top: number; text: string }[];
  coffee: { top: number } | null;
  workout: { top: number } | null;
  wind: { top: number; height: number };
  sleep: { top: number; height: number };
  now: number;
  nowTag: number;
}

const HOUR = 28;
export const PILL = 38;
// stub for the phone-section-tabs gates: the px styles.css sets.
export const TAG_H = 22;
export const ROW_H = 22;
export const SLEEP_PAD = 10;
export const SLEEP_ROW = 34;
export const TAG_GAP = 2;
const GAP = 4;
const MIN_WIND = 28;

const r1 = (x: number) => Math.round(x * 10) / 10;

function hours(at: string, tz: string): number | null {
  if (!Number.isFinite(Date.parse(at))) return null;
  const [h, m] = clock(at, tz).split(":").map(Number);
  return h + m / 60;
}

// dayline is null when the day does not fit a noon-to-morning axis (bed
// between 08:00 and 12:00, or a wake after noon): then the list shows alone.
export function dayline(plan: Plan, now: Date, tz: string): Dayline | null {
  const bed = hours(plan.bedtime_target_utc, tz);
  const wake = hours(plan.wake_time_utc, tz);
  const wind = hours(plan.wind_down_start_utc, tz);
  if (bed === null || wake === null || wind === null) return null;
  if ((bed >= 8 && bed < 12) || wake >= 12) return null;
  const rel = (h: number) => (h - 12 + 24) % 24; // hours since 12:00
  const span = Math.min(24, Math.ceil(wake + 1) + 12);
  const height = span * HOUR;

  const labels: { top: number; text: string }[] = [];
  for (let k = 0; k * 6 < span; k++) labels.push({ top: k * 6 * HOUR - 8, text: `${String((12 + k * 6) % 24).padStart(2, "0")}:00` });

  const bedTop = rel(bed) * HOUR;
  let windTop = rel(wind) * HOUR;
  if (bedTop - windTop < MIN_WIND) windTop = bedTop - MIN_WIND;
  const sleep = { top: r1(bedTop), height: r1((rel(wake) - rel(bed)) * HOUR) };

  // Pills: coffee and workout at their time, an item before 12:00 at the top;
  // then apart from each other, and clear of the wind block.
  const pills = (["coffee", "workout"] as const).flatMap((name) => {
    const h = hours(name === "coffee" ? plan.caffeine_cutoff_utc : plan.workout_cutoff_utc, tz);
    return h === null ? [] : [{ name, h, top: h < 12 ? 0 : Math.max(0, (h - 12) * HOUR - 10) }];
  }).sort((a, b) => a.h - b.h);
  for (let i = 1; i < pills.length; i++) pills[i].top = Math.max(pills[i].top, pills[i - 1].top + PILL + GAP);
  for (let i = pills.length - 1; i >= 0; i--) {
    const below = i === pills.length - 1 ? windTop : pills[i + 1].top;
    pills[i].top = Math.max(0, Math.min(pills[i].top, below - GAP - PILL));
  }
  const pill = (name: string) => {
    const p = pills.find((x) => x.name === name);
    return p ? { top: r1(p.top) } : null;
  };

  const n = rel(hours(now.toISOString(), tz) ?? 0);
  const nowPx = n > span ? -7 : r1(n * HOUR - 7);
  return {
    height, labels,
    coffee: pill("coffee"), workout: pill("workout"),
    wind: { top: r1(windTop), height: r1(bedTop - windTop) },
    sleep,
    now: nowPx,
    nowTag: r1(nowPx - 4), // stub for the phone-section-tabs gates
  };
}
