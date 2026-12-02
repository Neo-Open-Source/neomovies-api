import { describe, expect, it } from 'vitest';
import { createApp } from '../src/adapters/http/app';
import { emptyDetail } from '../src/core/domain';
import type { SearchEngine } from '../src/core/ports';
import { rankFeeds } from '../src/core/rank';
import { ok } from '../src/core/result';
import { candidate, NOW, testDb } from './helpers/db';

describe('catalog API', () => {
  it('serves the v1 envelope and a detail card from the local database', async () => {
    const db = testDb();
    try {
      await db.store.migrate();
      expect((await db.store.upsertCandidates([candidate()])).ok).toBe(true);
      const detail = emptyDetail();
      detail.players = [
        {
          provider: 'YummyTV',
          translation: 'Озвучка',
          url: 'https://example.com/player',
          season: null,
          episode: 1,
          addedAt: NOW - 100,
        },
      ];
      await db.store.upsertDetails([{ key: 'yani_1', detail, visible: true }]);
      const inputs = await db.store.readFeedInputs();
      if (!inputs.ok) throw new Error(inputs.error);
      const ranked = rankFeeds(inputs.value, NOW);
      await db.store.replaceFeed('popular', ranked.popular, NOW);

      const app = createApp({ store: db.store });
      const listResponse = await app.request('/api/v1/catalog/lists/popular?page=1&limit=10');
      expect(listResponse.status).toBe(200);
      const list = (await listResponse.json()) as {
        success: boolean;
        data: { feed: string; total: number; items: { id: number }[] };
      };
      expect(list.success).toBe(true);
      expect(list.data.feed).toBe('popular');
      expect(list.data.items[0]?.id).toBeGreaterThanOrEqual(100_000);
      expect(list.data.items[0]?.id).toBeLessThan(1_000_000);

      const detailResponse = await app.request(
        `/api/v1/catalog/media/${String(list.data.items[0]?.id ?? 0)}`,
      );
      expect(detailResponse.status).toBe(200);
      const card = (await detailResponse.json()) as {
        data: { players: unknown[]; externalIds: { yani: number | null } };
      };
      expect(card.data.players).toHaveLength(1);
      expect(card.data.externalIds.yani).toBe(1);
      expect(card.data).not.toHaveProperty('key');

      const missing = await app.request('/api/v1/catalog/media/999');
      expect(missing.status).toBe(404);
      const alias = await app.request('/api/v1/catalog/lists/top_rating');
      expect(alias.status).toBe(200);
      const aliasBody = (await alias.json()) as { data: { feed: string } };
      expect(aliasBody.data.feed).toBe('top250');
      const freshAlias = await app.request('/api/v1/catalog/lists/created_at');
      expect(freshAlias.status).toBe(200);
      const freshBody = (await freshAlias.json()) as { data: { feed: string } };
      expect(freshBody.data.feed).toBe('fresh');

      const badFeed = await app.request('/api/v1/catalog/lists/unknown');
      expect(badFeed.status).toBe(400);
    } finally {
      db.close();
    }
  });

  it('serves search results through the v1 envelope', async () => {
    const db = testDb();
    try {
      const searcher: SearchEngine = {
        async save() {
          return ok(undefined);
        },
        async search(query) {
          return ok({ items: [], total: query.limit });
        },
      };
      const app = createApp({ store: db.store, searcher });
      const response = await app.request('/api/v1/catalog/search?q=ataka&page=1&limit=5');
      expect(response.status).toBe(200);
      const body = (await response.json()) as {
        success: boolean;
        data: { q: string; total: number };
      };
      expect(body.success).toBe(true);
      expect(body.data.q).toBe('ataka');
      expect(body.data.total).toBe(5);

      const invalid = await app.request('/api/v1/catalog/search?q=');
      expect(invalid.status).toBe(400);
    } finally {
      db.close();
    }
  });

  it('serves the upcoming schedule window filtered by site', async () => {
    const db = testDb();
    try {
      await db.store.migrate();
      await db.store.upsertCandidates([candidate()]);
      const detail = emptyDetail();
      detail.nextEpisodeAt = Date.now() + 3_600_000;
      detail.nextEpisode = 5;
      await db.store.upsertDetails([{ key: 'yani_1', detail, visible: true }]);

      const app = createApp({ store: db.store });
      const response = await app.request('/api/v1/catalog/schedule?days=14&site=neoani');
      expect(response.status).toBe(200);
      const body = (await response.json()) as {
        data: { items: { episode: number; site: string }[] };
      };
      expect(body.data.items).toHaveLength(1);
      expect(body.data.items[0]?.episode).toBe(5);
      expect(body.data.items[0]?.site).toBe('neoani');

      const otherSite = await app.request('/api/v1/catalog/schedule?days=14&site=neowatch');
      const otherBody = (await otherSite.json()) as { data: { items: unknown[] } };
      expect(otherBody.data.items).toHaveLength(0);

      const bad = await app.request('/api/v1/catalog/schedule?days=0');
      expect(bad.status).toBe(400);
    } finally {
      db.close();
    }
  });
});
