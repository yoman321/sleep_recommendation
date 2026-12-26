// stub for the mobile-app gates
import type { Screen, TopLink } from "../../../web/src/lib/screens.ts";

export type MobileScreen = Screen | "privacy";
export type MobileLink = TopLink | "privacy";

export function mobileScreen(_route: string, _s: { hasToken: boolean; me: { settings: unknown; is_demo?: boolean } | null }): MobileScreen {
  return "loading";
}

export function backRoute(_screen: MobileScreen, _from: string | null): string | null {
  return "";
}

export function mobileLinks(_me: { is_demo?: boolean }): MobileLink[] {
  return [];
}

export function privacyEntry(_screen: MobileScreen, _me: { is_demo?: boolean } | null): boolean {
  return false;
}
