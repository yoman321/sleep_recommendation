// The demo button and the demo user's connections (plans/demo-account.md,
// Design 5). Plain functions, so they are tested under node --test.

import type { Api, Connection, User } from "./api.ts";

// demoAvailable is whether the sign-in page shows "Try the demo": the
// gateway has a snapshot loaded. Any error is false, so a gateway without
// the demo route still shows a plain sign-in page.
export async function demoAvailable(api: Pick<Api, "demo">): Promise<boolean> {
  try {
    return (await api.demo()).available === true;
  } catch {
    return false;
  }
}

// isConnected is whether a card says "Connected.": the connection is active
// and holds tokens, or it is a demo user's, which is active with none (its
// Connect and Sync call nothing outside).
export function isConnected(conn: Connection | null, me: Pick<User, "is_demo"> | null): boolean {
  return conn !== null && conn.status === "active" && (conn.has_tokens || me?.is_demo === true);
}

// stub for the demo-account Change 1 gates
export async function leaveDemo(_api: Pick<Api, "logout">, _signedOut: () => void): Promise<void> {}
