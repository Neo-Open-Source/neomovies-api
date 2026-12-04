import { z } from 'zod';
import type { ProviderItem } from '../../core/domain';
import type { Result } from '../../core/result';
import { fail, ok } from '../../core/result';
import { fetchJson } from '../http/fetch-json';
import { collectPlayers } from './client';

const Text = z.string().catch('');

const Translation = z
  .object({
    name: Text,
    translation: Text,
    iframe: Text,
    date: Text,
    quality: Text,
    adv: z.boolean().catch(false),
  })
  .catch({ name: '', translation: '', iframe: '', date: '', quality: '', adv: false });

const Episode = z
  .object({
    iframe: Text,
    translation: z.record(z.string(), Translation).catch({}),
  })
  .catch({ iframe: '', translation: {} });

const Season = z
  .object({
    iframe: Text,
    episodes: z.record(z.string(), Episode).catch({}),
  })
  .catch({ iframe: '', episodes: {} });

const Item = z.object({
  name: Text,
  original_name: Text,
  year: z.coerce.number().catch(0),
  id_kp: z.coerce.number().catch(0),
  id_imdb: Text,
  id_tmdb: z.coerce.number().catch(0),
  token_movie: Text,
  iframe: Text,
  translation_iframe: z.record(z.string(), Translation).catch({}),
  seasons: z.record(z.string(), Season).catch({}),
  country: Text,
  category_id: z.coerce.number().catch(0),
  date: Text,
  poster: Text,
  description: Text,
  genre: Text,
  time: Text,
  age_restrictions: z.coerce.number().catch(0),
  premiere: Text,
  rating_kp: z.coerce.number().catch(0),
  rating_imdb: z.coerce.number().catch(0),
});

const ListWire = z.object({
  status: Text,
  error_info: Text.nullish(),
  data: z.array(Item).nullable().catch(null),
});

export type CatalogItem = ProviderItem;

export type AllohaCatalogConfig = { baseUrl: string; token: string };

function positive(value: number): number | null {
  return value > 0 ? value : null;
}

function text(value: string): string | null {
  const trimmed = value.trim();
  return trimmed === '' ? null : trimmed;
}

function runtime(raw: string): number | null {
  const match = /^(\d{1,2}):(\d{2})$/.exec(raw.trim());
  if (match === null) return null;
  const minutes = Number(match[1]) * 60 + Number(match[2]);
  return minutes > 0 ? minutes : null;
}

function genres(raw: string): string[] {
  return raw
    .split(',')
    .map((value) => value.trim().toLocaleLowerCase('ru'))
    .filter((value) => value !== '')
    .map((value) => value.charAt(0).toLocaleUpperCase('ru') + value.slice(1))
    .slice(0, 10);
}

function releaseDate(raw: string): string | null {
  return /^\d{4}-\d{2}-\d{2}$/.test(raw.trim()) ? raw.trim() : null;
}

function timestamp(raw: string): number {
  const parsed = Date.parse(`${raw.replace(' ', 'T')}Z`);
  return Number.isFinite(parsed) ? parsed : 0;
}

export async function fetchCatalogPage(
  config: AllohaCatalogConfig,
  page: number,
): Promise<Result<CatalogItem[]>> {
  if (config.token === '') return ok([]);
  const base = config.baseUrl.replace(/\/$/, '');
  const url = `${base}?token=${encodeURIComponent(config.token)}&list=1&page=${page}`;
  const result = await fetchJson(url, ListWire, { attempts: 2 });
  if (!result.ok) return fail(result.error);
  if (result.value.status !== 'success' || result.value.data === null) return ok([]);

  const items = result.value.data.flatMap((item): CatalogItem[] => {
    if (item.name === '') return [];
    const players = collectPlayers(item);
    if (players.length === 0) return [];
    const providerId =
      item.token_movie !== '' ? item.token_movie : String(item.id_imdb || item.id_kp);
    if (providerId === '') return [];
    return [
      {
        providerId,
        kp: positive(item.id_kp),
        imdb: item.id_imdb !== '' ? item.id_imdb : null,
        tmdb: positive(item.id_tmdb),
        title: item.name,
        originalTitle:
          item.original_name !== '' && item.original_name !== item.name ? item.original_name : null,
        year: positive(item.year),
        country: item.country,
        isSeries: item.category_id === 2,
        poster: text(item.poster),
        description: text(item.description),
        genres: genres(item.genre),
        rating: positive(item.rating_kp) ?? positive(item.rating_imdb),
        ageRating: positive(item.age_restrictions) === null ? null : `${item.age_restrictions}+`,
        runtime: runtime(item.time),
        releaseDate: releaseDate(item.premiere),
        players,
        addedAt: timestamp(item.date),
      },
    ];
  });
  return ok(items);
}
