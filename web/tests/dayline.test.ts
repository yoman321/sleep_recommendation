// G10 (plans/option-e-screen.md, Design 8): the "Rest of today" timeline in px.
// 12:00 is 0, 28 px an hour, every px rounded to 1 decimal. Times are the
// mockup's: caffeine 14:00, workout 19:00, wind-down 21:45, bed 22:45, wake 06:45.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { PILL, ROW_H, SLEEP_PAD, SLEEP_ROW, TAG_GAP, TAG_H, dayline } from "../src/lib/dayline.ts";
import type { Dayline } from "../src/lib/dayline.ts";
import { last, px } from "./css_rules.ts";
import type { Plan } from "../src/lib/plan.ts";

const TZ = "Europe/Paris"; // UTC+1 in December
const base: Plan = JSON.parse(readFileSync(join(import.meta.dirname, "fixtures", "plan.json"), "utf8"));

// paris is a Paris wall time on the evening (12-14) or the morning after (12-15), as UTC.
function paris(hhmm: string, day = "2026-12-14"): string {
  return new Date(`${day}T${hhmm}:00+01:00`).toISOString().replace(".000Z", "Z");
}

function plan(o: Partial<Record<"caffeine" | "workout" | "wind" | "bed" | "wake", string>> = {}): Plan {
  const t = { caffeine: "14:00", workout: "19:00", wind: "21:45", bed: "22:45", wake: "06:45", ...o };
  const morning = (hhmm: string) => (hhmm < "12:00" ? "2026-12-15" : "2026-12-14");
  return {
    ...base, night: "2026-12-15", timezone: TZ,
    caffeine_cutoff_utc: paris(t.caffeine), caffeine_cutoff_local: `2026-12-14T${t.caffeine}`,
    workout_cutoff_utc: paris(t.workout), workout_cutoff_local: `2026-12-14T${t.workout}`,
    wind_down_start_utc: paris(t.wind), wind_down_start_local: `2026-12-14T${t.wind}`,
    bedtime_target_utc: paris(t.bed, morning(t.bed)), bedtime_target_local: `${morning(t.bed)}T${t.bed}`,
    wake_time_utc: paris(t.wake, "2026-12-15"), wake_time_local: `2026-12-15T${t.wake}`,
  };
}

const at = (hhmm: string, day = "2026-12-14") => new Date(paris(hhmm, day));

test("G10 the mockup's day: pills, blocks, labels, height, Now", () => {
  const d = dayline(plan(), at("12:40"), TZ);
  assert.ok(d);
  assert.equal(d.coffee?.top, 46);
  assert.equal(d.workout?.top, 186);
  assert.deepEqual(d.wind, { top: 273, height: 28 });
  assert.deepEqual(d.sleep, { top: 301, height: 224 });
  assert.equal(d.height, 560);
  assert.deepEqual(d.labels.map((l) => l.top), [-8, 160, 328, 496]);
  assert.equal(d.now, 11.7);
  assert.equal(dayline(plan(), at("02:00", "2026-12-15"), TZ)?.now, 385);
  assert.equal(dayline(plan(), at("09:00"), TZ)?.now, -7);
});

test("G10 pills keep apart and clear the wind block; short wind-down; late wake; early items", () => {
  assert.equal(dayline(plan({ workout: "21:15" }), at("12:40"), TZ)?.workout?.top, 231);
  const close = dayline(plan({ caffeine: "14:00", workout: "15:00" }), at("12:40"), TZ);
  assert.equal(close?.coffee?.top, 46);
  assert.equal(close?.workout?.top, 88);
  assert.deepEqual(dayline(plan({ wind: "22:30", bed: "22:45" }), at("12:40"), TZ)?.wind, { top: 273, height: 28 });
  assert.equal(dayline(plan({ wake: "10:00" }), at("12:40"), TZ)?.height, 644);
  assert.equal(dayline(plan({ caffeine: "11:00" }), at("12:40"), TZ)?.coffee?.top, 0);
  assert.equal(dayline(plan({ bed: "09:00" }), at("12:40"), TZ), null);
});

// G4 (plans/phone-section-tabs.md, Design 3): the Now tag never covers a time.
// rows are the time texts' boxes [top, bottom] in px, from dayline's own px
// and the heights styles.css sets.
function rows(d: Dayline): [number, number][] {
  const out: [number, number][] = [];
  for (const p of [d.coffee, d.workout]) if (p) out.push([p.top + (PILL - ROW_H) / 2, p.top + (PILL + ROW_H) / 2]);
  out.push([d.wind.top + (d.wind.height - ROW_H) / 2, d.wind.top + (d.wind.height + ROW_H) / 2]);
  out.push([d.sleep.top + SLEEP_PAD, d.sleep.top + SLEEP_PAD + SLEEP_ROW]);
  out.push([d.sleep.top + d.sleep.height - SLEEP_PAD - SLEEP_ROW, d.sleep.top + d.sleep.height - SLEEP_PAD]);
  return out;
}

// gapTo is the tag's distance to the nearest row (negative when they overlap).
function gapTo(t: number, rs: [number, number][]): number {
  return Math.min(...rs.map(([a, b]) => Math.max(a - (t + TAG_H), t - b)));
}

function minutes(): Date[] {
  const out: Date[] = [];
  for (let m = 12 * 60; m <= (24 + 6) * 60 + 45; m++) {
    const h = Math.floor(m / 60) % 24;
    const hhmm = `${String(h).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`;
    out.push(at(hhmm, m >= 24 * 60 ? "2026-12-15" : "2026-12-14"));
  }
  return out;
}

const FIXTURES: [string, Plan][] = [
  ["wind 22:00, bed 23:00", plan({ wind: "22:00", bed: "23:00" })],
  ["wind 23:30, bed 00:30", plan({ wind: "23:30", bed: "00:30" })],
  ["wind 22:30, bed 22:45", plan({ wind: "22:30", bed: "22:45" })],
  ["workout 21:15", plan({ workout: "21:15" })],
];

test("G4 the Now tag stays inside the line and clear of every time, at every minute", () => {
  const bad: string[] = [];
  for (const [name, p] of FIXTURES) {
    for (const now of minutes()) {
      const d = dayline(p, now, TZ);
      assert.ok(d, name);
      if (d.now < 0) continue;
      const t = d.nowTag;
      const rs = rows(d);
      const when = `${name} at ${now.toISOString()}`;
      if (!Number.isFinite(t)) { bad.push(`${when}: nowTag ${t}`); continue; }
      if (t < 0 || t > d.height - TAG_H) bad.push(`${when}: nowTag ${t} outside 0..${d.height - TAG_H}`);
      if (gapTo(t, rs) < TAG_GAP - 0.05) bad.push(`${when}: nowTag ${t} is ${gapTo(t, rs).toFixed(1)} px from a time`);
      // Nearest clear spot to the default (centred on the line), by brute force.
      const want = d.now - 4;
      let best = Infinity;
      for (let k = 0; k <= Math.round((d.height - TAG_H) * 10); k++) {
        const c = k / 10;
        if (gapTo(c, rs) >= TAG_GAP) best = Math.min(best, Math.abs(c - want));
      }
      if (Math.abs(t - want) > best + 0.1) bad.push(`${when}: nowTag ${t} is ${Math.abs(t - want).toFixed(1)} from ${want}, nearest clear is ${best.toFixed(1)}`);
    }
  }
  assert.deepEqual(bad.slice(0, 5), [], `${bad.length} minutes wrong`);
  // Where the default spot is clear, the tag stays there: 12:40 on the mockup day.
  assert.equal(dayline(plan(), at("12:40"), TZ)?.nowTag, 7.7);
});

test("G4 styles.css sets the heights dayline counts on", () => {
  assert.equal(px(last(".dl-now-tag", "height")), TAG_H);
  assert.equal(last(".dl-now-tag", "position"), "absolute");
  assert.equal(px(last(".dl-pill", "height")), PILL);
  assert.equal(px(last(".dl-pill", "line-height")), ROW_H);
  assert.equal(px(last(".dl-wind", "line-height")), ROW_H);
  assert.equal(px(last(".dl-sleep-row", "height")), SLEEP_ROW);
  assert.equal(px((last(".dl-sleep", "padding") ?? "").split(/\s+/)[0]), SLEEP_PAD);
});

test("G4 the screen places the tag at d.nowTag, outside the .dl-now row", () => {
  const src = readFileSync(join(import.meta.dirname, "..", "src", "ui", "Dashboard.tsx"), "utf8");
  const i = src.indexOf("dl-now-tag");
  assert.ok(i > 0, "dl-now-tag is on the screen");
  const tag = src.slice(src.lastIndexOf("<", i), src.indexOf(">", i));
  assert.match(tag, /d\.nowTag/);
  const row = src.indexOf('className="dl-now"');
  assert.ok(row > 0, "the .dl-now row is on the screen");
  const rowBody = src.slice(row, src.indexOf("</div>", row));
  assert.ok(!rowBody.includes("dl-now-tag"), "the tag is no longer inside .dl-now");
});
