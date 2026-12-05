import { describe, expect, it } from 'vitest';
import type { SearchQuery } from '../src/core/domain';
import { NOW, testDb } from './helpers/db';

type Row = {
  publicId: number;
  title: string;
  kind?: string;
  library?: string;
  originalTitle?: string;
  aliases?: readonly string[];
  genres?: readonly string[];
  countries?: readonly string[];
  tags?: readonly string[];
  year?: number;
  rating?: number | null;
  status?: string;
  format?: string;
  visible?: boolean;
};

async function seed(db: Awaited<ReturnType<typeof testDb>>, rows: readonly Row[]): Promise<void> {
  await db.store.migrate();
  for (const row of rows) {
    await db.sql.execute({
      sql: `INSERT INTO media
        (key, public_id, kind, format, library, title, original_title, aliases, year, poster, status,
         rating, votes, genres, countries, tags, visible, created_at, updated_at)
        VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
      args: [
        `key_${row.publicId}`,
        row.publicId,
        row.kind ?? 'movie',
        row.format ?? 'MOVIE',
        row.library ?? 'neowatch',
        row.title,
        row.originalTitle ?? null,
        JSON.stringify(row.aliases ?? []),
        row.year ?? 2020,
        '/image/tmdb/backdrop/w500/poster.jpg',
        row.status ?? 'released',
        row.rating ?? null,
        100,
        JSON.stringify(row.genres ?? []),
        JSON.stringify(row.countries ?? []),
        JSON.stringify(row.tags ?? []),
        row.visible === false ? 0 : 1,
        NOW,
        NOW,
      ],
    });
  }
}

const query = (overrides: Partial<SearchQuery> = {}): SearchQuery => ({
  q: '',
  page: 1,
  limit: 10,
  ...overrides,
});

const rows: readonly Row[] = [
  {
    publicId: 1,
    title: 'След',
    year: 2007,
    rating: 6,
    genres: ['Детектив'],
    tags: ['длинный'],
    countries: ['Россия'],
  },
  {
    publicId: 2,
    title: 'Следствие вели',
    year: 2006,
    rating: 8,
    genres: ['Документальный'],
  },
  {
    publicId: 3,
    title: 'Тёмный лес',
    aliases: ['След в тумане'],
    year: 2018,
    rating: 5,
  },
  {
    publicId: 4,
    title: 'Следопыт',
    originalTitle: 'The Tracker',
    year: 2019,
    rating: 7,
    genres: ['Боевик'],
  },
  {
    publicId: 5,
    title: 'След',
    kind: 'tv',
    library: 'neodrama',
    year: 2021,
    rating: 9,
  },
  {
    publicId: 6,
    title: 'След',
    kind: 'anime',
    library: 'neoani',
    year: 2022,
    rating: 4,
  },
];

describe('search', () => {
  it('matches any case and ranks an exact title first', async () => {
    const db = await testDb();
    try {
      await seed(db, rows);
      const result = await db.store.search(query({ q: 'след' }));
      expect(result.ok).toBe(true);
      if (!result.ok) return;
      expect(result.value.items.map((item) => item.id)).toEqual([1, 6, 2, 4, 3]);
      expect(result.value.total).toBe(5);
      expect(result.value.items[0]?.site).toBe('neowatch');
      expect(result.value.items[1]?.site).toBe('neoani');
    } finally {
      await db.close();
    }
  });

  it('finds a title by an alias and by the original name', async () => {
    const db = await testDb();
    try {
      await seed(db, rows);
      const alias = await db.store.search(query({ q: 'тумане' }));
      expect(alias.ok && alias.value.items.map((item) => item.id)).toEqual([3]);
      const original = await db.store.search(query({ q: 'TRACKER' }));
      expect(original.ok && original.value.items.map((item) => item.id)).toEqual([4]);
    } finally {
      await db.close();
    }
  });

  it('applies the site, kind, year and json filters', async () => {
    const db = await testDb();
    try {
      await seed(db, rows);
      const anime = await db.store.search(query({ q: 'след', site: 'neoani' }));
      expect(anime.ok && anime.value.items.map((item) => item.id)).toEqual([6]);

      const recent = await db.store.search(query({ q: 'след', yearFrom: 2010 }));
      expect(recent.ok && recent.value.items.map((item) => item.id)).toEqual([6, 4, 3]);

      const tagged = await db.store.search(query({ q: 'след', tags: ['длинный'] }));
      expect(tagged.ok && tagged.value.items.map((item) => item.id)).toEqual([1]);

      const genre = await db.store.search(query({ q: '', genres: ['Боевик'] }));
      expect(genre.ok && genre.value.items.map((item) => item.id)).toEqual([4]);

      const country = await db.store.search(query({ q: '', countries: ['Россия'] }));
      expect(country.ok && country.value.items.map((item) => item.id)).toEqual([1]);
    } finally {
      await db.close();
    }
  });

  it('hides invisible and eastern titles', async () => {
    const db = await testDb();
    try {
      await seed(db, [...rows, { publicId: 7, title: 'След солнца', visible: false }]);
      const result = await db.store.search(query({ q: 'след' }));
      expect(result.ok && result.value.total).toBe(5);
    } finally {
      await db.close();
    }
  });

  it('paginates and keeps the full total', async () => {
    const db = await testDb();
    try {
      await seed(db, rows);
      const first = await db.store.search(query({ q: 'след', limit: 2 }));
      const second = await db.store.search(query({ q: 'след', limit: 2, page: 2 }));
      expect(first.ok && first.value.items.map((item) => item.id)).toEqual([1, 6]);
      expect(second.ok && second.value.items.map((item) => item.id)).toEqual([2, 4]);
      expect(second.ok && second.value.total).toBe(5);
    } finally {
      await db.close();
    }
  });
});
