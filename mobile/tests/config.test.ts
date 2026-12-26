// G1 (plans/mobile-app.md): the API base is a build setting. HTTPS for any
// host; plain HTTP only for this device; whole-string rules, no prefix match.
import { test } from "node:test";
import assert from "node:assert/strict";
import { baseCheck } from "../src/lib/config.ts";

const OK = [
  "https://sleep.example.org",
  "https://sleep.example.org:8443",
  "http://127.0.0.1:8090",
  "http://localhost:8090",
  "http://localhost",
  "http://[::1]:8090",
];

const BAD = [
  "http://192.168.1.5:8090",
  "http://sleep.example.org",
  "https://a.org/",
  "https://a.org/v1",
  "https://a.org?x=1",
  "https://u@a.org",
  "ftp://a.org",
  "sleep.example.org",
  "http://localhost.evil.org:8090",
  "http://127.0.0.1.evil.org",
  "http://127.0.0.1@evil.org",
  "https://",
  "HTTP://127.0.0.1:8090",
];

test("G1 baseCheck accepts 6 of 6 and keeps the string", () => {
  let n = 0;
  for (const v of OK) {
    const r = baseCheck(v);
    assert.deepEqual(r, { ok: true, base: v }, v);
    n++;
  }
  assert.equal(n, 6);
});

test("G1 baseCheck: unset and empty give the local dev gateway on 8090", () => {
  assert.deepEqual(baseCheck(undefined), { ok: true, base: "http://127.0.0.1:8090" });
  assert.deepEqual(baseCheck(""), { ok: true, base: "http://127.0.0.1:8090" });
});

test("G1 baseCheck refuses 13 of 13, each with a message", () => {
  let n = 0;
  for (const v of BAD) {
    const r = baseCheck(v);
    assert.equal(r.ok, false, v);
    if (!r.ok) assert.ok(r.message.length > 0, v);
    n++;
  }
  assert.equal(n, 13);
});
