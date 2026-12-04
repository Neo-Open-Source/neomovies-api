import { z } from 'zod';
import { type Feed, SITES } from '../../core/domain';

export const FEED_ALIASES: Record<string, Feed> = {
  popular: 'popular',
  views_count: 'popular',
  top250: 'top250',
  top_rating: 'top250',
  imdb_rating: 'top250',
  fresh: 'fresh',
  created_at: 'fresh',
};

const site = z.enum(['all', ...SITES]).default('all');
const page = z.coerce.number().int().min(1).default(1);
const limit = z.coerce.number().int().min(1).max(100);

export const FeedParams = z.object({ feed: z.string() });

export const ListQuery = z.object({ page, limit: limit.default(20), site });

export const BrowseQuery = z.object({
  sort: z.enum(['popular', 'top250', 'fresh']).default('popular'),
  page,
  limit: limit.default(60),
  site,
  kind: z.enum(['anime', 'movie', 'tv', 'dorama']).nullish(),
  yearFrom: z.coerce.number().int().min(1900).max(2100).nullish(),
  yearTo: z.coerce.number().int().min(1900).max(2100).nullish(),
  genre: z.string().default(''),
  format: z.string().default(''),
  ageRating: z.string().default(''),
  status: z.string().default(''),
});

export const IdParams = z.object({ id: z.coerce.number().int().min(1) });

export const UpdatesQuery = z.object({ site, limit: limit.default(18) });

export const FacetsQuery = z.object({ site });

export const CollectionsQuery = z.object({
  limit: limit.default(24),
  offset: z.coerce.number().int().min(0).default(0),
  safe: z.coerce.boolean().default(true),
});

export const ScheduleQuery = z.object({
  days: z.coerce.number().int().min(1).max(31).default(14),
  site,
});

export const BatchQuery = z.object({
  provider: z.string(),
  ids: z.string().default(''),
  titles: z.string().default(''),
});

export const SearchQuery = z
  .object({
    q: z.string().trim().max(100).default(''),
    page,
    limit: limit.default(20),
    yearFrom: z.coerce.number().int().min(1900).max(2100).nullish(),
    yearTo: z.coerce.number().int().min(1900).max(2100).nullish(),
    genres: z.string().default(''),
    tags: z.string().default(''),
    countries: z.string().default(''),
    kind: z.enum(['anime', 'movie', 'tv', 'dorama']).nullish(),
    site,
    ageRating: z.string().default(''),
    status: z.string().default(''),
    format: z.string().default(''),
  })
  .refine(
    (value) =>
      value.q !== '' ||
      value.yearFrom != null ||
      value.yearTo != null ||
      value.genres !== '' ||
      value.tags !== '' ||
      value.countries !== '' ||
      value.ageRating !== '' ||
      value.status !== '' ||
      value.format !== '' ||
      value.kind != null,
  );
