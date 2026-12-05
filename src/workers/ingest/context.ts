import { fetchCatalogPage } from '../../adapters/alloha/catalog';
import { createAllohaEnricher } from '../../adapters/alloha/client';
import { createAllohaSeasons } from '../../adapters/alloha/seasons';
import { createCollapsEnricher } from '../../adapters/collaps/client';
import { createKodikStills } from '../../adapters/kodik/stills';
import { createKpPosters } from '../../adapters/kp/posters';
import { pgSql } from '../../adapters/pg/client';
import { createStore } from '../../adapters/pg/store';
import { createShikimoriSource } from '../../adapters/shikimori/client';
import { createTenraiEnricher } from '../../adapters/tenrai/client';
import { createTmdbArt } from '../../adapters/tmdb/art';
import { createTmdbBackdrops } from '../../adapters/tmdb/backdrops';
import { createTmdbEnricher } from '../../adapters/tmdb/client';
import { createTmdbIds } from '../../adapters/tmdb/ids';
import { createTmdbMovies } from '../../adapters/tmdb/movies';
import { createTmdbPosters } from '../../adapters/tmdb/posters';
import { createTmdbStills } from '../../adapters/tmdb/stills';
import { createVibixEnricher } from '../../adapters/vibix/client';
import { createYaniSource } from '../../adapters/yani/client';
import { routeStills } from '../../core/stills';

export type IngestEnv = {
  DATABASE_URL: string;
  TMDB_API_KEY?: string | undefined;
  ALLOHA_API_URL?: string | undefined;
  ALLOHA_TOKEN?: string | undefined;
  ALLOHA_REFERER?: string | undefined;
  CATALOG_PAGES?: string | undefined;
  CATALOG_FULL?: string | undefined;
  SEED_LIMIT?: string | undefined;
  SEED_BATCH?: string | undefined;
  POSTER_LIMIT?: string | undefined;
  POSTER_BATCH?: string | undefined;
  POSTER_CONCURRENCY?: string | undefined;
  ART_LIMIT?: string | undefined;
  ART_CONCURRENCY?: string | undefined;
  YANI_API_URL?: string | undefined;
  YANI_APP_TOKEN?: string | undefined;
  SHIKIMORI_API_URL?: string | undefined;
  SHIKIMORI_ROLES_URL?: string | undefined;
  ADMIN_TOKEN?: string | undefined;
  COLLAPSE_SEARCH_URL?: string | undefined;
  COLLAPSE_EMBED_URL?: string | undefined;
  COLLAPSE_TOKEN?: string | undefined;
  KODIK_API_URL?: string | undefined;
  KODIK_TOKEN?: string | undefined;
  VIBIX_API_URL?: string | undefined;
  VIBIX_EMBED_URL?: string | undefined;
  VIBIX_API_TOKEN?: string | undefined;
};

export type IngestContext = ReturnType<typeof createContext>;

const log = (event: {
  stage: string;
  source: string;
  level: 'info' | 'warn';
  message: string;
}): void => {
  console.log(JSON.stringify(event));
};

export function createContext(env: IngestEnv) {
  const tmdbKey = env.TMDB_API_KEY ?? '';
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
  const vibix = createVibixEnricher({
    apiUrl: env.VIBIX_API_URL ?? 'https://vibix.org',
    embedUrl: env.VIBIX_EMBED_URL ?? 'https://river-3-329.kinescopecdn.net',
    token: env.VIBIX_API_TOKEN ?? '',
  });
  const allohaCatalog = {
    baseUrl: env.ALLOHA_API_URL ?? 'https://api.apbugall.org/',
    token: env.ALLOHA_TOKEN ?? '',
  };
  const kodik = createKodikStills({
    apiUrl: env.KODIK_API_URL ?? 'https://kodik-api.com',
    token: env.KODIK_TOKEN ?? '',
  });

  return {
    store: createStore(pgSql(env.DATABASE_URL)),
    logger: log,
    yani,
    shikimori,
    vibix,
    tmdb: createTmdbEnricher({ apiKey: tmdbKey }),
    tmdbIds: createTmdbIds({ apiKey: tmdbKey }),
    tmdbBackdrops: createTmdbBackdrops({ apiKey: tmdbKey }),
    art: createTmdbArt({ apiKey: tmdbKey }),
    tmdbPosters: createTmdbPosters({ apiKey: tmdbKey }),
    kpPosters: createKpPosters(),
    movies: createTmdbMovies({ apiKey: tmdbKey, now: Date.now }),
    stills: routeStills(kodik, createTmdbStills({ apiKey: tmdbKey }), kodik),
    alloha: createAllohaEnricher(allohaCatalog),
    seasons: createAllohaSeasons({ referer: env.ALLOHA_REFERER ?? 'https://ru.yummyani.me/' }),
    allohaCatalog: (page: number) => fetchCatalogPage(allohaCatalog, page),
    collaps: createCollapsEnricher({
      searchUrl: env.COLLAPSE_SEARCH_URL ?? 'https://api.bhcesh.me',
      embedUrl: env.COLLAPSE_EMBED_URL ?? 'https://api.luxembd.ws',
      token: env.COLLAPSE_TOKEN ?? '',
    }),
    tenrai: createTenraiEnricher(),
  };
}
