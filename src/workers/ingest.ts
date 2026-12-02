import { createAllohaEnricher } from '../adapters/alloha/client';
import { createCollapsEnricher } from '../adapters/collaps/client';
import { createKodikStills } from '../adapters/kodik/stills';
import { remoteSql } from '../adapters/libsql/client';
import { createStore } from '../adapters/libsql/store';
import { createOramaEngine } from '../adapters/orama/engine';
import { createShikimoriSource } from '../adapters/shikimori/client';
import { createTenraiEnricher } from '../adapters/tenrai/client';
import { createTmdbBackdrops } from '../adapters/tmdb/backdrops';
import { createTmdbEnricher } from '../adapters/tmdb/client';
import { createTmdbIds } from '../adapters/tmdb/ids';
import { createTmdbMovies } from '../adapters/tmdb/movies';
import { discoverThemes } from '../adapters/tmdb/theme-source';
import { THEMES } from '../adapters/tmdb/themes';
import { createVibixEnricher } from '../adapters/vibix/client';
import { createYaniSource } from '../adapters/yani/client';
import { runAttach } from '../core/attach';
import { runCollections } from '../core/collections';
import { FEEDS, type Feed } from '../core/domain';
import { runHarvest } from '../core/harvest';
import { runPipeline } from '../core/pipeline';
import { rankFeeds } from '../core/rank';
import { fail, ok, type Result } from '../core/result';
import { runStills } from '../core/stills';

export type IngestEnv = {
  TURSO_DATABASE_URL: string;
  TURSO_AUTH_TOKEN: string;
  TMDB_API_KEY?: string;
  ALLOHA_API_URL?: string;
  ALLOHA_TOKEN?: string;
  SEARCH_BUCKET: R2Bucket;
  YANI_API_URL?: string;
  YANI_APP_TOKEN?: string;
  SHIKIMORI_API_URL?: string;
  SHIKIMORI_ROLES_URL?: string;
  ADMIN_TOKEN?: string;
  COLLAPSE_SEARCH_URL?: string;
  COLLAPSE_EMBED_URL?: string;
  COLLAPSE_TOKEN?: string;
  KODIK_API_URL?: string;
  KODIK_TOKEN?: string;
  VIBIX_API_URL?: string;
  VIBIX_EMBED_URL?: string;
  VIBIX_API_TOKEN?: string;
};

type Stage = 'pipeline' | 'feeds' | 'anime' | 'movies' | 'collections' | 'vibix' | 'stills';
type StageReport = {
  stage: Stage;
  candidates: number;
  enriched: number;
  visible: number;
  feeds: Record<Feed, number>;
};

const CRON_STAGES: Record<string, Stage> = {
  '*/15 * * * *': 'pipeline',
  '17 * * * *': 'feeds',
  '23 3 * * *': 'anime',
  '47 4 * * *': 'movies',
  '13 5 * * *': 'collections',
};

function context(env: IngestEnv) {
  const store = createStore(remoteSql(env.TURSO_DATABASE_URL, env.TURSO_AUTH_TOKEN));
  const yani = createYaniSource({
    baseUrl: env.YANI_API_URL ?? 'https://api.yani.tv',
    appToken: env.YANI_APP_TOKEN ?? '',
    now: Date.now,
  });
  const shikimori = createShikimoriSource({
    baseUrl: env.SHIKIMORI_API_URL ?? 'https://shikimori.rip/api',
    rolesBaseUrl: env.SHIKIMORI_ROLES_URL ?? 'https://shikimori.one/api',
    now: Date.now,
  });
  const tmdb = createTmdbEnricher({ apiKey: env.TMDB_API_KEY ?? '' });
  const movies = createTmdbMovies({ apiKey: env.TMDB_API_KEY ?? '', now: Date.now });
  const tmdbIds = createTmdbIds({ apiKey: env.TMDB_API_KEY ?? '' });
  const tmdbBackdrops = createTmdbBackdrops({ apiKey: env.TMDB_API_KEY ?? '' });
  const alloha = createAllohaEnricher({
    baseUrl: env.ALLOHA_API_URL ?? 'https://api.apbugall.org/',
    token: env.ALLOHA_TOKEN ?? '',
  });
  const collaps = createCollapsEnricher({
    searchUrl: env.COLLAPSE_SEARCH_URL ?? 'https://api.bhcesh.me',
    embedUrl: env.COLLAPSE_EMBED_URL ?? 'https://api.luxembd.ws',
    token: env.COLLAPSE_TOKEN ?? '',
  });
  const tenrai = createTenraiEnricher();
  const vibix = createVibixEnricher({
    apiUrl: env.VIBIX_API_URL ?? 'https://vibix.org',
    embedUrl: env.VIBIX_EMBED_URL ?? 'https://river-3-329.kinescopecdn.net',
    token: env.VIBIX_API_TOKEN ?? '',
  });
  const logger = (event: {
    stage: string;
    source: string;
    level: 'info' | 'warn';
    message: string;
  }): void => {
    console.log(JSON.stringify(event));
  };
  const kodik = createKodikStills({
    apiUrl: env.KODIK_API_URL ?? 'https://kodik-api.com',
    token: env.KODIK_TOKEN ?? '',
  });
  return {
    store,
    yani,
    shikimori,
    tmdb,
    movies,
    tmdbIds,
    tmdbBackdrops,
    alloha,
    collaps,
    tenrai,
    vibix,
    kodik,
    search: createOramaEngine(env.SEARCH_BUCKET),
    logger,
  };
}

async function runStage(env: IngestEnv, stage: Stage): Promise<Result<StageReport>> {
  const {
    store,
    yani,
    shikimori,
    tmdb,
    movies,
    tmdbIds,
    tmdbBackdrops,
    alloha,
    collaps,
    tenrai,
    vibix,
    kodik,
    search,
    logger,
  } = context(env);
  if (stage === 'stills') {
    const result = await runStills({
      store,
      source: kodik,
      logger,
      config: { limit: 5000, concurrency: 4 },
    });
    if (!result.ok) return fail(result.error);
    return ok({
      stage,
      candidates: result.value.media,
      enriched: result.value.updated,
      visible: result.value.images,
      feeds: { popular: 0, top250: 0, fresh: 0 },
    });
  }
  if (stage === 'vibix') {
    const result = await runAttach({
      store,
      enricher: vibix,
      logger,
      clock: Date.now,
      config: { limit: 5000, concurrency: 4, provider: 'Vibix' },
    });
    if (!result.ok) return fail(result.error);
    return ok({
      stage,
      candidates: result.value.media,
      enriched: result.value.attached,
      visible: 0,
      feeds: { popular: 0, top250: 0, fresh: 0 },
    });
  }
  if (stage === 'collections') {
    const discovery = await discoverThemes(env.TMDB_API_KEY ?? '', THEMES, 2);
    if (!discovery.ok) return fail(discovery.error);
    const result = await runCollections({
      store,
      candidates: discovery.value.candidates,
      groups: discovery.value.groups,
      enrichers: [tmdbIds, tmdbBackdrops, alloha, collaps, vibix],
      logger,
      clock: Date.now,
      config: { enrichLimit: 400, concurrency: 4 },
    });
    if (!result.ok) return fail(result.error);
    return ok({
      stage,
      candidates: discovery.value.candidates.length,
      enriched: result.value,
      visible: 0,
      feeds: { popular: 0, top250: 0, fresh: 0 },
    });
  }
  if (stage === 'movies') {
    const result = await runPipeline({
      store,
      sources: [movies],
      enrichers: [tmdbIds, tmdbBackdrops, alloha, collaps, vibix],
      logger,
      clock: Date.now,
      config: { pages: 3, pageSize: 20, enrichLimit: 120, concurrency: 4, keyPrefixes: ['tmdb_'] },
    });
    if (!result.ok) return fail(result.error);
    const documents = await store.readSearchDocuments();
    if (!documents.ok) {
      logger({ stage: 'index', source: 'store', level: 'warn', message: documents.error });
    } else {
      const indexed = await search.save(documents.value, Date.now());
      if (!indexed.ok) {
        logger({ stage: 'index', source: 'orama', level: 'warn', message: indexed.error });
      }
    }
    return ok({ stage, ...result.value });
  }
  if (stage === 'anime') {
    const result = await runHarvest({
      store,
      source: yani,
      logger,
      clock: Date.now,
      config: { pages: 340, pageSize: 50, concurrency: 5 },
    });
    if (!result.ok) return fail(result.error);
    return ok({
      stage,
      candidates: result.value.candidates,
      enriched: 0,
      visible: 0,
      feeds: { popular: 0, top250: 0, fresh: 0 },
    });
  }
  if (stage === 'pipeline') {
    const result = await runPipeline({
      store,
      sources: [yani, shikimori],
      enrichers: [shikimori, yani, tenrai, tmdb, vibix],
      logger,
      clock: Date.now,
      config: {
        pages: 3,
        pageSize: 50,
        enrichLimit: 400,
        concurrency: 5,
        keyPrefixes: ['yani_', 'shikimori_'],
      },
    });
    if (!result.ok) return fail(result.error);
    const documents = await store.readSearchDocuments();
    if (!documents.ok) {
      logger({ stage: 'index', source: 'store', level: 'warn', message: documents.error });
    } else {
      const indexed = await search.save(documents.value, Date.now());
      if (!indexed.ok) {
        logger({ stage: 'index', source: 'orama', level: 'warn', message: indexed.error });
      }
    }
    return ok({ stage, ...result.value });
  }

  const migrated = await store.migrate();
  if (!migrated.ok) return fail(migrated.error);
  const inputs = await store.readFeedInputs();
  if (!inputs.ok) return fail(inputs.error);
  const now = Date.now();
  const ranked = rankFeeds(inputs.value, now);
  for (const feed of FEEDS) {
    const replaced = await store.replaceFeed(feed, ranked[feed], now);
    if (!replaced.ok) return fail(replaced.error);
  }
  const state = await store.writeState('feeds:last', new Date(now).toISOString(), now);
  if (!state.ok) logger({ stage: 'feeds', source: 'store', level: 'warn', message: state.error });
  return ok({
    stage,
    candidates: 0,
    enriched: 0,
    visible: 0,
    feeds: {
      popular: ranked.popular.length,
      top250: ranked.top250.length,
      fresh: ranked.fresh.length,
    },
  });
}

export default {
  async scheduled(
    controller: ScheduledController,
    env: IngestEnv,
    ctx: ExecutionContext,
  ): Promise<void> {
    const stage = CRON_STAGES[controller.cron];
    if (stage === undefined) return;
    ctx.waitUntil(
      runStage(env, stage).then((result) => {
        if (result.ok) console.log(JSON.stringify({ stage, report: result.value }));
        else console.error(JSON.stringify({ stage, error: result.error }));
      }),
    );
  },

  async fetch(request: Request, env: IngestEnv): Promise<Response> {
    if (request.method !== 'POST') return new Response('Method Not Allowed', { status: 405 });
    if (env.ADMIN_TOKEN === undefined || request.headers.get('x-admin-token') !== env.ADMIN_TOKEN) {
      return new Response('Unauthorized', { status: 401 });
    }
    const raw = new URL(request.url).searchParams.get('stage');
    if (
      raw !== 'pipeline' &&
      raw !== 'feeds' &&
      raw !== 'anime' &&
      raw !== 'movies' &&
      raw !== 'collections' &&
      raw !== 'vibix' &&
      raw !== 'stills'
    ) {
      return Response.json(
        {
          success: false,
          error: 'stage must be pipeline, feeds, anime, movies, collections, vibix or stills',
        },
        { status: 400 },
      );
    }
    try {
      const result = await runStage(env, raw);
      return Response.json(
        result.ok ? { success: true, data: result.value } : { success: false, error: result.error },
        { status: result.ok ? 200 : 502 },
      );
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      return Response.json({ success: false, error: message }, { status: 502 });
    }
  },
};
