import { describe, expect, it } from 'vitest';
import { createOramaEngine, type SnapshotStore } from '../src/adapters/orama/engine';
import type { SearchDocument } from '../src/core/domain';

function fakeBucket(seed?: string): SnapshotStore {
  const values = new Map<string, string>();
  if (seed !== undefined) values.set('catalog.json', seed);
  return {
    async get(key) {
      const value = values.get(key);
      return value === undefined ? null : { text: async () => value };
    },
    async put(key, value) {
      values.set(key, value);
    },
  };
}

function document(id: number, title: string, aliases: string[]): SearchDocument {
  return {
    id,
    kind: 'anime',
    library: 'neoani',
    format: 'TV',
    title,
    originalTitle: null,
    aliases,
    year: 2024,
    poster: 'https://static.yani.tv/1.jpg',
    rating: 8,
    votes: 1_000,
    genres: ['Драма'],
  };
}

const documents = [
  document(1, 'Собеседница', ['Bloom into you']),
  document(2, 'Атака титанов', ['Shingeki no Kyojin']),
];

describe('orama search engine', () => {
  it('finds titles by Russian word forms and Latin aliases from a restored snapshot', async () => {
    const bucket = fakeBucket();
    expect((await createOramaEngine(bucket).save(documents, 1_000)).ok).toBe(true);

    const engine = createOramaEngine(bucket);
    for (const [query, expected] of [
      ['собеседниц', 'Собеседница'],
      ['bloom into', 'Собеседница'],
      ['атак титан', 'Атака титанов'],
    ] as const) {
      const result = await engine.search({ q: query, page: 1, limit: 10 });
      expect(result.ok).toBe(true);
      if (!result.ok) return;
      expect(result.value.items[0]?.title).toBe(expected);
    }
  });

  it('paginates and reports the total', async () => {
    const bucket = fakeBucket();
    await createOramaEngine(bucket).save(documents, 1_000);
    const result = await createOramaEngine(bucket).search({ q: 'драма', page: 1, limit: 1 });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.total).toBe(2);
    expect(result.value.items).toHaveLength(1);
  });

  it('never returns neodrama titles and keeps the library scope', async () => {
    const bucket = fakeBucket();
    const dorama = {
      ...document(3, 'Сегун', []),
      kind: 'tv' as const,
      library: 'neodrama' as const,
    };
    await createOramaEngine(bucket).save([...documents, dorama], 1_000);
    const engine = createOramaEngine(bucket);
    const all = await engine.search({ q: 'сегун', page: 1, limit: 10 });
    expect(all.ok).toBe(true);
    if (!all.ok) return;
    expect(all.value.total).toBe(0);

    const anime = await engine.search({ q: 'атака', page: 1, limit: 10, site: 'neoani' });
    expect(anime.ok).toBe(true);
    if (!anime.ok) return;
    expect(anime.value.items[0]?.site).toBe('neoani');
  });

  it('returns an empty page when the snapshot is missing', async () => {
    const result = await createOramaEngine(fakeBucket()).search({ q: 'любое', page: 1, limit: 10 });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.total).toBe(0);
    expect(result.value.items).toEqual([]);
  });
});
