// stub for the mobile-app gates
export interface Pair {
  fg: string;
  bg: string;
}

export const MOBILE_PAIRS: Pair[] = [];

export function palette(_vars: Record<string, string>): Record<string, string> {
  return {};
}

export function arcDots(_n: number): { left: number; top: number }[] {
  return [];
}
