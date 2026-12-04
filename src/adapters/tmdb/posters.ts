import { z } from 'zod';
import { ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';

const Entity = z.object({ poster_path: z.string().nullable().catch(null) });

export type TmdbPostersConfig = { apiKey: string };

export function createTmdbPosters(config: TmdbPostersConfig) {
  return {
    async poster(tmdb: number, isSeries: boolean): Promise<Result<string | null>> {
      if (config.apiKey === '') return ok(null);
      const kinds = isSeries ? (['tv', 'movie'] as const) : (['movie', 'tv'] as const);
      for (const kind of kinds) {
        const result = await fetchJson(
          `https://api.themoviedb.org/3/${kind}/${tmdb}?api_key=${encodeURIComponent(config.apiKey)}`,
          Entity,
          { attempts: 2 },
        );
        if (!result.ok) continue;
        if (result.value.poster_path !== null) {
          return ok(`https://image.tmdb.org/t/p/w500${result.value.poster_path}`);
        }
      }
      return ok(null);
    },
  };
}
