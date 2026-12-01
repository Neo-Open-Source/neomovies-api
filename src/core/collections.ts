import type { Candidate, CollectionSeed } from './domain';
import { runPipeline } from './pipeline';
import type { CandidateSource, Enricher, Logger, Store } from './ports';
import { fail, ok, type Result } from './result';

export type ThemeGroup = {
  seed: CollectionSeed;
  tmdbIds: number[];
};

export type CollectionsConfig = {
  enrichLimit: number;
  concurrency: number;
};

export type CollectionsDeps = {
  store: Store;
  candidates: readonly Candidate[];
  groups: readonly ThemeGroup[];
  enrichers: readonly Enricher[];
  logger: Logger;
  clock: () => number;
  config: CollectionsConfig;
};

export async function runCollections(deps: CollectionsDeps): Promise<Result<number>> {
  const migrated = await deps.store.migrate();
  if (!migrated.ok) return fail(migrated.error);
  const source: CandidateSource = {
    name: 'themes',
    async list() {
      return ok(deps.candidates);
    },
  };
  const pipeline = await runPipeline({
    store: deps.store,
    sources: [source],
    enrichers: deps.enrichers,
    logger: deps.logger,
    clock: deps.clock,
    config: {
      pages: 1,
      pageSize: 1,
      enrichLimit: deps.config.enrichLimit,
      concurrency: deps.config.concurrency,
      keyPrefixes: ['tmdb_'],
    },
  });
  if (!pipeline.ok) return fail(pipeline.error);

  let saved = 0;
  for (const group of deps.groups) {
    const resolved = await deps.store.findMediaByExternalBatch('tmdb', group.tmdbIds, []);
    if (!resolved.ok) continue;
    const byTmdb = new Map(
      resolved.value.flatMap((card) => {
        const id = card.externalIds.tmdb;
        return id === null ? [] : [[id, card.id] as const];
      }),
    );
    const ids = group.tmdbIds.flatMap((id) => {
      const mediaId = byTmdb.get(id);
      return mediaId === undefined ? [] : [mediaId];
    });
    if (ids.length === 0) continue;
    const written = await deps.store.writeCollection(
      group.seed.key,
      group.seed.titles,
      group.seed.descriptions,
      ids,
      deps.clock(),
    );
    if (written.ok) saved += 1;
  }
  return ok(saved);
}
