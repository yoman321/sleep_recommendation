// Last night's 7 numbers, as web's NightDetails shows them
// (web/src/ui/Dashboard.tsx). A missing number is a dash, never 0.
import type { NightDetail } from "../../../web/src/lib/api.ts";
import { DASH, duration, num } from "../../../web/src/lib/format.ts";

export interface Stat {
  label: string;
  value: string;
}

export function nightStats(d: NightDetail): Stat[] {
  const s = d.main_sleep;
  return [
    { label: "asleep", value: duration(s?.total_sleep_seconds) },
    { label: "deep", value: duration(s?.deep_seconds) },
    { label: "REM", value: duration(s?.rem_seconds) },
    { label: "efficiency", value: s?.efficiency == null ? DASH : s.efficiency + "%" },
    { label: "lowest heart rate", value: s?.lowest_heart_rate == null ? DASH : s.lowest_heart_rate + " bpm" },
    { label: "sleep score", value: num(d.scores.oura_sleep_score?.score) },
    { label: "readiness", value: num(d.scores.oura_readiness_score?.score) },
  ];
}
