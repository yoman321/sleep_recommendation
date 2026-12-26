// The few Node APIs the tests and scripts/lint.ts use, typed here so that
// @types/node is not needed (as web/src/node-shims.d.ts). The app reads one
// build setting from the env field: Expo inlines EXPO_PUBLIC_ names at bundle
// time (plans/mobile-app.md, Design 1).

interface ImportMeta {
  readonly dirname: string;
  readonly main: boolean;
}

declare const process: {
  readonly argv: string[];
  readonly stdout: { write(s: string): boolean };
  exitCode: number | undefined;
  readonly env: Record<string, string | undefined>;
};

declare module "node:test" {
  export function test(name: string, fn: () => void | Promise<void>): void;
}

declare module "node:assert/strict" {
  interface Assert {
    (value: unknown, message?: string): asserts value;
    ok(value: unknown, message?: string): asserts value;
    equal(actual: unknown, expected: unknown, message?: string): void;
    notEqual(actual: unknown, expected: unknown, message?: string): void;
    deepEqual(actual: unknown, expected: unknown, message?: string): void;
    throws(fn: () => unknown, message?: string): void;
    rejects(p: Promise<unknown>, expected?: unknown, message?: string): Promise<void>;
    match(value: string, re: RegExp, message?: string): void;
  }
  const assert: Assert;
  export default assert;
}

declare module "node:fs" {
  export function readFileSync(path: string, encoding: "utf8"): string;
  export function existsSync(path: string): boolean;
  export function readdirSync(path: string, options: { recursive: true }): string[];
  export function statSync(path: string): { isFile(): boolean };
}

declare module "node:path" {
  export function join(...parts: string[]): string;
  export function relative(from: string, to: string): string;
}
