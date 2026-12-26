// G13 (plans/mobile-app.md, Design 6): the Privacy screen's words, fixed
// here word for word, each section backed by a rule in docs/project.md's
// Invariants, which must hold the phone's two new rules (I1, I2).
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { PRIVACY, SOURCE_URL } from "../src/lib/privacy.ts";

const SRC = "https://github.com/yoman321/sleep_recommendation";

const WANT: [string, string[]][] = [
  ["What is kept", [
    "Your email address, and your password only as a salted PBKDF2 hash.",
    "Your name, time zone, sleep need, morning prep time and settings.",
    "From Oura: your sleep, readiness, activity and workouts, and Oura's answers as they were received.",
    "From Google Calendar: only the start and end of busy times, never the title, people or place.",
    "Your own logs, your nights and your plans.",
    "A record of each sign-in mail sent to you, cleared once it is older than 24 hours, the next time the server sends a sign-in mail.",
  ]],
  ["Where", [
    "Everything above is kept in one database on the server that runs this app, not on your phone.",
    "Your phone keeps only your sign-in (a token and your user id), encrypted in its keychain (iPhone) or keystore (Android).",
  ]],
  ["Who can see it", [
    "The app shows your data only to someone signed in as you.",
    "Your Oura and Google keys are stored only encrypted and are never shown.",
    "Server logs never hold your data: only the kind of request, its status and how long it took.",
    "Sign-in codes reach you by email, through the server's mail service.",
    "Whoever runs the server can read its database.",
  ]],
  ["What is never sent", [
    "The app has no trackers, analytics or ads.",
    "AI advice is on unless you turn it off in Settings.",
    "With AI advice on, Claude (Anthropic) gets only the morning summary lines, never a table of your nights.",
    "With AI advice off, nothing is sent to Claude.",
    "A demo account is never sent to Claude.",
  ]],
  ["Delete everything", [
    "Settings, then Delete my account, removes your account and every row linked to it at once, Oura's raw answers and your sign-in mail records included.",
    "Signing out deletes your sign-in from this phone.",
  ]],
  ["Source code", ["The app's source code: " + SRC]],
];

const I1 = "The phone app keeps its token and user id only through expo-secure-store: on iOS in the keychain with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`, on Android encrypted with an Android Keystore key and, in an app build, kept out of backups by the `expo-secure-store` plugin. Never AsyncStorage, an unencrypted file, a URL or a log. It stays across restarts; signing out or deleting the account deletes it (`plans/mobile-app.md`).";
const I2 = "The phone app sends data only to the gateway: no analytics, trackers or ads. The one outside page it opens is the source link, on a tap (`mobile/scripts/lint.ts`).";

function invariants(): string {
  const doc = readFileSync(join(import.meta.dirname, "../../docs/project.md"), "utf8");
  const start = doc.indexOf("## Invariants");
  assert.ok(start >= 0);
  const end = doc.indexOf("\n## ", start + 1);
  return doc.slice(start, end < 0 ? undefined : end);
}

test("G13 6 sections, 21 lines, word for word", () => {
  assert.deepEqual(PRIVACY.map((s) => s.heading), WANT.map(([h]) => h));
  assert.deepEqual(PRIVACY.map((s) => s.lines), WANT.map(([, l]) => l));
  assert.equal(PRIVACY.flatMap((s) => s.lines).length, 21);
});

test("G13 every section cites a rule that docs/project.md's Invariants hold; I1 and I2 are there word for word", () => {
  const inv = invariants();
  assert.equal(PRIVACY.length, 6);
  for (const s of PRIVACY) assert.ok(s.cites.length >= 1, s.heading);
  const missing = PRIVACY.flatMap((s) => s.cites).filter((c) => !inv.includes(c));
  assert.deepEqual(missing, []);
  assert.equal([I1, I2].filter((x) => inv.includes(x)).length, 2);
});

test("G13 one outside URL: SOURCE_URL, once in the text and once in privacy.ts", () => {
  assert.equal(SOURCE_URL, SRC);
  const text = PRIVACY.flatMap((s) => s.lines).join("\n");
  assert.equal(text.split("https://").length - 1, 1);
  const src = readFileSync(join(import.meta.dirname, "../src/lib/privacy.ts"), "utf8");
  assert.equal(src.split("https://").length - 1, 1);
});
