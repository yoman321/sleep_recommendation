// Which screen shows (plans/mobile-app.md, Design 1). The route is a state
// value holding web's hash strings ("#/signup"), so web's chooseScreen
// decides every screen; the phone adds only Privacy, open to anyone.
import { chooseScreen, topLinks } from "../../../web/src/lib/screens.ts";
import type { Screen, TopLink } from "../../../web/src/lib/screens.ts";

export type MobileScreen = Screen | "privacy";
export type MobileLink = TopLink | "privacy";

export const PRIVACY_ROUTE = "#/privacy";

export function mobileScreen(route: string, s: { hasToken: boolean; me: { settings: unknown; is_demo?: boolean } | null }): MobileScreen {
  if (route === PRIVACY_ROUTE) return "privacy";
  return chooseScreen({ hasToken: s.hasToken, me: s.me, hash: route });
}

const BACK: Partial<Record<MobileScreen, string>> = {
  signup: "#/login",
  forgot: "#/login",
  verify: "#/signup",
  reset: "#/forgot",
  settings: "#/",
};

// backRoute is where Android's Back button goes; null lets the phone close
// the app. Privacy goes back to the route it was opened from.
export function backRoute(screen: MobileScreen, from: string | null): string | null {
  if (screen === "privacy") return from ?? "#/";
  return BACK[screen] ?? null;
}

// mobileLinks is the top bar. A demo user has no Settings, so Privacy sits
// in the bar itself, before Leave demo.
export function mobileLinks(me: { is_demo?: boolean }): MobileLink[] {
  const links: MobileLink[] = topLinks(me);
  const i = links.indexOf("leave_demo");
  return i < 0 ? links : [...links.slice(0, i), "privacy", ...links.slice(i)];
}

// privacyEntry is whether a screen shows its own Privacy link: the sign-in
// screen, Settings, and a demo user's main screen (no Settings to reach).
export function privacyEntry(screen: MobileScreen, me: { is_demo?: boolean } | null): boolean {
  if (screen === "login" || screen === "settings") return true;
  return screen === "dashboard" && me?.is_demo === true;
}
