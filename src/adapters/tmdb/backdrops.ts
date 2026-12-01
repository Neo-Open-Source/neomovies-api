import { z } from 'zod';
import { emptyDetail } from '../../core/domain';
import type { Enricher } from '../../core/ports';
import { ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';
import { countryNames } from './countries';

const NextEpisode = z
  .object({
    air_date: z.string().catch(''),
    season_number: z.number().catch(0),
    episode_number: z.number().catch(0),
  })
  .nullable()
  .catch(null);

const ProductionCountry = z.object({ iso_3166_1: z.string().catch('') }).catch({ iso_3166_1: '' });

const DetailSchema = z.object({
  backdrop_path: z.string().nullable().catch(null),
  release_date: z.string().catch(''),
  next_episode_to_air: NextEpisode,
  production_countries: z.array(ProductionCountry).catch([]),
});

export type TmdbBackdropsConfig = { apiKey: string };

export function createTmdbBackdrops(config: TmdbBackdropsConfig): Enricher {
  return {
    name: 'tmdb-backdrops',

    async enrich(candidate): Promise<Result<ReturnType<typeof emptyDetail>>> {
      const detail = emptyDetail();
      const id = candidate.externalIds.tmdb;
      if (config.apiKey === '' || id === null) return ok(detail);
      const query = new URLSearchParams({ api_key: config.apiKey });
      const kind = candidate.kind === 'tv' ? 'tv' : 'movie';
      const result = await fetchJson(
        `https://api.themoviedb.org/3/${kind}/${id}?${query.toString()}`,
        DetailSchema,
      );
      if (!result.ok) return ok(detail);
      const data = result.value;
      detail.countries = countryNames(
        data.production_countries.flatMap((country) =>
          country.iso_3166_1 === '' ? [] : [country.iso_3166_1],
        ),
      );
      if (data.backdrop_path !== null)
        detail.banner = `https://image.tmdb.org/t/p/w1280${data.backdrop_path}`;
      const next = candidate.kind === 'tv' ? data.next_episode_to_air : null;
      const date = next !== null ? next.air_date : data.release_date;
      const at = date === '' ? null : Date.parse(`${date}T00:00:00Z`);
      if (at !== null && Number.isFinite(at) && at > Date.now()) {
        detail.nextEpisodeAt = at;
        detail.nextEpisode = candidate.kind === 'tv' && next !== null ? next.episode_number : null;
      }
      return ok(detail);
    },
  };
}
