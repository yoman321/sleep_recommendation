// The gateway's API, for the page. The token is sent only as
// "Authorization: Bearer", never in a URL, and kept only in the storage the
// page passes in (sessionStorage: gone when the tab closes).

import type { Document, SeriesPoint } from "./activity.ts";
import type { Recommendation } from "./plan.ts";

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
  constructor(status: number, code: string, message: string, field: string | null = null) {
    super(message);
    this.status = status;
    this.code = code;
    this.field = field;
  }
}

export interface User {
  id: string;
  display_name: string;
  timezone: string;
  prep_minutes: number;
  default_sleep_need_minutes: number;
  settings: Record<string, unknown>;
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

export interface NightDetail {
  night: Record<string, unknown>;
  main_sleep: Record<string, unknown> | null;
  scores: Record<string, { score: number | null } | null>;
}

export interface ReadUrls {
  tonight: string;
  latest: string;
  steps: string;
  workouts: string;
  heartRate: string;
  lastNight: string;
  connections: string;
}

// stub for the web-app gates
export function apiBase(_v: string | undefined): string {
  return "";
}

// stub for the web-app gates
export function readUrls(_base: string, _userId: string, _tz: string, _now: Date): ReadUrls {
  return { tonight: "", latest: "", steps: "", workouts: "", heartRate: "", lastNight: "", connections: "" };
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
  signup(b: { email: string; display_name: string; timezone: string }): Promise<void>;
  verify(b: { email: string; code: string; password: string }): Promise<void>;
  login(b: { email: string; password: string }): Promise<void>;
  forgot(b: { email: string }): Promise<void>;
  reset(b: { email: string; code: string; password: string }): Promise<void>;
  logout(): Promise<void>;
  changePassword(current: string, next: string): Promise<void>;
  me(): Promise<User>;
  meLogin(): Promise<LoginInfo>;
  updateUser(me: User, patch: UserPatch): Promise<User>;
  connections(): Promise<Connection[]>;
  ouraAuthorize(): Promise<string>;
  tonight(me: User, now: Date): Promise<{ plan: Recommendation | null; latest: Recommendation | null }>;
  stepsWeek(me: User, now: Date): Promise<Document[]>;
  workouts(me: User, now: Date): Promise<Workout[]>;
  heartRate(me: User, now: Date): Promise<SeriesPoint[]>;
  lastNight(me: User, now: Date): Promise<NightDetail | null>;
}

// stub for the web-app gates
export function createApi(_o: ApiOptions): Api {
  const no = () => Promise.reject(new ApiError(0, "stub", "stub for the web-app gates"));
  return {
    hasToken: () => false,
    userId: () => null,
    signup: no,
    verify: no,
    login: no,
    forgot: no,
    reset: no,
    logout: no,
    changePassword: no,
    me: no,
    meLogin: no,
    updateUser: no,
    connections: no,
    ouraAuthorize: no,
    tonight: no,
    stepsWeek: no,
    workouts: no,
    heartRate: no,
    lastNight: no,
  };
}
