import { createClient } from 'redis';
import type { Cache } from '../../core/ports';

const noop: Cache = {
  get: async () => null,
  set: async () => undefined,
  close: async () => undefined,
};

export function valkeyCache(url: string): Cache {
  const client = createClient({
    url,
    socket: {
      connectTimeout: 1_000,
      reconnectStrategy: (retries) => (retries > 3 ? false : 1_000),
    },
  });
  client.on('error', () => undefined);
  const connected = client.connect().catch(() => null);
  let dead = false;

  return {
    async get(key) {
      if (dead) return null;
      if ((await connected) === null) {
        dead = true;
        return null;
      }
      try {
        const value = await client.get(key);
        return typeof value === 'string' ? value : null;
      } catch {
        dead = true;
        return null;
      }
    },
    async set(key, value, ttlSeconds) {
      if (dead) return;
      if ((await connected) === null) {
        dead = true;
        return;
      }
      try {
        await client.set(key, value, { EX: ttlSeconds });
      } catch {
        dead = true;
      }
    },
    async close() {
      dead = true;
      await client.quit().catch(() => undefined);
    },
  };
}

export const noCache: Cache = noop;
