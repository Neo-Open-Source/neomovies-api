import { z } from 'zod';
import { emptyDetail } from '../../core/domain';
import type { Enricher } from '../../core/ports';
import { ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';

const ExternalIdsSchema = z.object({
  imdb_id: z.string().catch(''),
});

export type TmdbIdsConfig = { apiKey: string };

export function createTmdbIds(config: TmdbIdsConfig): Enricher {
  return {
    name: 'tmdb-ids',

    async enrich(candidate): Promise<Result<ReturnType<typeof emptyDetail>>> {
      const detail = emptyDetail();
      const id = candidate.externalIds.tmdb;
      if (config.apiKey === '' || id === null) return ok(detail);
      const query = new URLSearchParams({ api_key: config.apiKey });
      const result = await fetchJson(
        `https://api.themoviedb.org/3/${candidate.kind === 'movie' ? 'movie' : 'tv'}/${id}/external_ids?${query.toString()}`,
        ExternalIdsSchema,
      );
      if (!result.ok) return ok(detail);
      const imdb = result.value.imdb_id.trim();
      detail.externalIds.imdb = /^tt\d+$/.test(imdb) ? imdb : null;
      return ok(detail);
    },
  };
}
