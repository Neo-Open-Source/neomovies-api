import { describe, expect, it } from 'vitest';
import { emptyDetail } from '../src/core/domain';
import { runPipeline } from '../src/core/pipeline';
import type { CandidateSource, Enricher } from '../src/core/ports';
import { ok } from '../src/core/result';
import { candidate, NOW, testDb } from './helpers/db';

const first = candidate();
const second = candidate({
  key: 'yani_2',
  externalIds: { ...first.externalIds, yani: 2 },
  title: 'Второе аниме',
  rating: 7,
  votes: 500,
  signals: [{ source: 'yani-views', position: 2, weight: 1, capturedAt: NOW }],
});
const posterless = candidate({
  key: 'yani_3',
  externalIds: { ...first.externalIds, yani: 3 },
  title: 'Без постера',
  poster: null,
  signals: [{ source: 'yani-views', position: 3, weight: 1, capturedAt: NOW }],
});

const source: CandidateSource = {
  name: 'fake',
  async list(kind, page) {
    return kind === 'popular' && page === 1 ? ok([first, second, posterless]) : ok([]);
  },
};

const enricher: Enricher = {
  name: 'fake-enrich',
  async enrich(value) {
    const detail = emptyDetail();
    if (value.externalIds.yani !== null) {
      detail.players = [
        {
          provider: 'Плеер Kodik',
          translation: 'Озвучка',
          url: `https://example.com/player/${String(value.externalIds.yani)}`,
          season: null,
          episode: 1,
          addedAt: NOW - 1_000,
        },
      ];
      detail.ratings = [{ source: 'yani', value: value.rating ?? 0, votes: value.votes ?? 0 }];
    }
    return ok(detail);
  },
};

function deps(db: Awaited<ReturnType<typeof testDb>>) {
  return {
    store: db.store,
    sources: [source],
    enrichers: [enricher],
    logger: () => undefined,
    clock: () => NOW,
    config: { pages: 1, pageSize: 10, enrichLimit: 10, concurrency: 2 },
  };
}

describe('ingest pipeline', () => {
  it('stores candidates, drops posterless titles and materializes all three feeds', async () => {
    const db = await testDb();
    try {
      const result = await runPipeline(deps(db));
      expect(result.ok).toBe(true);
      if (!result.ok) return;
      expect(result.value.candidates).toBe(3);
      expect(result.value.visible).toBe(2);
      expect(result.value.feeds.popular).toBe(2);
      expect(result.value.feeds.top250).toBe(1);
      expect(result.value.feeds.fresh).toBe(2);

      const feed = await db.store.readFeed('popular', 1, 10);
      expect(feed.ok).toBe(true);
      if (!feed.ok) return;
      expect(feed.value.items.map((item) => item.id)).toHaveLength(2);
      expect(feed.value.items.every((item) => item.id >= 100_000 && item.id < 1_000_000)).toBe(
        true,
      );
      expect(feed.value.total).toBe(2);

      const detail = await db.store.readMedia(feed.value.items[0]?.id ?? 0);
      expect(detail.ok).toBe(true);
      if (!detail.ok || detail.value === null) return;
      expect(detail.value.players).toHaveLength(1);
      expect(detail.value.ratings[0]?.source).toBe('yani');
    } finally {
      await db.close();
    }
  });

  it('is idempotent on a second run', async () => {
    const db = await testDb();
    try {
      const firstRun = await runPipeline(deps(db));
      const secondRun = await runPipeline(deps(db));
      expect(firstRun.ok && secondRun.ok).toBe(true);
      const inputs = await db.store.readFeedInputs();
      expect(inputs.ok).toBe(true);
      if (inputs.ok) expect(inputs.value).toHaveLength(2);
    } finally {
      await db.close();
    }
  });
});
