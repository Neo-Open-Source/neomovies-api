import { afterEach, describe, expect, it, vi } from 'vitest';
import { createKodikStills } from '../src/adapters/kodik/stills';
import { emptyExternalIds } from '../src/core/domain';
import type { StillsTarget, Store } from '../src/core/ports';
import { ok } from '../src/core/result';
import { runStills } from '../src/core/stills';

afterEach(() => vi.unstubAllGlobals());

const config = { apiUrl: 'https://kodik-api.com', token: 'secret' };
const query = {
  kind: 'anime' as const,
  externalIds: { ...emptyExternalIds(), shikimori: 16498 },
  title: 'Атака титанов',
  originalTitle: 'Shingeki no Kyojin',
  year: 2013,
  seasons: [{ season: 1, episodes: [1, 2] }],
};

const payload = {
  total: 1,
  results: [
    {
      id: 'serial-495',
      title: 'Атака титанов [ТВ-1]',
      title_orig: 'Shingeki no Kyojin',
      year: 2013,
      shikimori_id: '16498',
      kinopoisk_id: null,
      imdb_id: null,
      seasons: {
        '1': {
          link: '//kodikplayer.com/season/723/hash/720p',
          episodes: {
            '1': {
              link: '//kodikplayer.com/seria/9902/hash/720p',
              screenshots: ['https://i.kodikres.com/screenshots/seria/9902/1.jpg'],
            },
            '2': {
              link: '//kodikplayer.com/seria/9903/hash/720p',
              screenshots: ['https://i.kodikres.com/screenshots/seria/9903/1.jpg'],
            },
          },
        },
      },
    },
  ],
};

function stub(body: unknown): void {
  vi.stubGlobal(
    'fetch',
    vi.fn(
      async () =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        }),
    ),
  );
}

describe('kodik stills', () => {
  it('maps episode screenshots to proxied urls', async () => {
    stub(payload);
    const result = await createKodikStills(config).stills(query);
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value).toEqual([
      {
        season: 1,
        episode: 1,
        url: '/image/kodik/still/9902/1.jpg',
        original: 'https://i.kodikres.com/screenshots/seria/9902/1.jpg',
      },
      {
        season: 1,
        episode: 2,
        url: '/image/kodik/still/9903/1.jpg',
        original: 'https://i.kodikres.com/screenshots/seria/9903/1.jpg',
      },
    ]);
  });

  it('skips matched titles without missing episodes', async () => {
    stub(payload);
    const target: StillsTarget = {
      ...query,
      key: 'yani_530982',
      kind: 'anime',
      episodes: [1, 2],
      seasons: [{ season: 1, episodes: [1, 2] }],
      images: 2,
    };
    const writes: unknown[] = [];
    const store = {
      readStillsTargets: async () => ok([target]),
      writeEpisodeImages: async (items: unknown[]) => {
        writes.push(items);
        return ok(0);
      },
    } as unknown as Store;
    const result = await runStills({
      store,
      source: createKodikStills(config),
      logger: () => {},
      config: { limit: 10, concurrency: 1 },
    });
    expect(result.ok).toBe(true);
    expect(writes).toEqual([]);
  });
});
