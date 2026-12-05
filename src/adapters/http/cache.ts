import type { MiddlewareHandler } from 'hono';
import type { Cache } from '../../core/ports';

const MAX_AGE = 120;

const CACHED_PATHS = [
  '/api/v1/catalog/lists/*',
  '/api/v1/catalog/browse',
  '/api/v1/catalog/search',
  '/api/v1/catalog/collections',
  '/api/v1/catalog/collections/*',
  '/api/v1/catalog/schedule',
  '/api/v1/catalog/media/*',
];

export function cachedPaths(): readonly string[] {
  return CACHED_PATHS;
}

export function cached(cache: Cache): MiddlewareHandler {
  return async (c, next) => {
    if (c.req.method !== 'GET') return next();
    const key = `nw:${c.req.url}`;
    const hit = await cache.get(key);
    if (hit !== null) {
      return c.body(hit, 200, {
        'content-type': 'application/json; charset=utf-8',
        'cache-control': `public, max-age=${String(MAX_AGE)}, stale-while-revalidate=600`,
        'x-cache': 'hit',
      });
    }
    await next();
    if (c.res.status !== 200) return;
    const type = c.res.headers.get('content-type') ?? '';
    if (!type.includes('application/json')) return;
    const body = await c.res.clone().text();
    await cache.set(key, body, MAX_AGE);
  };
}
