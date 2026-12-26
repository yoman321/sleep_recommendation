// stub for the mobile-app gates
import type { KeyValueStore } from "../../../web/src/lib/api.ts";

export interface Backend {
  get(k: string): Promise<string | null>;
  set(k: string, v: string): Promise<void>;
  delete(k: string): Promise<void>;
}

export interface TokenStore extends KeyValueStore {
  flush(): Promise<void>;
}

export async function loadStore(_backend: Backend): Promise<TokenStore> {
  return {
    getItem: () => null,
    setItem: () => {},
    removeItem: () => {},
    flush: async () => {},
  };
}
