// G8 (plans/mobile-app.md, Design 4): the phone's lint. Web's rules, the
// phone's own bans, the one allowed outside URL, and the counts that pin
// where fetch, the build setting, the one outside link and the keychain live.
import { test } from "node:test";
import assert from "node:assert/strict";
import { join } from "node:path";
import { counts, countFindings, lineFindings, lintFiles, lintTree, treeFiles } from "../scripts/lint.ts";

const SRC = "https://github.com/yoman321/sleep_recommendation";

type F = { file: string; text: string };

// A tree that holds each counted call exactly once, in its own file.
const BASE: F[] = [
  { file: "src/ui/App.tsx", text: "const r = await fetch(u, i);\n" },
  { file: "src/config.ts", text: "const v = process.env.EXPO_PUBLIC_API_URL;\n" },
  { file: "src/ui/Privacy.tsx", text: "Linking.openURL(SOURCE_URL);\n" },
  {
    file: "src/secure.ts",
    text: 'import * as SecureStore from "expo-secure-store";\nSecureStore.setItemAsync(k, v, { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY });\n',
  },
];

const with_ = (extra: F[], drop?: string) => [...BASE.filter((f) => f.file !== drop), ...extra];

test("G8 each banned sample gives exactly 1 finding (11 phone rules, 4 web rules)", () => {
  const samples = [
    'import AsyncStorage from "@react-native-async-storage/async-storage";',
    'import { WebView } from "react-native-webview";',
    "el.innerHTML = text;",
    "sessionStorage.setItem(k, v);",
    "const t = d.toLocaleTimeString();",
    "const f = { hour12: true };",
    'const c = { hourCycle: "h12" };',
    "const x = new XMLHttpRequest();",
    "const k = w.energy_kcal;",
    "const h = w.avg_heart_rate;",
    "const c = calories;",
    "localStorage.getItem(k);",
    "document.cookie = c;",
    "console.log(x);",
    "<Text dangerouslySetInnerHTML={x} />",
  ];
  let n = 0;
  for (const s of samples) {
    assert.equal(lineFindings(s, "src/ui/X.tsx").length, 1, s);
    n++;
  }
  assert.equal(n, 15);
});

test("G8 the source URL passes only in src/lib/privacy.ts, and only exactly", () => {
  const lit = `export const SOURCE_URL = "${SRC}";`;
  assert.equal(lineFindings(lit, "src/lib/privacy.ts").length, 0);
  assert.equal(lineFindings(lit, "src/lib/words.ts").length, 1);
  assert.equal(lineFindings(`Linking.openURL("${SRC}");`, "src/ui/Privacy.tsx").length, 1);
  assert.equal(lineFindings('const u = "https://github.com/other";', "src/lib/privacy.ts").length, 1);
  assert.equal(lineFindings(`const u = "${SRC}" + "https://evil.example";`, "src/lib/privacy.ts").length, 1);
  assert.equal(lineFindings(`const u = "${SRC}/issues";`, "src/lib/privacy.ts").length, 1);
  assert.equal(lineFindings(`const u = "${SRC}-evil";`, "src/lib/privacy.ts").length, 1);
});

test("G8 counts: the base tree is clean; each off count is 1 finding", () => {
  assert.equal(countFindings(BASE).length, 0);
  assert.equal(countFindings(with_([{ file: "src/ui/Dashboard.tsx", text: "Linking.openURL(x);\n" }])).length, 1);
  assert.equal(counts(with_([{ file: "src/ui/Auth.tsx", text: "// fetch( is called only in App.tsx\n" }]))["fetch("], 1);
  assert.equal(counts(with_([{ file: "app.json", text: '{ "expo": { "plugins": ["expo-secure-store"] } }\n' }]))["expo-secure-store"], 1);
  const noOption = { file: "src/secure.ts", text: 'import * as SecureStore from "expo-secure-store";\nSecureStore.setItemAsync(k, v);\n' };
  assert.equal(countFindings(with_([noOption], "src/secure.ts")).length, 1);
  assert.equal(countFindings(with_([{ file: "src/lib/store.ts", text: 'import { getItem } from "expo-secure-store";\n' }])).length, 1);
  assert.equal(lintFiles(BASE).length, 0);
});

test("G8 the real tree: 0 findings, each counted call exactly once", () => {
  const root = join(import.meta.dirname, "..");
  assert.deepEqual(lintTree(root), []);
  const c = counts(treeFiles(root));
  assert.deepEqual(c, { "fetch(": 1, "process.env": 1, "openURL(": 1, "setItemAsync(": 1, "expo-secure-store": 1 });
});
