import type { EpisodeImage, ExternalIds } from '../../core/domain';
import { proxyImage } from '../../core/image-proxy';
import { normalizeTitle } from '../../core/normalize';
import { ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';
import { type KodikResult, KodikSearchSchema } from './schema';

export type KodikConfig = {
  apiUrl: string;
  token: string;
};

export type StillsQuery = {
  externalIds: ExternalIds;
  title: string;
  originalTitle: string | null;
  year: number | null;
};

function matches(result: KodikResult, query: StillsQuery): boolean {
  const ids = query.externalIds;
  if (ids.shikimori !== null && result.shikimori_id === String(ids.shikimori)) return true;
  if (ids.kp !== null && result.kinopoisk_id === String(ids.kp)) return true;
  if (ids.imdb !== null && result.imdb_id === ids.imdb) return true;

  const wanted = [query.title, query.originalTitle]
    .map((title) => normalizeTitle(title ?? ''))
    .filter((title) => title !== '');
  const found = [result.title, result.title_orig]
    .map((title) => normalizeTitle(title ?? ''))
    .filter((title) => title !== '');
  if (!wanted.some((title) => found.some((name) => name === title || name.startsWith(title)))) {
    return false;
  }
  return query.year === null || result.year === null || Math.abs(result.year - query.year) <= 1;
}

function images(result: KodikResult): EpisodeImage[] {
  const byPair = new Map<string, string>();
  for (const [number, season] of Object.entries(result.seasons)) {
    const seasonNumber = Number.parseInt(number, 10);
    for (const [number, entry] of Object.entries(season.episodes)) {
      const episode = Number.parseInt(number, 10);
      if (!Number.isFinite(episode) || episode <= 0) continue;
      const key = `${Number.isFinite(seasonNumber) ? seasonNumber : 0}:${episode}`;
      if (byPair.has(key)) continue;
      const screenshot = entry.screenshots[0];
      if (screenshot === undefined || screenshot === '') continue;
      byPair.set(key, screenshot);
    }
  }
  return [...byPair].flatMap(([key, original]) => {
    const parts = key.split(':');
    const season = Number(parts[0]) || 0;
    const episode = Number(parts[1]) || 0;
    const proxied = proxyImage(original);
    return [{ season, episode, url: proxied?.url ?? original, original }];
  });
}

export function createKodikStills(config: KodikConfig) {
  const api = `${config.apiUrl.replace(/\/$/, '')}/search`;

  async function search(params: Record<string, string>): Promise<KodikResult[]> {
    const query = new URLSearchParams({ token: config.token, ...params });
    const result = await fetchJson(`${api}?${query.toString()}`, KodikSearchSchema, {
      body: {},
      attempts: 2,
    });
    return result.ok ? result.value.results : [];
  }

  return {
    async stills(query: StillsQuery): Promise<Result<EpisodeImage[]>> {
      const ids = query.externalIds;
      const byId: Record<string, string>[] = [];
      if (ids.shikimori !== null) byId.push({ shikimori_id: String(ids.shikimori) });
      if (ids.kp !== null) byId.push({ kinopoisk_id: String(ids.kp) });
      if (ids.imdb !== null) byId.push({ imdb_id: ids.imdb });

      const found = new Map<string, EpisodeImage>();
      const collect = (results: KodikResult[]): void => {
        for (const result of results) {
          if (!matches(result, query)) continue;
          for (const image of images(result)) {
            const key = `${image.season ?? 0}:${image.episode ?? 0}`;
            if (!found.has(key)) found.set(key, image);
          }
        }
      };

      for (const params of byId) {
        collect(await search({ ...params, with_episodes_data: 'true', limit: '3' }));
        if (found.size > 0) break;
      }
      if (found.size === 0) {
        collect(await search({ title: query.title, with_episodes_data: 'true', limit: '3' }));
      }
      return ok([...found.values()]);
    },
  };
}
