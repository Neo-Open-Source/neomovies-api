import { describe, expect, it } from 'vitest';
import type { SimilarCandidate, SimilarTarget } from '../src/core/similar';
import { rankSimilar } from '../src/core/similar';

const target: SimilarTarget = {
  id: 1,
  kind: 'anime',
  format: 'TV',
  year: 2020,
  rating: 8,
  votes: 10_000,
  genres: ['Сэйнэн', 'Психология'],
};

function candidate(id: number, overrides: Partial<SimilarCandidate> = {}): SimilarCandidate {
  return {
    id,
    kind: 'anime',
    format: 'TV',
    title: `Тайтл ${id}`,
    year: 2020,
    poster: 'https://example.com/p.jpg',
    rating: 8,
    votes: 10_000,
    status: 'released',
    genres: ['Сэйнэн', 'Психология'],
    ...overrides,
  };
}

describe('rankSimilar', () => {
  it('prefers shared genres and skips unreleased or unrated titles', () => {
    const ranked = rankSimilar(target, [
      candidate(2, { genres: ['Сэйнэн'] }),
      candidate(3, { genres: ['Сэйнэн', 'Психология'], rating: 9, votes: 50_000 }),
      candidate(4, { genres: ['Сэйнэн', 'Психология'], status: 'anons' }),
      candidate(5, { genres: ['Сэйнэн', 'Психология'], year: null }),
      candidate(6, { genres: ['Сэйнэн', 'Психология'], poster: null }),
    ]);
    expect(ranked.map((item) => item.id)).toEqual([3, 2]);
  });

  it('falls back to rating and year when the title has no genres', () => {
    const ranked = rankSimilar({ ...target, genres: [], year: null }, [
      candidate(2, { genres: [], rating: 6, year: 2001 }),
      candidate(3, { genres: [], rating: 9, year: 2020 }),
    ]);
    expect(ranked.map((item) => item.id)).toEqual([3, 2]);
  });
});
