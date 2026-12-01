import { afterEach, describe, expect, it, vi } from 'vitest';
import { createShikimoriSource } from '../src/adapters/shikimori/client';
import { createYaniSource } from '../src/adapters/yani/client';
import type { Candidate } from '../src/core/domain';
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

describe('yani adapter', () => {
  it('parses the catalog wire format and builds https poster urls', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        json({
          response: [
            {
              anime_id: 1,
              title: 'Аниме',
              poster: { fullsize: '//static.yani.tv/posters/full/1.jpg' },
              rating: { average: 8, counters: 100 },
              year: 2024,
              views: 900,
              top: { global: 12, category: 3 },
              remote_ids: { shikimori_id: 10, myanimelist_id: 10, kp_id: 0 },
              genres: [{ id: 1, title: 'Драма', alias: 'drama' }],
              anime_status: { alias: 'ongoing', value: 1 },
              type: { alias: 'tv', name: 'Сериал' },
            },
            {
              anime_id: 2,
              title: 'Концепт',
              poster: { fullsize: '//static.yani.tv/posters/full/2.jpg' },
              rating: { average: 7, counters: 10 },
              year: 2015,
              views: 5,
              top: null,
              remote_ids: { shikimori_id: 0, myanimelist_id: 0, kp_id: 0 },
              genres: [],
              anime_status: { alias: 'released', value: 0 },
              type: { alias: 'short-movie', name: 'Короткометражный фильм' },
            },
          ],
        }),
      ),
    );
    const source = createYaniSource({
      baseUrl: 'https://api.yani.tv',
      appToken: 'token',
      now: () => NOW,
    });
    const list = await source.list('top250', 1, 10);
    expect(list.ok).toBe(true);
    if (!list.ok) return;
    expect(list.value).toHaveLength(2);
    expect(list.value[0]?.key).toBe('yani_1');
    expect(list.value[0]?.format).toBe('TV');
    expect(list.value[0]?.poster).toBe('https://static.yani.tv/posters/full/1.jpg');
    expect(list.value[0]?.externalIds.shikimori).toBe(10);
    expect(list.value[0]?.signals[0]?.source).toBe('yani-top');
    expect(list.value[0]?.signals[0]?.position).toBe(12);
  });

  it('turns player videos into players and drops placeholder posters', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes('/videos')) {
          return json({
            response: [
              {
                video_id: 1,
                number: '1',
                iframe_url: '//kodikplayer.com/season/1/hash/720p',
                date: 1_700_000_000,
                data: { player: 'Плеер Kodik', dubbing: 'Субтитры' },
              },
            ],
          });
        }
        return json({
          response: {
            anime_id: 1,
            title: 'Аниме',
            poster: { fullsize: '/img/default-poster.jpg' },
            rating: { average: 8, counters: 100, kp_rating: 7 },
            duration: 1200,
            viewing_order: [
              { anime_id: 1, title: 'Аниме', year: 2024, poster: {}, type: { alias: 'tv' } },
              {
                anime_id: 2,
                title: 'Аниме 2',
                year: 2025,
                poster: {},
                type: { alias: 'movie' },
              },
              {
                anime_id: 3,
                title: 'Аниме 3',
                year: 2015,
                poster: {},
                type: { alias: 'short-movie' },
              },
            ],
          },
        });
      }),
    );
    const source = createYaniSource({
      baseUrl: 'https://api.yani.tv',
      appToken: 'token',
      now: () => NOW,
    });
    const detail = await source.enrich(candidate());
    expect(detail.ok).toBe(true);
    if (!detail.ok) return;
    expect(detail.value.players[0]?.url).toBe(
      'https://kodikplayer.com/season/1/hash/720p?translations=false&only_season=true&only_episode=true',
    );
    expect(detail.value.players[0]?.addedAt).toBe(1_700_000_000_000);
    expect(detail.value.franchise?.entries).toHaveLength(3);
    expect(detail.value.ratings.map((rating) => rating.source)).toContain('kp');
  });
});

describe('shikimori adapter', () => {
  it('keeps only characters with a real picture', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        json([
          {
            character: {
              id: 1,
              name: 'Hero',
              russian: 'Герой',
              image: { original: '/system/characters/original/1.jpg' },
            },
            roles_russian: ['Главный герой'],
          },
          {
            character: {
              id: 2,
              name: 'Ghost',
              image: { original: '/assets/globals/missing_original.jpg' },
            },
            roles_russian: [],
          },
          { character: null, roles_russian: [], person: { name: 'Staff' } },
        ]),
      ),
    );
    const source = createShikimoriSource({ baseUrl: 'https://shikimori.rip/api', now: () => NOW });
    const shikimoriCandidate: Candidate = candidate({
      externalIds: { ...emptyExternalIds(), shikimori: 10 },
    });
    const detail = await source.enrich(shikimoriCandidate);
    expect(detail.ok).toBe(true);
    if (!detail.ok) return;
    expect(detail.value.characters).toHaveLength(1);
    expect(detail.value.characters[0]?.role).toBe('main');
    expect(detail.value.characters[0]?.image).toBe(
      'https://shikimori.rip/system/characters/original/1.jpg',
    );
  });
});
