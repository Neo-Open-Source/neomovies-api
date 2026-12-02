import { z } from 'zod';
import type { EpisodeImage } from '../../core/domain';
import { proxyImage } from '../../core/image-proxy';
import { ok, type Result } from '../../core/result';
import type { StillsQuery } from '../../core/stills';
import { fetchJson } from '../http/fetch-json';

const SeasonEpisode = z.object({
  episode_number: z.number(),
  still_path: z.string().nullable().catch(null),
});

const SeasonSchema = z.object({
  episodes: z.array(SeasonEpisode).catch([]),
});

export type TmdbStillsConfig = {
  apiKey: string;
};

function still(path: string, episode: number, season: number): EpisodeImage | null {
  const original = `https://image.tmdb.org/t/p/w1280${path}`;
  const proxied = proxyImage(original);
  return proxied === null ? null : { episode, season, url: proxied.url, original };
}

export function createTmdbStills(config: TmdbStillsConfig) {
  const api = 'https://api.themoviedb.org/3';

  return {
    async stills(query: StillsQuery): Promise<Result<EpisodeImage[]>> {
      const id = query.externalIds.tmdb;
      if (config.apiKey === '' || id === null) return ok([]);
      const images: EpisodeImage[] = [];
      const seasons = query.seasons.length > 0 ? query.seasons : [{ season: 1, episodes: [] }];
      for (const entry of seasons) {
        const params = new URLSearchParams({ api_key: config.apiKey });
        const result = await fetchJson(
          `${api}/tv/${id}/season/${entry.season}?${params.toString()}`,
          SeasonSchema,
          { attempts: 2 },
        );
        if (!result.ok) continue;
        for (const episode of result.value.episodes) {
          const path = episode.still_path;
          if (path === null || path === '') continue;
          const wanted =
            entry.episodes.length === 0 || entry.episodes.includes(episode.episode_number);
          if (!wanted) continue;
          const image = still(path, episode.episode_number, entry.season);
          if (image !== null) images.push(image);
        }
      }
      return ok(images);
    },
  };
}
