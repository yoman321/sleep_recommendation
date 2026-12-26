// W1 (plans/web-app.md): the API client. A fake fetch records each call; a
// fake storage stands in for sessionStorage.
import { test } from "node:test";
import assert from "node:assert/strict";
import { ApiError, TOKEN_KEY, USER_KEY, apiBase, createApi, oneRefresh, readUrls } from "../src/lib/api.ts";
import type { KeyValueStore, User } from "../src/lib/api.ts";
import { gcalReturn } from "../src/lib/onboarding.ts";

const BASE = "http://127.0.0.1:8080";
const TOKEN = "slp_" + "a".repeat(43);
const UID = "11111111-2222-3333-4444-555555555555";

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
  body: string | null;
}

type Reply = { status: number; body?: unknown; type?: string; headers?: Record<string, string> } | "throw";

function setup(replies: Reply[], loggedIn = true) {
  const calls: Call[] = [];
  const storage = new MemStore();
  if (loggedIn) {
    storage.setItem(TOKEN_KEY, TOKEN);
    storage.setItem(USER_KEY, UID);
  }
  let loggedOut = 0;
  const fetch = async (url: string, init: RequestInit) => {
    const headers: Record<string, string> = {};
    new Headers(init.headers).forEach((v, k) => (headers[k] = v));
    calls.push({ url, method: init.method ?? "GET", headers, body: typeof init.body === "string" ? init.body : null });
    const r = replies.shift() ?? { status: 200, body: {} };
    if (r === "throw") throw new TypeError("network down");
    if (r.status === 204) return new Response(null, { status: 204 });
    const text = r.type === "text/html" ? String(r.body) : JSON.stringify(r.body ?? {});
    return new Response(text, { status: r.status, headers: { "Content-Type": r.type ?? "application/json", ...r.headers } });
  };
  const api = createApi({ base: BASE, fetch, storage, onLoggedOut: () => loggedOut++ });
  return { api, calls, storage, loggedOut: () => loggedOut };
}

const tokenReply = { status: 200, body: { token: TOKEN, user_id: UID, expires_at: "2027-03-15T00:00:00Z" } };
const me: User = { id: UID, display_name: "Pat", timezone: "America/Toronto", prep_minutes: 45, default_sleep_need_minutes: 450, settings: { onboarding_step: "done" } };

test("login: one JSON POST, no Authorization, then the token is kept", async () => {
  const { api, calls, storage } = setup([tokenReply], false);
  await api.login({ email: "pat@example.com", password: "pw-0123456789" });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, BASE + "/v1/auth/login");
  assert.equal(calls[0].method, "POST");
  assert.equal(calls[0].headers["content-type"], "application/json");
  assert.equal(calls[0].headers["authorization"], undefined);
  assert.equal(storage.m.size, 2);
  assert.equal(storage.getItem(TOKEN_KEY), TOKEN);
  assert.equal(storage.getItem(USER_KEY), UID);
});

test("me: Bearer header, never the token in the URL", async () => {
  const { api, calls } = setup([{ status: 200, body: me }]);
  const got = await api.me();
  assert.equal(got.id, UID);
  assert.equal(calls[0].url, BASE + "/v1/me");
  assert.equal(calls[0].headers["authorization"], "Bearer " + TOKEN);
  assert.equal(calls[0].url.includes(TOKEN), false);
});

test("a 401 on a token route logs out once; a 401 from login does not", async () => {
  const t = setup([{ status: 401, body: { error: { code: "unauthorized", message: "x" } } }]);
  await assert.rejects(t.api.me(), (e: unknown) => e instanceof ApiError && e.status === 401);
  assert.equal(t.storage.m.size, 0);
  assert.equal(t.loggedOut(), 1);

  const l = setup([{ status: 401, body: { error: { code: "invalid_login", message: "wrong email or password" } } }]);
  await assert.rejects(l.api.login({ email: "a@b.co", password: "x" }), (e: unknown) => e instanceof ApiError && e.code === "invalid_login");
  assert.equal(l.storage.m.size, 2);
  assert.equal(l.loggedOut(), 0);
});

test("a non-JSON answer or a failed fetch is a network error", async () => {
  const h = setup([{ status: 502, body: "<html>bad gateway</html>", type: "text/html" }]);
  await assert.rejects(h.api.me(), (e: unknown) => e instanceof ApiError && e.code === "network");
  const t = setup(["throw"]);
  await assert.rejects(t.api.me(), (e: unknown) => e instanceof ApiError && e.code === "network");
});

test("errors keep the code and the field", async () => {
  const { api } = setup([{ status: 400, body: { error: { code: "wrong_password", message: "m", field: "current_password" } } }]);
  await assert.rejects(api.changePassword("a", "b"), (e: unknown) => e instanceof ApiError && e.status === 400 && e.code === "wrong_password" && e.field === "current_password");
});

test("logout: one call, storage empty whatever the answer", async () => {
  for (const reply of [{ status: 204 }, { status: 500, body: { error: { code: "internal", message: "x" } } }, "throw"] as Reply[]) {
    const { api, calls, storage } = setup([reply]);
    await api.logout();
    assert.equal(calls.length, 1);
    assert.equal(calls[0].url, BASE + "/v1/me/logout");
    assert.equal(calls[0].method, "POST");
    assert.equal(calls[0].headers["authorization"], "Bearer " + TOKEN);
    assert.equal(storage.m.size, 0);
  }
});

test("change password keeps the new token", async () => {
  const next = "slp_" + "b".repeat(43);
  const { api, calls, storage } = setup([{ status: 200, body: { token: next, user_id: UID, expires_at: "x" } }]);
  await api.changePassword("old-password-1", "new-password-2");
  assert.equal(calls[0].url, BASE + "/v1/me/password");
  assert.deepEqual(JSON.parse(calls[0].body ?? ""), { current_password: "old-password-1", new_password: "new-password-2" });
  assert.equal(storage.getItem(TOKEN_KEY), next);
});

test("updateUser sends all five fields, so PUT keeps the ones not changed", async () => {
  const { api, calls } = setup([{ status: 200, body: me }]);
  await api.updateUser(me, { display_name: "Sam" });
  assert.equal(calls[0].method, "PUT");
  assert.equal(calls[0].url, BASE + "/v1/users/" + UID);
  const sent = JSON.parse(calls[0].body ?? "");
  assert.deepEqual(Object.keys(sent).sort(), ["default_sleep_need_minutes", "display_name", "prep_minutes", "settings", "timezone"]);
  assert.equal(sent.display_name, "Sam");
  assert.equal(sent.prep_minutes, 45);
  assert.equal(sent.default_sleep_need_minutes, 450);
  assert.equal(sent.timezone, "America/Toronto");
});

test("apiBase takes local origins only", () => {
  assert.equal(apiBase(undefined), "http://127.0.0.1:8080");
  assert.equal(apiBase(""), "http://127.0.0.1:8080");
  assert.equal(apiBase("http://localhost:18080"), "http://localhost:18080");
  assert.throws(() => apiBase("https://example.com"));
  assert.throws(() => apiBase("http://localhost:8080/api"));
});

const NOW = new Date("2026-12-15T17:00:00Z");
const U = BASE + "/v1/users/" + UID;
const DAY_F = "2026-12-15T05%3A00%3A00Z";
const DAY_T = "2026-12-16T05%3A00%3A00Z";

// G1 (plans/sleep-focus-page.md): no steps, calories or heart rate; 29 nights
// and the manual logs instead.
test("G1 the dashboard reads exactly these URLs", () => {
  const urls = readUrls(BASE, UID, "America/Toronto", NOW);
  assert.deepEqual(urls, {
    // N4 (plans/day-plan.md): nights D and D+1, so after midnight last night's plan is still found.
    tonight: U + "/recommendations?from=2026-12-15&to=2026-12-17&limit=50",
    latest: U + "/recommendations?limit=1",
    workouts: U + "/workouts?from=" + DAY_F + "&to=" + DAY_T + "&limit=50",
    lastNight: U + "/nights/2026-12-15/detail",
    nights: U + "/nights?from=2026-11-17&to=2026-12-16&limit=29",
    logs: U + "/manual-logs?from=2026-12-14&to=2026-12-17&limit=100",
    connections: U + "/connections",
  });
  for (const v of Object.values(urls)) {
    for (const w of ["daily_activity", "time-series", "heart_rate"]) assert.equal(v.includes(w), false, v);
  }
  const { api } = setup([]);
  assert.equal("stepsWeek" in api, false);
  assert.equal("heartRate" in api, false);
  assert.equal(typeof api.recentNights, "function");
  assert.equal(typeof api.restedLogs, "function");
});

// G13: both reads send the token as Bearer and keep only the keys the page uses.
test("G13 restedLogs and recentNights: one Bearer GET each; the note never comes back", async () => {
  const log = {
    id: "l1", user_id: UID, source: "manual", source_id: "s1", kind: "rested_rating", occurred_at: "2026-12-15T12:00:00Z",
    tz: "America/Toronto", value: 2, note: "private", created_at: "2026-12-15T12:00:00Z", updated_at: "2026-12-15T12:00:00Z",
  };
  const a = setup([{ status: 200, body: { items: [log] } }]);
  const logs = typeof a.api.restedLogs === "function" ? await a.api.restedLogs(me, NOW) : null;
  assert.equal(a.calls.length, 1);
  assert.equal(a.calls[0].url, U + "/manual-logs?from=2026-12-14&to=2026-12-17&limit=100");
  assert.equal(a.calls[0].headers["authorization"], "Bearer " + TOKEN);
  assert.deepEqual(logs, [{ kind: "rested_rating", occurred_at: "2026-12-15T12:00:00Z", tz: "America/Toronto", value: 2 }]);
  assert.equal(JSON.stringify(logs).includes("private"), false);

  const row = {
    id: "n1", user_id: UID, day: "2026-12-15", main_sleep_id: null, label_version: "v1", labels: { total_sleep_minutes: 420 },
    flags: { usable_for_baseline: true }, computed_at: "2026-12-15T12:00:00Z", created_at: "2026-12-15T12:00:00Z", updated_at: "2026-12-15T12:00:00Z",
  };
  const b = setup([{ status: 200, body: { items: [row] } }]);
  const rows = typeof b.api.recentNights === "function" ? await b.api.recentNights(me, NOW) : null;
  assert.equal(b.calls.length, 1);
  assert.equal(b.calls[0].url, U + "/nights?from=2026-11-17&to=2026-12-16&limit=29");
  assert.equal(b.calls[0].headers["authorization"], "Bearer " + TOKEN);
  assert.deepEqual(rows, [{ day: "2026-12-15", labels: { total_sleep_minutes: 420 }, flags: { usable_for_baseline: true } }]);
  assert.equal(Object.keys(rows?.[0] ?? {}).length, 3);
});

test("tonight falls back to the latest plan when tonight has none", async () => {
  const row = { id: "r1", night: "2026-12-14", plan: {}, confidence: "low", explanation: "x", explanation_source: "template", created_at: "2026-12-14T03:00:00Z" };
  const { api, calls } = setup([{ status: 200, body: { items: [] } }, { status: 200, body: { items: [row] } }]);
  const got = await api.tonight(me, NOW);
  assert.equal(calls.length, 2);
  assert.equal(calls[0].url, U + "/recommendations?from=2026-12-15&to=2026-12-17&limit=50");
  assert.equal(calls[1].url, U + "/recommendations?limit=1");
  assert.equal(got.plan, null);
  assert.equal(got.latest?.id, "r1");
});

test("last night: a 404 is no night, not an error, and does not log out", async () => {
  const { api, storage, loggedOut } = setup([{ status: 404, body: { error: { code: "not_found", message: "no such record" } } }]);
  assert.equal(await api.lastNight(me, NOW), null);
  assert.equal(storage.m.size, 2);
  assert.equal(loggedOut(), 0);
});

// N4 (plans/day-plan.md) ---------------------------------------------------------

test("N4 tonight is the current plan: last night's before its bed, else tonight's", async () => {
  const row = (id: string, night: string, bed: string, created: string) => ({
    id, night, plan: { bedtime_target_utc: bed }, confidence: "low", explanation: "x", explanation_source: "template", created_at: created,
  });
  // Midnight in Toronto on 12-16; last night's plan (night 12-16) has bed at 00:45.
  const midnight = new Date("2026-12-16T05:00:00Z");
  const rows = [row("n17", "2026-12-17", "2026-12-17T04:35:00Z", "2026-12-16T10:00:00Z"), row("n16", "2026-12-16", "2026-12-16T05:45:00Z", "2026-12-15T10:00:00Z")];
  const { api, calls } = setup([{ status: 200, body: { items: rows } }]);
  const got = await api.tonight(me, midnight);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, U + "/recommendations?from=2026-12-16&to=2026-12-18&limit=50");
  assert.equal(got.plan?.id, "n16");
});

// G9 (plans/option-e-screen.md, Design 7): last night's plan next to tonight's ---

test("G9 tonight: previous is the newest plan of the night before the shown one", async () => {
  const row = (id: string, night: string, bed: string, created: string) => ({
    id, night, plan: { bedtime_target_utc: bed }, confidence: "low", explanation: "x", explanation_source: "template", created_at: created,
  });
  // NOW is 12:00 in Toronto on 12-15: last night's bed (night 12-15) has passed, so tonight (12-16) shows.
  const d1 = row("d-old", "2026-12-15", "2026-12-15T04:30:00Z", "2026-12-14T10:00:00Z");
  const d2 = row("d-new", "2026-12-15", "2026-12-15T04:15:00Z", "2026-12-14T12:00:00Z");
  const t = row("t", "2026-12-16", "2026-12-16T04:15:00Z", "2026-12-15T10:00:00Z");
  const both = setup([{ status: 200, body: { items: [d1, t, d2] } }]);
  const got = await both.api.tonight(me, NOW);
  assert.equal(got.plan?.id, "t");
  assert.equal(got.previous?.id, "d-new");
  const only = setup([{ status: 200, body: { items: [t] } }]);
  assert.equal((await only.api.tonight(me, NOW)).previous, null);
});

test("N4 gcalAuthorize: one Bearer GET, the authorize URL back", async () => {
  const { api, calls } = setup([{ status: 200, body: { authorize_url: "http://127.0.0.1:9999/fake-google-allow?x=1" } }]);
  assert.equal(await api.gcalAuthorize(), "http://127.0.0.1:9999/fake-google-allow?x=1");
  assert.equal(calls.length, 1);
  assert.equal(calls[0].method, "GET");
  assert.equal(calls[0].url, U + "/connections/gcal/authorize");
  assert.equal(calls[0].headers["authorization"], "Bearer " + TOKEN);
});

test("N4 the ?gcal= word from Google's return trip", () => {
  assert.equal(gcalReturn("?gcal=connected"), "connected");
  assert.equal(gcalReturn("?gcal=oauth_denied"), "oauth_denied");
  assert.equal(gcalReturn("?oura=connected"), null);
  assert.equal(gcalReturn("?gcal=<b>hi</b>"), null);
  assert.equal(gcalReturn(""), null);
});

// G11 (plans/oura-fewer-calls.md): the page's Oura refresh -----------------------

const U1: User = { ...me, id: "u1" };

test("G11 ouraRefresh: one Bearer POST with no body; true only for refreshed true", async () => {
  const { api, calls, loggedOut } = setup([{ status: 200, body: { refreshed: true } }]);
  assert.equal(await api.ouraRefresh(U1), true);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].method, "POST");
  assert.equal(calls[0].url, BASE + "/v1/users/u1/connections/oura/refresh");
  assert.equal(calls[0].headers["authorization"], "Bearer " + TOKEN);
  assert.equal(calls[0].body, null);
  assert.equal(loggedOut(), 0);

  const no = setup([{ status: 200, body: { refreshed: false } }]);
  assert.equal(await no.api.ouraRefresh(U1), false);
  assert.equal(no.calls.length, 1);
});

test("G11 ouraRefresh: 409, 503 or no network is false and keeps the sign-in; 401 signs out", async () => {
  const replies: Reply[] = [
    { status: 409, body: { error: { code: "oura_reconnect_needed", message: "x" } } },
    { status: 503, body: { error: { code: "not_configured", message: "x" } } },
    "throw",
  ];
  for (const r of replies) {
    const { api, calls, loggedOut } = setup([r]);
    assert.equal(await api.ouraRefresh(U1), false);
    assert.equal(calls.length, 1);
    assert.equal(loggedOut(), 0);
  }
  const { api, calls, loggedOut } = setup([{ status: 401, body: { error: { code: "unauthorized", message: "x" } } }]);
  assert.equal(await api.ouraRefresh(U1), false);
  assert.equal(calls.length, 1);
  assert.equal(loggedOut(), 1);
});

// heldRefresh is a fake ouraRefresh whose answer the test gives.
function heldRefresh() {
  let n = 0;
  let settle: { ok: (v: boolean) => void; fail: (e: unknown) => void } = { ok: () => {}, fail: () => {} };
  const fake = {
    ouraRefresh: (_me: User) =>
      new Promise<boolean>((ok, fail) => {
        n++;
        settle = { ok, fail };
      }),
  };
  return { fake, count: () => n, answer: (v: boolean) => settle.ok(v), reject: () => settle.fail(new Error("x")) };
}

const tick = () => new Promise((r) => setTimeout(r, 0));

test("G11 oneRefresh: two calls in flight (StrictMode) send 1 request; only the newest onFresh runs on true", async () => {
  const h = heldRefresh();
  const refresh = oneRefresh(h.fake);
  let first = 0;
  let second = 0;
  refresh(U1, () => first++);
  refresh(U1, () => second++);
  assert.equal(h.count(), 1);
  h.answer(true);
  await tick();
  assert.equal(first, 0);
  assert.equal(second, 1);

  refresh(U1, () => second++);
  assert.equal(h.count(), 2);
});

test("G11 oneRefresh: false or a rejection calls no onFresh", async () => {
  for (const end of ["false", "reject"]) {
    const h = heldRefresh();
    const refresh = oneRefresh(h.fake);
    let calls = 0;
    refresh(U1, () => calls++);
    refresh(U1, () => calls++);
    assert.equal(h.count(), 1);
    if (end === "false") h.answer(false);
    else h.reject();
    await tick();
    assert.equal(calls, 0);
  }
});

// G7 (plans/public-web.md, D3 to D5).
test("G7 a production build calls its own origin, whatever VITE_API_URL says", () => {
  for (const v of [undefined, "http://localhost:18080", "https://example.com"]) assert.equal(apiBase(v, true), "", String(v));
});

test("G7 signup sends a typed invite code trimmed, and leaves out a blank one", async () => {
  const { api, calls } = setup([{ status: 202, body: {} }, { status: 202, body: {} }], false);
  const b = { email: "pat@example.com", display_name: "Pat", timezone: "America/Toronto" };
  await api.signup({ ...b, invite_code: " abcd-efgh " });
  await api.signup({ ...b, invite_code: "  " });
  assert.deepEqual(JSON.parse(calls[0].body!), { ...b, invite_code: "abcd-efgh" });
  assert.deepEqual(Object.keys(JSON.parse(calls[1].body!)).sort(), ["display_name", "email", "timezone"]);
});

test("G7 a 429 keeps Retry-After as whole seconds, else null", async () => {
  const cases: [Record<string, string>, number | null][] = [
    [{ "Retry-After": "25" }, 25],
    [{}, null],
    [{ "Retry-After": "0" }, null],
    [{ "Retry-After": "soon" }, null],
  ];
  for (const [headers, want] of cases) {
    const { api } = setup([{ status: 429, body: { error: { code: "rate_limited", message: "slow down" } }, headers }], false);
    await assert.rejects(api.login({ email: "a@b.co", password: "x" }), (e: unknown) => {
      assert.ok(e instanceof ApiError);
      assert.equal(e.code, "rate_limited");
      assert.equal(e.retryAfter, want, JSON.stringify(headers));
      return true;
    });
  }
});
