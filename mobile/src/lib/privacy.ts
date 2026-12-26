// The Privacy screen's words (plans/mobile-app.md, Design 6), plain text.
// Each section cites the rules in docs/project.md's Invariants that make it
// true, copied word for word; G13 checks every cite is still there. Change a
// line only when the rule behind it changes.

export interface PrivacySection {
  heading: string;
  lines: string[];
  cites: string[];
}

// SOURCE_URL is the one outside page the app opens, on a tap (I2).
export const SOURCE_URL = "https://github.com/yoman321/sleep_recommendation";

// I1 is cited by its two parts that make the lines true; its middle names the
// banned plain store, which mobile/scripts/lint.ts refuses in any file.
const I1_WHERE =
  "The phone app keeps its token and user id only through expo-secure-store: on iOS in the keychain with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`, on Android encrypted with an Android Keystore key";
const I1_DELETE = "It stays across restarts; signing out or deleting the account deletes it";
const I2 =
  "The phone app sends data only to the gateway: no analytics, trackers or ads. The one outside page it opens is the source link, on a tap (`mobile/scripts/lint.ts`).";

export const PRIVACY: PrivacySection[] = [
  {
    heading: "What is kept",
    lines: [
      "Your email address, and your password only as a salted PBKDF2 hash.",
      "Your name, time zone, sleep need, morning prep time and settings.",
      "From Oura: your sleep, readiness, activity and workouts, and Oura's answers as they were received.",
      "From Google Calendar: only the start and end of busy times, never the title, people or place.",
      "Your own logs, your nights and your plans.",
      "A record of each sign-in mail sent to you, cleared once it is older than 24 hours, the next time the server sends a sign-in mail.",
    ],
    cites: ["`busy_blocks` hold start, end and `tz` only", "Passwords are stored only as PBKDF2-HMAC-SHA256", "`raw_payloads` is append-only"],
  },
  {
    heading: "Where",
    lines: [
      "Everything above is kept in one database on the server that runs this app, not on your phone.",
      "Your phone keeps only your sign-in (a token and your user id), encrypted in its keychain (iPhone) or keystore (Android).",
    ],
    cites: [I1_WHERE],
  },
  {
    heading: "Who can see it",
    lines: [
      "The app shows your data only to someone signed in as you.",
      "Your Oura and Google keys are stored only encrypted and are never shown.",
      "Server logs never hold your data: only the kind of request, its status and how long it took.",
      "Sign-in codes reach you by email, through the server's mail service.",
      "Whoever runs the server can read its database.",
    ],
    cites: ["needs a Bearer token", "OAuth tokens are stored only AES-GCM encrypted", "Request logs hold method, route pattern, status and duration"],
  },
  {
    heading: "What is never sent",
    lines: [
      "The app has no trackers, analytics or ads.",
      "AI advice is on unless you turn it off in Settings.",
      "With AI advice on, Claude (Anthropic) gets only the morning summary lines, never a table of your nights.",
      "With AI advice off, nothing is sent to Claude.",
      "A demo account is never sent to Claude.",
    ],
    cites: [I2, "is never sent to a model", "never a per-night table", "A demo user is never sent to a model"],
  },
  {
    heading: "Delete everything",
    lines: [
      "Settings, then Delete my account, removes your account and every row linked to it at once, Oura's raw answers and your sign-in mail records included.",
      "Signing out deletes your sign-in from this phone.",
    ],
    cites: ["Deleting a user deletes every row they own, `raw_payloads` included", I1_DELETE],
  },
  {
    heading: "Source code",
    lines: ["The app's source code: " + SOURCE_URL],
    cites: [I2],
  },
];
