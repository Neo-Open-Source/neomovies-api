import { Hono } from 'hono';
import { cache } from 'hono/cache';
import type { SearchEngine, Store } from '../../core/ports';
import type { createYaniCollections } from '../yani/collections';
import { imageResponse } from './image';
import { ok } from './respond';
import { collectionRoutes } from './routes/collections';
import { feedRoutes } from './routes/feed';
import { mediaRoutes } from './routes/media';
import { scheduleRoutes } from './routes/schedule';
import { searchRoutes } from './routes/search';

export type ApiEnv = {
  TURSO_DATABASE_URL: string;
  TURSO_AUTH_TOKEN: string;
  SEARCH_BUCKET: R2Bucket;
  YANI_API_URL?: string;
  YANI_APP_TOKEN?: string;
  CACHE_ENABLED?: string;
};

export type AppOptions = {
  store: Store;
  searcher?: SearchEngine;
  enableCache?: boolean;
  collections?: ReturnType<typeof createYaniCollections>;
};

const CACHED_PATHS = [
  '/api/v1/catalog/lists/*',
  '/api/v1/catalog/browse',
  '/api/v1/catalog/search',
  '/api/v1/catalog/collections',
  '/api/v1/catalog/collections/*',
  '/api/v1/catalog/schedule',
];

export function createApp(options: AppOptions): Hono {
  const app = new Hono();

  if (options.enableCache === true) {
    for (const path of CACHED_PATHS) {
      app.use(
        path,
        cache({
          cacheName: 'neowatch-catalog',
          cacheControl: 'public, max-age=120, stale-while-revalidate=600',
          onCacheNotAvailable: false,
        }),
      );
    }
  }

  app.get('/image/:provider/:type/:size/:key', imageResponse);
  app.get('/image/:provider/:type/:key', imageResponse);

  app.get('/api/v1/health', (c) => ok(c, { status: 'ok', time: new Date().toISOString() }));

  feedRoutes(app, options.store);
  searchRoutes(app, options.searcher);
  mediaRoutes(app, options.store);
  collectionRoutes(app, options.store, options.collections);
  scheduleRoutes(app, options.store);

  return app;
}
