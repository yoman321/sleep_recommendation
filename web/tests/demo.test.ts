// G17 (plans/demo-account.md): the demo calls and the connected rule. The
// screens (Auth.tsx, Settings.tsx) only call these; they are checked by hand.
import { test } from "node:test";
import assert from "node:assert/strict";
import { TOKEN_KEY, USER_KEY, createApi } from "../src/lib/api.ts";
import type { Connection, KeyValueStore } from "../src/lib/api.ts";
import { demoAvailable, isConnected } from "../src/lib/demo.ts";

const BASE = "http://127.0.0.1:8080";
const TOKEN = "slp_" + "d".repeat(43);
const UID = "11111111-2222-3333-4444-666666666666";

class MemStore implements KeyValueStore {
  m = new Map<string, string>();
  getItem(k: string) {
    return this.m.get(k) ?? null;
  }
  setItem(k: string, v: string) {
    this.m.set(k, v);
  }
  removeItem(k: string) {
    this.m.delete(k);
  }
}

interface Call {
  url: string;
  method: string;
  headers: Record<string, string>;
  body: unknown;
}

function setup(reply: { status: number; body?: unknown } | "throw") {
  const calls: Call[] = [];
  const storage = new MemStore();
  const fetch = async (url: string, init: RequestInit) => {
    const headers: Record<string, string> = {};
    new Headers(init.headers).forEach((v, k) => (headers[k] = v));
    calls.push({ url, method: init.method ?? "GET", headers, body: init.body });
    if (reply === "throw") throw new TypeError("network down");
    return new Response(JSON.stringify(reply.body ?? {}), { status: reply.status, headers: { "Content-Type": "application/json" } });
  };
  const api = createApi({ base: BASE, fetch, storage, onLoggedOut: () => {} });
  return { api, calls, storage };
}

test("demoStart: POST with no Authorization and no body; keeps exactly the 2 keys login keeps", async () => {
  const { api, calls, storage } = setup({ status: 200, body: { token: TOKEN, user_id: UID, expires_at: "2026-12-24T12:00:00Z" } });
  await api.demoStart();
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, BASE + "/v1/demo/start");
  assert.equal(calls[0].method, "POST");
  assert.equal(calls[0].headers["authorization"], undefined);
  assert.equal(calls[0].body, undefined);
  assert.deepEqual([...storage.m.keys()].sort(), [TOKEN_KEY, USER_KEY].sort());
  assert.equal(storage.getItem(TOKEN_KEY), TOKEN);
  assert.equal(storage.getItem(USER_KEY), UID);
});

test("demoAvailable reads available, and is false on a 503 or a network error", async () => {
  const on = setup({ status: 200, body: { available: true } });
  assert.equal(await demoAvailable(on.api), true);
  assert.equal(on.calls[0].url, BASE + "/v1/demo");
  assert.equal(on.calls[0].headers["authorization"], undefined);
  assert.equal(await demoAvailable(setup({ status: 200, body: { available: false } }).api), false);
  assert.equal(await demoAvailable(setup({ status: 503, body: { error: { code: "not_configured", message: "off" } } }).api), false);
  assert.equal(await demoAvailable(setup("throw").api), false);
});

test("isConnected: active with no tokens counts only for a demo user", () => {
  const noTokens: Connection = { provider: "oura", status: "active", has_tokens: false, missing_scopes: null };
  const tokens: Connection = { ...noTokens, has_tokens: true };
  assert.equal(isConnected(noTokens, { is_demo: true }), true);
  assert.equal(isConnected(noTokens, { is_demo: false }), false);
  assert.equal(isConnected(tokens, { is_demo: false }), true);
  assert.equal(isConnected({ ...noTokens, status: "pending" }, { is_demo: true }), false);
  assert.equal(isConnected(null, { is_demo: true }), false);
});
