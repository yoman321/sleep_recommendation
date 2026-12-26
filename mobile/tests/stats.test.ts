// G7 (plans/mobile-app.md, Design 1): last night's 7 numbers, as web shows
// them. A missing number is a dash, never 0.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { NightDetail, SleepSession } from "../../web/src/lib/api.ts";
import { nightStats } from "../src/lib/stats.ts";

const LABELS = ["asleep", "deep", "REM", "efficiency", "lowest heart rate", "sleep score", "readiness"];

function session(o: Partial<SleepSession>): SleepSession {
  return {
    start_at: "2026-12-24T23:00:00Z", end_at: "2026-12-25T07:00:00Z",
    total_sleep_seconds: null, deep_seconds: null, rem_seconds: null, light_seconds: null, awake_seconds: null,
    efficiency: null, lowest_heart_rate: null, avg_hrv_ms: null, ...o,
  };
}

function detail(s: SleepSession, sleep: number | null, ready: number | null): NightDetail {
  return {
    night: { day: "2026-12-25", labels: null },
    main_sleep: s,
    naps: [],
    scores: { oura_sleep_score: { score: sleep }, oura_readiness_score: { score: ready } },
  };
}

test("G7 7 labels in web's order; all null gives 7 dashes", () => {
  const st = nightStats(detail(session({}), null, null));
  assert.deepEqual(st.map((x) => x.label), LABELS);
  assert.deepEqual(st.map((x) => x.value), ["—", "—", "—", "—", "—", "—", "—"]);
});

test("G7 a full night", () => {
  const st = nightStats(detail(session({ total_sleep_seconds: 27000, deep_seconds: 5400, rem_seconds: 2700, efficiency: 91, lowest_heart_rate: 48 }), 85, 78));
  assert.deepEqual(st.map((x) => x.value), ["7 h 30 min", "1 h 30 min", "45 min", "91%", "48 bpm", "85", "78"]);
});

test("G7 efficiency 0 is 0%, not a dash", () => {
  const st = nightStats(detail(session({ efficiency: 0 }), null, null));
  assert.equal(st[3].value, "0%");
});
