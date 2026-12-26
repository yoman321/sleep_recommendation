// stub for the phone-section-tabs gates
export type TabId = "now" | "sleep" | "day" | "today" | "why";
export interface Tab {
  id: TabId;
  label: string;
  icon: "alarm" | "moon" | "calendar" | "bolt" | "info";
}
export const TABS: Tab[] = [];
export const FIRST_TAB = "" as TabId;
export const TAB_MAX: number = 0;
export const TAB_QUERY: string = "";
export const PANELS: Partial<Record<TabId, string[]>> = {};
export function nextTab(_id: TabId, _key: string): TabId | null {
  return null;
}
