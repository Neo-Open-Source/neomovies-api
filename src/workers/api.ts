import { type ApiEnv, createApp } from '../adapters/http/app';
import { remoteSql } from '../adapters/libsql/client';
import { createStore } from '../adapters/libsql/store';
import { createOramaEngine } from '../adapters/orama/engine';
import { createYaniCollections } from '../adapters/yani/collections';

let app: ReturnType<typeof createApp> | undefined;

export default {
  fetch(request: Request, env: ApiEnv, ctx: ExecutionContext): Response | Promise<Response> {
    app ??= createApp({
      store: createStore(remoteSql(env.TURSO_DATABASE_URL, env.TURSO_AUTH_TOKEN)),
      searcher: createOramaEngine(env.SEARCH_BUCKET),
      collections: createYaniCollections({
        baseUrl: env.YANI_API_URL ?? 'https://api.yani.tv',
        appToken: env.YANI_APP_TOKEN ?? '',
      }),
      enableCache: env.CACHE_ENABLED !== 'false',
    });
    return app.fetch(request, env, ctx);
  },
};
