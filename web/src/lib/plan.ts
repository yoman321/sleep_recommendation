// Tonight's plan, as the worker writes it (worker/sleepworker/rule_plan.py,
// planner.py). The page reads it; it never changes it.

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

// stub for the web-app gates
export function pickTonight(_items: Recommendation[], _night: string): { plan: Recommendation | null; latest: Recommendation | null } {
  return { plan: null, latest: null };
}

// stub for the web-app gates
export function timeline(_plan: Plan, _now: Date): TimelineItem[] {
  return [];
}

// stub for the web-app gates
export function warningText(_code: string): string {
  return "";
}
