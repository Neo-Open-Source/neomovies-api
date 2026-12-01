import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { localSql } from '../../src/adapters/libsql/client';
import { createStore } from '../../src/adapters/libsql/store';
import type { Candidate } from '../../src/core/domain';
import { emptyExternalIds } from '../../src/core/domain';

export const NOW = 1_760_000_000_000;

export function testDb() {
  const dir = mkdtempSync(join(tmpdir(), 'neowatch-test-'));
  const sql = localSql(join(dir, 'catalog.db'));
  const store = createStore(sql, () => NOW);
  return {
    sql,
    store,
    close(): void {
      sql.close();
      rmSync(dir, { recursive: true, force: true });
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
