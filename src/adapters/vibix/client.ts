import type { Candidate, MediaDetail, Player } from '../../core/domain';
import { emptyDetail, emptyExternalIds } from '../../core/domain';
import { normalizeTitle } from '../../core/normalize';
import { canonicalTranslation } from '../../core/players';
import type { Enricher } from '../../core/ports';
import { ok, type Result } from '../../core/result';
import { type FetchOptions, fetchJson } from '../http/fetch-json';
import { VibixSearchSchema, VibixSerialSchema, type VibixVideo, VibixVideoSchema } from './schema';

export type VibixConfig = {
  apiUrl: string;
  embedUrl: string;
  token: string;
};

type Episode = { season: number; episode: number };

const MAX_VOICEOVERS = 24;
const MAX_EPISODES = 24;
const MAX_PLAYERS = 60;

function attribute(code: string, name: string): string | null {
  const match = code.match(new RegExp(`data-${name}="([^"]+)"`));
  return match?.[1] ?? null;
}

function baseUrl(config: VibixConfig, video: VibixVideo): string | null {
  const type = attribute(video.embed_code, 'type');
  const id = attribute(video.embed_code, 'id');
  const publisher = attribute(video.embed_code, 'publisher-id');
  if (type === null || id === null || publisher === null) return null;
  const path = type === 'serial' ? 'embed-serials' : 'embed';
  return `${config.embedUrl.replace(/\/$/, '')}/${publisher}/${path}/${id}`;
}

function playerUrl(base: string, voiceover: number | null, at: Episode | null): string {
  // `voiceover=ID!` blocks the voice selector, `hideplaylist` hides the episode list,
  // `norewind` hides the ±15s buttons — our own UI provides all three.
  const params = ['lang=ru', 'hideplaylist=true', 'norewind=true'];
  if (at !== null) params.push(`season=${at.season}`, `episode[]=${at.episode}`);
  if (voiceover !== null) params.push(`voiceover=${voiceover}!`);
  return `${base}?${params.join('&')}`;
}

function makePlayer(
  base: string,
  voiceover: number | null,
  translation: string,
  at: Episode | null,
): Player {
  return {
    provider: 'Vibix',
    translation: canonicalTranslation(translation),
    url: playerUrl(base, voiceover, at),
    season: at?.season ?? null,
    episode: at?.episode ?? null,
    addedAt: 0,
  };
}

function players(base: string | null, video: VibixVideo, episodes: Episode[]): Player[] {
  if (base === null) {
    if (video.iframe_url.trim() === '') return [];
    return [
      {
        provider: 'Vibix',
        translation: 'Vibix: Озвучка',
        url: video.iframe_url.trim(),
        season: null,
        episode: null,
        addedAt: 0,
      },
    ];
  }
  const voiceovers = video.voiceovers.slice(0, MAX_VOICEOVERS);
  const result: Player[] = [];
  for (const at of episodes.slice(0, MAX_EPISODES)) {
    for (const voiceover of voiceovers) {
      if (result.length >= MAX_PLAYERS) return result;
      result.push(makePlayer(base, voiceover.id, voiceover.name.trim() || 'Озвучка', at));
    }
  }
  if (result.length === 0) {
    for (const voiceover of voiceovers) {
      if (result.length >= MAX_PLAYERS) break;
      result.push(makePlayer(base, voiceover.id, voiceover.name.trim() || 'Озвучка', null));
    }
  }
  if (result.length === 0) result.push(makePlayer(base, null, 'Vibix: Озвучка', null));
  return result;
}

function positive(value: number | string): number | null {
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed > 0 ? Math.floor(parsed) : null;
}

function matches(video: VibixVideo, candidate: Candidate): boolean {
  const wanted = [candidate.title, candidate.originalTitle]
    .map((title) => normalizeTitle(title ?? ''))
    .filter((title) => title !== '');
  if (wanted.length === 0) return false;
  const names = [video.name, video.name_rus, video.name_eng, video.name_original]
    .map((name) => normalizeTitle(name ?? ''))
    .filter((name) => name !== '');
  if (!wanted.some((title) => names.some((name) => name === title || name.startsWith(title))))
    return false;
  const found = video.year === null ? null : positive(video.year);
  return candidate.year === null || found === null || Math.abs(found - candidate.year) <= 1;
}

export function createVibixEnricher(config: VibixConfig): Enricher {
  const api = `${config.apiUrl.replace(/\/$/, '')}/api/v1/publisher/videos`;
  const options: FetchOptions =
    config.token === ''
      ? { attempts: 1 }
      : { attempts: 1, headers: { Authorization: `Bearer ${config.token}` } };

  async function find(path: string): Promise<VibixVideo | null> {
    const result = await fetchJson(`${api}/${path}`, VibixVideoSchema, options);
    return result.ok ? result.value : null;
  }

  async function search(candidate: Candidate): Promise<VibixVideo | null> {
    const query = new URLSearchParams({ name: candidate.title, limit: '20' });
    const result = await fetchJson(`${api}/search?${query.toString()}`, VibixSearchSchema, {
      ...options,
      body: {},
    });
    if (!result.ok) return null;
    return result.value.data.find((video) => matches(video, candidate)) ?? null;
  }

  async function episodes(video: VibixVideo): Promise<Episode[]> {
    if (attribute(video.embed_code, 'type') !== 'serial') return [];
    const path =
      video.kp_id !== null
        ? `serials/kp/${video.kp_id}`
        : video.imdb_id !== null
          ? `serials/imdb/${encodeURIComponent(video.imdb_id)}`
          : null;
    if (path === null) return [];
    const result = await fetchJson(
      `${config.apiUrl.replace(/\/$/, '')}/api/v1/${path}`,
      VibixSerialSchema,
      options,
    );
    if (!result.ok || result.value.seasons === null) return [];
    const found: Episode[] = [];
    for (const season of result.value.seasons) {
      const number = positive(season.name);
      if (number === null) continue;
      for (const item of season.series) {
        const episode = positive(item.name);
        if (episode !== null) found.push({ season: number, episode });
      }
    }
    return found;
  }

  async function toDetail(video: VibixVideo, candidate: Candidate): Promise<MediaDetail> {
    const detail = emptyDetail();
    const found = players(baseUrl(config, video), video, await episodes(video));
    if (found.length === 0) return detail;
    detail.players = found;
    detail.banner = video.backdrop_url?.trim() || null;
    detail.externalIds = {
      ...emptyExternalIds(),
      kp: video.kp_id ?? candidate.externalIds.kp,
      imdb: video.imdb_id ?? candidate.externalIds.imdb,
      tmdb: candidate.externalIds.tmdb,
    };
    return detail;
  }

  return {
    name: 'vibix',

    async enrich(candidate): Promise<Result<MediaDetail>> {
      const detail = emptyDetail();
      if (config.token === '') return ok(detail);
      const ids = candidate.externalIds;
      const paths = [
        ids.kp === null ? null : `kp/${ids.kp}`,
        ids.imdb === null ? null : `imdb/${encodeURIComponent(ids.imdb)}`,
      ].filter((path): path is string => path !== null);
      for (const path of paths) {
        const video = await find(path);
        if (video === null) continue;
        const found = await toDetail(video, candidate);
        if (found.players.length > 0) return ok(found);
      }
      const byTitle = await search(candidate);
      return ok(byTitle === null ? detail : await toDetail(byTitle, candidate));
    },
  };
}
