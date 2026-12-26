// Signing out, saving a sign-in and deleting the account (plans/mobile-app.md,
// Designs 3 and 5). Each waits for the keychain, so the person is told when
// the phone could not keep or erase a sign-in, and ends on a known screen.
import type { Api, User } from "../../../web/src/lib/api.ts";

export type DeleteResult = "deleted" | "deleted_phone_kept";
export type SignOutResult = "signed_out" | "phone_kept";
export type After = { route: string; notice: string | null };

interface Flushable {
  flush(): Promise<void>;
}

export const PHONE_KEPT = "Signed out, but this phone could not erase its sign-in. Open the app again and sign out once more.";
export const DELETED_KEPT = "Your account is deleted, but this phone could not erase its sign-in. It no longer works.";
export const NOT_SAVED = "This phone could not save your sign-in. You will need to sign in again next time.";

async function flushed(store: Flushable): Promise<boolean> {
  try {
    await store.flush();
    return true;
  } catch {
    return false;
  }
}

// confirmDelete: the person types DELETE (in capitals) to arm the button.
export function confirmDelete(typed: string): boolean {
  return typed.trim() === "DELETE";
}

// deleteAccount deletes on the gateway, then waits for the phone to drop the
// token. A failed delete throws before anything is erased: still signed in.
export async function deleteAccount(api: Pick<Api, "deleteUser">, me: User, store: Flushable): Promise<DeleteResult> {
  await api.deleteUser(me);
  return (await flushed(store)) ? "deleted" : "deleted_phone_kept";
}

export function afterDelete(r: DeleteResult): After {
  return { route: "#/login", notice: r === "deleted" ? null : DELETED_KEPT };
}

// signOut revokes this token (api.logout clears it whatever the gateway
// answers), then waits for the phone to erase it.
export async function signOut(api: Pick<Api, "logout">, store: Flushable): Promise<SignOutResult> {
  await api.logout();
  return (await flushed(store)) ? "signed_out" : "phone_kept";
}

export function afterSignOut(r: SignOutResult): After {
  return { route: "#/login", notice: r === "signed_out" ? null : PHONE_KEPT };
}

// saveSignIn runs after each call that keeps a token: null when the phone
// kept it, else the notice to show.
export async function saveSignIn(store: Flushable): Promise<string | null> {
  return (await flushed(store)) ? null : NOT_SAVED;
}
