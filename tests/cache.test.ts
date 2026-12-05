import { Hono } from 'hono';
import { describe, expect, it } from 'vitest';
import { cached } from '../src/adapters/http/cache';
import type { Cache } from '../src/core/ports';

function memoryCache(): Cache & { entries: Map<string, string> } {
  const entries = new Map<string, string>();
  return {
    entries,
    async get(key) {
      return entries.get(key) ?? null;
    },
    async set(key, value) {
      entries.set(key, value);
    },
    async close() {
      return undefined;
    },
  };
}

function app(cache: Cache | undefined) {
  const hono = new Hono();
  let calls = 0;
  if (cache !== undefined) hono.use('/api/v1/catalog/search', cached(cache));
  hono.get('/api/v1/catalog/search', (c) => {
    calls += 1;
    return c.json({ success: true, data: { calls } });
  });
  return { app: hono, calls: () => calls };
}

describe('valkey cache middleware', () => {
  it('serves the second request from cache', async () => {
    const cache = memoryCache();
    const server = app(cache);
    await server.app.request('/api/v1/catalog/search');
    const response = await server.app.request('/api/v1/catalog/search');
    expect(server.calls()).toBe(1);
    expect(response.headers.get('x-cache')).toBe('hit');
    expect(await response.json()).toEqual({ success: true, data: { calls: 1 } });
    expect(cache.entries.size).toBe(1);
  });

  it('works without a cache', async () => {
    const server = app(undefined);
    await server.app.request('/api/v1/catalog/search');
    const response = await server.app.request('/api/v1/catalog/search');
    expect(server.calls()).toBe(2);
    expect(response.headers.get('x-cache')).toBeNull();
  });
});
