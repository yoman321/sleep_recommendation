// stub for the mobile-app gates
import type { Api, User } from "../../../web/src/lib/api.ts";

export type DeleteResult = "deleted" | "deleted_phone_kept";
export type SignOutResult = "signed_out" | "phone_kept";
export type After = { route: string; notice: string | null };

export function confirmDelete(_typed: string): boolean {
  return false;
}

export async function deleteAccount(_api: Pick<Api, "deleteUser">, _me: User, _store: { flush(): Promise<void> }): Promise<DeleteResult> {
  return "deleted_phone_kept";
}

export function afterDelete(_r: DeleteResult): After {
  return { route: "", notice: null };
}

export async function signOut(_api: Pick<Api, "logout">, _store: { flush(): Promise<void> }): Promise<SignOutResult> {
  return "phone_kept";
}

export function afterSignOut(_r: SignOutResult): After {
  return { route: "", notice: null };
}

export async function saveSignIn(_store: { flush(): Promise<void> }): Promise<string | null> {
  return "";
}
