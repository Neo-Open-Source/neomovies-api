import { describe, expect, it, vi } from 'vitest';
import { createTenraiEnricher } from '../src/adapters/tenrai/client';
import type { Candidate } from '../src/core/domain';
import { emptyExternalIds } from '../src/core/domain';

function candidate(mal: number | null): Candidate {
  return {
    key: 'yani_1',
    externalIds: { ...emptyExternalIds(), mal },
    kind: 'anime',
    format: 'TV',
    title: 'Тайтл',
    originalTitle: null,
    year: 2024,
    poster: null,
    description: null,
    ageRating: null,
    status: 'released',
    rating: null,
    votes: null,
    releaseDate: null,
    genres: [],
    tags: [],
    countries: [],
    signals: [],
  };
}

describe('tenrai adapter', () => {
  it('maps characters with Japanese seiyuu only', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              data: [
                {
                  character: {
                    mal_id: 7,
                    name: 'Fern',
                    images: { webp: { image_url: 'https://cdn.myanimelist.net/fern.webp' } },
                  },
                  role: 'Main',
                  voice_actors: [
                    { person: { name: 'English One' }, language: 'English' },
                    { person: { name: 'Japanese One' }, language: 'Japanese' },
                  ],
                },
                {
                  character: {
                    mal_id: 8,
                    name: 'No Image',
                    images: { webp: { image_url: '' } },
                  },
                  role: 'Supporting',
                  voice_actors: [],
                },
              ],
            }),
            { status: 200, headers: { 'content-type': 'application/json' } },
          ),
      ),
    );
    const detail = await createTenraiEnricher().enrich(candidate(52991));
    expect(detail.ok).toBe(true);
    if (!detail.ok) return;
    expect(detail.value.characters).toHaveLength(1);
    expect(detail.value.characters[0]).toMatchObject({
      name: 'Fern',
      role: 'main',
      seiyuu: 'Japanese One',
      image: 'https://cdn.myanimelist.net/fern.webp',
    });
  });
});
