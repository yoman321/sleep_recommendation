// stub for the oura-fewer-calls gates

export type Read = "tonight" | "steps" | "workouts" | "hr" | "last";

// stub for the oura-fewer-calls gates
export function readDeps(_read: Read, _id: string, _day: string, _fresh: number): unknown[] {
  return [];
}
