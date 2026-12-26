// G9 (plans/mobile-app.md, Design 2): the phone imports web's logic, never
// copies it. No top-level declaration in mobile/src shares a name with a web
// lib export, and exactly one file makes the API client, from web's file.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";

const here = import.meta.dirname;
const DECL = /^(?:export\s+)?(?:async\s+)?(?:function|const|let|class|interface|type)\s+(\w+)/gm;

function files(dir: string, re: RegExp): string[] {
  return readdirSync(dir, { recursive: true })
    .map((f) => join(dir, f))
    .filter((f) => re.test(f) && statSync(f).isFile());
}

test("G9 no mobile declaration is named like a web lib export", () => {
  const web = new Set<string>();
  for (const f of files(join(here, "../../web/src/lib"), /\.ts$/)) {
    for (const m of readFileSync(f, "utf8").matchAll(/^export\s+(?:async\s+)?(?:function|const|let|class|interface|type)\s+(\w+)/gm)) web.add(m[1]);
  }
  assert.ok(web.size > 0);
  const clash: string[] = [];
  for (const f of files(join(here, "../src"), /\.tsx?$/)) {
    for (const m of readFileSync(f, "utf8").matchAll(DECL)) if (web.has(m[1])) clash.push(`${f}: ${m[1]}`);
  }
  assert.deepEqual(clash, []);
});

test("G9 exactly one file calls createApi(, and it imports it from web/src/lib/api.ts", () => {
  const callers = files(join(here, "../src"), /\.tsx?$/).filter((f) => readFileSync(f, "utf8").includes("createApi("));
  assert.equal(callers.length, 1, `callers: ${callers.join(", ")}`);
  assert.ok(callers[0].endsWith(join("src", "ui", "App.tsx")));
  assert.match(readFileSync(callers[0], "utf8"), /import \{[^}]*\bcreateApi\b[^}]*\} from "\.\.\/\.\.\/\.\.\/web\/src\/lib\/api\.ts"/);
});
