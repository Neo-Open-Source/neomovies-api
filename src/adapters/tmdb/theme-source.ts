import { z } from 'zod';
import type { Candidate, LocalizedText } from '../../core/domain';
import { emptyExternalIds } from '../../core/domain';
import { canonicalKey } from '../../core/normalize';
import { fail, ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';
import { countryNames } from './countries';
import { genreNames, isAllowedLanguage, isEasternOrigin } from './genres';

const Wire = z.object({
  results: z
    .array(
      z.object({
        id: z.number(),
        title: z.string().catch(''),
        original_title: z.string().catch(''),
        overview: z.string().catch(''),
        poster_path: z.string().nullable().catch(null),
        release_date: z.string().catch(''),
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

export type ThemeSeed = {
  key: string;
  keywordId: number;
  titles: LocalizedText;
  descriptions: LocalizedText;
};

export type ThemeDiscovery = {
  seed: { key: string; titles: LocalizedText; descriptions: LocalizedText };
  tmdbIds: number[];
};

function positive(value: number): number | null {
  return value > 0 ? value : null;
}

export async function discoverThemes(
  apiKey: string,
  seeds: readonly ThemeSeed[],
  pages: number,
): Promise<Result<{ candidates: Candidate[]; groups: ThemeDiscovery[] }>> {
  if (apiKey === '') return ok({ candidates: [], groups: [] });
  const discovered = await Promise.all(
    seeds.map(async (seed) => {
      const pagesData = await Promise.all(
        Array.from({ length: pages }, (_, index) => {
          const query = new URLSearchParams({
            api_key: apiKey,
            language: 'ru-RU',
            include_adult: 'false',
            sort_by: 'popularity.desc',
            with_keywords: String(seed.keywordId),
            page: String(index + 1),
          });
          return fetchJson(`https://api.themoviedb.org/3/discover/movie?${query.toString()}`, Wire);
        }),
      );
      const candidates: Candidate[] = [];
      const tmdbIds: number[] = [];
      for (const page of pagesData) {
        if (!page.ok) continue;
        for (const item of page.value.results) {
          if (item.poster_path === null || item.adult || item.video || item.title === '') continue;
          if (!isAllowedLanguage(item.original_language)) continue;
          if (isEasternOrigin(item.origin_country)) continue;
          if (item.release_date === '' || item.release_date > new Date().toISOString().slice(0, 10))
            continue;
          const year = Number.parseInt(item.release_date.slice(0, 4), 10);
          const ids = { ...emptyExternalIds(), tmdb: item.id };
          tmdbIds.push(item.id);
          candidates.push({
            key: canonicalKey(ids, item.title, Number.isFinite(year) ? year : null),
            externalIds: ids,
            kind: 'movie',
            format: 'MOVIE',
            title: item.title,
            originalTitle:
              item.original_title !== '' && item.original_title !== item.title
                ? item.original_title
                : null,
            year: Number.isFinite(year) ? year : null,
            poster: `https://image.tmdb.org/t/p/w500${item.poster_path}`,
            description: item.overview !== '' ? item.overview : null,
            ageRating: null,
            status: 'released',
            rating: positive(item.vote_average),
            votes: positive(item.vote_count),
            releaseDate: item.release_date,
            genres: genreNames(item.genre_ids),
            tags: [],
            countries: countryNames(item.origin_country),
            signals: [],
          });
        }
      }
      return {
        seed: { key: seed.key, titles: seed.titles, descriptions: seed.descriptions },
        candidates,
        tmdbIds,
      };
    }),
  );
  const failed = discovered.filter((item) => item.tmdbIds.length === 0);
  if (failed.length === seeds.length) return fail('all theme discoveries failed');
  return ok({
    candidates: discovered.flatMap((item) => item.candidates),
    groups: discovered.map((item) => ({
      seed: item.seed,
      tmdbIds: item.tmdbIds,
    })),
  });
}
