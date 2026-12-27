// Words the phone's screens share (plans/mobile-app.md, Design 1). greeting
// and message are copies of web's (web/src/ui/Dashboard.tsx, common.tsx),
// which live in web's screens, not its lib; G6 reads web's source so the
// copies cannot drift (BACKLOG: move both into web/src/lib).
import { ApiError } from "../../../web/src/lib/api.ts";
import { tooMany } from "../../../web/src/lib/format.ts";
import { clock } from "../../../web/src/lib/time.ts";

export function greeting(tz: string, now: Date): string {
  const h = Number(clock(now.toISOString(), tz).slice(0, 2));
  return h < 5 ? "Good night" : h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening";
}

const DAY_NAMES = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
const MONTH_NAMES = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

// longDay is "Friday, December 25" for "2026-12-25". Fixed English names:
// the phone's own locale formatting could differ by device.
export function longDay(day: string): string {
  const [y, m, d] = day.split("-").map(Number);
  const w = new Date(Date.UTC(y, m - 1, d)).getUTCDay();
  return `${DAY_NAMES[w]}, ${MONTH_NAMES[m - 1]} ${d}`;
}

// message turns an API error into words for the person (web's message).
export function message(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.code === "rate_limited" && e.retryAfter != null) return tooMany(e.retryAfter);
    if (e.code === "rate_limited") return "Lots of sign-ins at once. Wait a few seconds, then try again.";
    // Oura, Google Calendar and email all answer 503 not_configured; only the message tells them apart.
    if (e.code === "not_configured" && e.message.startsWith("Oura")) return "Oura is not set up on this server yet. Ask whoever runs it to add the Oura settings. You can skip this for now.";
    if (e.code === "not_configured" && e.message.startsWith("Google Calendar")) return "Google Calendar is not set up on this server yet. Ask whoever runs it to add the Google Calendar settings.";
    if (e.code === "not_configured" && e.message.startsWith("The demo")) return "The demo is not set up on this server.";
    if (e.code === "not_configured") return "Email codes are not set up on this server yet, so sign-up and password reset are off. Ask whoever runs it to add the SMTP settings.";
    // Gateway messages start lowercase; the screen shows them as sentences.
    return e.message.charAt(0).toUpperCase() + e.message.slice(1);
  }
  return "Something went wrong. Try again.";
}

// zoneOk is whether the phone knows an IANA zone name. The gateway checks again.
export function zoneOk(z: string): boolean {
  if (!z) return false;
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: z });
    return true;
  } catch {
    return false;
  }
}
