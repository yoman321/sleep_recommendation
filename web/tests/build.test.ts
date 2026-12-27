// G6 (plans/public-web.md, D3): what a production build calls, and that the
// built page fits the gateway's CSP and LoadPage.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync } from "node:fs";
import { join } from "node:path";
import { build } from "vite";
import type { InlineConfig } from "vite";

const root = join(import.meta.dirname, "..");

// files builds in memory and gives each output file's text by name.
async function files(config: InlineConfig): Promise<Map<string, string>> {
  const out = await build({ root, logLevel: "silent", ...config, build: { ...config.build, write: false } });
  const all = new Map<string, string>();
  for (const o of Array.isArray(out) ? out : [out]) {
    if (!("output" in o)) throw new Error("vite gave a watcher");
    for (const f of o.output) all.set(f.fileName, f.type === "chunk" ? f.code : String(f.source));
  }
  return all;
}

test("G6 the built page calls its own origin, even with a local VITE_API_URL set", async () => {
  const out = await files({
    define: { "import.meta.env.VITE_API_URL": JSON.stringify("http://localhost:18080") },
    build: { lib: { entry: join(root, "src/config.ts"), formats: ["es"], fileName: "config" } },
  });
  assert.equal(out.size, 1);
  const mod = (await import("data:text/javascript," + encodeURIComponent([...out.values()][0]))) as { API_BASE: string };
  assert.equal(mod.API_BASE, "");
});

test("G6 guard: only index.html, scripts and styles, with nothing inline and nothing fetched from CSS", async () => {
  let inPublic: string[] = [];
  try {
    inPublic = readdirSync(join(root, "public"), { recursive: true });
  } catch (e) {
    if ((e as { code?: string }).code !== "ENOENT") throw e; // no such folder is what we want
  }
  assert.deepEqual(inPublic, [], "web/public is copied as is, and LoadPage does not serve it");

  const out = await files({});
  const names = [...out.keys()];
  assert.ok(names.includes("index.html"));
  for (const n of names) if (n !== "index.html") assert.match(n, /^assets\/[\w-]+-[\w-]{8}\.(js|css)$/);

  const html = out.get("index.html")!;
  assert.deepEqual([...html.matchAll(/<script\b[^>]*>/g)].length, 1);
  assert.match(html, /<script\b[^>]* src="\/assets\/[^"]+\.js"[^>]*><\/script>/);
  assert.equal(/<style|\sstyle=|\son\w+=/i.test(html), false);
  const css = names.filter((n) => n.endsWith(".css"));
  assert.equal(css.length, 1);
  assert.equal(/url\(|@import/i.test(out.get(css[0])!), false);
});
