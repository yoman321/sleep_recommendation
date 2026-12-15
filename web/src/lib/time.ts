// Days and clock times in the person's own zone. API times are UTC
// (docs/project.md); only the page turns them into local words.

// stub for the web-app gates
export function zonedToday(_tz: string, _now: Date): string {
  return "";
}

// stub for the web-app gates
export function addDays(_day: string, _n: number): string {
  return "";
}

// stub for the web-app gates
export function tonight(_tz: string, _now: Date): string {
  return "";
}

// stub for the web-app gates
export function dayRange(_tz: string, _day: string): { from: string; to: string } {
  return { from: "", to: "" };
}

// stub for the web-app gates
export function clock(_utc: string, _tz: string): string {
  return "";
}

// stub for the web-app gates
export function hhmm(_local: string): string {
  return "";
}

// stub for the web-app gates
export function until(_utc: string, _now: Date): string {
  return "";
}
