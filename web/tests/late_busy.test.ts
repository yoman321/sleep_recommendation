// G8, G9 and G12 (plans/short-night-warning.md): the calendar warnings in plain
// words. The plan is the worker's fixed example (fixtures/day-plan.json):
// Toronto, evening 2026-12-15; wind-down 22:35, bed 23:35, wake 07:45 (12:45Z).
// late-busy-plan.json is the same plan with a block 23:00–00:30 (checked by G4).
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { earlyStartText, lateBusyText, warningLines } from "../src/lib/plan.ts";
import type { Plan } from "../src/lib/plan.ts";

const load = (name: string): Plan => JSON.parse(readFileSync(join(import.meta.dirname, "fixtures", name), "utf8"));
const plan = load("day-plan.json");
const latePlan = load("late-busy-plan.json");

const PAST = "You are busy 23:00–00:30. That is past your bedtime (23:35). Only 7 h 15 min are left until your alarm at 07:45.";
const INTO = "You are busy 22:00–23:00. That runs into your wind-down (22:35). Keep a few calm minutes before bed at 23:35.";
const PAST_ALARM = "You are busy 03:00–03:45. That is past your bedtime (20:15) and your alarm at 03:30.";
const SHORT = "Your first thing tomorrow starts at 08:30. Your alarm at 07:45 leaves 45 min to get ready, not the 1 h you set.";
const EARLIER = "Your first thing tomorrow starts at 07:30. Your alarm is at 07:45, so set an earlier one.";

const without = (p: Plan, key: "late_busy" | "early_start"): Plan => {
  const out: Plan = { ...p };
  delete out[key];
  return out;
};

// G8 ---------------------------------------------------------------------------

test("G8 lateBusyText and earlyStartText", () => {
  const into = { ...plan, late_busy: { warning: "busy_into_wind_down", start_utc: "2026-12-16T03:00:00Z", end_utc: "2026-12-16T04:00:00Z" } };
  const early = {
    ...plan, wake_time_local: "2026-12-16T03:30", wake_time_utc: "2026-12-16T08:30:00Z", bedtime_target_local: "2026-12-15T20:15",
    late_busy: { warning: "busy_past_bedtime", start_utc: "2026-12-16T08:00:00Z", end_utc: "2026-12-16T08:45:00Z" },
  };
  const unknown = { ...plan, late_busy: { warning: "x", start_utc: "2026-12-16T04:00:00Z", end_utc: "2026-12-16T05:30:00Z" } };
  assert.deepEqual([
    lateBusyText(latePlan),
    lateBusyText(into),
    lateBusyText(early),
    lateBusyText(without(latePlan, "late_busy")),
    lateBusyText({ ...latePlan, late_busy: null }),
    lateBusyText(unknown),
    earlyStartText({ ...plan, early_start: { start_utc: "2026-12-16T13:30:00Z", prep_minutes: 60 } }),
    earlyStartText({ ...plan, early_start: { start_utc: "2026-12-16T12:30:00Z", prep_minutes: 45 } }),
    earlyStartText(without(plan, "early_start")),
    earlyStartText({ ...plan, early_start: null }),
  ], [PAST, INTO, PAST_ALARM, null, null, null, SHORT, EARLIER, null, null]);
});

// G9 ---------------------------------------------------------------------------

test("G9 a title on a block is never read", () => {
  const lb = { warning: "busy_past_bedtime", start_utc: "2026-12-16T04:00:00Z", end_utc: "2026-12-16T05:30:00Z", title: "SENTINEL" };
  const es = { start_utc: "2026-12-16T12:30:00Z", prep_minutes: 45, title: "SENTINEL" };
  const got = [lateBusyText({ ...plan, late_busy: lb }), earlyStartText({ ...plan, early_start: es })];
  assert.deepEqual(got, [PAST, EARLIER]);
  for (const line of got) assert.ok(!String(line).includes("SENTINEL"), String(line));
});

// G12 --------------------------------------------------------------------------

test("G12 warningLines: today's codes, then the late line, then the early line", () => {
  const both = { ...plan, warnings: ["bedtime_already_passed"], early_start: { start_utc: "2026-12-16T12:30:00Z", prep_minutes: 45 } };
  assert.deepEqual([warningLines(latePlan), warningLines(plan), warningLines(both)], [
    [PAST],
    [],
    ["Your bedtime has passed. Head to bed when you can.", EARLIER],
  ]);
});
