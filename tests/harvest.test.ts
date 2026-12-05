import { describe, expect, it } from 'vitest';
import { runHarvest } from '../src/core/harvest';
import type { CandidateSource } from '../src/core/ports';
import { ok } from '../src/core/result';
import { candidate, NOW, testDb } from './helpers/db';

const first = candidate();
const second = candidate({
  key: 'yani_2',
  externalIds: { ...first.externalIds, yani: 2 },
  title: 'Второе аниме',
});

const source: CandidateSource = {
  name: 'fake',
  async list(_kind, page) {
    if (page === 1) return ok([first, second]);
    if (page === 2) return ok([second]);
    return ok([]);
  },
};

describe('catalog harvest', () => {
  it('stores unique candidates across pages and records state', async () => {
    const db = await testDb();
    try {
      const warnings: string[] = [];
      const result = await runHarvest({
        store: db.store,
        source,
        logger: (event) => warnings.push(event.message),
        clock: () => NOW,
        config: { pages: 3, pageSize: 10, concurrency: 2 },
      });
      expect(result.ok).toBe(true);
      if (!result.ok) return;
      expect(result.value.pages).toBe(3);
      expect(result.value.candidates).toBe(2);
      expect(result.value.stored).toBe(2);
      expect(result.value.failures).toEqual([]);
      expect(warnings).toEqual([]);

      const state = await db.store.readState('harvest:fake');
      expect(state.ok).toBe(true);
      if (!state.ok) return;
      expect(state.value).toBe(new Date(NOW).toISOString());
    } finally {
      await db.close();
    }
  });

  it('keeps harvesting when one page fails', async () => {
    const db = await testDb();
    try {
      const broken: CandidateSource = {
        name: 'broken',
        async list(_kind, page) {
          return page === 2 ? { ok: false, error: 'HTTP 503' } : ok([first]);
        },
      };
      const warnings: string[] = [];
      const result = await runHarvest({
        store: db.store,
        source: broken,
        logger: (event) => warnings.push(event.message),
        clock: () => NOW,
        config: { pages: 2, pageSize: 10, concurrency: 1 },
      });
      expect(result.ok).toBe(true);
      if (!result.ok) return;
      expect(result.value.failures).toEqual(['broken:2 HTTP 503']);
      expect(warnings).toEqual(['2: HTTP 503']);
      expect(result.value.stored).toBe(1);
    } finally {
      await db.close();
    }
  });
});
