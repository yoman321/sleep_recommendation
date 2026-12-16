// N1 to N3 (plans/day-plan.md, phase 3): what to do right now, and why. The
// plan is the worker's fixed example (fixtures/day-plan.json, checked by W5):
// Toronto, evening 2026-12-15; wake 07:45, coffee 09:00, lunch 13:30,
// caffeine 14:35, workout 19:35, wind-down 22:35, bed 23:35.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { dayStrip, nowCard, pickCurrent, whyLines } from "../src/lib/now.ts";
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
