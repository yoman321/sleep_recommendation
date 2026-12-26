// Phone lint (plans/mobile-app.md, Design 4): `make lint` runs it. Web's
// rules and its outside-URL check on every line, the phone's own bans, the
// one allowed outside URL (only in src/lib/privacy.ts), counts that pin where
// fetch, the build setting, the outside link and the keychain live, and the
// no-copy check against web's lib. This file and the tests are not walked:
// they hold the banned words as samples.
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { findings } from "../../web/scripts/lint.ts";
import type { Finding } from "../../web/scripts/lint.ts";

type F = { file: string; text: string };

const SOURCE_URL = "https://github.com/yoman321/sleep_recommendation";
const PRIVACY_FILE = "src/lib/privacy.ts";
// The source URL passes only when nothing that could extend it follows.
const SOURCE_EXACT = new RegExp(SOURCE_URL.replace(/[.*+?^${}()|[\]\\/]/g, "\\$&") + "(?=$|[\\s\"'`),;<>])", "g");

const RULES: [RegExp, string][] = [
  [/\bAsyncStorage\b/, "AsyncStorage is plain storage; the token lives only in the keychain (src/secure.ts)"],
  [/webview/i, "no WebView: plan and model text shows as plain text only"],
  [/\binnerHTML\b/, "no HTML: text shows as plain text only"],
  [/\bsessionStorage\b/, "no web storage on the phone"],
  [/\btoLocale\w*String\b/, "times and numbers come from web's lib, 24-hour, in the person's zone"],
  [/\bhour12\b/, "times are 24-hour"],
  [/\bh12\b/, "times are 24-hour"],
  [/\bXMLHttpRequest\b/, "all API calls go through createApi"],
  [/\benergy_kcal\b/, "only data that can change sleep: no calories"],
  [/\bavg_heart_rate\b/, "only data that can change sleep: no heart-rate series"],
  [/\bcalories\b/, "only data that can change sleep: no calories"],
  [/\bglobalThis\b/, "no globalThis: it reaches fetch and other calls around the counts below"],
];

// Linking opens outside pages, so only the Privacy screen may name it.
const LINKING = /\bLinking\b/;
const LINKING_HOME = "src/ui/Privacy.tsx";

// lineFindings checks each line of text, as the file at path (relative to mobile/).
export function lineFindings(text: string, file: string): Finding[] {
  const out: Finding[] = [];
  text.split("\n").forEach((raw, i) => {
    const line = file === PRIVACY_FILE ? raw.replace(SOURCE_EXACT, "") : raw;
    for (const f of findings(line, file)) out.push({ ...f, line: i + 1 });
    for (const [re, what] of RULES) if (re.test(raw)) out.push({ file, line: i + 1, what });
    if (file !== LINKING_HOME && isCode(file) && LINKING.test(raw)) out.push({ file, line: i + 1, what: `Linking only in ${LINKING_HOME}: the one outside page is the source link` });
  });
  return out;
}

const isCode = (file: string) => /\.tsx?$/.test(file);
const isComment = (line: string) => /^\s*(\/\/|\/\*|\*)/.test(line);
const IMPORT_STORE = /from\s+["']expo-secure-store["']|(?:require|import)\s*\(\s*["']expo-secure-store["']\s*\)/;

interface Hit {
  file: string;
  line: string;
}

function hits(files: F[], re: RegExp): Hit[] {
  const out: Hit[] = [];
  for (const f of files) {
    if (!isCode(f.file)) continue;
    for (const line of f.text.split("\n")) {
      if (isComment(line)) continue;
      for (const _ of line.matchAll(re)) out.push({ file: f.file, line });
    }
  }
  return out;
}

// Each name counts with or without a call after it (`fetch (`, `const f =
// fetch`), so an alias is a second hit; `fetch:` as an object key is not one.
const COUNTED: [string, RegExp, string][] = [
  ["fetch(", /\bfetch\b(?!\s*:)/g, "src/ui/App.tsx"],
  ["process.env", /\bprocess\.env\b/g, "src/config.ts"],
  ["openURL(", /\bopenURL\b/g, "src/ui/Privacy.tsx"],
  ["setItemAsync(", /\bsetItemAsync\b/g, "src/secure.ts"],
];
// The line that holds the pinned call must also hold this.
const SAME_LINE: Record<string, string> = { "setItemAsync(": "WHEN_UNLOCKED_THIS_DEVICE_ONLY", "openURL(": "SOURCE_URL" };

function importers(files: F[]): string[] {
  return files.filter((f) => isCode(f.file) && f.text.split("\n").some((l) => !isComment(l) && IMPORT_STORE.test(l))).map((f) => f.file);
}

// counts is how often each pinned call appears in code, comments skipped.
export function counts(files: F[]): Record<string, number> {
  const out: Record<string, number> = {};
  for (const [name, re] of COUNTED) out[name] = hits(files, re).length;
  out["expo-secure-store"] = importers(files).length;
  return out;
}

// countFindings: each pinned call exactly once, in its own file.
export function countFindings(files: F[]): Finding[] {
  const out: Finding[] = [];
  for (const [name, re, home] of COUNTED) {
    const h = hits(files, re);
    const must = SAME_LINE[name];
    const ok = h.length === 1 && h[0].file === home && (!must || h[0].line.includes(must));
    if (!ok) {
      const extra = must ? `, with ${must}` : "";
      out.push({ file: home, line: 0, what: `${name} must appear exactly once, in ${home}${extra}; found ${h.length}` });
    }
  }
  const imp = importers(files);
  if (imp.length !== 1 || imp[0] !== "src/secure.ts") {
    out.push({ file: "src/secure.ts", line: 0, what: `only src/secure.ts may import expo-secure-store; found: ${imp.join(", ") || "none"}` });
  }
  return out;
}

export function lintFiles(files: F[]): Finding[] {
  return [...files.flatMap((f) => lineFindings(f.text, f.file)), ...countFindings(files)];
}

// treeFiles are the phone's own files: src, index.ts and app.json.
export function treeFiles(root: string): F[] {
  const src = join(root, "src");
  const paths = readdirSync(src, { recursive: true })
    .map((f) => join(src, f))
    .filter((f) => /\.(ts|tsx)$/.test(f) && statSync(f).isFile());
  paths.push(join(root, "index.ts"), join(root, "app.json"));
  return paths.map((p) => ({ file: relative(root, p).split("\\").join("/"), text: readFileSync(p, "utf8") }));
}

// copyFindings: a top-level declaration named like a web lib export is a copy.
function copyFindings(root: string, files: F[]): Finding[] {
  const lib = join(root, "..", "web", "src", "lib");
  const web = new Set<string>();
  for (const f of readdirSync(lib, { recursive: true }).filter((f) => f.endsWith(".ts"))) {
    for (const m of readFileSync(join(lib, f), "utf8").matchAll(/^export\s+(?:async\s+)?(?:function|const|let|class|interface|type)\s+(\w+)/gm)) web.add(m[1]);
  }
  const out: Finding[] = [];
  for (const f of files.filter((x) => isCode(x.file))) {
    f.text.split("\n").forEach((line, i) => {
      const m = line.match(/^(?:export\s+)?(?:async\s+)?(?:function|const|let|class|interface|type)\s+(\w+)/);
      if (m && web.has(m[1])) out.push({ file: f.file, line: i + 1, what: `${m[1]} is a web lib export: import it from web/src/lib, never copy it` });
    });
  }
  return out;
}

export function lintTree(root: string): Finding[] {
  const files = treeFiles(root);
  return [...lintFiles(files), ...copyFindings(root, files)];
}

if (import.meta.main) {
  const found = lintTree(join(import.meta.dirname, ".."));
  for (const f of found) process.stdout.write(`mobile/${f.file}:${f.line}: ${f.what}\n`);
  if (found.length > 0) process.exitCode = 1;
}
