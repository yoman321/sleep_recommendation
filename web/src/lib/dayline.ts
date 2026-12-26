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
// The px styles.css sets for the Now tag and the time texts
// (plans/phone-section-tabs.md, Design 3); web/tests/dayline.test.ts checks
// the CSS against them.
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
  const coffee = pill("coffee");
  const workout = pill("workout");
  const windBox = { top: r1(windTop), height: r1(bedTop - windTop) };
  return {
    height, labels,
    coffee, workout,
    wind: windBox,
    sleep,
    now: nowPx,
    nowTag: nowTag(nowPx, height, timeRows(coffee, workout, windBox, sleep)),
  };
}

// timeRows are the boxes [top, bottom] of the right-aligned time texts: each
// pill's, the wind block's, and the in-bed and wake rows of the sleep block.
function timeRows(coffee: { top: number } | null, workout: { top: number } | null, wind: { top: number; height: number }, sleep: { top: number; height: number }): [number, number][] {
  const out: [number, number][] = [];
  for (const p of [coffee, workout]) if (p) out.push([p.top + (PILL - ROW_H) / 2, p.top + (PILL + ROW_H) / 2]);
  out.push([wind.top + (wind.height - ROW_H) / 2, wind.top + (wind.height + ROW_H) / 2]);
  out.push([sleep.top + SLEEP_PAD, sleep.top + SLEEP_PAD + SLEEP_ROW]);
  out.push([sleep.top + sleep.height - SLEEP_PAD - SLEEP_ROW, sleep.top + sleep.height - SLEEP_PAD]);
  return out;
}

// nowTag is the Now tag's top: centred on the line when that spot is clear,
// else the clear spot nearest to it (ties go up). Clear is inside the line and
// TAG_GAP from every time, since the tag and the times share the right edge.
function nowTag(now: number, height: number, rows: [number, number][]): number {
  const want = now - 4;
  const clear = (t: number) => t >= 0 && t <= height - TAG_H && rows.every(([a, b]) => t + TAG_H + TAG_GAP <= a || t >= b + TAG_GAP);
  if (clear(want)) return r1(want);
  const spots = [0, height - TAG_H, ...rows.flatMap(([a, b]) => [b + TAG_GAP, a - TAG_GAP - TAG_H])].filter(clear);
  if (!spots.length) return r1(Math.max(0, Math.min(want, height - TAG_H)));
  spots.sort((x, y) => Math.abs(x - want) - Math.abs(y - want) || x - y);
  return r1(spots[0]);
}
