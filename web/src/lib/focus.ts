// What the page says about things that can change sleep
// (plans/sleep-focus-page.md): today's workouts and naps against tonight's
// plan, last night against the person's usual, and the last 7 nights against
// their need. Plain functions; the screen only shows the strings. A missing
// value gives a dash or no line, never 0.

import type { ManualLog, NightDetail, NightRow, SleepSession, Workout } from "./api.ts";
import { DASH, duration } from "./format.ts";
import { after6pm } from "./now.ts";
import type { Plan } from "./plan.ts";
import { addDays, clock, zonedToday } from "./time.ts";

export interface Line {
  text: string;
  warn: boolean;
}

export interface Section {
  heading: string | null;
  lines: Line[];
}

export interface ScheduleRow {
  label: string;
  last: string;
  usual: string;
  diff: string;
}

// An "off" rule from recap.OFF: last <op> factor × usual + add.
export interface OffRule {
  key: string;
  metric: string;
  usual: "median" | "window";
  op: "<=" | ">=";
  add: number;
  factor: number;
}

// These mirror worker/sleepworker/recap.py; G8 reads that file and checks them.
export const WORST_ORDER: string[] = ["sleep", "rested", "readiness", "efficiency", "fall_asleep", "hrv", "resting_hr"];
export const OFF_RULES: OffRule[] = [
  { key: "sleep", metric: "total_sleep_minutes", usual: "median", op: "<=", add: -30, factor: 1 },
  { key: "readiness", metric: "oura_readiness_score", usual: "window", op: "<=", add: -10, factor: 1 },
  { key: "efficiency", metric: "sleep_efficiency_percent", usual: "median", op: "<=", add: -5, factor: 1 },
  { key: "fall_asleep", metric: "minutes_to_fall_asleep", usual: "median", op: ">=", add: 10, factor: 1 },
  { key: "hrv", metric: "average_hrv_ms", usual: "median", op: "<=", add: 0, factor: 0.85 },
  { key: "resting_hr", metric: "lowest_heart_rate_bpm", usual: "median", op: ">=", add: 3, factor: 1 },
];
export const RESTED_OFF_AT = 2;
export const READINESS_WINDOW_DAYS = 28;
export const READINESS_MIN_NIGHTS = 7;
// A nap ending less than 7 h before bed may delay sleep (F053). The only copy:
// no rules knob has it.
export const NAP_CUTOFF_HOURS = 7;

const HOUR = 3600_000;

function num(v: unknown): number | null {
  return typeof v === "number" && Number.isFinite(v) ? v : null;
}

function obj(v: unknown): Record<string, unknown> {
  return v !== null && typeof v === "object" ? (v as Record<string, unknown>) : {};
}

const round1 = (x: number) => Math.round(x * 10) / 10;

// roundHalfEven is Python's round(): 22.5 → 22, 78.5 → 78, 73.5 → 74.
export function roundHalfEven(x: number): number {
  const f = Math.floor(x);
  const d = x - f;
  if (d > 0.5) return f + 1;
  if (d < 0.5) return f;
  return f % 2 === 0 ? f : f + 1;
}

// n prints as recap._n: one decimal, none when whole.
function n(x: number): string {
  return String(round1(x));
}

// hm floors to the minute, as recap._hm: 380.6 → "6 h 20 min".
function hm(minutes: number): string {
  const m = Math.floor(minutes);
  const h = Math.floor(m / 60);
  const rest = m % 60;
  if (h === 0) return `${rest} min`;
  return rest === 0 ? `${h} h` : `${h} h ${rest} min`;
}

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

// Workouts -----------------------------------------------------------------------

// workoutLines judges each workout by when it ended, against the plan's own
// workout cutoff and bedtime. Only a hard one past the cutoff warns (F020, F021).
export function workoutLines(workouts: Workout[], plan: Plan | null): Line[] {
  if (!plan) return [];
  const tz = plan.timezone;
  const cutoff = Date.parse(plan.workout_cutoff_utc);
  const bed = Date.parse(plan.bedtime_target_utc);
  const cutoffAt = clock(plan.workout_cutoff_utc, tz);
  return [...workouts]
    .sort((a, b) => Date.parse(a.start_at) - Date.parse(b.start_at))
    .map((w) => {
      const end = Date.parse(w.end_at);
      const hard = w.intensity === "hard";
      const sport = w.sport.replaceAll("_", " ");
      const desc = w.intensity ? `${cap(w.intensity)} ${sport}` : cap(sport);
      const ended = `${desc} ended ${clock(w.end_at, tz)}`;
      if (end <= cutoff) return { text: `${ended}, by your ${cutoffAt} cutoff. No effect on tonight expected.`, warn: false };
      if (end >= bed) return { text: `${ended}, after your ${clock(plan.bedtime_target_utc, tz)} bedtime.`, warn: hard };
      const gap = `${ended}, ${duration((bed - end) / 1000)} before bed.`;
      if (hard) return { text: `${gap} That is past your ${cutoffAt} cutoff, so sleep may come later.`, warn: true };
      if (w.intensity) return { text: `${gap} That is past your ${cutoffAt} cutoff, but a lighter workout matters less than a hard one.`, warn: false };
      return { text: `${gap} Hard workouts should end by ${cutoffAt}; the ring did not say how hard this was.`, warn: false };
    });
}

// Naps ---------------------------------------------------------------------------

// napLines judges each nap by how long before bed it ended (F053).
export function napLines(naps: SleepSession[], plan: Plan | null): Line[] {
  if (!plan) return [];
  const tz = plan.timezone;
  const bed = Date.parse(plan.bedtime_target_utc);
  return [...naps]
    .sort((a, b) => Date.parse(a.start_at) - Date.parse(b.start_at))
    .map((s) => {
      const span = `Nap ${clock(s.start_at, tz)}–${clock(s.end_at, tz)}`;
      const gap = bed - Date.parse(s.end_at);
      if (gap <= 0) return { text: `${span}, after your ${clock(plan.bedtime_target_utc, tz)} bedtime.`, warn: true };
      const before = `${span}, ${duration(gap / 1000)} before bed.`;
      if (gap >= NAP_CUTOFF_HOURS * HOUR) return { text: `${before} Early enough: no effect on tonight expected.`, warn: false };
      return { text: `${before} A nap this close to bed can make it harder to fall asleep.`, warn: true };
    });
}

// Bed and wake -------------------------------------------------------------------

function median(labels: Record<string, unknown>, metric: string): number | null {
  return num(obj(obj(labels.baseline_28_days)[metric]).median);
}

// scheduleRows is last night's bed and wake next to the usual ones, from the
// night's own labels.
export function scheduleRows(labels: Record<string, unknown>): ScheduleRow[] {
  const diffs = obj(labels.difference_from_baseline);
  const row = (label: string, local: string, metric: string): ScheduleRow => {
    const last = labels[local];
    const usual = median(labels, metric);
    const d = num(diffs[metric]);
    let diff = "";
    if (d !== null) {
      const m = Math.round(Math.abs(d));
      diff = m === 0 ? "same as usual" : `${m} min ${d > 0 ? "later" : "earlier"}`;
    }
    return { label, last: typeof last === "string" ? last : DASH, usual: usual === null ? DASH : after6pm(usual), diff };
  };
  return [
    row("In bed", "main_sleep_start_local_time", "bedtime_minutes_after_6pm"),
    row("Woke", "main_sleep_end_local_time", "wake_minutes_after_6pm"),
  ];
}

// Far from usual -----------------------------------------------------------------

const OFF_TEXT: Record<string, (last: number, usual: number) => string> = {
  sleep: (l, u) => `Slept ${hm(l)}; usual ${hm(u)}`,
  readiness: (l, u) => `Readiness ${n(l)}; usual ${u}`,
  efficiency: (l, u) => `Sleep efficiency ${n(l)}%; usual ${u}%`,
  fall_asleep: (l, u) => `Took ${n(l)} min to fall asleep; usual ${u} min`,
  hrv: (l, u) => `HRV ${n(l)} ms; usual ${u} ms`,
  resting_hr: (l, u) => `Lowest heart rate ${n(l)} bpm; usual ${u} bpm`,
};

// offLines is what was far from usual last night, by the worker's own rules
// (recap.OFF), judged on the numbers shown: last to 1 decimal, usual rounded
// half to even. compared counts what an all-clear would rest on; known says
// some usual exists.
export function offLines(labels: Record<string, unknown>, readinessUsual: number | null, rested: number | null): { lines: string[]; compared: number; known: boolean } {
  const lines: string[] = [];
  let compared = 0;
  let known = false;
  for (const key of WORST_ORDER) {
    if (key === "rested") {
      if (rested === null) continue;
      compared++;
      if (rested <= RESTED_OFF_AT) lines.push(`Rested rating ${n(rested)} of 5 this morning`);
      continue;
    }
    const rule = OFF_RULES.find((r) => r.key === key);
    if (!rule) continue;
    const last = num(labels[rule.metric]);
    const usual = rule.usual === "window" ? readinessUsual : median(labels, rule.metric);
    if (usual === null) continue;
    known = true;
    if (last === null) continue;
    compared++;
    const l = round1(last);
    const u = roundHalfEven(usual);
    const bound = rule.factor * u + rule.add;
    if (rule.op === "<=" ? l <= bound : l >= bound) lines.push(OFF_TEXT[key](l, u));
  }
  return { lines, compared, known };
}

// readinessUsual mirrors recap._readiness_usual: the median readiness over
// usable nights in [today − 28, today − 1], at least 7 of them.
export function readinessUsual(rows: NightRow[], today: string): number | null {
  const lo = addDays(today, -READINESS_WINDOW_DAYS);
  const vals = rows
    .filter((r) => r.day >= lo && r.day < today && obj(r.flags).usable_for_baseline)
    .map((r) => num(obj(r.labels).oura_readiness_score))
    .filter((v): v is number => v !== null)
    .sort((a, b) => a - b);
  if (vals.length < READINESS_MIN_NIGHTS) return null;
  const mid = vals.length >> 1;
  return vals.length % 2 ? vals[mid] : (vals[mid - 1] + vals[mid]) / 2;
}

// restedToday mirrors recap._rested: the newest rested rating whose local
// date, in the log's own zone, is today.
export function restedToday(logs: ManualLog[], today: string): number | null {
  const mine = logs.filter((l) => l.kind === "rested_rating" && num(l.value) !== null && zonedToday(l.tz, new Date(l.occurred_at)) === today);
  if (mine.length === 0) return null;
  mine.sort((a, b) => Date.parse(b.occurred_at) - Date.parse(a.occurred_at));
  return mine[0].value;
}

// Sleep debt ---------------------------------------------------------------------

// sleepDebt adds up the last `days` nights' shortfalls and, apart, their extra
// sleep. The two are never netted: extra sleep helps some (F040, F073, F077),
// but recovery is slow and partial (F073, F078, F079), and no finding gives a
// payback rate. A night with no sleep recorded is not counted, never 0.
// The page asks for 14 nights (plans/option-e-screen.md, Design 6); the 7
// default is kept on purpose for the older G9 asserts: do not remove it or
// flip it to 14.
export function sleepDebt(rows: NightRow[], today: string, needHours: number | null, days = 7): { debt: number; extra: number; k: number; n: number } | null {
  if (needHours === null) return null;
  const need = Math.round(needHours * 60);
  let debt = 0;
  let extra = 0;
  let k = 0;
  let count = 0;
  for (let i = -(days - 1); i <= 0; i++) {
    const day = addDays(today, i);
    const row = rows.find((r) => r.day === day);
    const sleep = row ? num(obj(row.labels).total_sleep_minutes) : null;
    if (sleep === null) continue;
    count++;
    debt += Math.max(0, need - sleep);
    extra += Math.max(0, sleep - need);
    if (sleep > need) k++;
  }
  // Labels carry 1 decimal, so sums round to 1 decimal, then floor as _hm does.
  return { debt: Math.floor(round1(debt)), extra: Math.floor(round1(extra)), k, n: count };
}

export function debtLines(rows: NightRow[], today: string, needHours: number | null, days = 7): string[] {
  const r = sleepDebt(rows, today, needHours, days);
  if (r === null || needHours === null) return ["Sleep debt shows once your first plan is made."];
  if (r.n === 0) return [`Last ${days} nights: no sleep recorded yet.`];
  const need = hm(Math.round(needHours * 60));
  const out = [
    r.debt > 0
      ? `Last ${days} nights: ${hm(r.debt)} short of your ${need} need${r.n < days ? ` (${r.n} of ${days} nights recorded)` : ""}.`
      : `Last ${days} nights: you met your ${need} need each night recorded.`,
  ];
  if (r.extra > 0) out.push(`${hm(r.extra)} extra over ${r.k} night${r.k === 1 ? "" : "s"}. That helps, but making up short nights takes several nights.`);
  return out;
}

// debtCard is the 14-night sleep-debt card (plans/option-e-screen.md, Design
// 6). change is today's 14-night debt minus yesterday's, both with today's
// need; with no sleep for last night it is a dash, since the window would only
// lose a night. No night recorded, or no need, is a dash, never 0.
export const DEBT_DAYS = 14;

export function debtCard(rows: NightRow[], today: string, needHours: number | null): { debt: string; change: string; note: string | null; extra: string | null } {
  const now = sleepDebt(rows, today, needHours, DEBT_DAYS);
  if (now === null || now.n === 0) return { debt: DASH, change: DASH, note: null, extra: null };
  const lastRow = rows.find((r) => r.day === today);
  const lastKnown = lastRow ? num(obj(lastRow.labels).total_sleep_minutes) !== null : false;
  const before = sleepDebt(rows, addDays(today, -1), needHours, DEBT_DAYS);
  let change = DASH;
  if (lastKnown && before !== null && before.n > 0) {
    const d = now.debt - before.debt;
    change = d > 0 ? `+${hm(d)}` : d < 0 ? `−${hm(-d)}` : "no change";
  }
  return {
    debt: hm(now.debt),
    change,
    note: now.n < DEBT_DAYS ? `(${now.n} of ${DEBT_DAYS} nights recorded)` : null,
    extra: debtLines(rows, today, needHours, DEBT_DAYS)[1] ?? null,
  };
}

// The cards ----------------------------------------------------------------------

const plain = (texts: string[]): Line[] => texts.map((text) => ({ text, warn: false }));

// todayView is the "Today, before bed" card. Workouts and naps are judged only
// against tonight's plan: before last night's bedtime, today's all sit after it.
export function todayView(plan: Plan | null, workouts: Workout[], naps: SleepSession[], today: string): Section[] {
  if (plan?.night === addDays(today, 1)) {
    const w = workoutLines(workouts, plan);
    const s = napLines(naps, plan);
    return [
      { heading: "Workouts", lines: w.length ? w : plain(["No workouts recorded today."]) },
      { heading: "Naps", lines: s.length ? s : plain(["No naps recorded today."]) },
    ];
  }
  if (plan?.night === today) {
    const bed = clock(plan.bedtime_target_utc, plan.timezone);
    return [{ heading: null, lines: plain([`Last night's plan runs until its ${bed} bedtime. Today's workouts and naps show here after that.`]) }];
  }
  return [{ heading: null, lines: plain(["No plan for tonight yet, so there is no bedtime to compare."]) }];
}

// lastNightView is the rest of the "How you slept" card. rows or logs null
// means that read failed or is loading: then no all-clear is claimed. Sleep
// debt has its own card now (debtCard); the need is no longer read here.
export function lastNightView(detail: NightDetail | null, rows: NightRow[] | null, logs: ManualLog[] | null, _needHours: number | null, today: string): { schedule: ScheduleRow[] | null; sections: Section[] } {
  const labels = detail?.night.labels ?? null;
  const sections: Section[] = [];
  if (labels) {
    const off = offLines(labels, readinessUsual(rows ?? [], today), restedToday(logs ?? [], today));
    if (off.lines.length > 0) {
      sections.push({ heading: "Far from your usual", lines: plain(off.lines) });
    } else if (rows !== null && logs !== null) {
      const line = off.compared > 0 ? "Nothing far from your usual last night." : off.known ? "Last night's numbers are not in yet." : "Not enough nights yet to know your usual.";
      sections.push({ heading: "Far from your usual", lines: plain([line]) });
    }
  }
  return { schedule: labels ? scheduleRows(labels) : null, sections };
}
