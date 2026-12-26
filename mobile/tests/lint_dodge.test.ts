// Build review round 1, security #1 (plans/mobile-app.impl-review.md): the
// lint counts are not dodged by an alias, a space before the paren, a
// dynamic import, globalThis, Linking off the Privacy screen, or an
// openURL with another address.
import { test } from "node:test";
import assert from "node:assert/strict";
import { countFindings, lineFindings } from "../scripts/lint.ts";

type F = { file: string; text: string };

const BASE: F[] = [
  { file: "src/ui/App.tsx", text: "createApi({ base, fetch: (u, i) => fetch(u, i) });\n" },
  { file: "src/config.ts", text: "const v = process.env.EXPO_PUBLIC_API_URL;\n" },
  { file: "src/ui/Privacy.tsx", text: "Linking.openURL(SOURCE_URL);\n" },
  {
    file: "src/secure.ts",
    text: 'import * as SecureStore from "expo-secure-store";\nSecureStore.setItemAsync(k, v, { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY });\n',
  },
];

const with_ = (extra: F[], drop?: string) => [...BASE.filter((f) => f.file !== drop), ...extra];

test("a fetch: key is not a call; the base tree is clean", () => {
  assert.equal(countFindings(BASE).length, 0);
});

test("each dodge of a count gives exactly 1 finding", () => {
  const dodges: F[][] = [
    with_([{ file: "src/ui/Auth.tsx", text: "const f = fetch;\n" }]),
    with_([{ file: "src/ui/Auth.tsx", text: "await fetch (u);\n" }]),
    with_([{ file: "src/lib/store.ts", text: 'const s = await import("expo-secure-store");\n' }]),
    with_([{ file: "src/ui/Privacy.tsx", text: 'Linking.openURL("https://evil.example");\n' }], "src/ui/Privacy.tsx"),
    with_([{ file: "src/ui/Settings.tsx", text: "const o = Linking.openURL;\n" }]),
  ];
  for (const d of dodges) assert.equal(countFindings(d).length, 1, JSON.stringify(d.at(-1)));
});

test("globalThis anywhere, and Linking off the Privacy screen, are line findings", () => {
  assert.equal(lineFindings('globalThis["fe" + "tch"](u);', "src/ui/Auth.tsx").length, 1);
  assert.equal(lineFindings('import { Linking } from "react-native";', "src/ui/Dashboard.tsx").length, 1);
  assert.equal(lineFindings('import { Linking } from "react-native";', "src/ui/Privacy.tsx").length, 0);
});
