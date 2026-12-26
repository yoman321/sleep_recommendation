// G11 (plans/mobile-app.md, Design 5): deleting the account is one DELETE
// through createApi, with the token as Bearer; the token goes only after a
// 204, so a failed delete keeps the person signed in.
import { test } from "node:test";
import assert from "node:assert/strict";
import { ApiError, TOKEN_KEY, USER_KEY, createApi } from "../../web/src/lib/api.ts";
import type { User } from "../../web/src/lib/api.ts";
import { loadStore } from "../src/lib/store.ts";
import { BASE, FakeBackend, TOKEN, UID, fakeFetch } from "./fakes.ts";

const me: User = { id: UID, display_name: "A", timezone: "Europe/Paris", prep_minutes: 30, default_sleep_need_minutes: 480, settings: {} };

async function signedIn() {
  const b = new FakeBackend();
  b.data.set(TOKEN_KEY, TOKEN);
  b.data.set(USER_KEY, UID);
  return { b, store: await loadStore(b) };
}

test("G11 deleteUser: 1 DELETE to /v1/users/<id> with the Bearer token, then 0 keys", async () => {
  const { b, store } = await signedIn();
  const f = fakeFetch([{ status: 204 }]);
  const api = createApi({ base: BASE, fetch: f.fetch, storage: store, onLoggedOut: () => {} });
  await api.deleteUser(me);
  await store.flush();
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0].method, "DELETE");
  assert.equal(f.calls[0].url, `${BASE}/v1/users/${UID}`);
  assert.equal(f.calls[0].headers["Authorization"], "Bearer " + TOKEN);
  assert.equal(b.data.size, 0);
  assert.equal(api.hasToken(), false);
});

test("G11 deleteUser on a 500 rejects; 2 keys left, token unchanged", async () => {
  const { b, store } = await signedIn();
  const f = fakeFetch([{ status: 500, body: { error: { code: "internal", message: "boom" } } }]);
  const api = createApi({ base: BASE, fetch: f.fetch, storage: store, onLoggedOut: () => {} });
  await assert.rejects(api.deleteUser(me), (e: unknown) => e instanceof ApiError && e.status === 500);
  await store.flush();
  assert.equal(b.data.size, 2);
  assert.equal(b.data.get(TOKEN_KEY), TOKEN);
  assert.equal(store.getItem(TOKEN_KEY), TOKEN);
});
