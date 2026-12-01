import { describe, expect, it } from 'vitest';
import type { FeedCard } from '../src/core/domain';
import { emptyExternalIds } from '../src/core/domain';
import { filterFeed } from '../src/core/filters';

function card(overrides: Partial<FeedCard> = {}): FeedCard {
  return {
    id: 1,
    kind: 'anime',
    format: 'TV',
    title: 'Тайтл',
    originalTitle: null,
    year: 2024,
    poster: null,
    description: null,
    ageRating: null,
    rating: null,
    votes: null,
    status: 'released',
    genres: [],
    externalIds: emptyExternalIds(),
    addedAt: null,
    lastEpisode: null,
    site: 'neoani',
    ...overrides,
  };
}

describe('filterFeed', () => {
  const japanese = card({ id: 1 });
  const chinese = card({ id: 2, genres: ['Фэнтези', 'Китайское 3D'] });
  const movie = card({ id: 3, kind: 'movie', site: 'neowatch' });

  it('neoani keeps japanese anime only', () => {
    expect(filterFeed([japanese, chinese, movie], 'neoani').map((item) => item.id)).toEqual([1]);
  });

  it('neowatch keeps films and series', () => {
    expect(filterFeed([japanese, movie], 'neowatch').map((item) => item.id)).toEqual([3]);
  });

  it('all keeps everything', () => {
    expect(filterFeed([japanese, chinese, movie], 'all')).toHaveLength(3);
  });
});
