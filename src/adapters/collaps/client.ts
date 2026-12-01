import type { MediaDetail, Player } from '../../core/domain';
import { emptyDetail, emptyExternalIds } from '../../core/domain';
import { normalizeTitle } from '../../core/normalize';
import type { Enricher } from '../../core/ports';
import { ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';
import { type CollapsItem, CollapsSearchSchema } from './schema';

export type CollapsConfig = {
  searchUrl: string;
  embedUrl: string;
  token: string;
};

function positive(value: string | number): number | null {
  const number = Number(value);
  return Number.isFinite(number) && number > 0 ? number : null;
}

function imdbId(value: string | number): string | null {
  const raw = String(value).trim();
  if (/^tt\d+$/.test(raw)) return raw;
  return /^\d+$/.test(raw) ? `tt${raw}` : null;
}

function matches(item: CollapsItem, title: string, year: number | null): boolean {
  const wanted = normalizeTitle(title);
  if (wanted === '') return false;
  const names = [item.name, item.origin_name].map(normalizeTitle);
  if (!names.some((name) => name === wanted || name.startsWith(wanted) || wanted.startsWith(name)))
    return false;
  return year === null || item.year === 0 || Math.abs(item.year - year) <= 1;
}

async function hasPlayer(url: string): Promise<boolean> {
  try {
    const response = await fetch(url, { signal: AbortSignal.timeout(10_000) });
    if (!response.ok) return false;
    const html = await response.text();
    return html.includes('makePlayer(') || html.includes('seasons:');
  } catch {
    return false;
  }
}

function embedPlayer(base: string, path: string): Player {
  const url = `${base}/${path}`;
  return {
    provider: 'Collaps',
    translation: 'Озвучка',
    url,
    season: null,
    episode: null,
    addedAt: 0,
  };
}

export function createCollapsEnricher(config: CollapsConfig): Enricher {
  const search = config.searchUrl.replace(/\/$/, '');
  const embed = `${config.embedUrl.replace(/\/$/, '')}/embed`;

  async function findByItem(item: CollapsItem): Promise<Player | null> {
    const id = imdbId(item.imdb_id);
    const paths = [
      id === null ? null : `imdb/${id}`,
      positive(item.kinopoisk_id) === null ? null : `kp/${String(positive(item.kinopoisk_id))}`,
      `movie/${item.id}`,
    ].filter((path): path is string => path !== null);
    for (const path of paths) {
      if (await hasPlayer(`${embed}/${path}`)) return embedPlayer(embed, path);
    }
    return null;
  }

  return {
    name: 'collaps',

    async enrich(candidate): Promise<Result<MediaDetail>> {
      const detail = emptyDetail();
      if (config.token === '') return ok(detail);
      const ids = candidate.externalIds;
      const direct = [
        ids.imdb === null ? null : `imdb/${ids.imdb}`,
        ids.kp === null ? null : `kp/${ids.kp}`,
      ].filter((path): path is string => path !== null);
      for (const path of direct) {
        if (await hasPlayer(`${embed}/${path}`)) {
          detail.players = [embedPlayer(embed, path)];
          return ok(detail);
        }
      }

      const query = new URLSearchParams({ token: config.token, name: candidate.title });
      const result = await fetchJson(`${search}/list?${query.toString()}`, CollapsSearchSchema);
      if (!result.ok) return ok(detail);
      const item = result.value.results.find((entry) =>
        matches(entry, candidate.title, candidate.year),
      );
      if (item === undefined) return ok(detail);
      detail.externalIds = {
        ...emptyExternalIds(),
        kp: positive(item.kinopoisk_id),
        imdb: imdbId(item.imdb_id),
        tmdb: candidate.externalIds.tmdb,
      };
      const found = await findByItem(item);
      if (found !== null) detail.players = [found];
      return ok(detail);
    },
  };
}
