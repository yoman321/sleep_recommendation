// Which screen to show. Hash routes (#/settings), no router library.

import { stepFrom } from "./onboarding.ts";

export const SCREENS = ["login", "signup", "verify", "forgot", "reset", "loading", "onboarding", "dashboard", "settings"] as const;
export type Screen = (typeof SCREENS)[number];

const SIGNED_OUT: Record<string, Screen> = { "#/signup": "signup", "#/verify": "verify", "#/forgot": "forgot", "#/reset": "reset" };

export function chooseScreen(s: { hasToken: boolean; me: { settings: unknown; is_demo?: boolean } | null; hash: string }): Screen {
  if (!s.hasToken) return SIGNED_OUT[s.hash] ?? "login";
  if (!s.me) return "loading";
  if (stepFrom(s.me.settings) !== "done") return "onboarding";
  // A demo user has no Settings: an old or typed #/settings shows Today.
  if (s.me.is_demo === true) return "dashboard";
  return s.hash === "#/settings" ? "settings" : "dashboard";
}

// The top bar's links, in order (plans/demo-account.md, Change 1). A demo
// user gets "Leave demo" in place of Settings, its only other way out being
// to close the tab. A missing is_demo is a normal user.
export type TopLink = "today" | "settings" | "leave_demo";

export function topLinks(me: { is_demo?: boolean }): TopLink[] {
  return me.is_demo === true ? ["today", "leave_demo"] : ["today", "settings"];
}
