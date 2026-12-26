// G2 (plans/mobile-app.md, Design 3): the token store. It reads the keychain
// once, then answers createApi from memory and writes through, in order.
import { test } from "node:test";
import assert from "node:assert/strict";
import { TOKEN_KEY, USER_KEY, createApi } from "../../web/src/lib/api.ts";
import { loadStore } from "../src/lib/store.ts";
import { BASE, FakeBackend, TOKEN, UID, fakeFetch } from "./fakes.ts";

test("G2 loadStore reads the 2 keys once; a kept token shows in hasToken", async () => {
  const b = new FakeBackend();
  b.data.set(TOKEN_KEY, TOKEN);
  b.data.set(USER_KEY, UID);
  const store = await loadStore(b);
  assert.deepEqual(b.ops, [["get", TOKEN_KEY], ["get", USER_KEY]]);
  const api = createApi({ base: BASE, fetch: fakeFetch([]).fetch, storage: store, onLoggedOut: () => {} });
  assert.equal(api.hasToken(), true);
  assert.equal(api.userId(), UID);
});

test("G2 login writes token then user; logout deletes both; 0 keys left", async () => {
  const b = new FakeBackend();
  const store = await loadStore(b);
  const f = fakeFetch([{ status: 200, body: { token: TOKEN, user_id: UID } }, { status: 204 }]);
  const api = createApi({ base: BASE, fetch: f.fetch, storage: store, onLoggedOut: () => {} });
  await api.login({ email: "a@b.org", password: "pw-long-enough" });
  await store.flush();
  assert.deepEqual(b.ops.slice(2), [["set", TOKEN_KEY], ["set", USER_KEY]]);
  assert.equal(b.data.size, 2);
  await api.logout();
  await store.flush();
  assert.deepEqual(b.ops.slice(2), [["set", TOKEN_KEY], ["set", USER_KEY], ["del", TOKEN_KEY], ["del", USER_KEY]]);
  assert.equal(b.data.size, 0);
  assert.equal(api.hasToken(), false);
});

test("G2 a 401 on a token route leaves 0 keys", async () => {
  const b = new FakeBackend();
  b.data.set(TOKEN_KEY, TOKEN);
  b.data.set(USER_KEY, UID);
  const store = await loadStore(b);
  let out = 0;
  const f = fakeFetch([{ status: 401, body: { error: { code: "unauthorized", message: "token gone" } } }]);
  const api = createApi({ base: BASE, fetch: f.fetch, storage: store, onLoggedOut: () => out++ });
  await assert.rejects(api.me());
  await store.flush();
  assert.equal(out, 1);
  assert.equal(b.data.size, 0);
});

test("G2 a failing delete makes flush reject", async () => {
  const b = new FakeBackend();
  b.data.set(TOKEN_KEY, TOKEN);
  const store = await loadStore(b);
  b.failDelete = true;
  store.removeItem(TOKEN_KEY);
  assert.equal(store.getItem(TOKEN_KEY), null);
  await assert.rejects(store.flush());
});
