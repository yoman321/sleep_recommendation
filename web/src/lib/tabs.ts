// The main screen's tabs on phones and tablets (plans/phone-section-tabs.md):
// at 1024 px wide or less the sections below the greeting become five tabs
// in a bar at the bottom, and a tap shows one section. Now is first, always.
// The screen only places what this says.

export type TabId = "now" | "sleep" | "day" | "today" | "why";

export interface Tab {
  id: TabId;
  label: string;
  icon: "alarm" | "moon" | "calendar" | "bolt" | "info";
}

export const TABS: Tab[] = [
  { id: "now", label: "Now", icon: "alarm" },
  { id: "sleep", label: "Sleep", icon: "moon" },
  { id: "day", label: "Day", icon: "calendar" },
  { id: "today", label: "Today", icon: "bolt" },
  { id: "why", label: "Why", icon: "info" },
];

export const FIRST_TAB: TabId = "now";

// The only place the breakpoint lives: the screen adds .dash-tabbed when the
// query matches, and the CSS hangs off that class, not a media query.
export const TAB_MAX = 1024;
export const TAB_QUERY = `(max-width: ${TAB_MAX}px)`;

// Which of the screen's sections each tab shows (the user's choice). The
// tests read it; the screen writes its panels out by hand.
export const PANELS: Record<TabId, string[]> = {
  now: ["Hero"],
  sleep: ["DebtCard"],
  day: ["RestOfToday"],
  today: ["TodayCard"],
  why: ["PickedCard"],
};

// nextTab is the tab a key moves to, as tab lists do: arrows wrap, Home and
// End jump to the ends. Any other key moves nowhere.
export function nextTab(id: TabId, key: string): TabId | null {
  const i = TABS.findIndex((t) => t.id === id);
  const n = TABS.length;
  if (key === "ArrowRight") return TABS[(i + 1) % n].id;
  if (key === "ArrowLeft") return TABS[(i - 1 + n) % n].id;
  if (key === "Home") return TABS[0].id;
  if (key === "End") return TABS[n - 1].id;
  return null;
}
