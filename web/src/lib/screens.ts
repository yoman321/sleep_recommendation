// Which screen to show. Hash routes (#/settings), no router library.

export const SCREENS = ["login", "signup", "verify", "forgot", "reset", "loading", "onboarding", "dashboard", "settings"] as const;
export type Screen = (typeof SCREENS)[number];

// stub for the web-app gates
export function chooseScreen(_s: { hasToken: boolean; me: { settings: unknown } | null; hash: string }): Screen {
  return "dashboard";
}
