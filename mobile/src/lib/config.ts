// stub for the mobile-app gates
export type BaseCheck = { ok: true; base: string } | { ok: false; message: string };

export function baseCheck(_v: string | undefined): BaseCheck {
  return { ok: false, message: "" };
}
