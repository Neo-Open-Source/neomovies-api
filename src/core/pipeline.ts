import pLimit from 'p-limit';
import { mergeDetails } from './detail';
import type { Candidate, Feed, MediaDetail } from './domain';
import { emptyDetail, FEEDS } from './domain';
import { mergeCandidates } from './merge';
import { isVisible } from './normalize';
import type { CandidateSource, Enricher, Logger, Store } from './ports';
import { rankFeeds } from './rank';
import { fail, ok, type Result } from './result';

export type PipelineConfig = {
  pages: number;
  pageSize: number;
  enrichLimit: number;
  concurrency: number;
  keyPrefixes?: readonly string[];
};

export type PipelineReport = {
  candidates: number;
  enriched: number;
  visible: number;
  feeds: Record<Feed, number>;
  failures: string[];
};

export type PipelineDeps = {
  store: Store;
  sources: readonly CandidateSource[];
  enrichers: readonly Enricher[];
  logger: Logger;
  clock: () => number;
  config: PipelineConfig;
};

function emptyReport(): PipelineReport {
  return {
    candidates: 0,
    enriched: 0,
    visible: 0,
    feeds: { popular: 0, top250: 0, fresh: 0 },
    failures: [],
  };
}

async function collect(deps: PipelineDeps, report: PipelineReport): Promise<Candidate[]> {
  const limit = pLimit(deps.config.concurrency);
  const jobs = deps.sources.flatMap((source) =>
    FEEDS.flatMap((feed) =>
      Array.from({ length: deps.config.pages }, (_, index) => ({ source, feed, page: index + 1 })),
    ),
  );
  const pages = await Promise.all(
    jobs.map((job) =>
      limit(async (): Promise<readonly Candidate[]> => {
        const result = await job.source.list(job.feed, job.page, deps.config.pageSize);
        if (result.ok) return result.value;
        report.failures.push(`${job.source.name}:${job.feed}:${job.page} ${result.error}`);
        deps.logger({
          stage: 'collect',
          source: job.source.name,
          level: 'warn',
          message: result.error,
        });
        return [];
      }),
    ),
  );
  return mergeCandidates(pages.flat());
}

const REMOTE_PLAYERS = new Set(['alloha', 'collaps']);

function catalogKey(candidate: Candidate): string | null {
  const ids = candidate.externalIds;
  if (ids.tmdb !== null) return `tmdb:${ids.tmdb}`;
  if (ids.imdb !== null) return `imdb:${ids.imdb}`;
  if (ids.kp !== null) return `kp:${ids.kp}`;
  return null;
}

async function enrich(
  deps: PipelineDeps,
  candidates: readonly Candidate[],
  report: PipelineReport,
): Promise<Result<{ key: string; detail: MediaDetail; visible: boolean }[]>> {
  const catalog = await deps.store.readProviderPlayers({
    tmdb: candidates.flatMap((candidate) =>
      candidate.externalIds.tmdb === null ? [] : [candidate.externalIds.tmdb],
    ),
    imdb: candidates.flatMap((candidate) =>
      candidate.externalIds.imdb === null ? [] : [candidate.externalIds.imdb],
    ),
    kp: candidates.flatMap((candidate) =>
      candidate.externalIds.kp === null ? [] : [candidate.externalIds.kp],
    ),
  });
  if (!catalog.ok) return fail(catalog.error);
  const pending = await deps.store.readPendingKeys(
    deps.config.enrichLimit,
    deps.config.keyPrefixes,
    deps.clock(),
  );
  if (!pending.ok) return fail(pending.error);
  const byKey = new Map(candidates.map((candidate) => [candidate.key, candidate]));
  const limit = pLimit(deps.config.concurrency);
  const enriched = await Promise.all(
    pending.value
      .filter((key) => byKey.has(key))
      .map((key) =>
        limit(async () => {
          const candidate = byKey.get(key);
          if (candidate === undefined) return null;
          const local = catalogKey(candidate);
          const known = local === null ? [] : (catalog.value.get(local) ?? []);
          let detail = {
            ...emptyDetail(),
            externalIds: { ...candidate.externalIds },
            players: [...known],
          };
          let current = candidate;
          let succeeded = known.length > 0 ? 1 : 0;
          for (const enricher of deps.enrichers) {
            if (known.length > 0 && REMOTE_PLAYERS.has(enricher.name)) continue;
            const result = await enricher.enrich(current);
            if (!result.ok) {
              report.failures.push(`${enricher.name}:${key} ${result.error}`);
              deps.logger({
                stage: 'enrich',
                source: enricher.name,
                level: 'warn',
                message: `${key}: ${result.error}`,
              });
              continue;
            }
            succeeded += 1;
            detail = mergeDetails(detail, result.value);
            current = { ...current, externalIds: { ...detail.externalIds } };
          }
          if (succeeded === 0) return null;
          report.enriched += 1;
          return { key, detail, visible: isVisible(candidate, detail) };
        }),
      ),
  );
  const items = enriched.filter(
    (item): item is { key: string; detail: MediaDetail; visible: boolean } => item !== null,
  );
  report.visible = items.filter((item) => item.visible).length;
  return ok(items);
}

export async function runPipeline(deps: PipelineDeps): Promise<Result<PipelineReport>> {
  const report = emptyReport();
  const migrated = await deps.store.migrate();
  if (!migrated.ok) return fail(migrated.error);

  const candidates = await collect(deps, report);
  report.candidates = candidates.length;
  const upserted = await deps.store.upsertCandidates(candidates);
  if (!upserted.ok) return fail(upserted.error);

  const enriched = await enrich(deps, candidates, report);
  if (!enriched.ok) return fail(enriched.error);
  const saved = await deps.store.upsertDetails(enriched.value);
  if (!saved.ok) return fail(saved.error);

  const now = deps.clock();
  const inputs = await deps.store.readFeedInputs();
  if (!inputs.ok) return fail(inputs.error);
  const ranked = rankFeeds(inputs.value, now);
  for (const feed of FEEDS) {
    const replaced = await deps.store.replaceFeed(feed, ranked[feed], now);
    if (!replaced.ok) return fail(replaced.error);
    report.feeds[feed] = ranked[feed].length;
  }

  const state = await deps.store.writeState('pipeline:last', new Date(now).toISOString(), now);
  if (!state.ok)
    deps.logger({ stage: 'state', source: 'store', level: 'warn', message: state.error });
  return ok(report);
}
