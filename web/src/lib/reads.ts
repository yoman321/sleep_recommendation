// Which dashboard reads run again after a kept Oura refresh
// (plans/oura-fewer-calls.md, Design 4): the activity reads and last night.
// Tonight's plan comes from the worker, not from Oura, so it does not.

export type Read = "tonight" | "steps" | "workouts" | "hr" | "last";

const AFTER_REFRESH: ReadonlySet<Read> = new Set<Read>(["steps", "workouts", "hr", "last"]);

// readDeps is a read's effect dependencies: the person and the day, and for
// the reads that repeat, the count of kept refreshes.
export function readDeps(read: Read, id: string, day: string, fresh: number): unknown[] {
  return AFTER_REFRESH.has(read) ? [id, day, fresh] : [id, day];
}
