import type { Cache } from '../../core/ports';

type EdgeStore = {
  match(request: Request): Promise<Response | undefined>;
  put(request: Request, response: Response): Promise<void>;
};

const PREFIX = 'nw:';

export function edgeStore(): EdgeStore {
  return (globalThis as unknown as { caches: { default: EdgeStore } }).caches.default;
}

function requestFor(key: string): Request | null {
  const raw = key.startsWith(PREFIX) ? key.slice(PREFIX.length) : key;
  if (!raw.startsWith('http://') && !raw.startsWith('https://')) return null;
  try {
    return new Request(raw);
  } catch {
    return null;
  }
}

export function edgeCache(): Cache {
  return {
    async get(key) {
      const request = requestFor(key);
      if (request === null) return null;
      const hit = await edgeStore().match(request);
      return hit === undefined ? null : hit.text();
    },
    async set(key, value, ttlSeconds) {
      const request = requestFor(key);
      if (request === null) return;
      await edgeStore().put(
        request,
        new Response(value, {
          headers: {
            'content-type': 'application/json; charset=utf-8',
            'cache-control': `public, max-age=${String(ttlSeconds)}`,
          },
        }),
      );
    },
    async close() {
      return undefined;
    },
  };
}
