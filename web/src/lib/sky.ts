// The sky on the "Right now" card, and the clock the colours follow
// (plans/option-e-screen.md, Design 1 and 2). The sun rises at the person's
// planned wake and sets at their planned bed, not at real sunrise: that would
// need a location, which the app does not store.

import type { Recommendation } from "./plan.ts";
import { clock } from "./time.ts";

// The colour stops in theme.ts are placed for this day.
export const DEFAULT_WAKE = 6.75;
export const DEFAULT_BED = 22.75;

export interface SkyTimes {
  wake: number;
  bed: number;
  fromPlan: boolean; // false: the defaults, never shown as the person's times
}

export interface SkyBody {
  kind: "sun" | "moon";
  left: number; // % across the arc
  top: number; // px from the top of the 132 px sky
  low: boolean; // a low sun: within 1.5 h of wake or 3.5 h of bed
}

const mod = (x: number, n: number) => ((x % n) + n) % n;

// hours is an instant's wall clock in tz, in hours (to the minute).
function hours(at: string, tz: string): number | null {
  if (!Number.isFinite(Date.parse(at))) return null;
  const [h, m] = clock(at, tz).split(":").map(Number);
  return h + m / 60;
}

export function hourIn(tz: string, now: Date): number {
  return hours(now.toISOString(), tz) ?? 0;
}

// skyTimes are the shown plan's wake and bed in the person's zone.
export function skyTimes(row: Recommendation | null, tz: string): SkyTimes {
  const wake = row ? hours(row.plan.wake_time_utc, tz) : null;
  const bed = row ? hours(row.plan.bedtime_target_utc, tz) : null;
  if (wake === null || bed === null || wake === bed) return { wake: DEFAULT_WAKE, bed: DEFAULT_BED, fromPlan: false };
  return { wake, bed, fromPlan: true };
}

// phase is where h falls: in the day (wake to bed) or the night (bed to
// wake), and how far through it, 0 to 1.
function phase(h: number, wake: number, bed: number): { day: boolean; t: number; x: number; d: number } {
  const d = mod(bed - wake, 24) || 24;
  const x = mod(h - wake, 24);
  if (x < d) return { day: true, t: x / d, x, d };
  return { day: false, t: (x - d) / (24 - d), x, d };
}

// themeHour warps h onto the stops' 06:45–22:45 day: wake is always sunrise
// and bed always night, whatever the day's length.
export function themeHour(h: number, wake: number, bed: number): number {
  const p = phase(h, wake, bed);
  return p.day ? DEFAULT_WAKE + (DEFAULT_BED - DEFAULT_WAKE) * p.t : mod(DEFAULT_BED + (24 - (DEFAULT_BED - DEFAULT_WAKE)) * p.t, 24);
}

// skyBody places the sun (wake to bed) or the moon (bed to wake) on the arc.
export function skyBody(h: number, wake: number, bed: number): SkyBody {
  const p = phase(h, wake, bed);
  return {
    kind: p.day ? "sun" : "moon",
    left: p.t * 100,
    top: 132 - 440 * p.t * (1 - p.t),
    low: p.day && (p.x < 1.5 || p.d - p.x < 3.5),
  };
}

function hhmmOf(h: number): string {
  const m = Math.round(mod(h, 24) * 60) % 1440;
  return `${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`;
}

// arcLabels are the two ends of the arc. With no plan there are none.
export function arcLabels(times: SkyTimes, kind: "sun" | "moon"): [string, string] | null {
  if (!times.fromPlan) return null;
  const wake = `${hhmmOf(times.wake)} wake`;
  const bed = `${hhmmOf(times.bed)} bed`;
  return kind === "sun" ? [wake, bed] : [bed, wake];
}
