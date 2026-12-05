import { discoverThemes } from '../../adapters/tmdb/theme-source';
import { THEMES } from '../../adapters/tmdb/themes';
import { runArt } from '../../core/art';
import { runAttach } from '../../core/attach';
import { runCatalog } from '../../core/catalog';
import { runCollections } from '../../core/collections';
import { FEEDS, type Feed } from '../../core/domain';
import { runHarvest } from '../../core/harvest';
import { runPipeline } from '../../core/pipeline';
import { runPosters } from '../../core/posters';
import { rankFeeds } from '../../core/rank';
import { fail, ok, type Result } from '../../core/result';
import { runSeasons } from '../../core/seasons';
import { runSeed } from '../../core/seed';
import { runStills } from '../../core/stills';
import { createContext, type IngestContext, type IngestEnv } from './context';

export const STAGES = [
  'pipeline',
  'feeds',
  'anime',
  'movies',
  'collections',
  'vibix',
  'stills',
  'seasons',
  'art',
  'catalog',
  'seed',
  'posters',
  'prune',
] as const;

export type Stage = (typeof STAGES)[number];

export type StageReport = {
  stage: Stage;
  candidates: number;
  enriched: number;
  visible: number;
  feeds: Record<Feed, number>;
};

type PipelineOptions = Omit<Parameters<typeof runPipeline>[0], 'store' | 'logger' | 'clock'>;
type HarvestOptions = Omit<Parameters<typeof runHarvest>[0], 'store' | 'logger' | 'clock'>;

const empty = (stage: Stage): StageReport => ({
  stage,
  candidates: 0,
  enriched: 0,
  visible: 0,
  feeds: { popular: 0, top250: 0, fresh: 0 },
});

export async function runStage(env: IngestEnv, stage: Stage): Promise<Result<StageReport>> {
  const ctx = createContext(env);

  switch (stage) {
    case 'stills': {
      const result = await runStills({
        store: ctx.store,
        source: ctx.stills,
        logger: ctx.logger,
        config: { limit: 5000, concurrency: 4 },
      });
      if (!result.ok) return fail(result.error);
      return ok({
        ...empty(stage),
        candidates: result.value.media,
        enriched: result.value.updated,
        visible: result.value.images,
      });
    }
    case 'seasons': {
      const result = await runSeasons({
        store: ctx.store,
        source: ctx.seasons,
        logger: ctx.logger,
        config: { limit: 5000, concurrency: 6 },
      });
      if (!result.ok) return fail(result.error);
      return ok({
        ...empty(stage),
        candidates: result.value.titles,
        enriched: result.value.replaced,
        visible: result.value.players,
      });
    }
    case 'art': {
      const result = await runArt({
        store: ctx.store,
        source: ctx.art,
        logger: ctx.logger,
        config: {
          limit: Number(env.ART_LIMIT ?? '4000'),
          concurrency: Number(env.ART_CONCURRENCY ?? '8'),
        },
      });
      if (!result.ok) return fail(result.error);
      return ok({
        ...empty(stage),
        candidates: result.value.titles,
        enriched: result.value.described + result.value.bannered + result.value.meta,
      });
    }
    case 'vibix': {
      const result = await runAttach({
        store: ctx.store,
        enricher: ctx.vibix,
        logger: ctx.logger,
        clock: Date.now,
        config: { limit: 5000, concurrency: 4, provider: 'Vibix' },
      });
      if (!result.ok) return fail(result.error);
      return ok({
        ...empty(stage),
        candidates: result.value.media,
        enriched: result.value.attached,
      });
    }
    case 'collections': {
      const discovery = await discoverThemes(env.TMDB_API_KEY ?? '', THEMES, 2);
      if (!discovery.ok) return fail(discovery.error);
      const result = await runCollections({
        store: ctx.store,
        candidates: discovery.value.candidates,
        groups: discovery.value.groups,
        enrichers: [ctx.tmdbIds, ctx.tmdbBackdrops, ctx.alloha, ctx.collaps, ctx.vibix],
        logger: ctx.logger,
        clock: Date.now,
        config: { enrichLimit: 400, concurrency: 4 },
      });
      if (!result.ok) return fail(result.error);
      return ok({
        ...empty(stage),
        candidates: discovery.value.candidates.length,
        enriched: result.value,
      });
    }
    case 'catalog': {
      const result = await runCatalog({
        store: ctx.store,
        logger: ctx.logger,
        clock: Date.now,
        provider: 'Alloha',
        pages: Number(env.CATALOG_PAGES ?? '4000'),
        concurrency: 2,
        full: env.CATALOG_FULL === '1',
        fetch: (page) => ctx.allohaCatalog(page),
      });
      if (!result.ok) return fail(result.error);
      return ok({
        ...empty(stage),
        candidates: result.value.fetched,
        enriched: result.value.stored,
      });
    }
    case 'seed': {
      const result = await runSeed({
        store: ctx.store,
        logger: ctx.logger,
        clock: Date.now,
        provider: 'Alloha',
        limit: Number(env.SEED_LIMIT ?? '200000'),
        batch: Number(env.SEED_BATCH ?? '500'),
      });
      if (!result.ok) return fail(result.error);
      return ok({
        ...empty(stage),
        candidates: result.value.examined,
        enriched: result.value.created,
        visible: result.value.visible,
      });
    }
    case 'posters': {
      const result = await runPosters({
        store: ctx.store,
        kp: ctx.kpPosters,
        tmdb: ctx.tmdbPosters,
        logger: ctx.logger,
        limit: Number(env.POSTER_LIMIT ?? '12000'),
        batch: Number(env.POSTER_BATCH ?? '500'),
        concurrency: Number(env.POSTER_CONCURRENCY ?? '8'),
      });
      if (!result.ok) return fail(result.error);
      const filled = await ctx.store.markFilled();
      if (!filled.ok) return fail(filled.error);
      return ok({
        ...empty(stage),
        candidates: result.value.examined,
        enriched: result.value.updated,
        visible: filled.value,
      });
    }
    case 'prune': {
      const result = await ctx.store.pruneDead(Date.now() - 180 * 24 * 60 * 60 * 1_000);
      if (!result.ok) return fail(result.error);
      return ok({ ...empty(stage), candidates: result.value });
    }
    case 'movies':
      return pipelineStage(ctx, stage, {
        sources: [ctx.movies],
        enrichers: [ctx.tmdbIds, ctx.tmdbBackdrops, ctx.alloha, ctx.collaps, ctx.vibix],
        config: {
          pages: 30,
          pageSize: 20,
          enrichLimit: 3000,
          concurrency: 4,
          keyPrefixes: ['tmdb_'],
        },
      });
    case 'pipeline':
      return pipelineStage(ctx, stage, {
        sources: [ctx.yani, ctx.shikimori],
        enrichers: [ctx.shikimori, ctx.yani, ctx.tenrai, ctx.tmdb, ctx.vibix],
        config: {
          pages: 3,
          pageSize: 50,
          enrichLimit: 400,
          concurrency: 5,
          keyPrefixes: ['yani_', 'shikimori_'],
        },
      });
    case 'anime':
      return animeStage(ctx, stage, { pages: 340, pageSize: 50, concurrency: 5 });
    case 'feeds':
      return feedsStage(ctx, stage);
  }
}

async function pipelineStage(
  ctx: IngestContext,
  stage: Stage,
  options: PipelineOptions,
): Promise<Result<StageReport>> {
  const result = await runPipeline({
    store: ctx.store,
    logger: ctx.logger,
    clock: Date.now,
    ...options,
  });
  if (!result.ok) return fail(result.error);
  return ok({ ...empty(stage), ...result.value });
}

async function animeStage(
  ctx: IngestContext,
  stage: Stage,
  config: HarvestOptions['config'],
): Promise<Result<StageReport>> {
  const result = await runHarvest({
    store: ctx.store,
    source: ctx.yani,
    logger: ctx.logger,
    clock: Date.now,
    config,
  });
  if (!result.ok) return fail(result.error);
  return ok({ ...empty(stage), candidates: result.value.candidates });
}

async function feedsStage(ctx: IngestContext, stage: Stage): Promise<Result<StageReport>> {
  const migrated = await ctx.store.migrate();
  if (!migrated.ok) return fail(migrated.error);

  const inputs = await ctx.store.readFeedInputs();
  if (!inputs.ok) return fail(inputs.error);

  const now = Date.now();
  const ranked = rankFeeds(inputs.value, now);
  for (const feed of FEEDS) {
    const replaced = await ctx.store.replaceFeed(feed, ranked[feed], now);
    if (!replaced.ok) return fail(replaced.error);
  }

  const facets = await ctx.store.refreshFacets(now);
  if (!facets.ok) return fail(facets.error);

  const state = await ctx.store.writeState('feeds:last', new Date(now).toISOString(), now);
  if (!state.ok) {
    ctx.logger({ stage, source: 'store', level: 'warn', message: state.error });
  }

  return ok({
    ...empty(stage),
    feeds: {
      popular: ranked.popular.length,
      top250: ranked.top250.length,
      fresh: ranked.fresh.length,
    },
  });
}
