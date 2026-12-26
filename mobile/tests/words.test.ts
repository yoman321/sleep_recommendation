// G6 (plans/mobile-app.md, Design 1): words copied from web's screens. The
// gate reads web's source, so a copy that drifts from web fails.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { ApiError } from "../../web/src/lib/api.ts";
import { greeting, longDay, message, zoneOk } from "../src/lib/words.ts";

const web = (p: string) => readFileSync(join(import.meta.dirname, "../../web/src/ui", p), "utf8");

test("G6 greeting matches web's bounds and words at 6 local times", () => {
  const line = web("Dashboard.tsx").split("\n").find((l) => l.includes('"Good night"'));
  assert.ok(line, "web's greeting line");
  const bounds = [...line.matchAll(/h < (\d+)/g)].map((m) => Number(m[1]));
  const words = [...line.matchAll(/"([^"]+)"/g)].map((m) => m[1]);
  assert.deepEqual(bounds, [5, 12, 18]);
  assert.equal(words.length, 4);
  // 2026-12-25 in New York is UTC−5.
  const at = (hh: number, mm: number) => new Date(Date.UTC(2026, 11, 25, hh + 5, mm));
  const cases: [Date, string][] = [
    [at(4, 59), words[0]],
    [at(5, 0), words[1]],
    [at(11, 59), words[1]],
    [at(12, 0), words[2]],
    [at(17, 59), words[2]],
    [at(18, 0), words[3]],
  ];
  let n = 0;
  for (const [now, want] of cases) {
    assert.equal(greeting("America/New_York", now), want, now.toISOString());
    n++;
  }
  assert.equal(n, 6);
  assert.deepEqual(words, ["Good night", "Good morning", "Good afternoon", "Good evening"]);
});

test("G6 longDay uses fixed English names", () => {
  assert.equal(longDay("2026-12-25"), "Friday, December 25");
  assert.equal(longDay("2027-02-28"), "Sunday, February 28");
});

test("G6 message gives web's 6 strings, word for word", () => {
  const src = web("common.tsx");
  const body = src.slice(src.indexOf("export function message"), src.indexOf("export function fieldOf"));
  const s = [...body.matchAll(/return "([^"]+)"/g)].map((m) => m[1]);
  assert.equal(s.length, 6, "web's message has 6 string returns");
  assert.equal(message(new ApiError(429, "rate_limited", "slow down")), s[0]);
  assert.equal(message(new ApiError(503, "not_configured", "Oura is not configured on this server")), s[1]);
  assert.equal(message(new ApiError(503, "not_configured", "Google Calendar is not configured on this server")), s[2]);
  assert.equal(message(new ApiError(503, "not_configured", "The demo is not configured on this server")), s[3]);
  assert.equal(message(new ApiError(503, "not_configured", "email is not configured on this server")), s[4]);
  assert.equal(message(new Error("boom")), s[5]);
  assert.equal(message(new ApiError(400, "invalid", "display_name is required", "display_name")), "Display_name is required");
});

test("G6 zoneOk", () => {
  assert.equal(zoneOk("Europe/Paris"), true);
  assert.equal(zoneOk("Mars/Base"), false);
  assert.equal(zoneOk(""), false);
});
