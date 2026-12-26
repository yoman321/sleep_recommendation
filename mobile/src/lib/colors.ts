// The time-of-day colours as plain values (plans/mobile-app.md, Design 1).
// The phone has no CSS variables, so it takes web's themeVars and drops the
// "--t-" prefix. It uses only text/background pairs web already lists in
// TEXT_PAIRS, so web's contrast work holds here too (G4).

export interface Pair {
  fg: string;
  bg: string;
}

export function palette(vars: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(vars)) out[k.startsWith("--t-") ? k.slice(4) : k] = v;
  return out;
}

// MOBILE_PAIRS is every text colour the screens set, on the background it
// sits on. A new pair must be one of web's TEXT_PAIRS (G4).
export const MOBILE_PAIRS: Pair[] = [
  { fg: "footInk", bg: "page" },
  { fg: "footSub", bg: "page" },
  { fg: "pageLabel", bg: "page" },
  { fg: "ink", bg: "card" },
  { fg: "sub", bg: "card" },
  { fg: "label", bg: "card" },
  { fg: "warn", bg: "card" },
  { fg: "btnInk", bg: "btnBg" },
  { fg: "badInk", bg: "badBg" },
  { fg: "okInk", bg: "okBg" },
  { fg: "chipStrong", bg: "chipBg" },
  { fg: "chipInk", bg: "chipBg" },
  { fg: "ink", bg: "heroMid" },
  { fg: "arcLabel", bg: "heroMid" },
  { fg: "label", bg: "heroMid" },
  { fg: "coachInk", bg: "coachBg" },
  { fg: "coachLabel", bg: "coachBg" },
  { fg: "card", bg: "ink" },
  { fg: "coffeeInk", bg: "coffeeBg" },
  { fg: "workInk", bg: "workBg" },
  { fg: "windInk", bg: "windBg" },
  { fg: "#FFFFFF", bg: "#4338CA" },
];

// arcDots are n+1 points on web's sky curve, the one skyBody moves the sun
// and moon along: left 0..100 (% of the width), top 132 at the ends, 22 at
// the middle (px from the top of a 150 px sky).
export function arcDots(n: number): { left: number; top: number }[] {
  const out: { left: number; top: number }[] = [];
  for (let i = 0; i <= n; i++) {
    const t = i / n;
    out.push({ left: t * 100, top: 132 - 440 * t * (1 - t) });
  }
  return out;
}
