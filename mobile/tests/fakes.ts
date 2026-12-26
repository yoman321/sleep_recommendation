// Fakes shared by the mobile gates: a secure-store backend that records every
// call, and a fetch that answers from a list.
import type { FetchFn } from "../../web/src/lib/api.ts";

export type Op = ["get" | "set" | "del", string];

export class FakeBackend {
  data = new Map<string, string>();
  ops: Op[] = [];
  failSet = false;
  failDelete = false;
  async get(k: string): Promise<string | null> {
    this.ops.push(["get", k]);
    return this.data.get(k) ?? null;
  }
  async set(k: string, v: string): Promise<void> {
    this.ops.push(["set", k]);
    if (this.failSet) throw new Error("keychain refused");
    this.data.set(k, v);
  }
  async delete(k: string): Promise<void> {
    this.ops.push(["del", k]);
    if (this.failDelete) throw new Error("keychain refused");
    this.data.delete(k);
  }
}

export interface Call {
  url: string;
  method: string;
  headers: Record<string, string>;
}

export function fakeFetch(answers: { status: number; body?: unknown }[]): { fetch: FetchFn; calls: Call[] } {
  const calls: Call[] = [];
  const fetch: FetchFn = async (url, init) => {
    calls.push({ url, method: String(init.method), headers: { ...(init.headers as Record<string, string>) } });
    const a = answers.shift() ?? { status: 500, body: { error: { code: "error", message: "no answer" } } };
    return new Response(a.status === 204 ? null : JSON.stringify(a.body ?? {}), { status: a.status, headers: { "Content-Type": "application/json" } });
  };
  return { fetch, calls };
}

export const BASE = "https://sleep.example.org";
export const TOKEN = "slp_" + "a".repeat(43);
export const UID = "11111111-2222-3333-4444-555555555555";
