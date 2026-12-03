import { discoverThemes } from '../../adapters/tmdb/theme-source';
import { THEMES } from '../../adapters/tmdb/themes';
import { runAttach } from '../../core/attach';
import { runCollections } from '../../core/collections';
import { FEEDS, type Feed } from '../../core/domain';
import { runHarvest } from '../../core/harvest';
import { runPipeline } from '../../core/pipeline';
import type { SearchEngine } from '../../core/ports';
import { rankFeeds } from '../../core/rank';
import { fail, ok, type Result } from '../../core/result';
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

export async function runStage(
  env: IngestEnv,
  stage: Stage,
  search: SearchEngine,
): Promise<Result<StageReport>> {
  const ctx = createContext(env, search);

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
    case 'movies':
      return pipelineStage(ctx, stage, {
        sources: [ctx.movies],
        enrichers: [ctx.tmdbIds, ctx.tmdbBackdrops, ctx.alloha, ctx.collaps, ctx.vibix],
        config: {
          pages: 3,
          pageSize: 20,
          enrichLimit: 120,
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
  await reindex(ctx);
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

async function reindex(ctx: IngestContext): Promise<void> {
  const documents = await ctx.store.readSearchDocuments();
  if (!documents.ok) {
    ctx.logger({ stage: 'index', source: 'store', level: 'warn', message: documents.error });
    return;
  }
  const indexed = await ctx.search.save(documents.value, Date.now());
  if (!indexed.ok) {
    ctx.logger({ stage: 'index', source: 'orama', level: 'warn', message: indexed.error });
  }
}
