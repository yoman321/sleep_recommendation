// The gateway's API, for the page. The token is sent only as
// "Authorization: Bearer", never in a URL, and kept only in the storage the
// page passes in (sessionStorage: gone when the tab closes).

import { pickCurrent } from "./now.ts";
import { newestFirst } from "./plan.ts";
import type { Recommendation } from "./plan.ts";
import { addDays, dayRange, zonedToday } from "./time.ts";

export const TOKEN_KEY = "sleepplanner.token";
export const USER_KEY = "sleepplanner.user_id";

export interface KeyValueStore {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

export type FetchFn = (url: string, init: RequestInit) => Promise<Response>;

export class ApiError extends Error {
  status: number;
  code: string;
  field: string | null;
  // retryAfter is the seconds to wait (Retry-After), when the answer says.
  retryAfter: number | null;
  constructor(status: number, code: string, message: string, field: string | null = null, retryAfter: number | null = null) {
    super(message);
    this.status = status;
    this.code = code;
    this.field = field;
    this.retryAfter = retryAfter;
  }
}

export interface User {
  id: string;
  display_name: string;
  timezone: string;
  prep_minutes: number;
  default_sleep_need_minutes: number;
  settings: Record<string, unknown>;
  is_demo?: boolean;
}

export interface UserPatch {
  display_name?: string;
  timezone?: string;
  prep_minutes?: number;
  default_sleep_need_minutes?: number;
  settings?: Record<string, unknown>;
}

export interface LoginInfo {
  email: string | null;
  has_password: boolean;
}

export interface Connection {
  provider: string;
  status: string;
  has_tokens: boolean;
  missing_scopes: string[] | null;
}

export interface Workout {
  id: string;
  sport: string;
  start_at: string;
  end_at: string;
  intensity: string | null;
  avg_heart_rate: number | null;
  energy_kcal: number | null;
}

export interface SleepSession {
  start_at: string;
  end_at: string;
  total_sleep_seconds: number | null;
  deep_seconds: number | null;
  rem_seconds: number | null;
  light_seconds: number | null;
  awake_seconds: number | null;
  efficiency: number | null;
  lowest_heart_rate: number | null;
  avg_hrv_ms: number | null;
}

export interface NightDetail {
  night: { day: string; labels: Record<string, unknown> | null };
  main_sleep: SleepSession | null;
  naps: SleepSession[];
  scores: {
    oura_sleep_score: { score: number | null } | null;
    oura_readiness_score: { score: number | null } | null;
  };
}

// A row of the nights list: only what the page judges (plans/sleep-focus-page.md).
export interface NightRow {
  day: string;
  labels: Record<string, unknown> | null;
  flags: Record<string, unknown> | null;
}

// A manual log, without its note: the page never shows one.
export interface ManualLog {
  kind: string;
  occurred_at: string;
  tz: string;
  value: number | null;
}

export interface ReadUrls {
  tonight: string;
  latest: string;
  workouts: string;
  lastNight: string;
  nights: string;
  logs: string;
  connections: string;
}

const DEFAULT_BASE = "http://127.0.0.1:8080";

// apiBase is the gateway's origin. A production build is served by the
// gateway itself (WEB_DIR, plans/public-web.md), so it calls its own origin
// whatever VITE_API_URL says: `make build` exports .env, and a value meant for
// `make web-dev` must not end up in the page. The dev page's gateway must be
// on this machine, like the gateway's own CORS_ORIGINS.
export function apiBase(v: string | undefined, prod = false): string {
  if (prod) return "";
  if (!v) return DEFAULT_BASE;
  let u: URL;
  try {
    u = new URL(v);
  } catch {
    throw new Error("VITE_API_URL is not a URL: " + v);
  }
  const local = ["localhost", "127.0.0.1", "[::1]"].includes(u.hostname);
  if (!local || (u.protocol !== "http:" && u.protocol !== "https:") || v !== u.protocol + "//" + u.host) {
    throw new Error("VITE_API_URL must be an origin on this machine, like http://127.0.0.1:8080 (no path): " + v);
  }
  return v;
}

// readUrls are the dashboard's reads (plans/web-app.md, Design 1). D is
// today in the person's zone. The plan reads nights D and D+1: after
// midnight, last night's plan is current until its bedtime (plans/day-plan.md,
// phase 3); 50 rows hold every re-plan of both (at most 6 a night). Nights
// D−28..D feed the sleep debt and readiness's usual; the manual logs D−1..D+2
// (UTC dates) hold every instant whose local date is D in any zone, for this
// morning's rested rating (plans/sleep-focus-page.md, Design 2).
export function readUrls(base: string, userId: string, tz: string, now: Date): ReadUrls {
  const d = zonedToday(tz, now);
  const day = dayRange(tz, d);
  const u = `${base}/v1/users/${encodeURIComponent(userId)}`;
  const q = (o: Record<string, string>) => new URLSearchParams(o).toString();
  return {
    tonight: `${u}/recommendations?` + q({ from: d, to: addDays(d, 2), limit: "50" }),
    latest: `${u}/recommendations?limit=1`,
    workouts: `${u}/workouts?` + q({ from: day.from, to: day.to, limit: "50" }),
    lastNight: `${u}/nights/${d}/detail`,
    nights: `${u}/nights?` + q({ from: addDays(d, -28), to: addDays(d, 1), limit: "29" }),
    logs: `${u}/manual-logs?` + q({ from: addDays(d, -1), to: addDays(d, 2), limit: "100" }),
    connections: `${u}/connections`,
  };
}

export interface ApiOptions {
  base: string;
  fetch: FetchFn;
  storage: KeyValueStore;
  onLoggedOut: () => void;
}

export interface Api {
  hasToken(): boolean;
  userId(): string | null;
  signup(b: { email: string; display_name: string; timezone: string; invite_code?: string }): Promise<void>;
  verify(b: { email: string; code: string; password: string }): Promise<void>;
  login(b: { email: string; password: string }): Promise<void>;
  demo(): Promise<{ available: boolean }>;
  demoStart(): Promise<void>;
  forgot(b: { email: string }): Promise<void>;
  reset(b: { email: string; code: string; password: string }): Promise<void>;
  logout(): Promise<void>;
  changePassword(current: string, next: string): Promise<void>;
  deleteUser(me: User): Promise<void>;
  me(): Promise<User>;
  meLogin(): Promise<LoginInfo>;
  updateUser(me: User, patch: UserPatch): Promise<User>;
  connections(): Promise<Connection[]>;
  ouraAuthorize(): Promise<string>;
  gcalAuthorize(): Promise<string>;
  ouraRefresh(me: User): Promise<boolean>;
  tonight(me: User, now: Date): Promise<{ plan: Recommendation | null; latest: Recommendation | null; previous: Recommendation | null }>;
  workouts(me: User, now: Date): Promise<Workout[]>;
  lastNight(me: User, now: Date): Promise<NightDetail | null>;
  recentNights(me: User, now: Date): Promise<NightRow[]>;
  restedLogs(me: User, now: Date): Promise<ManualLog[]>;
}

const NETWORK = "Can't reach the sleep planner right now. Check that it is running, then try again.";

// waitSeconds reads Retry-After. Null when it is missing or not whole
// seconds; a page on another origin (make web-dev) cannot read it.
function waitSeconds(res: Response): number | null {
  const s = Number(res.headers.get("Retry-After") ?? NaN);
  return Number.isInteger(s) && s >= 1 ? s : null;
}

interface TokenAnswer {
  token: string;
  user_id: string;
}

export function createApi(o: ApiOptions): Api {
  const clear = () => {
    o.storage.removeItem(TOKEN_KEY);
    o.storage.removeItem(USER_KEY);
  };
  const keep = (a: TokenAnswer) => {
    o.storage.setItem(TOKEN_KEY, a.token);
    o.storage.setItem(USER_KEY, a.user_id);
  };

  // call sends one request. Token routes send the token as Bearer; a 401 on
  // one means the token is gone, so the page signs out.
  async function call<T>(method: string, url: string, opts: { body?: unknown; token?: boolean } = {}): Promise<T> {
    const headers: Record<string, string> = { Accept: "application/json" };
    if (opts.body !== undefined) headers["Content-Type"] = "application/json";
    if (opts.token) {
      const tok = o.storage.getItem(TOKEN_KEY);
      if (!tok) {
        clear();
        o.onLoggedOut();
        throw new ApiError(401, "unauthorized", "Please sign in again.");
      }
      headers["Authorization"] = "Bearer " + tok;
    }
    let res: Response;
    try {
      res = await o.fetch(url, { method, headers, body: opts.body === undefined ? undefined : JSON.stringify(opts.body) });
    } catch {
      throw new ApiError(0, "network", NETWORK);
    }
    if (res.status === 204) return undefined as T;
    let data: unknown;
    try {
      data = await res.json();
    } catch {
      throw new ApiError(res.status, "network", NETWORK);
    }
    if (res.ok) return data as T;
    const e = ((data as { error?: { code?: string; message?: string; field?: string } })?.error) ?? {};
    if (res.status === 401 && opts.token) {
      clear();
      o.onLoggedOut();
    }
    throw new ApiError(res.status, e.code ?? "error", e.message ?? "Something went wrong.", e.field ?? null, waitSeconds(res));
  }

  const base = o.base;
  const uid = () => o.storage.getItem(USER_KEY) ?? "";
  const get = <T>(url: string) => call<T>("GET", url, { token: true });
  const items = async <T>(url: string) => (await get<{ items: T[] }>(url)).items;
  const urls = (me: User, now: Date) => readUrls(base, me.id, me.timezone, now);

  return {
    hasToken: () => o.storage.getItem(TOKEN_KEY) !== null,
    userId: () => o.storage.getItem(USER_KEY),
    // A blank invite code is left out: open sign-up needs none.
    signup: async ({ invite_code, ...b }) => {
      const invite = invite_code?.trim();
      await call("POST", base + "/v1/auth/signup", { body: invite ? { ...b, invite_code: invite } : b });
    },
    verify: async (b) => keep(await call<TokenAnswer>("POST", base + "/v1/auth/verify", { body: b })),
    login: async (b) => keep(await call<TokenAnswer>("POST", base + "/v1/auth/login", { body: b })),
    // The demo button (plans/demo-account.md, Design 5): no token goes out,
    // and the demo user's token is kept exactly as login keeps one.
    demo: () => call<{ available: boolean }>("GET", base + "/v1/demo"),
    demoStart: async () => keep(await call<TokenAnswer>("POST", base + "/v1/demo/start")),
    forgot: async (b) => {
      await call("POST", base + "/v1/auth/forgot", { body: b });
    },
    reset: async (b) => keep(await call<TokenAnswer>("POST", base + "/v1/auth/reset", { body: b })),
    // logout clears the token here whatever the gateway answers.
    logout: async () => {
      try {
        await call("POST", base + "/v1/me/logout", { token: true });
      } catch {
        // signed out here either way
      } finally {
        clear();
      }
    },
    changePassword: async (current, next) =>
      keep(await call<TokenAnswer>("POST", base + "/v1/me/password", { token: true, body: { current_password: current, new_password: next } })),
    // deleteUser deletes the account and every row it owns (the phone's
    // Delete my account, plans/mobile-app.md, Design 5). The token is cleared
    // only after the gateway answers 204, so a failed delete stays signed in.
    deleteUser: async (me) => {
      await call("DELETE", `${base}/v1/users/${encodeURIComponent(me.id)}`, { token: true });
      clear();
    },
    me: () => get<User>(base + "/v1/me"),
    meLogin: () => get<LoginInfo>(base + "/v1/me/login"),
    // PUT replaces the user, so every field is sent; the ones not in patch keep their values.
    updateUser: (me, patch) =>
      call<User>("PUT", `${base}/v1/users/${encodeURIComponent(me.id)}`, {
        token: true,
        body: {
          display_name: patch.display_name ?? me.display_name,
          timezone: patch.timezone ?? me.timezone,
          prep_minutes: patch.prep_minutes ?? me.prep_minutes,
          default_sleep_need_minutes: patch.default_sleep_need_minutes ?? me.default_sleep_need_minutes,
          settings: patch.settings ?? me.settings,
        },
      }),
    connections: () => items<Connection>(`${base}/v1/users/${encodeURIComponent(uid())}/connections`),
    ouraAuthorize: async () =>
      (await get<{ authorize_url: string }>(`${base}/v1/users/${encodeURIComponent(uid())}/connections/oura/authorize`)).authorize_url,
    gcalAuthorize: async () =>
      (await get<{ authorize_url: string }>(`${base}/v1/users/${encodeURIComponent(uid())}/connections/gcal/authorize`)).authorize_url,
    // ouraRefresh asks the gateway for a short Oura run (plans/oura-fewer-calls.md,
    // Design 3). true only when one was kept, so the page reads again; any
    // error is false (a 401 has already signed out in call).
    ouraRefresh: async (me) => {
      try {
        const body = await call<{ refreshed?: unknown }>("POST", `${base}/v1/users/${encodeURIComponent(me.id)}/connections/oura/refresh`, { token: true });
        return body?.refreshed === true;
      } catch (e) {
        if (e instanceof ApiError) return false;
        throw e;
      }
    },
    // tonight is the plan for right now (now.pickCurrent), else the newest plan there is.
    tonight: async (me, now) => {
      const u = urls(me, now);
      const rows = await items<Recommendation>(u.tonight);
      // previous is the newest plan of the night before the shown one, for the
      // "earlier than last night" chip (plans/option-e-screen.md, Design 7).
      if (rows.length > 0) {
        const plan = pickCurrent(rows, me.timezone, now);
        const sorted = newestFirst(rows);
        const shown = plan ?? sorted[0];
        return { plan, latest: sorted[0], previous: sorted.find((r) => r.night === addDays(shown.night, -1)) ?? null };
      }
      return { plan: null, latest: (await items<Recommendation>(u.latest))[0] ?? null, previous: null };
    },
    workouts: (me, now) => items<Workout>(urls(me, now).workouts),
    lastNight: async (me, now) => {
      try {
        return await get<NightDetail>(urls(me, now).lastNight);
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) return null;
        throw e;
      }
    },
    // Each row and log keeps only the keys the page judges: a log's note is
    // dropped here and never shown.
    recentNights: async (me, now) =>
      (await items<NightRow>(urls(me, now).nights)).map((n) => ({ day: n.day, labels: n.labels, flags: n.flags })),
    restedLogs: async (me, now) =>
      (await items<ManualLog>(urls(me, now).logs)).map((l) => ({ kind: l.kind, occurred_at: l.occurred_at, tz: l.tz, value: l.value })),
  };
}

// oneRefresh shares one ouraRefresh request per person while it is in
// flight: a second call sends nothing and only replaces the onFresh to call.
// On true the newest onFresh runs once. React's StrictMode runs each effect
// twice, and the server throttles, so a second request would answer false
// and the page would never read again (plans/oura-fewer-calls.md, Design 4).
export function oneRefresh(api: Pick<Api, "ouraRefresh">): (me: User, onFresh: () => void) => void {
  let current: { id: string; onFresh: () => void } | null = null;
  return (me, onFresh) => {
    if (current && current.id === me.id) {
      current.onFresh = onFresh;
      return;
    }
    const mine = { id: me.id, onFresh };
    current = mine;
    const done = (fresh: boolean) => {
      if (current === mine) current = null;
      if (fresh) mine.onFresh();
    };
    api.ouraRefresh(me).then(done, () => done(false));
  };
}
