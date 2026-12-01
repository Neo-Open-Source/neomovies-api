import pLimit from 'p-limit';
import type { Candidate } from './domain';
import { mergeCandidates } from './merge';
import type { CandidateSource, Logger, Store } from './ports';
import { fail, ok, type Result } from './result';

export type HarvestConfig = {
  pages: number;
  pageSize: number;
  concurrency: number;
};

export type HarvestReport = {
  source: string;
  pages: number;
  candidates: number;
  stored: number;
  failures: string[];
};

export type HarvestDeps = {
  store: Store;
  source: CandidateSource;
  logger: Logger;
  clock: () => number;
  config: HarvestConfig;
};

export async function runHarvest(deps: HarvestDeps): Promise<Result<HarvestReport>> {
  const report: HarvestReport = {
    source: deps.source.name,
    pages: 0,
    candidates: 0,
    stored: 0,
    failures: [],
  };
  const migrated = await deps.store.migrate();
  if (!migrated.ok) return fail(migrated.error);

  const limit = pLimit(deps.config.concurrency);
  const batches = await Promise.all(
    Array.from({ length: deps.config.pages }, (_, index) =>
      limit(async (): Promise<readonly Candidate[]> => {
        const page = index + 1;
        const result = await deps.source.list('fresh', page, deps.config.pageSize);
        if (result.ok) {
          report.pages += 1;
          return result.value;
        }
        report.failures.push(`${deps.source.name}:${page} ${result.error}`);
        deps.logger({
          stage: 'harvest',
          source: deps.source.name,
          level: 'warn',
          message: `${page}: ${result.error}`,
        });
        return [];
      }),
    ),
  );

  const candidates = mergeCandidates(batches.flat());
  report.candidates = candidates.length;
  const saved = await deps.store.upsertCandidates(candidates);
  if (!saved.ok) return fail(saved.error);
  report.stored = saved.value;

  const state = await deps.store.writeState(
    `harvest:${deps.source.name}`,
    new Date(deps.clock()).toISOString(),
    deps.clock(),
  );
  if (!state.ok)
    deps.logger({ stage: 'harvest', source: 'store', level: 'warn', message: state.error });
  return ok(report);
}
