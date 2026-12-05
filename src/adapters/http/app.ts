import { Hono } from 'hono';
import type { Cache, Store } from '../../core/ports';
import type { createYaniCollections } from '../yani/collections';
import { cached, cachedPaths } from './cache';
import { imageResponse } from './image';
import { ok } from './respond';
import { collectionRoutes } from './routes/collections';
import { feedRoutes } from './routes/feed';
import { mediaRoutes } from './routes/media';
import { scheduleRoutes } from './routes/schedule';
import { searchRoutes } from './routes/search';

export type ApiEnv = {
  DATABASE_URL: string;
  VALKEY_URL?: string;
  YANI_API_URL?: string;
  YANI_APP_TOKEN?: string;
  CACHE_ENABLED?: string;
};

export type AppOptions = {
  store: Store;
  cache?: Cache;
  collections?: ReturnType<typeof createYaniCollections>;
};

export function createApp(options: AppOptions): Hono {
  const app = new Hono();

  if (options.cache !== undefined) {
    for (const path of cachedPaths()) app.use(path, cached(options.cache));
  }

  app.get('/image/:provider/:type/:size/:key', imageResponse);
  app.get('/image/:provider/:type/:key', imageResponse);

  app.get('/api/v1/health', (c) => ok(c, { status: 'ok', time: new Date().toISOString() }));

  feedRoutes(app, options.store);
  searchRoutes(app, options.store);
  mediaRoutes(app, options.store);
  collectionRoutes(app, options.store, options.collections);
  scheduleRoutes(app, options.store);

  return app;
}
