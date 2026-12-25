// G3–G12 (plans/sleep-focus-page.md): the page shows only what can change
// sleep. The fixture plan is America/Toronto, bed 00:30 (05:30Z), workout
// cutoff 20:30 (01:30Z), night 2026-12-15.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import {
  OFF_RULES, READINESS_MIN_NIGHTS, READINESS_WINDOW_DAYS, RESTED_OFF_AT, WORST_ORDER,
  debtCard, debtLines, lastNightView, napLines, offLines, readinessUsual, restedToday, scheduleRows, sleepDebt, todayView, workoutLines,
} from "../src/lib/focus.ts";
import type { ManualLog, NightDetail, NightRow, SleepSession, Workout } from "../src/lib/api.ts";
import type { Plan } from "../src/lib/plan.ts";
import { DASH } from "../src/lib/format.ts";

const WEB = join(import.meta.dirname, "..");
const ROOT = join(WEB, "..");
const plan: Plan = JSON.parse(readFileSync(join(WEB, "tests", "fixtures", "plan.json"), "utf8"));
const TODAY = "2026-12-15";

const lines = (texts: string[]) => texts.map((text) => ({ text, warn: false }));

// G3 ---------------------------------------------------------------------------

test("G3 the activity code, the charts and recharts are gone", () => {
  let gone = true;
  try {
    statSync(join(WEB, "src", "lib", "activity.ts"));
    gone = false;
  } catch {
    // the file does not exist
  }
  assert.equal(gone, true, "web/src/lib/activity.ts still exists");
  const src = join(WEB, "src");
  const text = readdirSync(src, { recursive: true })
    .filter((f) => /\.(ts|tsx|css)$/.test(f))
    .map((f) => readFileSync(join(src, f), "utf8"))
    .join("\n");
  for (const word of ["stepsWeek", "heartRate", "hrPoints", "activitySummary", 'from "recharts"', "Steps, last 7 days", "Heart rate today", "activity score", "kcal("]) {
    assert.equal(text.split(word).length - 1, 0, word);
  }
  const pkg = JSON.parse(readFileSync(join(WEB, "package.json"), "utf8"));
  assert.deepEqual(Object.keys(pkg.dependencies).sort(), ["react", "react-dom"]);
  const lock = JSON.parse(readFileSync(join(WEB, "package-lock.json"), "utf8"));
  assert.equal("node_modules/recharts" in lock.packages, false);
  assert.equal("node_modules/react-is" in lock.packages, false);
});

// G4 ---------------------------------------------------------------------------

const wo = (id: string, sport: string, intensity: string | null, start: string, end: string): Workout => ({
  id, sport, start_at: start, end_at: end, intensity, avg_heart_rate: null, energy_kcal: null,
});

const workouts: Workout[] = [
  wo("w4", "strength_training", null, "2026-12-15T02:15:00Z", "2026-12-15T03:00:00Z"),
  wo("w3", "walking", "easy", "2026-12-15T02:00:00Z", "2026-12-15T02:40:00Z"),
  wo("w2", "cycling", "hard", "2026-12-15T01:20:00Z", "2026-12-15T02:10:00Z"),
  wo("w1", "running", "hard", "2026-12-14T19:50:00Z", "2026-12-14T20:40:00Z"),
];

const WORKOUT_LINES = [
  { text: "Hard running ended 15:40, by your 20:30 cutoff. No effect on tonight expected.", warn: false },
  { text: "Hard cycling ended 21:10, 3 h 20 min before bed. That is past your 20:30 cutoff, so sleep may come later.", warn: true },
  { text: "Easy walking ended 21:40, 2 h 50 min before bed. That is past your 20:30 cutoff, but a lighter workout matters less than a hard one.", warn: false },
  { text: "Strength training ended 22:00, 2 h 30 min before bed. Hard workouts should end by 20:30; the ring did not say how hard this was.", warn: false },
];

test("G4 workout lines: by the cutoff, past it hard, past it lighter, intensity unknown", () => {
  assert.deepEqual(workoutLines(workouts, plan), WORKOUT_LINES);
  assert.equal(workoutLines(workouts, plan).filter((l) => l.warn).length, 1);
});

test("G4 workout boundaries: at the cutoff, a minute past, after bed; no plan", () => {
  const one = (end: string) => workoutLines([wo("w", "running", "hard", "2026-12-15T00:30:00Z", end)], plan);
  assert.deepEqual(one("2026-12-15T01:30:00Z"), [{ text: "Hard running ended 20:30, by your 20:30 cutoff. No effect on tonight expected.", warn: false }]);
  assert.deepEqual(one("2026-12-15T01:31:00Z"), [
    { text: "Hard running ended 20:31, 3 h 59 min before bed. That is past your 20:30 cutoff, so sleep may come later.", warn: true },
  ]);
  assert.deepEqual(one("2026-12-15T05:40:00Z"), [{ text: "Hard running ended 00:40, after your 00:30 bedtime.", warn: true }]);
  assert.deepEqual(workoutLines(workouts, null), []);
});

// G5 ---------------------------------------------------------------------------

const nap = (start: string, end: string): SleepSession => ({
  start_at: start, end_at: end, total_sleep_seconds: null, deep_seconds: null, rem_seconds: null, light_seconds: null,
  awake_seconds: null, efficiency: null, lowest_heart_rate: null, avg_hrv_ms: null,
});

const naps = [nap("2026-12-14T18:00:00Z", "2026-12-14T18:40:00Z"), nap("2026-12-14T23:00:00Z", "2026-12-14T23:40:00Z")];
const NAP_LINES = [
  { text: "Nap 13:00–13:40, 10 h 50 min before bed. Early enough: no effect on tonight expected.", warn: false },
  { text: "Nap 18:00–18:40, 5 h 50 min before bed. A nap this close to bed can make it harder to fall asleep.", warn: true },
];

test("G5 nap lines: 7 h before bed is the line; at or after bed", () => {
  assert.deepEqual(napLines(naps, plan), NAP_LINES);
  const one = (s: string, e: string) => napLines([nap(s, e)], plan);
  assert.deepEqual(one("2026-12-14T22:00:00Z", "2026-12-14T22:30:00Z"), [
    { text: "Nap 17:00–17:30, 7 h before bed. Early enough: no effect on tonight expected.", warn: false },
  ]);
  assert.deepEqual(one("2026-12-14T22:00:00Z", "2026-12-14T22:31:00Z"), [
    { text: "Nap 17:00–17:31, 6 h 59 min before bed. A nap this close to bed can make it harder to fall asleep.", warn: true },
  ]);
  assert.deepEqual(one("2026-12-15T04:50:00Z", "2026-12-15T05:30:00Z"), [{ text: "Nap 23:50–00:30, after your 00:30 bedtime.", warn: true }]);
  assert.deepEqual(one("2026-12-15T05:00:00Z", "2026-12-15T05:40:00Z"), [{ text: "Nap 00:00–00:40, after your 00:30 bedtime.", warn: true }]);
  assert.deepEqual(napLines([], plan), []);
});

// G6 ---------------------------------------------------------------------------

const schedLabels = (bedDiff: number | null, wakeDiff: number | null) => ({
  main_sleep_start_local_time: "00:40",
  main_sleep_end_local_time: "07:55",
  bedtime_minutes_after_6pm: 400,
  wake_minutes_after_6pm: 835,
  baseline_28_days: { bedtime_minutes_after_6pm: { median: 350 }, wake_minutes_after_6pm: { median: 810 } },
  difference_from_baseline: { bedtime_minutes_after_6pm: bedDiff, wake_minutes_after_6pm: wakeDiff },
});

const SCHEDULE = [
  { label: "In bed", last: "00:40", usual: "23:50", diff: "50 min later" },
  { label: "Woke", last: "07:55", usual: "07:30", diff: "25 min later" },
];

test("G6 bed and wake against usual, rounded with the sign kept", () => {
  assert.deepEqual(scheduleRows(schedLabels(50, 25)), SCHEDULE);
  const diffs = (b: number, w: number) => scheduleRows(schedLabels(b, w)).map((r) => r.diff);
  assert.deepEqual(diffs(-20, 0.4), ["20 min earlier", "same as usual"]);
  assert.deepEqual(diffs(-0.4, 0.5), ["same as usual", "1 min later"]);
  assert.deepEqual(diffs(-0.5, 0), ["1 min earlier", "same as usual"]);
  assert.deepEqual(scheduleRows({}), [
    { label: "In bed", last: "—", usual: "—", diff: "" },
    { label: "Woke", last: "—", usual: "—", diff: "" },
  ]);
});

// G7 ---------------------------------------------------------------------------

const MEDIANS = { total_sleep_minutes: 420, sleep_efficiency_percent: 88, minutes_to_fall_asleep: 22.5, average_hrv_ms: 42, lowest_heart_rate_bpm: 55 };
type Lasts = Partial<Record<keyof typeof MEDIANS | "oura_readiness_score", number | null>>;
const offLabels = (last: Lasts, medians: Partial<typeof MEDIANS> | null = MEDIANS) => ({
  total_sleep_minutes: 380, sleep_efficiency_percent: 82, minutes_to_fall_asleep: 32, average_hrv_ms: 35, lowest_heart_rate_bpm: 57,
  oura_readiness_score: null,
  ...last,
  baseline_28_days: Object.fromEntries(Object.entries(medians ?? {}).map(([k, v]) => [k, { median: v }])),
});
const ALL_NULL: Lasts = { total_sleep_minutes: null, sleep_efficiency_percent: null, minutes_to_fall_asleep: null, average_hrv_ms: null, lowest_heart_rate_bpm: null };
const AT_MEDIAN: Lasts = { ...MEDIANS };
const FOUR = ["Slept 6 h 20 min; usual 7 h", "Sleep efficiency 82%; usual 88%", "Took 32 min to fall asleep; usual 22 min", "HRV 35 ms; usual 42 ms"];

test("G7 far from usual: the worker's rules, half-even usual, worst first", () => {
  assert.deepEqual(offLines(offLabels({}), null, null), { lines: FOUR, compared: 5, known: true });
  assert.deepEqual(offLines(offLabels({ total_sleep_minutes: 380.6, sleep_efficiency_percent: 82.4 }), null, null).lines.slice(0, 2), [
    "Slept 6 h 20 min; usual 7 h",
    "Sleep efficiency 82.4%; usual 88%",
  ]);
  assert.deepEqual(offLines(offLabels(ALL_NULL), null, null), { lines: [], compared: 0, known: true });
  assert.deepEqual(offLines(offLabels({ oura_readiness_score: 68 }), 78.5, 2).lines, [
    "Slept 6 h 20 min; usual 7 h", "Rested rating 2 of 5 this morning", "Readiness 68; usual 78",
    "Sleep efficiency 82%; usual 88%", "Took 32 min to fall asleep; usual 22 min", "HRV 35 ms; usual 42 ms",
  ]);
});

test("G7 edges: readiness half-even, rested 3, sleep 390/391, a missing last", () => {
  const has = (l: string[], start: string) => l.filter((x) => x.startsWith(start)).length;
  assert.equal(has(offLines(offLabels({ oura_readiness_score: 69 }), 78.5, null).lines, "Readiness"), 0);
  assert.equal(has(offLines(offLabels({}), null, 3).lines, "Rested"), 0);
  assert.equal(has(offLines(offLabels({ total_sleep_minutes: 390 }), null, null).lines, "Slept"), 1);
  assert.equal(has(offLines(offLabels({ total_sleep_minutes: 391 }), null, null).lines, "Slept"), 0);
  assert.equal(has(offLines(offLabels({ minutes_to_fall_asleep: null }), null, null).lines, "Took"), 0);
});

test("G7 known and compared with no usual", () => {
  assert.deepEqual(offLines(offLabels({}, null), null, null), { lines: [], compared: 0, known: false });
  assert.deepEqual(offLines(offLabels({}, null), null, 1), { lines: ["Rested rating 1 of 5 this morning"], compared: 1, known: false });
  assert.deepEqual(offLines(offLabels({ oura_readiness_score: 78 }, null), 78.5, null), { lines: [], compared: 1, known: true });
});

// G8 ---------------------------------------------------------------------------

test("G8 the rules mirror worker/sleepworker/recap.py", () => {
  const py = readFileSync(join(ROOT, "worker", "sleepworker", "recap.py"), "utf8");
  const order = [...(py.match(/^WORST_ORDER = \[(.*)\]$/m)?.[1] ?? "").matchAll(/"(\w+)"/g)].map((m) => m[1]);
  assert.equal(order.length, 7);
  assert.deepEqual(WORST_ORDER, order);

  const off = new Map<string, { op: string; add: number; factor: number }>();
  for (const m of py.matchAll(/^\s+"(\w+)": lambda last, usual: last (<=|>=) (?:usual ([+-]) (\d+(?:\.\d+)?)|(\d+(?:\.\d+)?) \* usual),$/gm)) {
    off.set(m[1], m[5] ? { op: m[2], add: 0, factor: Number(m[5]) } : { op: m[2], add: (m[3] === "-" ? -1 : 1) * Number(m[4]), factor: 1 });
  }
  assert.equal(off.size, 6);
  const pairs = new Map<string, { metric: string; usual: "median" | "window" }>();
  for (const m of py.matchAll(/pair\("(\w+)", lab\.get\("(\w+)"\), (?:usual\("(\w+)"\)|(_readiness_usual)\()/g)) {
    if (m[3]) assert.equal(m[3], m[2], m[1]); // a median of the same metric
    pairs.set(m[1], { metric: m[2], usual: m[4] ? "window" : "median" });
  }
  const want = order.filter((k) => off.has(k)).map((k) => ({ key: k, metric: pairs.get(k)?.metric, usual: pairs.get(k)?.usual, ...off.get(k) }));
  assert.equal(want.length, 6);
  assert.deepEqual(OFF_RULES, want);
  assert.equal(RESTED_OFF_AT, Number(py.match(/^RESTED_OFF_AT = (\d+)/m)?.[1]));
  const win = py.match(/^WINDOW_DAYS, MIN_NIGHTS = (\d+), (\d+)/m);
  assert.equal(READINESS_WINDOW_DAYS, Number(win?.[1]));
  assert.equal(READINESS_MIN_NIGHTS, Number(win?.[2]));
  assert.equal(RESTED_OFF_AT, 2);
  assert.equal(READINESS_WINDOW_DAYS, 28);
  assert.equal(READINESS_MIN_NIGHTS, 7);
});

// G9 ---------------------------------------------------------------------------

const night = (day: string, labels: Record<string, unknown>, flags: Record<string, unknown> = {}): NightRow => ({ day, labels, flags });
const sleepRows = (mins: (number | null)[]) =>
  mins.map((m, i) => night(`2026-12-${String(9 + i).padStart(2, "0")}`, { total_sleep_minutes: m }));
const G9_ROWS = [...sleepRows([420, 480, 500, null, 450, 390, 470]), night("2026-12-08", { total_sleep_minutes: 100 })];
const G9_LINES = [
  "Last 7 nights: 3 h 10 min short of your 8 h need (6 of 7 nights recorded).",
  "20 min extra over 1 night. That helps, but making up short nights takes several nights.",
];

test("G9 sleep debt: shortfalls and extra, never netted; a missing night is not 0", () => {
  assert.deepEqual(sleepDebt(G9_ROWS, TODAY, 8), { debt: 190, extra: 20, k: 1, n: 6 });
  assert.deepEqual(debtLines(G9_ROWS, TODAY, 8), G9_LINES);
  assert.deepEqual(debtLines(sleepRows([420, 480, 500, 600, 450, 390, 470]), TODAY, 8), [
    "Last 7 nights: 3 h 10 min short of your 8 h need.",
    "2 h 20 min extra over 2 nights. That helps, but making up short nights takes several nights.",
  ]);
  const seven = (m: number) => sleepRows([m, m, m, m, m, m, m]);
  assert.deepEqual(debtLines(seven(480), TODAY, 8), ["Last 7 nights: you met your 8 h need each night recorded."]);
  assert.deepEqual(debtLines(seven(480), TODAY, 7.5), [
    "Last 7 nights: you met your 7 h 30 min need each night recorded.",
    "3 h 30 min extra over 7 nights. That helps, but making up short nights takes several nights.",
  ]);
  assert.deepEqual(debtLines(seven(479.6), TODAY, 8), ["Last 7 nights: 2 min short of your 8 h need."]);
  assert.deepEqual(debtLines(seven(480.1), TODAY, 8), ["Last 7 nights: you met your 8 h need each night recorded."]);
  assert.deepEqual(debtLines([], TODAY, 8), ["Last 7 nights: no sleep recorded yet."]);
  assert.deepEqual(debtLines(G9_ROWS, TODAY, null), ["Sleep debt shows once your first plan is made."]);
});

// G10 --------------------------------------------------------------------------

test("G10 the Today card: judged only against tonight's plan", () => {
  assert.deepEqual(todayView(plan, workouts, naps, "2026-12-14"), [
    { heading: "Workouts", lines: WORKOUT_LINES },
    { heading: "Naps", lines: NAP_LINES },
  ]);
  assert.deepEqual(todayView(plan, [], [], "2026-12-14"), [
    { heading: "Workouts", lines: lines(["No workouts recorded today."]) },
    { heading: "Naps", lines: lines(["No naps recorded today."]) },
  ]);
  assert.deepEqual(todayView(plan, workouts, naps, "2026-12-15"), [
    { heading: null, lines: lines(["Last night's plan runs until its 00:30 bedtime. Today's workouts and naps show here after that."]) },
  ]);
  assert.deepEqual(todayView(null, workouts, naps, "2026-12-14"), [
    { heading: null, lines: lines(["No plan for tonight yet, so there is no bedtime to compare."]) },
  ]);
});

// G11 --------------------------------------------------------------------------

const detail = (labels: Record<string, unknown> | null): NightDetail => ({
  night: { day: TODAY, labels },
  main_sleep: null,
  naps: [],
  scores: { oura_sleep_score: null, oura_readiness_score: null },
});
// both joins G6's labels and G7's, keeping both sets of medians.
const both = (o: ReturnType<typeof offLabels>) => {
  const s = schedLabels(50, 25);
  return { ...s, ...o, baseline_28_days: { ...s.baseline_28_days, ...o.baseline_28_days } };
};
const FIRST = both(offLabels({}));
const rested = (value: number | null, at: string, tz = "America/Toronto", kind = "rested_rating"): ManualLog => ({ kind, occurred_at: at, tz, value });
const far = (texts: string[]) => ({ heading: "Far from your usual", lines: lines(texts) });
const debt = (texts: string[]) => ({ heading: "Sleep debt", lines: lines(texts) });

test("G11 the last-night card: bed and wake, far from usual, sleep debt", () => {
  const v = lastNightView(detail(FIRST), G9_ROWS, [], 8, TODAY);
  assert.deepEqual(v.schedule, SCHEDULE);
  assert.deepEqual(v.sections, [far(FOUR), debt(G9_LINES)]);

  const withRested = lastNightView(detail(FIRST), G9_ROWS, [rested(2, "2026-12-15T12:00:00Z")], 8, TODAY);
  assert.deepEqual(withRested.sections[0], far([FOUR[0], "Rested rating 2 of 5 this morning", ...FOUR.slice(1)]));

  const ready = Array.from({ length: 8 }, (_, i) => night(`2026-12-${String(7 + i).padStart(2, "0")}`, { oura_readiness_score: 70 + i }, { usable_for_baseline: true }));
  const withReady = lastNightView(detail({ ...FIRST, oura_readiness_score: 60 }), ready, [], 8, TODAY);
  assert.deepEqual(withReady.sections, [far([FOUR[0], "Readiness 60; usual 74", ...FOUR.slice(1)]), debt(["Last 7 nights: no sleep recorded yet."])]);
});

test("G11 empty states: nothing far, no usual yet, numbers not in", () => {
  const farOf = (labels: Record<string, unknown>) => lastNightView(detail(labels), G9_ROWS, [], 8, TODAY).sections[0];
  assert.deepEqual(farOf(both(offLabels(AT_MEDIAN))), far(["Nothing far from your usual last night."]));
  assert.deepEqual(farOf(both(offLabels({}, null))), far(["Not enough nights yet to know your usual."]));
  assert.deepEqual(farOf(both(offLabels(ALL_NULL))), far(["Last night's numbers are not in yet."]));
});

test("G11 reads not loaded: no all-clear, no debt; no night", () => {
  assert.deepEqual(lastNightView(detail(FIRST), null, null, 8, TODAY).sections, [far(FOUR)]);
  const calm = lastNightView(detail(both(offLabels(AT_MEDIAN))), G9_ROWS, null, 8, TODAY);
  assert.deepEqual(calm.sections, [debt(G9_LINES)]);
  assert.deepEqual(calm.schedule, SCHEDULE);
  assert.deepEqual(lastNightView(null, [], [], 8, TODAY), { schedule: null, sections: [debt(["Last 7 nights: no sleep recorded yet."])] });
  assert.deepEqual(lastNightView(detail(null), null, [], 8, TODAY), { schedule: null, sections: [] });
  const noNeed = lastNightView(detail(FIRST), G9_ROWS, [], null, TODAY).sections;
  assert.deepEqual(noNeed[noNeed.length - 1], debt(["Sleep debt shows once your first plan is made."]));
});

// G12 --------------------------------------------------------------------------

test("G12 readiness usual: 28 nights before today, usable, at least 7", () => {
  const usable = (day: string, r: number | null, ok = true) => night(day, { oura_readiness_score: r }, { usable_for_baseline: ok });
  const run = (from: number, vals: number[]) => vals.map((r, i) => usable(`2026-12-${String(from + i).padStart(2, "0")}`, r));
  assert.equal(readinessUsual(run(8, [70, 71, 72, 73, 74, 75, 76]), TODAY), 73);
  assert.equal(readinessUsual(run(7, [70, 71, 72, 73, 74, 75, 76, 77]), TODAY), 73.5);
  const six = run(9, [70, 70, 70, 70, 70, 70]);
  assert.equal(readinessUsual([...six, usable("2026-11-17", 90)], TODAY), 70);
  assert.equal(readinessUsual([...six, usable("2026-11-16", 90)], TODAY), null);
  assert.equal(readinessUsual([...six, usable("2026-12-15", 90)], TODAY), null);
  assert.equal(readinessUsual([...six, usable("2026-12-08", 90, false)], TODAY), null);
  assert.equal(readinessUsual([...six, usable("2026-12-08", null)], TODAY), null);
});

test("G12 rested today: in the log's own zone, the newest, ratings only", () => {
  assert.equal(restedToday([rested(4, "2026-12-15T12:00:00Z"), rested(2, "2026-12-15T13:00:00Z"), rested(1, "2026-12-15T14:00:00Z", "America/Toronto", "caffeine")], TODAY), 2);
  assert.equal(restedToday([rested(1, "2026-12-15T03:00:00Z")], TODAY), null);
  assert.equal(restedToday([rested(3, "2026-12-15T03:00:00Z", "-02:00")], TODAY), 3);
  assert.equal(restedToday([rested(null, "2026-12-15T12:00:00Z")], TODAY), null);
  assert.equal(restedToday([], TODAY), null);
});

// G7 (plans/option-e-screen.md, Design 6): sleep debt over 14 nights ------------

// need 8 h; D−14 = 480, D−13..D−1 = 450, D = 438 minutes.
const FOURTEEN = [
  night("2026-12-01", { total_sleep_minutes: 480 }),
  ...Array.from({ length: 13 }, (_, i) => night(`2026-12-${String(2 + i).padStart(2, "0")}`, { total_sleep_minutes: 450 })),
  night(TODAY, { total_sleep_minutes: 438 }),
];

test("G7 debtCard: 14-night debt, the change since yesterday, a missing night is not 0", () => {
  const card = debtCard(FOURTEEN, TODAY, 8);
  assert.equal(card.debt, "7 h 12 min");
  assert.equal(card.change, "+42 min");
  const noLast = debtCard(FOURTEEN.filter((r) => r.day !== TODAY), TODAY, 8);
  assert.equal(noLast.change, DASH);
  assert.equal(noLast.note, "(13 of 14 nights recorded)");
  const noNeed = debtCard(FOURTEEN, TODAY, null);
  assert.equal(noNeed.debt, DASH);
  assert.equal(noNeed.change, DASH);
  assert.ok(debtLines(FOURTEEN, TODAY, 8, 14)[0].startsWith("Last 14 nights:"), debtLines(FOURTEEN, TODAY, 8, 14)[0]);
});

test("G7 lastNightView no longer has a Sleep debt section", () => {
  const v = lastNightView(null, FOURTEEN, [], 8, TODAY);
  assert.equal(v.sections.filter((s) => s.heading === "Sleep debt").length, 0);
});
