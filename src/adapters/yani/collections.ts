import pLimit from 'p-limit';
import { z } from 'zod';
import { proxyImage } from '../../core/image-proxy';
import { imageUrl } from '../../core/normalize';
import { fail, ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';

const Poster = z
  .object({
    fullsize: z.string().nullish(),
    big: z.string().nullish(),
    medium: z.string().nullish(),
    small: z.string().nullish(),
    huge: z.string().nullish(),
    mega: z.string().nullish(),
  })
  .catch({});

const CollectionWire = z.object({
  id: z.number(),
  title: z.string(),
  description: z.string().nullish(),
  likes: z
    .object({ likes: z.number().catch(0), dislikes: z.number().catch(0) })
    .catch({ likes: 0, dislikes: 0 }),
  create_date: z.coerce.number().catch(0),
  views: z.coerce.number().catch(0),
  poster_previews: z.array(Poster).catch([]),
});

const MinAge = z
  .union([z.object({ value: z.coerce.number().catch(0) }), z.coerce.number()])
  .transform((value) => (typeof value === 'number' ? value : value.value))
  .catch(0);

const AnimeWire = z.object({
  anime_id: z.number(),
  title: z.string(),
  year: z.coerce.number().catch(0),
  rating: z.object({ average: z.coerce.number().catch(0) }).catch({ average: 0 }),
  type: z.object({ alias: z.string().catch('') }).catch({ alias: '' }),
  poster: Poster,
  min_age: MinAge,
});

const ListSchema = z.object({ response: z.array(CollectionWire).catch([]) });
const AgeSchema = z.object({
  response: z.object({ animes: z.array(AnimeWire).catch([]) }).catch({ animes: [] }),
});
const DETAIL_EMPTY = {
  id: 0,
  title: '',
  description: null,
  likes: { likes: 0, dislikes: 0 },
  create_date: 0,
  views: 0,
  poster_previews: [],
};

const DetailSchema = z.object({
  response: CollectionWire.extend({ animes: z.array(AnimeWire).catch([]) }).catch({
    ...DETAIL_EMPTY,
    animes: [],
  }),
});

export type CollectionSummary = {
  id: number;
  title: string;
  description: string | null;
  covers: string[];
  coversOriginal: string[];
  likes: number;
  dislikes: number;
  views: number;
  createdAt: number;
  adult: boolean;
  maxAge: number;
  size: number;
};

export type CollectionEntry = {
  yaniId: number;
  title: string;
  year: number | null;
  rating: number | null;
  format: string | null;
  poster: string | null;
  posterOriginal: string | null;
  minAge: number;
};

export type CollectionDetail = CollectionSummary & { entries: CollectionEntry[] };

export type YaniCollectionsConfig = { baseUrl: string; appToken: string };

function cover(raw: z.infer<typeof Poster>, baseUrl: string): string | null {
  const value = raw.fullsize ?? raw.big ?? raw.medium ?? raw.small ?? raw.huge ?? raw.mega ?? null;
  return imageUrl(value, baseUrl);
}

export function createYaniCollections(config: YaniCollectionsConfig) {
  const headers = { 'X-Application': config.appToken, Lang: 'ru', 'User-Agent': 'NeoWatch/5.0' };
  const baseUrl = config.baseUrl.replace(/\/$/, '');

  function toSummary(
    wire: z.infer<typeof CollectionWire>,
    maxAge = 0,
    size = 0,
  ): CollectionSummary {
    const covers = wire.poster_previews
      .map((item) => cover(item, baseUrl))
      .filter((value): value is string => value !== null)
      .slice(0, 4);
    return {
      id: wire.id,
      title: wire.title,
      description: wire.description ?? null,
      covers: covers.map((url) => proxyImage(url)?.url ?? url),
      coversOriginal: covers,
      likes: wire.likes.likes,
      dislikes: wire.likes.dislikes,
      views: wire.views,
      createdAt: wire.create_date * 1_000,
      adult: maxAge >= 5,
      maxAge,
      size,
    };
  }

  return {
    async list(limit = 24, offset = 0): Promise<Result<CollectionSummary[]>> {
      const query = new URLSearchParams({
        sort: 'best',
        limit: String(limit),
        offset: String(offset),
      });
      const result = await fetchJson(`${baseUrl}/collection?${query.toString()}`, ListSchema, {
        headers,
      });
      if (!result.ok) return fail(result.error);
      const queue = pLimit(5);
      const details = await Promise.all(
        result.value.response.map((item) =>
          queue(async () => {
            const detailQuery = new URLSearchParams({ limit: '30', offset: '0' });
            const detail = await fetchJson(
              `${baseUrl}/collection/${item.id}?${detailQuery.toString()}`,
              AgeSchema,
              { headers },
            );
            const entries = detail.ok ? detail.value.response.animes : [];
            return {
              maxAge: entries.reduce((max, entry) => Math.max(max, entry.min_age), 0),
              size: entries.length,
            };
          }),
        ),
      );
      return ok(
        result.value.response.map((item, index) =>
          toSummary(item, details[index]?.maxAge ?? 0, details[index]?.size ?? 0),
        ),
      );
    },

    async detail(id: number, limit = 50): Promise<Result<CollectionDetail | null>> {
      const query = new URLSearchParams({ limit: String(limit), offset: '0' });
      const result = await fetchJson(
        `${baseUrl}/collection/${id}?${query.toString()}`,
        DetailSchema,
        {
          headers,
        },
      );
      if (!result.ok) return fail(result.error);
      const wire = result.value.response;
      if (wire.id === 0) return ok(null);
      const entries = wire.animes.map((item) => {
        const poster = cover(item.poster, baseUrl);
        const proxied = poster === null ? null : proxyImage(poster);
        return {
          yaniId: item.anime_id,
          title: item.title,
          year: item.year > 0 ? item.year : null,
          rating: item.rating.average > 0 ? item.rating.average : null,
          format: item.type.alias || null,
          poster: proxied?.url ?? poster,
          posterOriginal: poster,
          minAge: item.min_age,
        };
      });
      const maxAge = entries.reduce((max, entry) => Math.max(max, entry.minAge), 0);
      return ok({
        ...toSummary(wire, maxAge, entries.length),
        entries,
      });
    },
  };
}
