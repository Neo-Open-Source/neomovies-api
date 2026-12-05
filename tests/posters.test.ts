import { describe, expect, it } from 'vitest';
import type { ProviderItem } from '../src/core/domain';
import { type KpPosterSource, runPosters, type TmdbPosterSource } from '../src/core/posters';
import { fail, ok } from '../src/core/result';
import { candidate, NOW, testDb } from './helpers/db';

const tmdb = 555;
const kp = 777;

function providerItem(overrides: Partial<ProviderItem> = {}): ProviderItem {
  return {
    providerId: 'alloha-1',
    kp,
    imdb: null,
    tmdb,
    title: 'Тестовый фильм',
    originalTitle: null,
    year: 2025,
    country: 'США',
    isSeries: false,
    poster: null,
    description: null,
    genres: [],
    rating: null,
    ageRating: null,
    runtime: null,
    releaseDate: null,
    players: [
      {
        provider: 'Alloha',
        translation: 'Многоголосый',
        url: 'https://example.com/player/1',
        season: null,
        episode: null,
        addedAt: NOW,
      },
    ],
    addedAt: NOW,
    ...overrides,
  };
}

const posterless = candidate({
  key: 'tmdb_555',
  externalIds: { kp, imdb: null, tmdb, yani: null, shikimori: null, mal: null },
  kind: 'movie',
  format: 'MOVIE',
  poster: null,
});

const noKp: KpPosterSource = { poster: async () => ok(null) };
const noTmdb: TmdbPosterSource = { poster: async () => ok(null) };

async function prepare(): Promise<Awaited<ReturnType<typeof testDb>>> {
  const db = await testDb();
  await db.store.migrate();
  await db.store.upsertCandidates([posterless]);
  await db.store.appendPlayers([{ key: 'tmdb_555', players: providerItem().players }], NOW);
  await db.store.upsertProviderItems('Alloha', [providerItem()], NOW);
  return db;
}

describe('poster backfill', () => {
  it('prefers the kinopoisk cdn and makes the title visible', async () => {
    const db = await prepare();
    try {
      const result = await runPosters({
        store: db.store,
        kp: { poster: async (id) => ok(`https://st.kp.yandex.net/images/film_big/${id}.jpg`) },
        tmdb: { poster: async () => fail('should not be called') },
        logger: () => undefined,
        limit: 10,
        batch: 10,
        concurrency: 1,
      });
      expect(result.ok).toBe(true);
      if (!result.ok) return;
      expect(result.value.found).toBe(1);

      const filled = await db.store.markFilled();
      expect(filled.ok && filled.value).toBe(1);

      const media = await db.sql.execute(
        'SELECT poster, poster_original, visible FROM media WHERE key=?',
        ['tmdb_555'],
      );
      expect(media.rows[0]?.poster).toBe('/image/kp/poster/777.jpg');
      expect(media.rows[0]?.visible).toBe(1);

      const provider = await db.sql.execute(
        'SELECT poster, poster_checked_at FROM provider_item WHERE provider=?',
        ['Alloha'],
      );
      expect(provider.rows[0]?.poster).toBe('/image/kp/poster/777.jpg');
      expect(provider.rows[0]?.poster_checked_at).toBe(NOW);
    } finally {
      await db.close();
    }
  });

  it('falls back to tmdb when kinopoisk has no art', async () => {
    const db = await prepare();
    try {
      const result = await runPosters({
        store: db.store,
        kp: noKp,
        tmdb: { poster: async () => ok('https://image.tmdb.org/t/p/w500/poster.jpg') },
        logger: () => undefined,
        limit: 10,
        batch: 10,
        concurrency: 1,
      });
      expect(result.ok).toBe(true);
      const media = await db.sql.execute('SELECT poster FROM media WHERE key=?', ['tmdb_555']);
      expect(media.rows[0]?.poster).toBe('/image/tmdb/backdrop/w500/poster.jpg');
    } finally {
      await db.close();
    }
  });

  it('leaves a failed lookup pending so it is retried', async () => {
    const db = await prepare();
    try {
      const failed = await runPosters({
        store: db.store,
        kp: noKp,
        tmdb: { poster: async () => fail('timeout') },
        logger: () => undefined,
        limit: 10,
        batch: 10,
        concurrency: 1,
      });
      expect(failed.ok).toBe(true);
      const provider = await db.sql.execute(
        'SELECT poster_checked_at FROM provider_item WHERE provider=?',
        ['Alloha'],
      );
      expect(provider.rows[0]?.poster_checked_at).toBeNull();

      const retried = await runPosters({
        store: db.store,
        kp: noKp,
        tmdb: noTmdb,
        logger: () => undefined,
        limit: 10,
        batch: 10,
        concurrency: 1,
      });
      expect(retried.ok && retried.value.examined).toBe(1);
      const done = await db.sql.execute(
        'SELECT poster_checked_at FROM provider_item WHERE provider=?',
        ['Alloha'],
      );
      expect(done.rows[0]?.poster_checked_at).toBe(NOW);
    } finally {
      await db.close();
    }
  });
});
