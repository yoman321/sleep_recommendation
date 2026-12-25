// G10 (plans/option-e-screen.md, Design 8): the "Rest of today" timeline in px.
// 12:00 is 0, 28 px an hour, every px rounded to 1 decimal. Times are the
// mockup's: caffeine 14:00, workout 19:00, wind-down 21:45, bed 22:45, wake 06:45.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { dayline } from "../src/lib/dayline.ts";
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
