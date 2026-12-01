import { z } from 'zod';
import type { Candidate, MediaDetail } from '../../core/domain';
import { emptyDetail } from '../../core/domain';
import type { Enricher } from '../../core/ports';
import { ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';

const SearchSchema = z.object({
  results: z
    .array(
      z.object({
        id: z.number(),
        backdrop_path: z.string().nullable().default(null),
        media_type: z.string().catch(''),
      }),
    )
    .catch([]),
});

export type TmdbConfig = {
  apiKey: string;
};

export function createTmdbEnricher(config: TmdbConfig): Enricher {
  return {
    name: 'tmdb',

    async enrich(candidate: Candidate): Promise<Result<MediaDetail>> {
      const detail = emptyDetail();
      if (config.apiKey === '') return ok(detail);
      const titles = [candidate.title, candidate.originalTitle].filter(
        (value): value is string => value !== null && value.trim() !== '',
      );
      for (const title of titles) {
        for (const kind of ['tv', 'movie']) {
          const query = new URLSearchParams({
            api_key: config.apiKey,
            query: title,
            include_adult: 'false',
          });
          if (candidate.year !== null) query.set('year', String(candidate.year));
          const result = await fetchJson(
            `https://api.themoviedb.org/3/search/${kind}?${query.toString()}`,
            SearchSchema,
          );
          if (!result.ok) continue;
          const hit = result.value.results.find((item) => item.backdrop_path !== null);
          if (hit?.backdrop_path) {
            detail.banner = `https://image.tmdb.org/t/p/w1280${hit.backdrop_path}`;
            return ok(detail);
          }
        }
      }
      return ok(detail);
    },
  };
}
