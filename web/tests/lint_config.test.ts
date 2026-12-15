// W6 (plans/web-app.md): the page's lint, and the dev server stays on this machine.
import { test } from "node:test";
import assert from "node:assert/strict";
import { join } from "node:path";
import { findings, lintTree } from "../scripts/lint.ts";
import config from "../vite.config.ts";

const banned = [
  "sessionStorage.x; localStorage.setItem('t', v)",
  "const c = document.cookie",
  "console.log(token)",
  "<div dangerouslySetInnerHTML={{ __html: x }} />",
  "fetch('https://cdn.example.com/x.js')",
  "<link href=\"http://fonts.example.com/a.css\">",
  "// keep it out of localStorage",
];

test("each banned sample is one finding; local and SVG URLs are fine", () => {
  for (const s of banned) assert.equal(findings(s, "x.ts").length, 1, s);
  // Local and SVG URLs are fine.
  assert.equal(findings("const a = 'http://127.0.0.1:8080'; const b = 'http://localhost:5173';", "x.ts").length, 0);
  assert.equal(findings("<svg xmlns=\"http://www.w3.org/2000/svg\">", "x.tsx").length, 0);
});

test("the real page has no findings", () => {
  assert.deepEqual(lintTree(join(import.meta.dirname, "..")), []);
});

test("the dev server and preview listen on localhost:5173 only", () => {
  assert.equal(config.server?.host, "localhost");
  assert.equal(config.server?.port, 5173);
  assert.equal(config.server?.strictPort, true);
  assert.equal(config.preview?.host, "localhost");
  assert.equal(config.preview?.port, 5173);
  assert.equal(config.preview?.strictPort, true);
});
