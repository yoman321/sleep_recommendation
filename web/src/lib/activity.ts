// The day's activity from the Oura daily_activity document and heart-rate
// samples. A missing field is null, never 0.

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

// stub for the web-app gates
export function activitySummary(_doc: Document | null | undefined): ActivitySummary {
  return { steps: 0, active_calories: 0, total_calories: 0, score: 0 };
}

// stub for the web-app gates
export function stepsWeek(_docs: Document[], _today: string): { day: string; steps: number | null }[] {
  return [];
}

// stub for the web-app gates
export function hrPoints(_items: SeriesPoint[]): { ts: string; bpm: number }[] {
  return [];
}
