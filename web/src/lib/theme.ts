// The time-of-day colours for every screen (plans/option-e-screen.md, Design 2 and 3).
// stub for the option-e-screen gates

import type { Recommendation } from "./plan.ts";
import type { User } from "./api.ts";
import type { Look } from "./settings.ts";

export interface Stops {
  top: string;
  page: string;
  card: string;
  accent: string;
}

// One text/background pair the page uses; bgSelector is the rule that paints bg.
export interface TextPair {
  fg: string;
  bg: string;
  selectors: string[];
  bgSelector: string;
}

export interface Theme {
  vars: Record<string, string>;
  scheme: "light" | "dark";
  wake: number;
  bed: number;
  fromPlan: boolean;
  look: Look;
}

export const TEXT_PAIRS: TextPair[] = [];

export function mix(_a: string, _b: string, _t: number): string {
  return "";
}

export function lum(_c: string): number {
  return 0;
}

export function contrast(_a: string, _b: string): number {
  return 0;
}

export function readable(_fg: string, _bg: string, _ink: string): string {
  return "";
}

export function settle(_bg: string): string {
  return "";
}

export function inkFor(_bg: string): string {
  return "";
}

export function themeAt(_h: number): Stops {
  return { top: "", page: "", card: "", accent: "" };
}

export function themeVars(_look: Look, _h: number, _wake: number, _bed: number): Record<string, string> {
  return {};
}

export function themeFor(_me: User | null, _shown: Recommendation | null, _now: Date, _browserTz: string): Theme {
  return { vars: {}, scheme: "light", wake: 0, bed: 0, fromPlan: false, look: "time" };
}
