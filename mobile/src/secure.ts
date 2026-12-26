// The keychain, bound for the token store (plans/mobile-app.md, Design 3; I1).
// The only file that imports expo-secure-store. On iOS the item opens only
// while the phone is unlocked and never moves to another device; on Android
// the module encrypts it with a key from the Android Keystore.
import * as SecureStore from "expo-secure-store";
import type { Backend } from "./lib/store.ts";

const OPTS = { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY };

export const secureBackend: Backend = {
  get: (k) => SecureStore.getItemAsync(k, OPTS),
  set: (k, v) => SecureStore.setItemAsync(k, v, { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY }),
  delete: (k) => SecureStore.deleteItemAsync(k, OPTS),
};
