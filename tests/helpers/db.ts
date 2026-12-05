import { randomBytes } from 'node:crypto';
import { pgSql } from '../../src/adapters/pg/client';
import { createStore } from '../../src/adapters/pg/store';
import { loadEnvFile } from '../../src/cli/env';
import type { Candidate } from '../../src/core/domain';
import { emptyExternalIds } from '../../src/core/domain';

loadEnvFile();

export const NOW = 1_760_000_000_000;

const TEST_URL =
  process.env.TEST_DATABASE_URL ?? process.env.DATABASE_URL ?? 'postgres:///neowatch_test';

export async function testDb() {
  const schema = `test_${randomBytes(6).toString('hex')}`;
  const admin = pgSql(TEST_URL);
  await admin.execute({ sql: `CREATE SCHEMA ${schema}` });
  const sql = pgSql(TEST_URL, { options: `-c search_path=${schema}` });
  const store = createStore(sql, () => NOW);
  return {
    sql,
    store,
    async close(): Promise<void> {
      await sql.close();
      await admin.execute({ sql: `DROP SCHEMA ${schema} CASCADE` });
      await admin.close();
    },
  };
}

export function candidate(overrides: Partial<Candidate> = {}): Candidate {
  return {
    key: 'yani_1',
    externalIds: { ...emptyExternalIds(), yani: 1 },
    kind: 'anime',
    format: null,
    title: 'Тестовое аниме',
    originalTitle: null,
    year: 2024,
    poster: 'https://static.yani.tv/posters/full/1.jpg',
    description: null,
    ageRating: null,
    status: 'released',
    rating: 8,
    votes: 10_000,
    releaseDate: '2024-01-01',
    genres: ['Драма'],
    tags: [],
    countries: [],
    signals: [{ source: 'yani-views', position: 1, weight: 1, capturedAt: NOW }],
    ...overrides,
  };
}
