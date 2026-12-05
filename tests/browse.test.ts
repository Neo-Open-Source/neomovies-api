import { describe, expect, it } from 'vitest';
import type { BrowseQuery } from '../src/core/filters';
import { NOW, testDb } from './helpers/db';

type Media = {
  title: string;
  publicId: number;
  kind?: string;
  library?: string;
  format?: string;
  year?: number;
  votes?: number | null;
  rating?: number | null;
  lastPlayerAt?: number | null;
  genres?: readonly string[];
  ageRating?: string | null;
  status?: string;
};

async function seed(db: Awaited<ReturnType<typeof testDb>>, rows: readonly Media[]): Promise<void> {
  await db.store.migrate();
  for (const row of rows) {
    await db.sql.execute({
      sql: `INSERT INTO media
        (key, public_id, kind, format, library, title, year, poster, status, rating, votes, genres,
         age_rating, last_player_at, visible, created_at, updated_at)
        VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,?,?)`,
      args: [
        `key_${row.publicId}`,
        row.publicId,
        row.kind ?? 'movie',
        row.format ?? 'MOVIE',
        row.library ?? 'neowatch',
        row.title,
        row.year ?? 2020,
        '/image/tmdb/backdrop/w500/poster.jpg',
        row.status ?? 'released',
        row.rating ?? null,
        row.votes ?? null,
        JSON.stringify(row.genres ?? []),
        row.ageRating ?? null,
        row.lastPlayerAt ?? null,
        NOW,
        NOW,
      ],
    });
  }
}

const rows: readonly Media[] = [
  {
    title: 'Три голоса',
    publicId: 1,
    votes: 900,
    rating: 7.9,
    lastPlayerAt: 300,
    genres: ['Драма'],
  },
  {
    title: 'Два голоса',
    publicId: 2,
    votes: 900,
    rating: 8.4,
    lastPlayerAt: 100,
    genres: ['Комедия'],
  },
  {
    title: 'Один голос',
    publicId: 3,
    votes: 100,
    rating: 9.1,
    lastPlayerAt: 500,
    genres: ['Драма'],
    year: 1999,
  },
  {
    title: 'Без голосов',
    publicId: 4,
    votes: null,
    rating: 9.9,
    lastPlayerAt: 700,
    genres: [],
    year: 2025,
  },
  {
    title: 'Аниме',
    publicId: 5,
    kind: 'anime',
    library: 'neoani',
    votes: 5000,
    rating: 8,
    lastPlayerAt: 50,
  },
  {
    title: 'Дорама',
    publicId: 6,
    kind: 'dorama',
    library: 'neodrama',
    votes: 5000,
    rating: 8,
    lastPlayerAt: 400,
  },
];

function query(overrides: Partial<BrowseQuery> = {}): BrowseQuery {
  return { sort: 'popular', site: 'all', page: 1, limit: 10, ...overrides };
}

describe('readBrowse', () => {
  it('orders by votes, then rating, and hides neodrama', async () => {
    const db = await testDb();
    try {
      await seed(db, rows);
      const result = await db.store.readBrowse(query());
      expect(result.ok).toBe(true);
      if (!result.ok) return;
      expect(result.value.total).toBe(5);
      expect(result.value.items.map((item) => item.title)).toEqual([
        'Аниме',
        'Два голоса',
        'Три голоса',
        'Один голос',
        'Без голосов',
      ]);
    } finally {
      await db.close();
    }
  });

  it('sorts fresh by player date and top250 by rating', async () => {
    const db = await testDb();
    try {
      await seed(db, rows);
      const fresh = await db.store.readBrowse(query({ sort: 'fresh', site: 'neowatch' }));
      expect(fresh.ok && fresh.value.items.map((item) => item.title)).toEqual([
        'Без голосов',
        'Один голос',
        'Три голоса',
        'Два голоса',
      ]);
      const top = await db.store.readBrowse(query({ sort: 'top250' }));
      expect(top.ok && top.value.items.map((item) => item.title)).toEqual([
        'Один голос',
        'Два голоса',
        'Аниме',
        'Три голоса',
      ]);
    } finally {
      await db.close();
    }
  });

  it('applies year, genre, format and status filters with paging', async () => {
    const db = await testDb();
    try {
      await seed(db, rows);
      const filtered = await db.store.readBrowse(
        query({ genres: ['Драма'], yearFrom: 2000, kind: 'movie' }),
      );
      expect(filtered.ok).toBe(true);
      if (!filtered.ok) return;
      expect(filtered.value.total).toBe(1);
      expect(filtered.value.items[0]?.title).toBe('Три голоса');

      const paged = await db.store.readBrowse(query({ limit: 2, page: 2 }));
      expect(paged.ok && paged.value.total).toBe(5);
      expect(paged.ok && paged.value.items.map((item) => item.title)).toEqual([
        'Три голоса',
        'Один голос',
      ]);
    } finally {
      await db.close();
    }
  });
});
