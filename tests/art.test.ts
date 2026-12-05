import { afterEach, describe, expect, it, vi } from 'vitest';
import { createTmdbArt } from '../src/adapters/tmdb/art';
import { bestDescription, needsRemote, runArt } from '../src/core/art';
import type { ArtPatch, ArtTarget, Store } from '../src/core/ports';
import { ok } from '../src/core/result';

afterEach(() => vi.unstubAllGlobals());

function json(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { 'content-type': 'application/json' },
  });
}

const bare: ArtTarget = {
  id: 7,
  kind: 'tv',
  tmdb: 60573,
  description: null,
  banner: null,
  providerDescription: null,
  genres: 0,
  rating: null,
  votes: null,
  year: null,
  runtime: null,
};

function stubStore(targets: readonly ArtTarget[], written: ArtPatch[]): Store {
  return {
    readArtTargets: async () => ok([...targets]),
    writeArt: async (patches: readonly ArtPatch[]) => {
      written.push(...patches);
      return ok(patches.length);
    },
  } as unknown as Store;
}

function source(overview: string | null, backdrop: string | null) {
  return {
    detail: vi.fn(async () =>
      ok({
        overview,
        backdrop,
        genres: ['Комедия'],
        rating: 8,
        votes: 100,
        year: 2014,
        runtime: 30,
      }),
    ),
  };
}

describe('art backfill', () => {
  it('prefers a longer provider synopsis over a one-line TMDB overview', () => {
    const long = 'Группа гиков живёт в инкубаторе и двигает мир интернета вперёд. '.repeat(3);
    expect(
      bestDescription(
        { ...bare, description: 'Короткая строка.', providerDescription: long },
        null,
      ),
    ).toBe(long.trim());
  });

  it('fills both fields from TMDB when the row has neither', async () => {
    const written: ArtPatch[] = [];
    const tmdb = source('Описание', 'https://image.tmdb.org/t/p/w1280/a.jpg');
    const result = await runArt({
      store: stubStore([bare], written),
      source: tmdb,
      logger: () => undefined,
      config: { limit: 10, concurrency: 2 },
    });

    expect(result.ok).toBe(true);
    expect(tmdb.detail).toHaveBeenCalledTimes(1);
    expect(written).toEqual([
      {
        id: 7,
        description: 'Описание',
        banner: 'https://image.tmdb.org/t/p/w1280/a.jpg',
        genres: ['Комедия'],
        rating: 8,
        votes: 100,
        year: 2014,
        runtime: 30,
      },
    ]);
  });

  it('promotes the provider synopsis without a network call when the banner exists', async () => {
    const written: ArtPatch[] = [];
    const tmdb = source(null, null);
    const target: ArtTarget = {
      ...bare,
      banner: '/image/tmdb/backdrop/w1280/old.jpg',
      description: 'Коротко.',
      providerDescription: 'Гораздо более подробное описание сериала от источника.',
      genres: 1,
      rating: 8,
      votes: 100,
      year: 2014,
      runtime: 30,
    };
    expect(needsRemote(target)).toBe(false);

    await runArt({
      store: stubStore([target], written),
      source: tmdb,
      logger: () => undefined,
      config: { limit: 10, concurrency: 2 },
    });

    expect(tmdb.detail).not.toHaveBeenCalled();
    expect(written).toEqual([
      {
        id: 7,
        description: 'Гораздо более подробное описание сериала от источника.',
        banner: null,
        genres: null,
        rating: null,
        votes: null,
        year: null,
        runtime: null,
      },
    ]);
  });

  it('falls back to the English overview when TMDB has no Russian one', async () => {
    const calls: string[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        calls.push(url);
        if (url.includes('ru-RU')) {
          return json({ overview: '', backdrop_path: '/ru.jpg' });
        }
        return json({ overview: 'English text', backdrop_path: '/en.jpg' });
      }),
    );

    const detail = await createTmdbArt({ apiKey: 'key' }).detail('tv', 1);

    expect(detail).toEqual({
      ok: true,
      value: {
        overview: 'English text',
        backdrop: 'https://image.tmdb.org/t/p/w1280/ru.jpg',
        genres: [],
        rating: null,
        votes: null,
        year: null,
        runtime: null,
      },
    });
    expect(calls.some((url) => url.includes('ru-RU'))).toBe(true);
    expect(calls.some((url) => url.includes('en-US'))).toBe(true);
  });
});
