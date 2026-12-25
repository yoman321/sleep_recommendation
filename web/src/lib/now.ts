// What to do right now, and why (plans/day-plan.md, phase 3). The day items
// come from the worker (plan.day), always, with its checked advice beside them
// (plan.advice, plans/recap-advice.md, plans/advice-fixes.md); the page only
// picks which one to show and turns its reasons into plain words. Times show in
// the person's zone.

import { duration } from "./format.ts";
import { newestFirst } from "./plan.ts";
import type { Plan, Recommendation, Why } from "./plan.ts";
import { addDays, clock, hhmm, until, zonedToday } from "./time.ts";

export interface StripItem {
  key: string;
  label: string;
  hhmm: string;
  utc: string;
  passed: boolean;
  next: boolean;
}

// The night plan's own times that join the day items in the strip.
const EVENING = ["caffeine_cutoff", "workout_cutoff", "wind_down_start", "bedtime_target"];

const LABELS: Record<string, string> = {
  wake_daylight: "Wake, get daylight",
  coffee_by: "Coffee by",
  lunch_by: "Lunch by",
  caffeine_cutoff: "Last caffeine",
  workout_cutoff: "Finish hard workouts",
  wind_down_start: "Start winding down",
  bedtime_target: "In bed",
};

// The card's words, fixed here: "before" while an item is ahead, "after" once it has passed.
const BEFORE: Record<string, (t: string) => string> = {
  wake_daylight: (t) => `Wake at ${t} and get some daylight`,
  coffee_by: (t) => `Have your coffee by ${t}`,
  lunch_by: (t) => `Eat lunch by ${t}`,
  caffeine_cutoff: (t) => `Last coffee by ${t}`,
  workout_cutoff: (t) => `Finish hard workouts by ${t}`,
  wind_down_start: (t) => `Start winding down at ${t}`,
  bedtime_target: (t) => `In bed by ${t}`,
};

const AFTER: Record<string, string> = {
  caffeine_cutoff: "No more coffee today. Decaf only.",
  workout_cutoff: "Keep any movement light from here.",
  wind_down_start: "Wind-down time. Dim the lights and put screens away.",
  bedtime_target: "Time to sleep. Lights out.",
};

// What each advice category is called on the strip (plans/recap-advice.md).
export const CATEGORY_LABELS: Record<string, string> = {
  caffeine: "Coffee",
  exercise: "Move",
  nap: "Nap",
  light: "Daylight",
  meal: "Eat",
  alcohol: "Alcohol",
  screens: "Screens off",
  wind_down: "Wind down",
};

const ADVICE = "advice:"; // an advice item's strip key is "advice:<index>"

// The code rows an advice item of each category may join, in strip input order.
const JOINS: Record<string, string[]> = {
  light: ["wake_daylight"],
  caffeine: ["coffee_by", "caffeine_cutoff"],
  meal: ["lunch_by"],
  exercise: ["workout_cutoff"],
  wind_down: ["wind_down_start"],
};

const SOON_MS = 180 * 60_000; // the next item shows once it is this close
const LIGHTS_OUT_MS = 60 * 60_000; // the last hour before bed counts down

// pickCurrent is the plan for right now. T is today in the person's zone: the
// night-T plan until its bedtime (after midnight, before last night's bed),
// then the night-(T+1) plan. The newest row for a night is its plan.
export function pickCurrent(items: Recommendation[], tz: string, now: Date): Recommendation | null {
  const today = zonedToday(tz, now);
  const sorted = newestFirst(items);
  const last = sorted.find((r) => r.night === today);
  if (last && now.getTime() < Date.parse(last.plan.bedtime_target_utc)) return last;
  return sorted.find((r) => r.night === addDays(today, 1)) ?? null;
}

// codeRows are the day items, then the evening times: the strip's input order.
function codeRows(plan: Plan): { key: string; label: string; hhmm: string; utc: string }[] {
  const p = plan as unknown as Record<string, string>;
  return [
    ...(plan.day?.items ?? []).map((i) => ({ key: i.key, label: LABELS[i.key] ?? i.key, hhmm: hhmm(i.at_local), utc: i.at_utc })),
    ...EVENING.map((key) => ({ key, label: LABELS[key], hhmm: hhmm(p[key + "_local"]), utc: p[key + "_utc"] })),
  ];
}

// joins maps a code row's key to the advice item that joins it: same topic,
// same minute. An item joins the first row it matches only, and a row takes
// one item at most. The stored plan is not changed.
export function joins(plan: Plan): Record<string, number> {
  const rows = codeRows(plan);
  const out: Record<string, number> = {};
  (plan.advice ?? []).forEach((a, i) => {
    const row = rows.find((r) => (JOINS[a.category] ?? []).includes(r.key) && !(r.key in out)
      && Date.parse(r.utc) === Date.parse(a.at_utc));
    if (row) out[row.key] = i;
  });
  return out;
}

// dayStrip is the day items, the advice that joins no row, and the evening
// times, in time order. Exactly one is `next` until bed has passed.
export function dayStrip(plan: Plan, now: Date): StripItem[] {
  const joined = new Set(Object.values(joins(plan)));
  const advice = (plan.advice ?? []).flatMap((a, i) => joined.has(i) ? [] : [
    { key: ADVICE + i, label: CATEGORY_LABELS[a.category] ?? a.category, hhmm: hhmm(a.at_local), utc: a.at_utc },
  ]);
  const rows = codeRows(plan);
  const items = [...rows.slice(0, rows.length - EVENING.length), ...advice, ...rows.slice(rows.length - EVENING.length)]
    .sort((a, b) => Date.parse(a.utc) - Date.parse(b.utc));
  let nextSet = false;
  return items.map((i) => {
    const passed = Date.parse(i.utc) <= now.getTime();
    const next = !passed && !nextSet;
    if (next) nextSet = true;
    return { ...i, passed, next };
  });
}

// adviceAt is the advice item a strip key names, or the one that joins that code row.
export function adviceAt(plan: Plan, key: string) {
  if (key.startsWith(ADVICE)) return plan.advice?.[Number(key.slice(ADVICE.length))];
  const i = joins(plan)[key];
  return i === undefined ? undefined : plan.advice?.[i];
}

// nowCard is the one thing to do now: the next item if it is within 3 hours;
// else what the last passed item means now, if it says anything; else the next
// item. Once bed has passed, bed's own words.
export function nowCard(plan: Plan, now: Date): { key: string; text: string } | null {
  const strip = dayStrip(plan, now);
  if (strip.length === 0) return null;
  const next = strip.find((s) => s.next);
  if (!next) {
    const bed = strip[strip.length - 1];
    return { key: bed.key, text: AFTER[bed.key] ?? BEFORE[bed.key](bed.hhmm) };
  }
  const ahead = Date.parse(next.utc) - now.getTime();
  if (ahead <= SOON_MS) return { key: next.key, text: before(plan, next, ahead) };
  const last = strip.filter((s) => s.passed).pop();
  if (last && AFTER[last.key]) return { key: last.key, text: AFTER[last.key] };
  return { key: next.key, text: before(plan, next, ahead) };
}

function before(plan: Plan, s: StripItem, aheadMs: number): string {
  const advice = adviceAt(plan, s.key);
  if (advice) return advice.text; // the checked sentence, as the worker kept it
  if (s.key === "bedtime_target" && aheadMs <= LIGHTS_OUT_MS) {
    return `Lights out in ${Math.max(1, Math.round(aheadMs / 60_000))} min`;
  }
  return (BEFORE[s.key] ?? ((t: string) => `${s.label} ${t}`))(s.hhmm);
}

// whyLines are an item's reasons in plain words. A busy block shows its start
// and end only: the page reads no other field of it, so no title can show.
export function whyLines(plan: Plan, key: string, tz: string): string[] {
  const advice = adviceAt(plan, key);
  const adviceWhy = advice ? advice.why.map((w) => w.text) : []; // texts the worker added: a recap line or a finding
  if (key.startsWith(ADVICE)) return adviceWhy;
  return [...adviceWhy, ...codeWhy(plan, key, tz)]; // a joined row: the advice's reasons, then the row's own
}

function codeWhy(plan: Plan, key: string, tz: string): string[] {
  const item = plan.day?.items.find((i) => i.key === key);
  if (item) return item.why.map((w) => whyLine(w, tz)).filter((l): l is string => l !== null);
  const about = (k: string) => plan.reasons.filter((r) => r.about === k).map((r) => r.text);
  const lines = about(key + "_local");
  if (key === "wind_down_start" || key === "bedtime_target") {
    lines.push(`Alarm ${hhmm(plan.wake_time_local)}`, ...about("wake_time_local"));
  }
  return lines;
}

function whyLine(w: Why, tz: string): string | null {
  if (w.source === "calendar" && w.start_utc && w.end_utc) return `Busy ${clock(w.start_utc, tz)}–${clock(w.end_utc, tz)}`;
  if (w.source === "research") return typeof w.text === "string" ? w.text : null;
  if (w.source === "your_nights" && w.fact && typeof w.value === "number") {
    const line = FACTS[w.fact];
    return line ? line(w.value) : null;
  }
  return null;
}

// Facts in minutes after 6 pm become a clock time; sleep becomes hours and minutes.
const FACTS: Record<string, (v: number) => string> = {
  last_night_total_sleep_minutes: (v) => `Slept ${duration(v * 60)}`,
  wake_today_minutes_after_6pm: (v) => `Woke at ${after6pm(v)}`,
  usual_wake_minutes_after_6pm: (v) => `You usually wake at ${after6pm(v)}`,
  first_commitment_minutes_after_6pm: (v) => `First commitment at ${after6pm(v)}`,
  target_wake_minutes_after_6pm: (v) => `Alarm ${after6pm(v)}`,
};

// after6pm floors to the minute, as the worker's clocks do (recap._clock).
export function after6pm(minutes: number): string {
  const m = (18 * 60 + Math.floor(minutes + 1e-6)) % (24 * 60);
  return `${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`;
}

// nowDetail is the line under the "Right now" title (plans/option-e-screen.md,
// Design 5): how long until the item, then its first reason. Once bed has
// passed, the alarm. When the card shows what a passed item means now, the
// next item and how long until it.
export function nowDetail(plan: Plan, key: string, now: Date, tz: string): string {
  const strip = dayStrip(plan, now);
  const next = strip.find((s) => s.next);
  if (!next) return `Wake at ${hhmm(plan.wake_time_local)}, in ${until(plan.wake_time_utc, now)}.`;
  const item = strip.find((s) => s.key === key);
  if (item && !item.passed) {
    const why = whyLines(plan, key, tz)[0];
    return `In ${until(item.utc, now)}.` + (why ? ` ${why}` : "");
  }
  return `Next: ${next.label} at ${next.hhmm}, in ${until(next.utc, now)}.`;
}
