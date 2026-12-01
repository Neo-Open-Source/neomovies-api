import type { Candidate, ExternalIds, Feed, MediaDetail, MediaStatus } from '../../core/domain';
import { emptyDetail, emptyExternalIds } from '../../core/domain';
import { proxyImage } from '../../core/image-proxy';
import { canonicalKey, imageUrl, normalizeFormat } from '../../core/normalize';
import type { CandidateSource, Enricher } from '../../core/ports';
import { fail, ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';
import {
  ShikimoriListSchema,
  ShikimoriRelatedSchema,
  ShikimoriRolesSchema,
  ShikimoriScreenshotSchema,
} from './schemas';

const MAX_CHARACTERS = 100;

const ORDERS: Partial<Record<Feed, string>> = { popular: 'popularity', top250: 'ranked' };
const SIGNALS: Partial<Record<Feed, string>> = {
  popular: 'shikimori-popularity',
  top250: 'shikimori-score',
};

const RELATIONS: Record<string, string> = {
  Sequel: 'Продолжение',
  Prequel: 'Приквел',
  Alternative: 'Другая история',
  'Side Story': 'Побочная история',
  Summary: 'Сводка',
  Adaptation: 'Адаптация',
  Character: 'Персонаж',
  Other: 'Связанное',
};

export type ShikimoriConfig = {
  baseUrl: string;
  rolesBaseUrl?: string;
  now: () => number;
};

function status(value: string): MediaStatus {
  if (value === 'anons' || value === 'announced') return 'anons';
  if (value === 'ongoing') return 'ongoing';
  return 'released';
}

export function createShikimoriSource(config: ShikimoriConfig): CandidateSource & Enricher {
  const baseUrl = config.baseUrl.replace(/\/$/, '');
  const imageBase = baseUrl.replace(/\/api$/, '');
  const rolesBase = (config.rolesBaseUrl ?? config.baseUrl).replace(/\/$/, '');
  const headers = { 'User-Agent': 'NeoWatch/5.0' };

  return {
    name: 'shikimori',

    async list(kind: Feed, page: number, limit: number): Promise<Result<readonly Candidate[]>> {
      const order = ORDERS[kind];
      const signal = SIGNALS[kind];
      if (order === undefined || signal === undefined) return ok([]);
      const query = new URLSearchParams({ order, limit: String(limit), page: String(page) });
      const result = await fetchJson(`${baseUrl}/animes?${query.toString()}`, ShikimoriListSchema, {
        headers,
      });
      if (!result.ok) return fail(result.error);
      return ok(
        result.value.map((item, index) => {
          const ids: ExternalIds = { ...emptyExternalIds(), shikimori: item.id };
          const score = Number.parseFloat(item.score ?? '');
          return {
            key: canonicalKey(ids, item.russian || item.name, null),
            externalIds: ids,
            kind: 'anime' as const,
            format: normalizeFormat(item.kind),
            title: item.russian || item.name,
            originalTitle: item.russian !== null && item.russian !== '' ? item.name : null,
            year:
              item.aired_on === null
                ? null
                : Number.parseInt(item.aired_on.slice(0, 4), 10) || null,
            poster: imageUrl(item.image.original ?? item.image.preview, imageBase),
            description: null,
            ageRating: null,
            status: status(item.status),
            rating: Number.isFinite(score) && score > 0 ? score : null,
            votes: null,
            releaseDate: item.aired_on,
            genres: [],
            tags: [],
            countries: [],
            signals: [
              {
                source: signal,
                position: (page - 1) * limit + index + 1,
                weight: 1,
                capturedAt: config.now(),
              },
            ],
          };
        }),
      );
    },

    async enrich(candidate: Candidate): Promise<Result<MediaDetail>> {
      const id = candidate.externalIds.shikimori;
      if (id === null) return ok(emptyDetail());
      const bases = [rolesBase, 'https://shikimori.net/api'.replace(/\/$/, '')];
      let lastError = 'shikimori roles unavailable';
      for (const base of bases) {
        const result = await fetchJson(`${base}/animes/${id}/roles`, ShikimoriRolesSchema, {
          headers,
        });
        if (!result.ok) {
          lastError = result.error;
          continue;
        }
        const detail = emptyDetail();
        const imageBase = base.replace(/\/api$/, '');
        for (const entry of result.value) {
          const character = entry.character;
          if (character === null) continue;
          const image = imageUrl(character.image.original ?? character.image.preview, imageBase);
          if (image === null) continue;
          detail.characters.push({
            id: character.id,
            name: character.name,
            russian: character.russian,
            image,
            role: entry.roles_russian.some((role) => /главн|main/i.test(role)) ? 'main' : 'support',
            seiyuu: entry.person?.russian || entry.person?.name || null,
            vaImage: null,
          });
        }
        detail.characters.sort(
          (a, b) => Number(b.role === 'main') - Number(a.role === 'main') || a.id - b.id,
        );
        detail.characters = detail.characters.slice(0, MAX_CHARACTERS);
        const screenshots = await fetchJson(
          `${base}/animes/${id}/screenshots`,
          ShikimoriScreenshotSchema,
          { headers },
        );
        if (screenshots.ok) {
          detail.episodeImages = screenshots.value.slice(0, 24).flatMap((entry, index) => {
            const original = imageUrl(entry.original, imageBase);
            if (original === null) return [];
            const proxied = proxyImage(original);
            return [{ episode: index + 1, url: proxied?.url ?? original, original }];
          });
        }
        for (const relatedBase of bases) {
          const related = await fetchJson(
            `${relatedBase}/animes/${id}/related`,
            ShikimoriRelatedSchema,
            { headers },
          );
          if (!related.ok) continue;
          const entries = related.value.flatMap((entry, index) => {
            const anime = entry.anime;
            if (anime === null || anime.kind === '') return [];
            return [
              {
                title: anime.russian || anime.name,
                year:
                  anime.aired_on === null
                    ? null
                    : Number.parseInt(anime.aired_on.slice(0, 4), 10) || null,
                poster: null,
                externalIds: { ...emptyExternalIds(), shikimori: anime.id },
                position: index + 1,
                relation: RELATIONS[entry.relation] ?? 'Связанное',
              },
            ];
          });
          if (entries.length > 0) {
            detail.franchise = {
              key: `shikimori_${id}`,
              title: candidate.title,
              entries: entries.slice(0, 30),
            };
            break;
          }
        }
        return ok(detail);
      }
      return fail(lastError);
    },
  };
}
