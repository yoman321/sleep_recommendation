// N1 to N3 (plans/day-plan.md, phase 3): what to do right now, and why. The
// plan is the worker's fixed example (fixtures/day-plan.json, checked by W5):
// Toronto, evening 2026-12-15; wake 07:45, coffee 09:00, lunch 13:30,
// caffeine 14:35, workout 19:35, wind-down 22:35, bed 23:35.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { CATEGORY_LABELS, dayStrip, joins, nowCard, nowDetail, pickCurrent, whyLines } from "../src/lib/now.ts";
import { adviceShown } from "../src/lib/settings.ts";
import type { Plan, Recommendation } from "../src/lib/plan.ts";

const TZ = "America/Toronto";
const plan: Plan = JSON.parse(readFileSync(join(import.meta.dirname, "fixtures", "day-plan.json"), "utf8"));

// at is a Toronto wall time (UTC-5 in December) as a Date.
const at = (day: string, hhmm: string) => new Date(`${day}T${hhmm}:00-05:00`);

const row = (id: string, night: string, bedUtc: string, created = "2026-12-15T10:00:00Z"): Recommendation => ({
  id, night, plan: { ...plan, night, bedtime_target_utc: bedUtc }, confidence: "low", explanation: "x",
  explanation_source: "template", created_at: created,
});

// N1 ---------------------------------------------------------------------------

test("N1 pickCurrent: before last night's bed it is still that night; after, tonight's", () => {
  const rows = [
    row("n16-old", "2026-12-16", "2026-12-16T05:45:00Z", "2026-12-15T10:00:00Z"),
    row("n16", "2026-12-16", "2026-12-16T05:45:00Z", "2026-12-15T12:00:00Z"), // bed 00:45 on 12-16
    row("n17", "2026-12-17", "2026-12-17T04:35:00Z"),
  ];
  assert.equal(pickCurrent(rows, TZ, at("2026-12-16", "00:30"))?.id, "n16");
  assert.equal(pickCurrent(rows, TZ, at("2026-12-16", "00:50"))?.id, "n17");

  const evening = [row("n15", "2026-12-15", "2026-12-15T05:30:00Z"), row("n16", "2026-12-16", "2026-12-16T04:35:00Z")];
  assert.equal(pickCurrent(evening, TZ, at("2026-12-15", "23:20"))?.id, "n16");
  assert.equal(pickCurrent([evening[0]], TZ, at("2026-12-15", "23:20")), null);
  assert.equal(pickCurrent([], TZ, at("2026-12-15", "23:20")), null);
});

// N2 ---------------------------------------------------------------------------

test("N2 nowCard says one thing to do, by the time of day", () => {
  const want: [string, string, string][] = [
    ["08:00", "coffee_by", "Have your coffee by 09:00"],
    ["13:00", "lunch_by", "Eat lunch by 13:30"],
    ["16:00", "caffeine_cutoff", "No more coffee today. Decaf only."],
    ["20:00", "wind_down_start", "Start winding down at 22:35"],
    ["23:20", "bedtime_target", "Lights out in 15 min"],
  ];
  for (const [hhmm, key, text] of want) {
    assert.deepEqual(nowCard(plan, at("2026-12-15", hhmm)), { key, text }, hhmm);
  }
});

// N3 ---------------------------------------------------------------------------

test("N3 dayStrip: seven items in time order, one next", () => {
  const strip = dayStrip(plan, at("2026-12-15", "13:00"));
  assert.deepEqual(strip.map((s) => [s.key, s.hhmm]), [
    ["wake_daylight", "07:45"],
    ["coffee_by", "09:00"],
    ["lunch_by", "13:30"],
    ["caffeine_cutoff", "14:35"],
    ["workout_cutoff", "19:35"],
    ["wind_down_start", "22:35"],
    ["bedtime_target", "23:35"],
  ]);
  assert.equal(strip.filter((s) => s.passed).length, 2);
  assert.deepEqual(strip.filter((s) => s.next).map((s) => s.key), ["lunch_by"]);
  for (const hhmm of ["06:00", "08:00", "16:00", "23:20"]) {
    assert.equal(dayStrip(plan, at("2026-12-15", hhmm)).filter((s) => s.next).length, 1, hhmm);
  }
  assert.equal(dayStrip(plan, at("2026-12-15", "23:40")).filter((s) => s.next).length, 0);
});

test("N3 whyLines: busy times as start and end only, facts in plain words, never a title", () => {
  // The fixture plus an extra `title` key on a calendar reason: a key the page must never show.
  const p: Plan = JSON.parse(JSON.stringify(plan));
  const cal = p.day!.items.flatMap((i) => i.why).filter((w) => w.source === "calendar");
  assert.equal(cal.length, 2);
  for (const w of cal) (w as unknown as Record<string, string>).title = "Team standup";

  const coffee = whyLines(p, "coffee_by", TZ);
  assert.ok(coffee.includes("Busy 09:30–10:00"), coffee.join(" | "));
  assert.ok(coffee.includes("Slept 7 h 15 min"), coffee.join(" | "));
  assert.ok(whyLines(p, "lunch_by", TZ).includes("Busy 14:00–16:00"));
  assert.ok(whyLines(p, "bedtime_target", TZ).includes("Alarm 07:45"));
  assert.ok(whyLines(p, "wind_down_start", TZ).includes("Alarm 07:45"));
  for (const s of dayStrip(p, at("2026-12-15", "08:00"))) {
    const lines = whyLines(p, s.key, TZ);
    assert.ok(lines.length > 0, s.key);
    for (const line of lines) assert.ok(!line.includes("Team standup"), `${s.key}: ${line}`);
  }
});

// G9 (plans/recap-advice.md): advice in the strip and the card --------------------
// fixtures/advice-plan.json is recap_fixtures' example (checked by G10): light 07:45,
// caffeine 09:00, screens 21:30, then the 4 evening times.

const advicePlan: Plan = JSON.parse(readFileSync(join(import.meta.dirname, "fixtures", "advice-plan.json"), "utf8"));

// advice-fixes G5 (plans/advice-fixes.md): the code day items always show. An advice
// item at the same minute as a code row of its topic joins that row (code key and
// label, the advice's sentence and whys first); the rest get their own row.

const KEYS_8 = [
  "wake_daylight", "coffee_by", "lunch_by", "caffeine_cutoff", "workout_cutoff", "advice:2", "wind_down_start",
  "bedtime_target",
];

// moved is the plan with one advice item and/or one day item at another Toronto time.
function moved(advice: Record<number, [string, string]>, day: Record<string, [string, string]> = {}): Plan {
  const p = structuredClone(advicePlan);
  for (const [i, [local, utc]] of Object.entries(advice)) Object.assign(p.advice![Number(i)], { at_local: local, at_utc: utc });
  for (const [key, [local, utc]] of Object.entries(day)) {
    Object.assign(p.day!.items.find((x) => x.key === key)!, { at_local: local, at_utc: utc });
  }
  return p;
}

const AT_CUTOFF: [string, string] = ["2026-12-15T14:35", "2026-12-15T19:35:00Z"];

test("G5 dayStrip: code day items, joined advice, the rest of the advice, the evening times", () => {
  const strip = dayStrip(advicePlan, at("2026-12-15", "08:00"));
  assert.deepEqual(strip.map((s) => s.key), KEYS_8);
  assert.equal(strip.length, 8);
  assert.equal(strip.find((s) => s.next)?.key, "coffee_by");
  assert.equal(strip.filter((s) => s.next).length, 1);
  assert.deepEqual(strip.slice(0, 2).map((s) => s.label), ["Wake, get daylight", "Coffee by"]);
  assert.deepEqual(joins(advicePlan), { wake_daylight: 0, coffee_by: 1 });
  const utc = strip.map((s) => Date.parse(s.utc));
  assert.deepEqual(utc, [...utc].sort((a, b) => a - b));
});

test("G5 nowCard says the joined advice's sentence; whyLines are its whys, then the code row's", () => {
  assert.deepEqual(nowCard(advicePlan, at("2026-12-15", "08:00")), { key: "coffee_by", text: advicePlan.advice![1].text });
  const why = whyLines(advicePlan, "coffee_by", TZ);
  assert.deepEqual(why, [...advicePlan.advice![1].why.map((w) => w.text), "Slept 6 h 10 min", "Busy 09:30–10:00"]);
  assert.equal(why.length, 4);
  assert.deepEqual(whyLines(advicePlan, "advice:2", TZ), advicePlan.advice![2].why.map((w) => w.text));
});

test("G5 caffeine advice at the cutoff joins caffeine_cutoff; a passed joined row keeps its after words", () => {
  const p = moved({ 1: AT_CUTOFF });
  assert.deepEqual(dayStrip(p, at("2026-12-15", "08:00")).map((s) => s.key), KEYS_8);
  assert.deepEqual(nowCard(p, at("2026-12-15", "14:00")), { key: "caffeine_cutoff", text: p.advice![1].text });
  assert.deepEqual(nowCard(p, at("2026-12-15", "08:00")), { key: "coffee_by", text: "Have your coffee by 09:00" });
  assert.deepEqual(nowCard(p, at("2026-12-15", "16:00")), { key: "caffeine_cutoff", text: "No more coffee today. Decaf only." });
});

test("G5 advice at a time no code row has gets its own row", () => {
  const strip = dayStrip(moved({ 1: ["2026-12-15T10:30", "2026-12-15T15:30:00Z"] }), at("2026-12-15", "08:00"));
  assert.equal(strip.length, 9);
  assert.ok(strip.some((s) => s.key === "advice:1"));
  assert.ok(strip.some((s) => s.key === "coffee_by"));
});

test("G5 an item joins one row only: the first it matches", () => {
  const p = moved({ 1: AT_CUTOFF }, { coffee_by: AT_CUTOFF });
  assert.deepEqual(joins(p), { wake_daylight: 0, coffee_by: 1 });
  assert.equal(Object.keys(joins(p)).length, 2);
  assert.equal(dayStrip(p, at("2026-12-15", "08:00")).length, 8);
  // Its lines are its own exactly (plan Decisions 7: the row's own F005 reason is also advice[1]'s).
  const cut = whyLines(p, "caffeine_cutoff", TZ);
  assert.deepEqual(cut, whyLines({ ...p, advice: [] }, "caffeine_cutoff", TZ));
  for (const w of p.advice![1].why.filter((x) => x.source === "recap")) assert.ok(!cut.includes(w.text), w.text);
});

test("G9 the day-plan fixture, with no advice, is unchanged", () => {
  assert.deepEqual(dayStrip(plan, at("2026-12-15", "08:00")).map((s) => s.key), [
    "wake_daylight", "coffee_by", "lunch_by", "caffeine_cutoff", "workout_cutoff", "wind_down_start", "bedtime_target",
  ]);
});

test("G9 switch off: stored advice hides at once and the code day items show", () => {
  const strip = dayStrip(adviceShown(advicePlan, { ai_advice: false }), at("2026-12-15", "08:00"));
  assert.equal(strip.length, 7);
  assert.equal(strip.filter((s) => s.key.startsWith("advice:")).length, 0);
  assert.deepEqual(strip.map((s) => s.key), [
    "wake_daylight", "coffee_by", "lunch_by", "caffeine_cutoff", "workout_cutoff", "wind_down_start", "bedtime_target",
  ]);
  // On: two items join code rows, one has its own (advice-fixes G5).
  assert.equal(dayStrip(adviceShown(advicePlan, {}), at("2026-12-15", "08:00")).filter(
    (s) => s.key.startsWith("advice:")).length, 1);
});

test("switch off hides older tips too (build review 3)", () => {
  const old = { ...advicePlan, tips: [{ finding_id: "F005", text: "An older tip." }] } as typeof advicePlan;
  assert.equal(adviceShown(old, { ai_advice: false }).tips.length, 0);
  assert.equal(adviceShown(old, {}).tips.length, 1);
});

test("G9 CATEGORY_LABELS: the 8 categories", () => {
  assert.deepEqual(Object.keys(CATEGORY_LABELS), [
    "caffeine", "exercise", "nap", "light", "meal", "alcohol", "screens", "wind_down",
  ]);
  assert.ok(Object.values(CATEGORY_LABELS).every((l) => l.length > 0));
});

// G12 (plans/option-e-screen.md, Design 5): the line under the "Right now" title --

// DETAIL_PLAN: Paris, evening 2026-12-14; caffeine 14:00, workout 19:00, wind-down
// 21:45, bed 22:45, wake 06:45; no day items, no advice, one reason.
const PARIS = "Europe/Paris";
const DETAIL_PLAN: Plan = {
  ...plan, night: "2026-12-15", timezone: PARIS, day: null, advice: [], tips: [], warnings: [],
  caffeine_cutoff_local: "2026-12-14T14:00", caffeine_cutoff_utc: "2026-12-14T13:00:00Z",
  workout_cutoff_local: "2026-12-14T19:00", workout_cutoff_utc: "2026-12-14T18:00:00Z",
  wind_down_start_local: "2026-12-14T21:45", wind_down_start_utc: "2026-12-14T20:45:00Z",
  bedtime_target_local: "2026-12-14T22:45", bedtime_target_utc: "2026-12-14T21:45:00Z",
  wake_time_local: "2026-12-15T06:45", wake_time_utc: "2026-12-15T05:45:00Z",
  reasons: [{ about: "caffeine_cutoff_local", source: "research", text: "Caffeine lasts hours." }],
};

test("G12 nowDetail: how long until the item, then its first reason; after bed, the alarm", () => {
  const noon = new Date("2026-12-14T11:40:00Z"); // 12:40 Paris
  assert.equal(nowCard(DETAIL_PLAN, noon)?.key, "caffeine_cutoff");
  assert.equal(nowDetail(DETAIL_PLAN, "caffeine_cutoff", noon, PARIS), "In 1 h 20 min. Caffeine lasts hours.");
  assert.equal(nowDetail({ ...DETAIL_PLAN, reasons: [] }, "caffeine_cutoff", noon, PARIS), "In 1 h 20 min.");
  const late = new Date("2026-12-14T22:35:00Z"); // 23:35 Paris
  assert.equal(nowCard(DETAIL_PLAN, late)?.key, "bedtime_target");
  assert.equal(nowDetail(DETAIL_PLAN, "bedtime_target", late, PARIS), "Wake at 06:45, in 7 h 10 min.");
});
