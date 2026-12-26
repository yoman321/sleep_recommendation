// W2 (plans/web-app.md): days, clock times and numbers.
import { test } from "node:test";
import assert from "node:assert/strict";
import { addDays, clock, dayRange, hhmm, tonight, until, zonedToday } from "../src/lib/time.ts";
import { DASH, duration, num, tooMany } from "../src/lib/format.ts";

const TO = "America/Toronto";
const hours = (r: { from: string; to: string }) => (Date.parse(r.to) - Date.parse(r.from)) / 3600_000;

test("today in the person's zone", () => {
  assert.equal(zonedToday(TO, new Date("2026-12-15T03:30:00Z")), "2026-12-14");
  assert.equal(zonedToday(TO, new Date("2026-12-15T05:00:00Z")), "2026-12-15");
  assert.equal(zonedToday("UTC", new Date("2026-12-15T03:30:00Z")), "2026-12-15");
});

test("a local day is its two local midnights, in UTC", () => {
  const d = dayRange(TO, "2026-12-14");
  assert.deepEqual(d, { from: "2026-12-14T05:00:00Z", to: "2026-12-15T05:00:00Z" });
  assert.equal(hours(d), 24);
  assert.equal(hours(dayRange(TO, "2026-03-08")), 23);
  assert.equal(hours(dayRange(TO, "2026-11-01")), 25);
});

test("tonight is today plus one, the worker's night", () => {
  assert.equal(tonight(TO, new Date("2026-12-15T03:30:00Z")), "2026-12-15");
  assert.equal(addDays("2026-12-31", 1), "2027-01-01");
  assert.equal(addDays("2026-03-01", -1), "2026-02-28");
});

test("clock times", () => {
  assert.equal(clock("2026-12-15T12:05:00Z", TO), "07:05");
  assert.equal(clock("2026-12-15T05:30:00Z", TO), "00:30");
  assert.equal(hhmm("2026-12-15T00:30"), "00:30");
});

test("time left", () => {
  const now = new Date("2026-12-15T10:00:00Z");
  assert.equal(until("2026-12-15T12:15:00Z", now), "2 h 15 min");
  assert.equal(until("2026-12-15T10:45:00Z", now), "45 min");
  assert.equal(until("2026-12-15T09:00:00Z", now), "passed");
});

test("numbers, never 0 for a missing value", () => {
  assert.equal(num(9312), "9,312");
  assert.equal(num(null), DASH);
  assert.equal(num(undefined), DASH);
  assert.equal(num(0), "0");
  assert.equal(duration(27000), "7 h 30 min");
  assert.equal(duration(8100), "2 h 15 min");
  assert.equal(duration(3600), "1 h");
  assert.equal(duration(null), DASH);
});

test("G7 the wait after too many tries: seconds, then minutes from 120 s", () => {
  const cases: [number, string][] = [
    [1, "1 second"],
    [25, "25 seconds"],
    [119, "119 seconds"],
    [120, "2 minutes"],
    [1141, "20 minutes"],
  ];
  for (const [s, want] of cases) assert.equal(tooMany(s), `Too many tries. Wait ${want}, then try again.`);
});
