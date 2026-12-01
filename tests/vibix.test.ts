import { afterEach, describe, expect, it, vi } from 'vitest';
import { createVibixEnricher } from '../src/adapters/vibix/client';
import { candidate } from './helpers/db';

afterEach(() => vi.unstubAllGlobals());

const config = {
  apiUrl: 'https://vibix.org',
  embedUrl: 'https://cdn.example.net',
  token: 'secret',
};

function stub(handler: (url: string) => unknown): void {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: string | URL | Request) => {
      const url = String(input);
      const body = handler(url);
      if (body === null) return new Response('not found', { status: 404 });
      return new Response(JSON.stringify(body), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    }),
  );
}

describe('vibix adapter', () => {
  it('maps kp id to voiceover players', async () => {
    stub((url) => {
      if (url.includes('/kp/484488')) {
        return {
          id: 927750,
          name: 'Меланхолия',
          kp_id: 484488,
          imdb_id: null,
          embed_code: 'data-publisher-id="680271077" data-type="movie" data-id="19355"',
          iframe_url: '',
          voiceovers: [
            { id: 26, name: 'Профессиональный (многоголосый закадровый)' },
            { id: 238, name: 'Silver AniAge' },
          ],
        };
      }
      return null;
    });
    const result = await createVibixEnricher(config).enrich(
      candidate({ externalIds: { ...candidate().externalIds, kp: 484488 } }),
    );
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.players).toHaveLength(2);
    expect(result.value.players[0]).toMatchObject({
      provider: 'Vibix',
      translation: 'Профессиональный многоголосый',
      url: 'https://cdn.example.net/680271077/embed/19355?lang=ru&hideplaylist=true&norewind=true&voiceover=26!',
    });
    expect(result.value.externalIds.kp).toBe(484488);
  });

  it('falls back to imdb and serial embed path', async () => {
    stub((url) => {
      if (url.includes('/imdb/tt43613803')) {
        return {
          id: 1399014,
          name: 'Fool Night',
          kp_id: null,
          imdb_id: 'tt43613803',
          embed_code: 'data-publisher-id="680271077" data-type="serial" data-id="9962"',
          iframe_url: '',
          voiceovers: [{ id: 238, name: 'Silver AniAge' }],
        };
      }
      return null;
    });
    const result = await createVibixEnricher(config).enrich(
      candidate({ externalIds: { ...candidate().externalIds, imdb: 'tt43613803' } }),
    );
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.players[0]?.url).toBe(
      'https://cdn.example.net/680271077/embed-serials/9962?lang=ru&hideplaylist=true&norewind=true&voiceover=238!',
    );
  });

  it('expands serial into per-episode players', async () => {
    stub((url) => {
      if (url.includes('/imdb/tt43613803') && !url.includes('serials/')) {
        return {
          id: 1399014,
          name: 'Fool Night',
          kp_id: null,
          imdb_id: 'tt43613803',
          embed_code: 'data-publisher-id="680271077" data-type="serial" data-id="9962"',
          iframe_url: '',
          voiceovers: [{ id: 238, name: 'Silver AniAge' }],
        };
      }
      if (url.includes('/serials/imdb/tt43613803')) {
        return {
          id: 1399014,
          name: 'Fool Night',
          seasons: [
            {
              name: 1,
              series: [
                { id: 11, name: 3 },
                { id: 12, name: 4 },
              ],
            },
          ],
        };
      }
      return null;
    });
    const result = await createVibixEnricher(config).enrich(
      candidate({ externalIds: { ...candidate().externalIds, imdb: 'tt43613803' } }),
    );
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.players).toHaveLength(2);
    expect(result.value.players[0]).toMatchObject({ season: 1, episode: 3 });
    expect(result.value.players[0]?.url).toContain('season=1&episode[]=3');
  });

  it('finds anime by title and uses backdrop as banner', async () => {
    stub((url) => {
      if (url.includes('/search?')) {
        return {
          data: [
            {
              id: 1399014,
              name: 'Fool Night',
              name_rus: null,
              name_eng: 'Fool Night',
              name_original: null,
              year: '2026',
              kp_id: null,
              imdb_id: 'tt43613803',
              embed_code: 'data-publisher-id="680271077" data-type="serial" data-id="9962"',
              iframe_url: '',
              poster_url: 'https://image.tmdb.org/t/p/original/one.jpg',
              backdrop_url: 'https://image.tmdb.org/t/p/original/two.jpg',
              voiceovers: [{ id: 238, name: 'Silver AniAge' }],
            },
          ],
        };
      }
      return null;
    });
    const result = await createVibixEnricher(config).enrich(
      candidate({ title: 'Fool Night', year: 2026 }),
    );
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.players).toHaveLength(1);
    expect(result.value.banner).toBe('https://image.tmdb.org/t/p/original/two.jpg');
    expect(result.value.externalIds.imdb).toBe('tt43613803');
  });

  it('returns no players without token', async () => {
    const result = await createVibixEnricher({ ...config, token: '' }).enrich(candidate());
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.players).toHaveLength(0);
  });
});
