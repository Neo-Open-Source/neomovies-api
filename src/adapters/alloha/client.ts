import pLimit from 'p-limit';
import type { MediaDetail, Player, Rating } from '../../core/domain';
import { emptyDetail, emptyExternalIds } from '../../core/domain';
import { canonicalTranslation, hiddenPlayerUi } from '../../core/players';
import type { Enricher } from '../../core/ports';
import { ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';
import { type AllohaData, AllohaDetailSchema, type AllohaTranslation } from './schema';

const MAX_PLAYERS = 300;
const limit = pLimit(2);

export type AllohaConfig = { baseUrl: string; token: string };

function positive(value: number): number | null {
  return value > 0 ? value : null;
}

function translationName(item: AllohaTranslation): string {
  const raw = item.name !== '' ? item.name : item.translation;
  return canonicalTranslation(raw);
}

function addedAt(raw: string): number {
  const parsed = Date.parse(`${raw.replace(' ', 'T')}Z`);
  return Number.isFinite(parsed) ? parsed : 0;
}

function player(
  raw: string,
  translation: string,
  season: number | null,
  episode: number | null,
  at: number,
): Player | null {
  if (!raw.startsWith('https://')) return null;
  return {
    provider: 'Alloha',
    translation,
    url: hiddenPlayerUi(raw),
    season,
    episode,
    addedAt: at,
  };
}

export function collectPlayers(data: NonNullable<AllohaData>): Player[] {
  const players: Player[] = [];
  const fallbackDate = Object.values(data.translation_iframe).reduce(
    (latest, item) => Math.max(latest, addedAt(item.date)),
    0,
  );
  for (const item of Object.values(data.translation_iframe)) {
    const found = player(item.iframe, translationName(item), null, null, addedAt(item.date));
    if (found !== null) players.push(found);
  }
  for (const [key, season] of Object.entries(data.seasons)) {
    const number = Number.parseInt(key, 10);
    const value = Number.isFinite(number) ? number : null;
    const fallback = player(season.iframe, 'Озвучка', value, null, fallbackDate);
    if (fallback !== null) players.push(fallback);
    for (const [episodeKey, episode] of Object.entries(season.episodes)) {
      const episodeNumber = Number.parseInt(episodeKey, 10);
      const numberOrNull = Number.isFinite(episodeNumber) ? episodeNumber : null;
      const main = player(episode.iframe, 'Озвучка', value, numberOrNull, fallbackDate);
      if (main !== null) players.push(main);
      for (const item of Object.values(episode.translation)) {
        const found = player(
          item.iframe,
          translationName(item),
          value,
          numberOrNull,
          addedAt(item.date) || fallbackDate,
        );
        if (found !== null) players.push(found);
      }
    }
  }
  return players
    .filter((item, index, all) => all.findIndex((other) => other.url === item.url) === index)
    .slice(0, MAX_PLAYERS);
}

export function createAllohaEnricher(config: AllohaConfig): Enricher {
  const base = config.baseUrl.replace(/\/$/, '');

  return {
    name: 'alloha',

    async enrich(candidate): Promise<Result<MediaDetail>> {
      const detail = emptyDetail();
      if (config.token === '') return ok(detail);
      const ids = candidate.externalIds;
      const selectors = [
        ids.imdb === null ? null : `imdb=${encodeURIComponent(ids.imdb)}`,
        ids.kp === null ? null : `kp=${ids.kp}`,
        ids.tmdb === null ? null : `tmdb=${ids.tmdb}`,
      ].filter((selector): selector is string => selector !== null);

      for (const selector of selectors) {
        const url = `${base}?token=${encodeURIComponent(config.token)}&${selector}`;
        const result = await limit(() => fetchJson(url, AllohaDetailSchema, { attempts: 2 }));
        if (!result.ok) continue;
        const wire = result.value;
        if (wire.status !== 'success' || wire.data === null) continue;
        const data = wire.data;
        detail.externalIds = {
          ...emptyExternalIds(),
          kp: positive(data.id_kp),
          imdb: data.id_imdb !== '' ? data.id_imdb : null,
          tmdb: positive(data.id_tmdb),
        };
        detail.players = collectPlayers(data);
        if (data.iframe !== '' && detail.players.length === 0) {
          const found = player(data.iframe, 'Озвучка', null, null, 0);
          if (found !== null) detail.players.push(found);
        }
        const ratings: Rating[] = [
          { source: 'kp', value: data.rating_kp, votes: 0 },
          { source: 'imdb', value: data.rating_imdb, votes: 0 },
        ];
        detail.ratings = ratings.filter((rating) => rating.value > 0);
        return ok(detail);
      }
      return ok(detail);
    },
  };
}
