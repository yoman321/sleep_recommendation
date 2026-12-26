// The phone's token store (plans/mobile-app.md, Design 3). createApi reads
// and writes its store at once, but the keychain answers later, so the two
// keys are read once at start into memory. Reads come from memory; each write
// changes memory, then goes to the keychain in order. flush() waits for every
// write so far and fails if one failed, so a screen can say the phone kept
// (or did not keep) a sign-in. The native calls live in src/secure.ts only.
import { TOKEN_KEY, USER_KEY } from "../../../web/src/lib/api.ts";
import type { KeyValueStore } from "../../../web/src/lib/api.ts";

export interface Backend {
  get(k: string): Promise<string | null>;
  set(k: string, v: string): Promise<void>;
  delete(k: string): Promise<void>;
}

export interface TokenStore extends KeyValueStore {
  flush(): Promise<void>;
}

export async function loadStore(backend: Backend): Promise<TokenStore> {
  const mem = new Map<string, string>();
  for (const k of [TOKEN_KEY, USER_KEY]) {
    const v = await backend.get(k);
    if (v !== null) mem.set(k, v);
  }
  // queue runs the writes one after another; failed remembers a failure
  // until the next flush reports it.
  let queue: Promise<void> = Promise.resolve();
  let failed: unknown = null;
  const write = (run: () => Promise<void>) => {
    queue = queue.then(run).catch((e) => {
      failed = e;
    });
  };
  return {
    getItem: (k) => mem.get(k) ?? null,
    setItem: (k, v) => {
      mem.set(k, v);
      write(() => backend.set(k, v));
    },
    removeItem: (k) => {
      mem.delete(k);
      write(() => backend.delete(k));
    },
    flush: async () => {
      await queue;
      if (failed !== null) {
        const e = failed;
        failed = null;
        throw e;
      }
    },
  };
}
