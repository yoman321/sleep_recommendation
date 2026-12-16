// Numbers for the page. A missing value shows as a dash, never as 0
// (docs/project.md: a missing value stays null).

export const DASH = "—";

function missing(n: number | null | undefined): n is null | undefined {
  return n == null || !Number.isFinite(n);
}

export function num(n: number | null | undefined): string {
  return missing(n) ? DASH : Math.round(n).toLocaleString("en-US");
}

export function kcal(n: number | null | undefined): string {
  return missing(n) ? DASH : num(n) + " kcal";
}

// duration is "7 h 30 min", "1 h" or "45 min".
export function duration(seconds: number | null | undefined): string {
  if (missing(seconds)) return DASH;
  const m = Math.round(seconds / 60);
  const h = Math.floor(m / 60);
  const rest = m % 60;
  if (h === 0) return `${rest} min`;
  return rest === 0 ? `${h} h` : `${h} h ${rest} min`;
}
