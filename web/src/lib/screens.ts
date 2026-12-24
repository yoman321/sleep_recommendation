// Which screen to show. Hash routes (#/settings), no router library.

import { stepFrom } from "./onboarding.ts";

export const SCREENS = ["login", "signup", "verify", "forgot", "reset", "loading", "onboarding", "dashboard", "settings"] as const;
export type Screen = (typeof SCREENS)[number];

const SIGNED_OUT: Record<string, Screen> = { "#/signup": "signup", "#/verify": "verify", "#/forgot": "forgot", "#/reset": "reset" };

export function chooseScreen(s: { hasToken: boolean; me: { settings: unknown; is_demo?: boolean } | null; hash: string }): Screen {
  if (!s.hasToken) return SIGNED_OUT[s.hash] ?? "login";
  if (!s.me) return "loading";
  if (stepFrom(s.me.settings) !== "done") return "onboarding";
  return s.hash === "#/settings" ? "settings" : "dashboard";
}

// The top bar's links, in order (plans/demo-account.md, Change 1).
export type TopLink = "today" | "settings" | "leave_demo";

// stub for the demo-account Change 1 gates
export function topLinks(_me: { is_demo?: boolean }): TopLink[] {
  return ["today", "settings"];
}
