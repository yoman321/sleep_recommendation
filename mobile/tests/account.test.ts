// G12 (plans/mobile-app.md, Designs 3 and 5): sign-out, saving a sign-in and
// deleting the account, each ending in a known place with an exact notice.
import { test } from "node:test";
import assert from "node:assert/strict";
import { TOKEN_KEY, USER_KEY } from "../../web/src/lib/api.ts";
import type { User } from "../../web/src/lib/api.ts";
import { afterDelete, afterSignOut, confirmDelete, deleteAccount, saveSignIn, signOut } from "../src/lib/account.ts";
import { loadStore } from "../src/lib/store.ts";
import { FakeBackend, TOKEN, UID } from "./fakes.ts";

const me: User = { id: UID, display_name: "A", timezone: "Europe/Paris", prep_minutes: 30, default_sleep_need_minutes: 480, settings: {} };
const PHONE_KEPT = "Signed out, but this phone could not erase its sign-in. Open the app again and sign out once more.";
const DELETED_KEPT = "Your account is deleted, but this phone could not erase its sign-in. It no longer works.";
const NOT_SAVED = "This phone could not save your sign-in. You will need to sign in again next time.";

test("G12 confirmDelete: 5 of 5", () => {
  const cases: [string, boolean][] = [["DELETE", true], [" DELETE ", true], ["delete", false], ["DELET", false], ["", false]];
  assert.equal(cases.filter(([t, want]) => confirmDelete(t) === want).length, 5);
});

test("G12 deleteAccount: deleteUser then flush; a failed flush is deleted_phone_kept; a failed delete throws before flush", async () => {
  const calls: string[] = [];
  const api = { deleteUser: async () => void calls.push("deleteUser") };
  const ok = { flush: async () => void calls.push("flush") };
  assert.equal(await deleteAccount(api, me, ok), "deleted");
  assert.deepEqual(calls, ["deleteUser", "flush"]);
  const bad = { flush: async () => { throw new Error("keychain"); } };
  assert.equal(await deleteAccount(api, me, bad), "deleted_phone_kept");
  let flushes = 0;
  const failing = { deleteUser: async () => { throw new Error("500"); } };
  await assert.rejects(deleteAccount(failing, me, { flush: async () => void flushes++ }));
  assert.equal(flushes, 0);
});

test("G12 afterDelete", () => {
  assert.deepEqual(afterDelete("deleted"), { route: "#/login", notice: null });
  assert.deepEqual(afterDelete("deleted_phone_kept"), { route: "#/login", notice: DELETED_KEPT });
});

test("G12 signOut: logout then flush; 0 keys, or phone_kept when the keychain refuses", async () => {
  const calls: string[] = [];
  const b = new FakeBackend();
  b.data.set(TOKEN_KEY, TOKEN);
  b.data.set(USER_KEY, UID);
  const store = await loadStore(b);
  const api = {
    logout: async () => {
      calls.push("logout");
      store.removeItem(TOKEN_KEY);
      store.removeItem(USER_KEY);
    },
  };
  const realFlush = store.flush.bind(store);
  const watched = Object.assign(Object.create(store), { flush: async () => { calls.push("flush"); return realFlush(); } });
  assert.equal(await signOut(api, watched), "signed_out");
  assert.deepEqual(calls, ["logout", "flush"]);
  assert.equal(b.data.size, 0);

  const b2 = new FakeBackend();
  b2.data.set(TOKEN_KEY, TOKEN);
  const s2 = await loadStore(b2);
  b2.failDelete = true;
  assert.equal(await signOut({ logout: async () => s2.removeItem(TOKEN_KEY) }, s2), "phone_kept");
});

test("G12 afterSignOut", () => {
  assert.deepEqual(afterSignOut("signed_out"), { route: "#/login", notice: null });
  assert.deepEqual(afterSignOut("phone_kept"), { route: "#/login", notice: PHONE_KEPT });
});

test("G12 saveSignIn: null when kept, the exact notice when the keychain refuses", async () => {
  const b = new FakeBackend();
  const store = await loadStore(b);
  store.setItem(TOKEN_KEY, TOKEN);
  assert.equal(await saveSignIn(store), null);
  assert.equal(b.data.get(TOKEN_KEY), TOKEN);
  const b2 = new FakeBackend();
  const s2 = await loadStore(b2);
  b2.failSet = true;
  s2.setItem(TOKEN_KEY, TOKEN);
  assert.equal(await saveSignIn(s2), NOT_SAVED);
});
