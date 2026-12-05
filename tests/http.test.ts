import { describe, expect, it } from 'vitest';
import { createApp } from '../src/adapters/http/app';
import { emptyDetail } from '../src/core/domain';
import { rankFeeds } from '../src/core/rank';
import { candidate, NOW, testDb } from './helpers/db';

describe('catalog API', () => {
  it('serves the v1 envelope and a detail card from the local database', async () => {
    const db = await testDb();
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
      await db.close();
    }
  });

  it('serves one season of players and summarizes the rest', async () => {
    const db = await testDb();
    try {
      await db.store.migrate();
      await db.store.upsertCandidates([candidate()]);
      const detail = emptyDetail();
      detail.players = [1, 2, 3].flatMap((season) =>
        [1, 2].map((episode) => ({
          provider: 'Alloha',
          translation: 'Дубляж',
          url: `https://example.com/${String(season)}/${String(episode)}`,
          season,
          episode,
          addedAt: NOW - 100,
        })),
      );
      detail.episodeImages = [1, 2].flatMap((season) =>
        [1, 2].map((episode) => ({
          season,
          episode,
          url: `/image/alloha/still/${String(season)}/${String(episode)}.jpg`,
          original: `/image/alloha/still/${String(season)}/${String(episode)}.jpg`,
        })),
      );
      await db.store.upsertDetails([{ key: 'yani_1', detail, visible: true }]);
      const app = createApp({ store: db.store });

      const found = await app.request('/api/v1/catalog/external/yani/1');
      const foundBody = (await found.json()) as { data: { id: number } };

      const auto = await app.request(`/api/v1/catalog/media/${String(foundBody.data.id)}`);
      const autoBody = (await auto.json()) as {
        data: {
          seasonStats: { season: number; episodes: number; firstEpisode: number }[];
          episodes: number[];
          players: { season: number | null }[];
        };
      };
      expect(autoBody.data.seasonStats).toEqual([
        { season: 1, episodes: 2, firstEpisode: 1 },
        { season: 2, episodes: 2, firstEpisode: 1 },
        { season: 3, episodes: 2, firstEpisode: 1 },
      ]);
      expect(autoBody.data.episodes).toEqual([1, 2]);
      expect(autoBody.data.players.map((player) => player.season)).toEqual([1]);

      const second = await app.request(
        `/api/v1/catalog/media/${String(foundBody.data.id)}?season=2&episode=2`,
      );
      const secondBody = (await second.json()) as {
        data: { episodes: number[]; players: { episode: number | null }[] };
      };
      expect(secondBody.data.episodes).toEqual([1, 2]);
      expect(secondBody.data.players.map((player) => player.episode)).toEqual([2]);

      const stills = await app.request(
        `/api/v1/catalog/media/${String(foundBody.data.id)}/stills?season=2&from=2&to=2`,
      );
      const stillsBody = (await stills.json()) as { data: { items: { season: number | null }[] } };
      expect(stillsBody.data.items.map((image) => image.season)).toEqual([2]);

      const bare = await app.request(
        `/api/v1/catalog/media/${String(foundBody.data.id)}?players=0`,
      );
      const bareBody = (await bare.json()) as {
        data: { players: unknown[]; episodes: number[]; seasonStats: unknown[] };
      };
      expect(bareBody.data.players).toEqual([]);
      expect(bareBody.data.episodes).toEqual([]);
      expect(bareBody.data.seasonStats).toHaveLength(3);
    } finally {
      await db.close();
    }
  });

  it('composes the detail page payload', async () => {
    const db = await testDb();
    try {
      await db.store.migrate();
      await db.store.upsertCandidates([candidate()]);
      const detail = emptyDetail();
      detail.aliases = ['Тестовое аниме', 'Test Anime', 'Тестове аніме', 'Другое имя'];
      detail.players = [1, 2].map((episode) => ({
        provider: 'Alloha',
        translation: 'Дубляж',
        url: `https://example.com/1/${String(episode)}`,
        season: 1,
        episode,
        addedAt: NOW - 100,
      }));
      detail.characters = [
        {
          id: 1,
          name: 'Hero',
          russian: 'Герой',
          image: 'https://example.com/hero.jpg',
          role: 'main',
          seiyuu: 'Актриса',
          vaImage: null,
        },
      ];
      await db.store.upsertDetails([{ key: 'yani_1', detail, visible: true }]);
      const app = createApp({ store: db.store });

      const found = await app.request('/api/v1/catalog/external/yani/1');
      const foundBody = (await found.json()) as { data: { id: number } };
      const response = await app.request(
        `/api/v1/catalog/media/${String(foundBody.data.id)}/detail`,
      );
      expect(response.status).toBe(200);
      const body = (await response.json()) as {
        data: {
          names: { en: string; uk: string; original: string; alternatives: string[] };
          episodes: number | null;
          seasons: number | null;
          characters: { main: { russian: string | null }[]; support: unknown[] };
          franchise: unknown[];
          similar: unknown[];
        };
      };
      expect(body.data.names).toEqual({
        en: 'Test Anime',
        uk: 'Тестове аніме',
        original: '',
        alternatives: ['Другое имя'],
      });
      expect(body.data.episodes).toBe(2);
      expect(body.data.seasons).toBe(1);
      expect(body.data.characters.main.map((item) => item.russian)).toEqual(['Герой']);
      expect(body.data.characters.support).toEqual([]);
      expect(body.data.franchise).toEqual([]);
      expect(body.data.similar).toEqual([]);
    } finally {
      await db.close();
    }
  });

  it('serves search results through the v1 envelope', async () => {
    const db = await testDb();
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

      const app = createApp({ store: db.store });
      const response = await app.request('/api/v1/catalog/search?q=аниме&page=1&limit=5');
      expect(response.status).toBe(200);
      const body = (await response.json()) as {
        success: boolean;
        data: { q: string; total: number; items: { title: string }[] };
      };
      expect(body.success).toBe(true);
      expect(body.data.q).toBe('аниме');
      expect(body.data.total).toBe(1);
      expect(body.data.items[0]?.title).toBe('Тестовое аниме');

      const invalid = await app.request('/api/v1/catalog/search?q=');
      expect(invalid.status).toBe(400);
    } finally {
      await db.close();
    }
  });

  it('serves the upcoming schedule window filtered by site', async () => {
    const db = await testDb();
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
      await db.close();
    }
  });
});
