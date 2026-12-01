import { afterEach, describe, expect, it, vi } from 'vitest';
import { createAllohaEnricher } from '../src/adapters/alloha/client';
import { createCollapsEnricher } from '../src/adapters/collaps/client';
import { createTmdbMovies } from '../src/adapters/tmdb/movies';
import { emptyExternalIds } from '../src/core/domain';
import { candidate, NOW } from './helpers/db';

afterEach(() => {
  vi.unstubAllGlobals();
});

function json(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { 'content-type': 'application/json' },
  });
}

const base = {
  overview: '',
  original_language: 'en',
  adult: false,
  video: false,
  vote_average: 8,
  vote_count: 500,
};

describe('tmdb movies source', () => {
  it('drops future, eastern, posterless and junk titles', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes('trending/movie/week')) {
          return json({
            results: [
              {
                ...base,
                id: 1,
                title: 'Дюна: Часть вторая',
                original_title: 'Dune: Part Two',
                release_date: '2024-03-01',
                poster_path: '/x.jpg',
                genre_ids: [878, 28],
              },
              {
                ...base,
                id: 2,
                title: 'Будущее',
                original_title: 'Future',
                release_date: '2027-01-01',
                poster_path: '/future.jpg',
                genre_ids: [878],
              },
              {
                ...base,
                id: 3,
                title: 'Корея',
                original_title: 'Korea',
                original_language: 'ko',
                release_date: '2024-01-01',
                poster_path: '/k.jpg',
                genre_ids: [18],
              },
              {
                ...base,
                id: 4,
                title: 'Без постера',
                original_title: 'No poster',
                release_date: '2024-01-01',
                poster_path: null,
                genre_ids: [18],
              },
              {
                ...base,
                id: 5,
                title: 'Взрослое',
                original_title: 'Adult',
                adult: true,
                release_date: '2024-01-01',
                poster_path: '/a.jpg',
                genre_ids: [18],
              },
            ],
          });
        }
        return json({
          results: [
            {
              ...base,
              id: 6,
              name: 'Разделение',
              original_name: 'Severance',
              first_air_date: '2022-02-18',
              poster_path: '/y.jpg',
              genre_ids: [18, 9648],
            },
            {
              ...base,
              id: 7,
              name: 'Ток-шоу',
              original_name: 'Talk',
              first_air_date: '2022-01-01',
              poster_path: '/t.jpg',
              genre_ids: [10767],
            },
            {
              ...base,
              id: 8,
              name: 'Китай',
              original_name: 'China',
              original_language: 'zh',
              first_air_date: '2022-01-01',
              poster_path: '/c.jpg',
              genre_ids: [18],
            },
          ],
        });
      }),
    );
    const source = createTmdbMovies({ apiKey: 'key', now: () => NOW });
    const list = await source.list('popular', 1, 20);
    expect(list.ok).toBe(true);
    if (!list.ok) return;
    expect(list.value.map((item) => item.key)).toEqual(['tmdb_1', 'tmdb_6']);
    expect(list.value[0]?.genres).toEqual(['Фантастика', 'Боевик']);
    expect(list.value[0]?.originalTitle).toBe('Dune: Part Two');
    expect(list.value[0]?.externalIds.tmdb).toBe(1);
    expect(list.value[1]?.kind).toBe('tv');
    expect(list.value[1]?.format).toBe('TV');
    expect(list.value[0]?.signals[0]?.source).toBe('tmdb-popular-movie');
  });
});

describe('movie player adapters', () => {
  it('maps alloha detail to players and ids', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        json({
          status: 'success',
          data: {
            name: 'Разделение',
            id_kp: 123,
            id_imdb: 'tt11280740',
            id_tmdb: 95396,
            iframe: '',
            translation_iframe: {
              '154': {
                name: 'Украинский',
                iframe: 'https://allarknow.online/?token_movie=x&translation=154',
                date: '2026-08-27 01:01:04',
              },
            },
            seasons: {},
            rating_kp: 8,
            rating_imdb: 0,
          },
        }),
      ),
    );
    const enricher = createAllohaEnricher({ baseUrl: 'https://api.example/', token: 'token' });
    const detail = await enricher.enrich(
      candidate({
        kind: 'movie',
        externalIds: { ...emptyExternalIds(), tmdb: 95396 },
      }),
    );
    expect(detail.ok).toBe(true);
    if (!detail.ok) return;
    expect(detail.value.externalIds.kp).toBe(123);
    expect(detail.value.externalIds.imdb).toBe('tt11280740');
    expect(detail.value.players).toHaveLength(1);
    expect(detail.value.players[0]?.provider).toBe('Alloha');
    expect(detail.value.players[0]?.url).toContain('hidden=season%2Cepisode%2Ctranslation');
  });

  it('matches collaps by title and year, then returns the embed player', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes('/list')) {
          return json({
            results: [
              {
                id: 1,
                name: 'Другое',
                origin_name: 'Other',
                year: 2022,
                kinopoisk_id: '1',
                imdb_id: 'tt1',
              },
              {
                id: 2,
                name: 'Разделение',
                origin_name: 'Severance',
                year: 2022,
                kinopoisk_id: '6256634',
                imdb_id: '11280740',
              },
            ],
          });
        }
        return new Response('<script>makePlayer({hls:"https://x/y.m3u8"})</script>', {
          status: 200,
          headers: { 'content-type': 'text/html' },
        });
      }),
    );
    const enricher = createCollapsEnricher({
      searchUrl: 'https://api.example',
      embedUrl: 'https://embed.example',
      token: 'token',
    });
    const result = await enricher.enrich(
      candidate({ kind: 'tv', title: 'Разделение', year: 2022, externalIds: emptyExternalIds() }),
    );
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.players).toHaveLength(1);
    expect(result.value.players[0]?.provider).toBe('Collaps');
    expect(result.value.players[0]?.url).toBe('https://embed.example/embed/imdb/tt11280740');
    expect(result.value.externalIds.kp).toBe(6256634);
  });
});
