// Page lint (plans/web-app.md, Design 6): `make lint` runs it. It fails on
// anything that could leak the token or pull in an outside file: persistent
// web storage, cookies, console output, raw HTML, and any URL not on this
// machine. Comments are read too, so they must not use these words.
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";

export interface Finding {
  file: string;
  line: number;
  what: string;
}

const RULES: [RegExp, string][] = [
  [/\blocalStorage\b/, "localStorage keeps the token after the tab closes; use sessionStorage"],
  [/\bdocument\.cookie\b/, "no cookies"],
  [/\bconsole\./, "no console output: it can show tokens or health data"],
  [/\bdangerouslySetInnerHTML\b/, "model text renders as text, never HTML"],
];

const URL_RE = /\bhttps?:\/\/(\[[^\]\s]*\]|[^\s/'"`)<>:\[]+)/g;
const OK_HOSTS = new Set(["localhost", "127.0.0.1", "[::1]", "www.w3.org"]);

export function findings(text: string, file: string): Finding[] {
  const out: Finding[] = [];
  text.split("\n").forEach((line, i) => {
    for (const [re, what] of RULES) {
      if (re.test(line)) out.push({ file, line: i + 1, what });
    }
    for (const m of line.matchAll(URL_RE)) {
      if (!OK_HOSTS.has(m[1])) out.push({ file, line: i + 1, what: `outside URL (${m[1]}): the page loads nothing from other hosts` });
    }
  });
  return out;
}

// lintTree checks web/src and web/index.html under root.
export function lintTree(root: string): Finding[] {
  const src = join(root, "src");
  const files = readdirSync(src, { recursive: true })
    .map((f) => join(src, f))
    .filter((f) => /\.(ts|tsx|css|html)$/.test(f) && statSync(f).isFile());
  files.push(join(root, "index.html"));
  return files.flatMap((f) => findings(readFileSync(f, "utf8"), relative(root, f)));
}

if (import.meta.main) {
  const found = lintTree(join(import.meta.dirname, ".."));
  for (const f of found) process.stdout.write(`web/${f.file}:${f.line}: ${f.what}\n`);
  if (found.length > 0) process.exitCode = 1;
}
