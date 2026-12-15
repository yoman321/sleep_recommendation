// The day's activity from the Oura daily_activity document and heart-rate
// samples. A missing field is null, never 0.

import { addDays } from "./time.ts";

export interface Document {
  resource_type: string;
  day: string | null;
  body: Record<string, unknown>;
}

export interface SeriesPoint {
  ts: string;
  value: number;
}

export interface ActivitySummary {
  steps: number | null;
  active_calories: number | null;
  total_calories: number | null;
  score: number | null;
}

function number(v: unknown): number | null {
  return typeof v === "number" && Number.isFinite(v) ? v : null;
}

export function activitySummary(doc: Document | null | undefined): ActivitySummary {
  const b = doc?.body ?? {};
  return {
    steps: number(b.steps),
    active_calories: number(b.active_calories),
    total_calories: number(b.total_calories),
    score: number(b.score),
  };
}

// stepsWeek is the 7 days ending today, oldest first; a day with no
// document has null steps.
export function stepsWeek(docs: Document[], today: string): { day: string; steps: number | null }[] {
  return Array.from({ length: 7 }, (_, i) => {
    const day = addDays(today, i - 6);
    return { day, steps: activitySummary(docs.find((d) => d.day === day)).steps };
  });
}

const BUCKET = 5 * 60 * 1000;

// hrPoints thins a day of heart-rate samples to one mean per 5 minutes, at
// most 288 points, so the chart stays light.
export function hrPoints(items: SeriesPoint[]): { ts: string; bpm: number }[] {
  const sums = new Map<number, { sum: number; n: number }>();
  for (const p of items) {
    const t = Date.parse(p.ts);
    if (!Number.isFinite(t) || !Number.isFinite(p.value)) continue;
    const k = Math.floor(t / BUCKET) * BUCKET;
    const b = sums.get(k) ?? { sum: 0, n: 0 };
    b.sum += p.value;
    b.n++;
    sums.set(k, b);
  }
  return [...sums.entries()]
    .sort(([a], [b]) => a - b)
    .map(([k, b]) => ({ ts: new Date(k).toISOString().replace(/\.\d{3}Z$/, "Z"), bpm: Math.round(b.sum / b.n) }));
}
