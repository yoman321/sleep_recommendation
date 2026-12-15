// Days and clock times in the person's own zone. API times are UTC
// (docs/project.md); only the page turns them into local words.

import { duration } from "./format.ts";

function parts(tz: string, t: number): Record<string, number> {
  const out: Record<string, number> = {};
  const f = new Intl.DateTimeFormat("en-US", {
    timeZone: tz, hourCycle: "h23",
    year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit",
  });
  for (const p of f.formatToParts(t)) {
    if (p.type !== "literal") out[p.type] = Number(p.value);
  }
  return out;
}

const pad = (n: number) => String(n).padStart(2, "0");

// utc formats an instant as RFC 3339 with Z and no fraction, as the API does.
function utc(t: number): string {
  return new Date(t).toISOString().replace(/\.\d{3}Z$/, "Z");
}

// offset is how far tz's wall clock is ahead of UTC at instant t, in ms.
function offset(tz: string, t: number): number {
  const p = parts(tz, t);
  return Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second) - Math.floor(t / 1000) * 1000;
}

export function zonedToday(tz: string, now: Date): string {
  const p = parts(tz, now.getTime());
  return `${p.year}-${pad(p.month)}-${pad(p.day)}`;
}

export function addDays(day: string, n: number): string {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, d + n)).toISOString().slice(0, 10);
}

export function tonight(tz: string, now: Date): string {
  return addDays(zonedToday(tz, now), 1);
}

// midnight is the instant the local day starts in tz.
function midnight(tz: string, day: string): number {
  const [y, m, d] = day.split("-").map(Number);
  const wall = Date.UTC(y, m - 1, d);
  let t = wall - offset(tz, wall);
  t = wall - offset(tz, t); // a second pass lands on the right side of a DST change
  return t;
}

// dayRange is a local day as its two midnights, in UTC: 23 or 25 hours on a DST day.
export function dayRange(tz: string, day: string): { from: string; to: string } {
  return { from: utc(midnight(tz, day)), to: utc(midnight(tz, addDays(day, 1))) };
}

export function clock(at: string, tz: string): string {
  const p = parts(tz, Date.parse(at));
  return `${pad(p.hour)}:${pad(p.minute)}`;
}

// hhmm is the clock part of a plan's local time, "2026-12-15T00:30" → "00:30".
export function hhmm(local: string): string {
  return local.slice(11, 16);
}

export function until(at: string, now: Date): string {
  const ms = Date.parse(at) - now.getTime();
  return ms <= 0 ? "passed" : duration(ms / 1000);
}
