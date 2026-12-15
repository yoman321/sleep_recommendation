// Page lint (plans/web-app.md, Design 6). stub for the web-app gates.

export interface Finding {
  file: string;
  line: number;
  what: string;
}

// stub for the web-app gates
export function findings(_text: string, _file: string): Finding[] {
  return [];
}

// stub for the web-app gates
export function lintTree(_root: string): Finding[] {
  return [{ file: "stub", line: 0, what: "stub for the web-app gates" }];
}
