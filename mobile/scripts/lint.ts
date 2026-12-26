// stub for the mobile-app gates
import type { Finding } from "../../web/scripts/lint.ts";

type F = { file: string; text: string };

export function lineFindings(_text: string, _file: string): Finding[] {
  return [];
}

export function counts(_files: F[]): Record<string, number> {
  return {};
}

export function countFindings(_files: F[]): Finding[] {
  return [];
}

export function lintFiles(_files: F[]): Finding[] {
  return [];
}

export function lintTree(_root: string): Finding[] {
  return [];
}
export function treeFiles(_root: string): F[] {
  return [];
}
