// The demo button and the demo user's connections (plans/demo-account.md,
// Design 5). Plain functions, so they are tested under node --test.

import type { Api, Connection, User } from "./api.ts";

// demoAvailable is whether the sign-in page shows "Try the demo". Stub for
// the demo-users gates.
export async function demoAvailable(_api: Pick<Api, "demo">): Promise<boolean> {
  return false;
}

// isConnected is whether a card says "Connected.". Stub for the demo-users
// gates: today's rule.
export function isConnected(conn: Connection | null, _me: Pick<User, "is_demo"> | null): boolean {
  return conn !== null && conn.status === "active" && conn.has_tokens;
}
