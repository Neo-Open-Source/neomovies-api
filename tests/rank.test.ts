import { describe, expect, it } from 'vitest';
import type { FeedInput } from '../src/core/domain';
import { rankFeeds } from '../src/core/rank';

const NOW = 1_760_000_000_000;

function input(overrides: Partial<FeedInput> = {}): FeedInput {
  return {
    id: 1,
    key: 'yani_1',
    kind: 'anime',
    year: 2024,
    releaseDate: null,
    rating: 8,
    votes: 10_000,
    status: 'released',
    createdAt: NOW - 10_000,
    lastPlayerAt: null,
    signals: [{ source: 'yani-views', position: 5, weight: 1, capturedAt: NOW }],
    ...overrides,
  };
}

describe('rankFeeds', () => {
  it('orders popular by signal strength, not by votes', () => {
    const strong = input({
      id: 1,
      votes: 1,
      signals: [{ source: 'yani-views', position: 1, weight: 1, capturedAt: NOW }],
    });
    const weak = input({
      id: 2,
      votes: 1_000_000,
      signals: [{ source: 'yani-views', position: 40, weight: 1, capturedAt: NOW }],
    });
    const ranked = rankFeeds([weak, strong], NOW);
    expect(ranked.popular).toEqual([1, 2]);
  });

  it('keeps movies and series in the popular feed', () => {
    const anime = Array.from({ length: 10 }, (_, index) =>
      input({
        id: index + 1,
        signals: [{ source: 'yani-views', position: index + 1, weight: 1, capturedAt: NOW }],
      }),
    );
    const movies = Array.from({ length: 10 }, (_, index) =>
      input({
        id: index + 11,
        kind: 'movie',
        key: `tmdb_${index + 1}`,
        signals: [
          { source: 'tmdb-popular-movie', position: index + 1, weight: 1, capturedAt: NOW },
        ],
      }),
    );
    const ranked = rankFeeds([...anime, ...movies], NOW);
    expect(ranked.popular.slice(0, 5).some((id) => id > 10)).toBe(true);
  });

  it('builds top250 only from titles with a real vote sample', () => {
    const rated = input({ id: 1, rating: 9, votes: 50_000 });
    const sparse = input({ id: 2, rating: 10, votes: 5 });
    const ranked = rankFeeds([sparse, rated], NOW);
    expect(ranked.top250).toEqual([1]);
  });

  it('uses player dates for fresh and skips titles without players', () => {
    const fresh = input({ id: 1, lastPlayerAt: NOW - 86_400_000 });
    const old = input({ id: 2, lastPlayerAt: NOW - 200 * 86_400_000 });
    const noPlayer = input({ id: 3, lastPlayerAt: null });
    const ranked = rankFeeds([old, fresh, noPlayer], NOW);
    expect(ranked.fresh).toEqual([1, 2]);
  });

  it('orders movie feeds by the TMDB list position', () => {
    const movies = [
      input({
        id: 21,
        kind: 'movie',
        signals: [{ source: 'tmdb-popular-movie', position: 3, weight: 1, capturedAt: NOW }],
      }),
      input({
        id: 22,
        kind: 'movie',
        signals: [{ source: 'tmdb-popular-movie', position: 1, weight: 1, capturedAt: NOW }],
      }),
      input({
        id: 23,
        kind: 'movie',
        signals: [{ source: 'tmdb-top250-movie', position: 2, weight: 1, capturedAt: NOW }],
      }),
      input({
        id: 24,
        kind: 'movie',
        signals: [{ source: 'tmdb-top250-movie', position: 1, weight: 1, capturedAt: NOW }],
      }),
    ];
    const ranked = rankFeeds(movies, NOW);
    expect(ranked.popular).toEqual([22, 21]);
    expect(ranked.top250).toEqual([24, 23]);
  });

  it('caps top250 at 250 and fresh at 500', () => {
    const inputs = Array.from({ length: 600 }, (_, index) =>
      input({ id: index + 1, votes: 5_000, lastPlayerAt: NOW - index }),
    );
    const ranked = rankFeeds(inputs, NOW);
    expect(ranked.top250).toHaveLength(250);
    expect(ranked.fresh).toHaveLength(500);
  });
});
