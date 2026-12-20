// Which dashboard reads run again after a kept Oura refresh
// (plans/oura-fewer-calls.md, Design 4; plans/sleep-focus-page.md, Design 2):
// workouts, last night and the nights list. Tonight's plan comes from the
// worker and the manual logs from the person, not from Oura, so they do not.

export type Read = "tonight" | "workouts" | "last" | "nights" | "logs";

const AFTER_REFRESH: ReadonlySet<Read> = new Set<Read>(["workouts", "last", "nights"]);

// readDeps is a read's effect dependencies: the person and the day, and for
// the reads that repeat, the count of kept refreshes.
export function readDeps(read: Read, id: string, day: string, fresh: number): unknown[] {
  return AFTER_REFRESH.has(read) ? [id, day, fresh] : [id, day];
}
