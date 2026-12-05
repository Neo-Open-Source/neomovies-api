import { z } from 'zod';
import type { ArtDetail, ArtSource } from '../../core/ports';
import { fail, ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';
import { genreNames } from './genres';

const DetailSchema = z.object({
  overview: z.string().catch(''),
  backdrop_path: z.string().nullable().catch(null),
  genres: z.array(z.object({ id: z.number() })).catch([]),
  genre_ids: z.array(z.number()).catch([]),
  vote_average: z.number().catch(0),
  vote_count: z.number().catch(0),
  first_air_date: z.string().catch(''),
  release_date: z.string().catch(''),
  runtime: z.number().catch(0),
  episode_run_time: z.array(z.number()).catch([]),
  number_of_episodes: z.number().catch(0),
});

type Detail = z.infer<typeof DetailSchema>;

export type TmdbArtConfig = { apiKey: string };

const empty: ArtDetail = {
  overview: null,
  backdrop: null,
  genres: [],
  rating: null,
  votes: null,
  year: null,
  runtime: null,
};

function backdropUrl(path: string | null): string | null {
  return path === null || path === '' ? null : `https://image.tmdb.org/t/p/w1280${path}`;
}

function yearOf(detail: Detail): number | null {
  const date = detail.first_air_date !== '' ? detail.first_air_date : detail.release_date;
  const year = Number.parseInt(date.slice(0, 4), 10);
  return Number.isFinite(year) && year > 1900 ? year : null;
}

function combine(kind: 'tv' | 'movie', ru: Detail, en: Detail | null): ArtDetail {
  const overview = ru.overview.trim() !== '' ? ru.overview.trim() : en?.overview.trim() || null;
  const ids =
    ru.genres.length > 0
      ? ru.genres.map((genre) => genre.id)
      : (en?.genres.map((genre) => genre.id) ?? ru.genre_ids);
  const enRuntime = en === null ? 0 : en.runtime > 0 ? en.runtime : (en.episode_run_time[0] ?? 0);
  const minutes = ru.runtime > 0 ? ru.runtime : (ru.episode_run_time[0] ?? enRuntime);
  // media.runtime is total seconds, like the anime catalog values. TMDB gives
  // movie length in minutes and episode length for series.
  const episodes = kind === 'tv' ? ru.number_of_episodes || en?.number_of_episodes || 0 : 1;
  const runtime = minutes > 0 && episodes > 0 ? minutes * 60 * episodes : 0;
  const positive = (value: number): number | null => (value > 0 ? value : null);
  return {
    overview,
    backdrop: backdropUrl(ru.backdrop_path ?? en?.backdrop_path ?? null),
    genres: genreNames(ids),
    rating: positive(ru.vote_average) ?? positive(en?.vote_average ?? 0),
    votes: positive(ru.vote_count) ?? positive(en?.vote_count ?? 0),
    year: yearOf(ru) ?? (en === null ? null : yearOf(en)),
    runtime: runtime > 0 ? runtime : null,
  };
}

export function createTmdbArt(config: TmdbArtConfig): ArtSource {
  async function fetchOne(
    kind: 'tv' | 'movie',
    tmdb: number,
    language: string,
  ): Promise<Result<Detail>> {
    const query = new URLSearchParams({ api_key: config.apiKey, language });
    return fetchJson(
      `https://api.themoviedb.org/3/${kind}/${String(tmdb)}?${query.toString()}`,
      DetailSchema,
      { attempts: 2, timeoutMs: 10_000 },
    );
  }

  return {
    async detail(kind, tmdb): Promise<Result<ArtDetail>> {
      if (config.apiKey === '') return ok(empty);
      const ru = await fetchOne(kind, tmdb, 'ru-RU');
      if (!ru.ok) return fail(ru.error);
      if (ru.value.overview.trim() !== '') return ok(combine(kind, ru.value, null));
      const en = await fetchOne(kind, tmdb, 'en-US');
      if (!en.ok) return ok(combine(kind, ru.value, null));
      return ok(combine(kind, ru.value, en.value));
    },
  };
}
