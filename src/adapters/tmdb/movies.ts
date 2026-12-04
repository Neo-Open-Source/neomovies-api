import { z } from 'zod';
import type { Candidate, Feed, MediaKind } from '../../core/domain';
import { emptyExternalIds } from '../../core/domain';
import { canonicalKey } from '../../core/normalize';
import type { CandidateSource } from '../../core/ports';
import { fail, ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';
import { countryNames } from './countries';
import { genreNames, hasTvJunk, isAllowedLanguage, isEasternOrigin } from './genres';

const Wire = z.object({
  results: z
    .array(
      z.object({
        id: z.number(),
        title: z.string().catch(''),
        name: z.string().catch(''),
        original_title: z.string().catch(''),
        original_name: z.string().catch(''),
        overview: z.string().catch(''),
        poster_path: z.string().nullable().catch(null),
        release_date: z.string().catch(''),
        first_air_date: z.string().catch(''),
        original_language: z.string().catch(''),
        origin_country: z.array(z.string()).catch([]),
        adult: z.boolean().catch(false),
        video: z.boolean().catch(false),
        vote_average: z.number().catch(0),
        vote_count: z.number().catch(0),
        genre_ids: z.array(z.number()).catch([]),
      }),
    )
    .catch([]),
});

type Endpoint = { path: string; kind: Extract<MediaKind, 'movie' | 'tv'> };

const ENDPOINTS: Record<Feed, readonly Endpoint[]> = {
  popular: [
    { path: 'trending/movie/week', kind: 'movie' },
    { path: 'trending/tv/week', kind: 'tv' },
  ],
  top250: [
    { path: 'movie/top_rated', kind: 'movie' },
    { path: 'tv/top_rated', kind: 'tv' },
  ],
  fresh: [
    { path: 'movie/now_playing', kind: 'movie' },
    { path: 'tv/on_the_air', kind: 'tv' },
  ],
};

export type TmdbMoviesConfig = { apiKey: string; now: () => number };

type WireItem = z.infer<typeof Wire>['results'][number];

function positive(value: number): number | null {
  return value > 0 ? value : null;
}

function toCandidate(
  item: WireItem,
  endpoint: Endpoint,
  feed: Feed,
  position: number,
  config: TmdbMoviesConfig,
): Candidate | null {
  const date = endpoint.kind === 'movie' ? item.release_date : item.first_air_date;
  const today = new Date(config.now()).toISOString().slice(0, 10);
  const freshCutoff = new Date(config.now() - 365 * 24 * 60 * 60 * 1_000)
    .toISOString()
    .slice(0, 10);
  if (date === '' || date > today) return null;
  if (feed === 'fresh' && date < freshCutoff) return null;
  if (item.poster_path === null || item.adult || item.video) return null;
  if (!isAllowedLanguage(item.original_language)) return null;
  if (endpoint.kind === 'tv' && hasTvJunk(item.genre_ids)) return null;
  const kind: MediaKind =
    endpoint.kind === 'tv' && isEasternOrigin(item.origin_country) ? 'dorama' : endpoint.kind;

  const original = endpoint.kind === 'movie' ? item.original_title : item.original_name;
  const local = endpoint.kind === 'movie' ? item.title : item.name;
  const title = local !== '' ? local : original;
  if (title === '') return null;
  const year = Number.parseInt(date.slice(0, 4), 10);
  const externalIds = { ...emptyExternalIds(), tmdb: item.id };
  return {
    key: canonicalKey(externalIds, title, Number.isFinite(year) ? year : null),
    externalIds,
    kind,
    format: kind === 'movie' ? 'MOVIE' : 'TV',
    title,
    originalTitle: original !== '' && original !== title ? original : null,
    year: Number.isFinite(year) ? year : null,
    poster: `https://image.tmdb.org/t/p/w500${item.poster_path}`,
    description: item.overview !== '' ? item.overview : null,
    ageRating: null,
    status: 'released',
    rating: positive(item.vote_average),
    votes: positive(item.vote_count),
    releaseDate: date,
    genres: genreNames(item.genre_ids),
    tags: [],
    countries: countryNames(item.origin_country),
    signals: [
      {
        source: `tmdb-${feed}-${endpoint.kind}`,
        position,
        weight: 1,
        capturedAt: config.now(),
      },
    ],
  };
}

export function createTmdbMovies(config: TmdbMoviesConfig): CandidateSource {
  const base = 'https://api.themoviedb.org/3';

  return {
    name: 'tmdb-movies',

    async list(feed: Feed, page: number, limit: number): Promise<Result<readonly Candidate[]>> {
      if (config.apiKey === '') return ok([]);
      const endpoints = ENDPOINTS[feed];
      const lists = await Promise.all(
        endpoints.map(async (endpoint) => {
          const query = new URLSearchParams({
            api_key: config.apiKey,
            language: 'ru-RU',
            page: String(page),
          });
          const result = await fetchJson(`${base}/${endpoint.path}?${query.toString()}`, Wire);
          if (!result.ok) {
            return { error: `${endpoint.path}: ${result.error}`, items: [] as Candidate[] };
          }
          const items = result.value.results.flatMap((item, index) => {
            const candidate = toCandidate(
              item,
              endpoint,
              feed,
              (page - 1) * limit + index + 1,
              config,
            );
            return candidate === null ? [] : [candidate];
          });
          return { error: null, items };
        }),
      );
      const errors = lists.flatMap((list) => (list.error === null ? [] : [list.error]));
      if (errors.length === endpoints.length) return fail(errors.join('; '));
      return ok(lists.flatMap((list) => list.items));
    },
  };
}
