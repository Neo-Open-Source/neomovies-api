import { edgeCache, edgeStore } from '../adapters/cf/cache';
import { createApp } from '../adapters/http/app';
import { pgSql } from '../adapters/pg/client';
import { createStore } from '../adapters/pg/store';
import { createYaniCollections } from '../adapters/yani/collections';

export type WorkerEnv = {
  DATABASE_URL: string;
  YANI_API_URL?: string | undefined;
  YANI_APP_TOKEN?: string | undefined;
  CACHE_ENABLED?: string | undefined;
};

type Context = {
  waitUntil(promise: Promise<unknown>): void;
  passThroughOnException(): void;
  props: Record<string, unknown>;
};

export default {
  async fetch(request: Request, env: WorkerEnv, ctx: Context): Promise<Response> {
    const image = new URL(request.url).pathname.startsWith('/image/');
    const sql = pgSql(env.DATABASE_URL, { max: 4 });

    if (image) {
      const hit = await edgeStore()
        .match(request)
        .catch(() => undefined);
      if (hit !== undefined) {
        ctx.waitUntil(sql.close());
        return hit;
      }
    }

    const app = createApp({
      store: createStore(sql),
      ...(env.CACHE_ENABLED === 'false' ? {} : { cache: edgeCache() }),
      collections: createYaniCollections({
        baseUrl: env.YANI_API_URL ?? 'https://api.yani.tv',
        appToken: env.YANI_APP_TOKEN ?? '',
      }),
    });

    const response = await app.fetch(request, env, ctx);
    if (image && response.status === 200) {
      ctx.waitUntil(edgeStore().put(request, response.clone()));
    }
    ctx.waitUntil(sql.close());
    return response;
  },
};
