import type { ProviderItem } from './domain';
import type { Logger, Store } from './ports';
import { fail, ok, type Result } from './result';

export type CatalogReport = {
  pages: number;
  fetched: number;
  stored: number;
  newest: number;
};

export type CatalogDeps = {
  store: Store;
  logger: Logger;
  clock: () => number;
  provider: string;
  pages: number;
  concurrency: number;
  full: boolean;
  fetch: (page: number) => Promise<Result<ProviderItem[]>>;
};

export async function runCatalog(deps: CatalogDeps): Promise<Result<CatalogReport>> {
  const migrated = await deps.store.migrate();
  if (!migrated.ok) return fail(migrated.error);
  const state = await deps.store.readState(`catalog:${deps.provider}:newest`);
  if (!state.ok) return fail(state.error);
  const cursor = Number(state.value ?? '0');
  const report: CatalogReport = { pages: 0, fetched: 0, stored: 0, newest: 0 };

  let page = 1;
  let emptyStreak = 0;
  while (page <= deps.pages) {
    const numbers: number[] = [];
    while (numbers.length < deps.concurrency && page <= deps.pages) {
      numbers.push(page);
      page += 1;
    }
    const results = await Promise.all(
      numbers.map(async (current) => {
        const result = await deps.fetch(current);
        if (!result.ok) {
          deps.logger({
            stage: 'catalog',
            source: deps.provider,
            level: 'warn',
            message: `page ${current}: ${result.error}`,
          });
          return { page: current, items: [] as ProviderItem[] };
        }
        return { page: current, items: result.value };
      }),
    );

    let datedInBatch = 0;
    let oldInBatch = 0;
    for (const { page: current, items } of results) {
      if (items.length === 0) {
        emptyStreak += 1;
        continue;
      }
      emptyStreak = 0;
      const stored = await deps.store.upsertProviderItems(deps.provider, items, deps.clock());
      if (!stored.ok) return fail(stored.error);
      report.pages += 1;
      report.fetched += items.length;
      report.stored += stored.value;
      for (const item of items) {
        if (item.addedAt > report.newest) report.newest = item.addedAt;
        if (item.addedAt > 0) {
          datedInBatch += 1;
          if (cursor > 0 && item.addedAt <= cursor) oldInBatch += 1;
        }
      }
      deps.logger({
        stage: 'catalog',
        source: deps.provider,
        level: 'info',
        message: `page ${current}: ${items.length} items`,
      });
    }

    if (emptyStreak >= 3) {
      deps.logger({
        stage: 'catalog',
        source: deps.provider,
        level: 'info',
        message: `stopped after page ${page - 1}: end of catalog`,
      });
      break;
    }
    if (!deps.full && cursor > 0 && datedInBatch > 0 && oldInBatch === datedInBatch) {
      deps.logger({
        stage: 'catalog',
        source: deps.provider,
        level: 'info',
        message: `stopped after page ${page - 1}: nothing newer than the cursor`,
      });
      break;
    }
  }

  if (report.newest > 0) {
    const written = await deps.store.writeState(
      `catalog:${deps.provider}:newest`,
      String(report.newest),
      deps.clock(),
    );
    if (!written.ok) return fail(written.error);
  }
  return ok(report);
}
