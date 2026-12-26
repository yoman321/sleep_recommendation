// The API base, a build setting (plans/mobile-app.md, Design 1). Any host over
// HTTPS; plain HTTP only for this device, so a token never crosses a network
// in clear. Whole-string patterns, never a prefix match, and no `new URL`:
// React Native's URL class lacks most getters.

export type BaseCheck = { ok: true; base: string } | { ok: false; message: string };

// The local gateway for mobile-dev: 8080 on the server is the shared LLM.
export const DEV_BASE = "http://127.0.0.1:8090";

const HTTPS = /^https:\/\/[a-z0-9-]+(\.[a-z0-9-]+)*(:\d{1,5})?$/;
const LOCAL = /^http:\/\/(localhost|127\.0\.0\.1|\[::1\])(:\d{1,5})?$/;

export function baseCheck(v: string | undefined): BaseCheck {
  if (!v) return { ok: true, base: DEV_BASE };
  if (HTTPS.test(v) || LOCAL.test(v)) return { ok: true, base: v };
  return {
    ok: false,
    message: "EXPO_PUBLIC_API_URL must be an https:// address with no path, or an http:// address on this device only (host 127.0.0.1, localhost or [::1], with a port if needed).",
  };
}
