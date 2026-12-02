import { createAllohaEnricher } from '../../adapters/alloha/client';
import { createCollapsEnricher } from '../../adapters/collaps/client';
import { createKodikStills } from '../../adapters/kodik/stills';
import { remoteSql } from '../../adapters/libsql/client';
import { createStore } from '../../adapters/libsql/store';
import { createOramaEngine } from '../../adapters/orama/engine';
import { createShikimoriSource } from '../../adapters/shikimori/client';
import { createTenraiEnricher } from '../../adapters/tenrai/client';
import { createTmdbBackdrops } from '../../adapters/tmdb/backdrops';
import { createTmdbEnricher } from '../../adapters/tmdb/client';
import { createTmdbIds } from '../../adapters/tmdb/ids';
import { createTmdbMovies } from '../../adapters/tmdb/movies';
import { createTmdbStills } from '../../adapters/tmdb/stills';
import { createVibixEnricher } from '../../adapters/vibix/client';
import { createYaniSource } from '../../adapters/yani/client';
import { routeStills } from '../../core/stills';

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
  const kodik = createKodikStills({
    apiUrl: env.KODIK_API_URL ?? 'https://kodik-api.com',
    token: env.KODIK_TOKEN ?? '',
  });

  return {
    store: createStore(remoteSql(env.TURSO_DATABASE_URL, env.TURSO_AUTH_TOKEN)),
    search: createOramaEngine(env.SEARCH_BUCKET),
    logger: log,
    yani,
    shikimori,
    vibix,
    tmdb: createTmdbEnricher({ apiKey: tmdbKey }),
    tmdbIds: createTmdbIds({ apiKey: tmdbKey }),
    tmdbBackdrops: createTmdbBackdrops({ apiKey: tmdbKey }),
    movies: createTmdbMovies({ apiKey: tmdbKey, now: Date.now }),
    stills: routeStills(kodik, createTmdbStills({ apiKey: tmdbKey }), kodik),
    alloha: createAllohaEnricher({
      baseUrl: env.ALLOHA_API_URL ?? 'https://api.apbugall.org/',
      token: env.ALLOHA_TOKEN ?? '',
    }),
    collaps: createCollapsEnricher({
      searchUrl: env.COLLAPSE_SEARCH_URL ?? 'https://api.bhcesh.me',
      embedUrl: env.COLLAPSE_EMBED_URL ?? 'https://api.luxembd.ws',
      token: env.COLLAPSE_TOKEN ?? '',
    }),
    tenrai: createTenraiEnricher(),
  };
}
