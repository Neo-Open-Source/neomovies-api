import { Hono } from 'hono';
import { cache } from 'hono/cache';
import { z } from 'zod';
import type { Feed, FeedCard, Media, SearchHit, Site } from '../../core/domain';
import { SITES, siteForKind } from '../../core/domain';
import { type FeedFilter, filterFeed } from '../../core/filters';
import type { SearchEngine, Store } from '../../core/ports';
import { rankSimilar } from '../../core/similar';
import type { createYaniCollections } from '../yani/collections';
import { imageResponse } from './image';

export type ApiEnv = {
  TURSO_DATABASE_URL: string;
  TURSO_AUTH_TOKEN: string;
  SEARCH_BUCKET: R2Bucket;
  YANI_API_URL?: string;
  YANI_APP_TOKEN?: string;
  CACHE_ENABLED?: string;
};

export type AppOptions = {
  store: Store;
  searcher?: SearchEngine;
  enableCache?: boolean;
  collections?: ReturnType<typeof createYaniCollections>;
};

const CJK = /[\u3400-\u9fff\u3040-\u30ff]/;

const FEED_ALIASES: Record<string, Feed> = {
  popular: 'popular',
  views_count: 'popular',
  top250: 'top250',
  top_rating: 'top250',
  imdb_rating: 'top250',
  fresh: 'fresh',
  created_at: 'fresh',
};

const FeedParams = z.object({ feed: z.string() });
const ListQuery = z.object({
  page: z.coerce.number().int().min(1).default(1),
  limit: z.coerce.number().int().min(1).max(100).default(20),
  site: z.enum(['all', ...SITES]).default('all'),
});
const IdParams = z.object({ id: z.coerce.number().int().min(1) });
const SearchQuerySchema = z
  .object({
    q: z.string().trim().max(100).default(''),
    page: z.coerce.number().int().min(1).default(1),
    limit: z.coerce.number().int().min(1).max(100).default(20),
    yearFrom: z.coerce.number().int().min(1900).max(2100).nullish(),
    yearTo: z.coerce.number().int().min(1900).max(2100).nullish(),
    genres: z.string().default(''),
    tags: z.string().default(''),
    countries: z.string().default(''),
    kind: z.enum(['anime', 'movie', 'tv', 'dorama']).nullish(),
    site: z.enum(['all', ...SITES]).default('all'),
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

type Success<T> = { success: true; data: T };
type Failure = { success: false; error: string };
type FeedResponse = {
  feed: Feed;
  page: number;
  limit: number;
  total: number;
  generatedAt: number;
  items: FeedCard[];
};
type SearchResponse = { q: string; page: number; limit: number; total: number; items: SearchHit[] };
type MediaResponse = Omit<Media, 'key'>;

export function createApp(options: AppOptions): Hono {
  const app = new Hono();
  const { store } = options;

  if (options.enableCache === true) {
    for (const path of [
      '/api/v1/catalog/lists/*',
      '/api/v1/catalog/search',
      '/api/v1/catalog/collections',
      '/api/v1/catalog/collections/*',
    ]) {
      app.use(
        path,
        cache({
          cacheName: 'neowatch-catalog',
          cacheControl: 'public, max-age=120, stale-while-revalidate=600',
          onCacheNotAvailable: false,
        }),
      );
    }
  }

  app.get('/image/:provider/:type/:size/:key', imageResponse);
  app.get('/image/:provider/:type/:key', imageResponse);

  app.get('/api/v1/health', (c) => {
    const body: Success<{ status: string; time: string }> = {
      success: true,
      data: { status: 'ok', time: new Date().toISOString() },
    };
    return c.json(body);
  });

  app.get('/api/v1/catalog/lists/:feed', async (c) => {
    const params = FeedParams.safeParse(c.req.param());
    const query = ListQuery.safeParse(c.req.query());
    if (!params.success || !query.success) {
      const body: Failure = { success: false, error: 'invalid feed, page or limit' };
      return c.json(body, 400);
    }
    const feed = FEED_ALIASES[params.data.feed];
    if (feed === undefined) {
      const body: Failure = { success: false, error: 'unknown feed' };
      return c.json(body, 400);
    }
    const site: FeedFilter = query.data.site;
    const source = await store.readFeed(
      feed,
      query.data.page,
      site === 'all' ? query.data.limit : 2_000,
    );
    if (!source.ok) {
      const body: Failure = { success: false, error: source.error };
      return c.json(body, 502);
    }
    const filtered = filterFeed(source.value.items, site);
    const total = site === 'all' ? source.value.total : filtered.length;
    const items =
      site === 'all'
        ? filtered
        : filtered.slice(
            (query.data.page - 1) * query.data.limit,
            query.data.page * query.data.limit,
          );
    const body: Success<FeedResponse> = {
      success: true,
      data: {
        feed,
        page: query.data.page,
        limit: query.data.limit,
        total,
        generatedAt: source.value.generatedAt,
        items,
      },
    };
    return c.json(body);
  });

  app.get('/api/v1/catalog/search', async (c) => {
    const searcher = options.searcher;
    if (searcher === undefined) {
      const body: Failure = { success: false, error: 'search is not configured' };
      return c.json(body, 503);
    }
    const query = SearchQuerySchema.safeParse(c.req.query());
    if (!query.success) {
      const body: Failure = { success: false, error: 'invalid search query' };
      return c.json(body, 400);
    }
    const result = await searcher.search({
      q: query.data.q,
      page: query.data.page,
      limit: query.data.limit,
      yearFrom: query.data.yearFrom ?? null,
      yearTo: query.data.yearTo ?? null,
      genres: query.data.genres
        .split(',')
        .map((item) => item.trim())
        .filter((item) => item !== ''),
      kind: query.data.kind ?? null,
      site: query.data.site,
      tags: query.data.tags
        .split(',')
        .map((item) => item.trim())
        .filter((item) => item !== ''),
      countries: query.data.countries
        .split(',')
        .map((item) => item.trim())
        .filter((item) => item !== ''),
      ageRatings: query.data.ageRating.split(',').filter((item) => item !== ''),
      statuses: query.data.status
        .split(',')
        .map((item) => item.trim())
        .filter((item) => item !== ''),
      formats: query.data.format
        .split(',')
        .map((item) => item.trim())
        .filter((item) => item !== ''),
    });
    if (!result.ok) {
      const body: Failure = { success: false, error: result.error };
      return c.json(body, 502);
    }
    const body: Success<SearchResponse> = {
      success: true,
      data: {
        q: query.data.q,
        page: query.data.page,
        limit: query.data.limit,
        total: result.value.total,
        items: result.value.items,
      },
    };
    return c.json(body);
  });

  app.get('/api/v1/catalog/media/:id', async (c) => {
    const params = IdParams.safeParse(c.req.param());
    if (!params.success) {
      const body: Failure = { success: false, error: 'invalid media id' };
      return c.json(body, 400);
    }
    const result = await store.readMedia(params.data.id);
    if (!result.ok) {
      const body: Failure = { success: false, error: result.error };
      return c.json(body, 502);
    }
    if (result.value === null) {
      const body: Failure = { success: false, error: 'media not found' };
      return c.json(body, 404);
    }
    const { key: _key, ...rest } = result.value;
    const media: MediaResponse = rest;
    const body: Success<MediaResponse> = { success: true, data: media };
    return c.json(body);
  });

  app.get('/api/v1/catalog/updates', async (c) => {
    const query = z
      .object({
        site: z.enum(['all', ...SITES]).default('all'),
        limit: z.coerce.number().int().min(1).max(100).default(18),
      })
      .safeParse(c.req.query());
    if (!query.success) {
      return c.json({ success: false, error: 'invalid updates query' }, 400);
    }
    const result = await store.readUpdates(query.data.limit, query.data.site);
    if (!result.ok) {
      return c.json({ success: false, error: result.error }, 502);
    }
    return c.json({ success: true, data: { items: result.value, generatedAt: Date.now() } });
  });

  app.get('/api/v1/catalog/facets', async (c) => {
    const query = z
      .object({ site: z.enum(['all', ...SITES]).default('all') })
      .safeParse(c.req.query());
    if (!query.success) {
      return c.json({ success: false, error: 'invalid facets query' }, 400);
    }
    const result = await store.readFacets(query.data.site);
    if (!result.ok) {
      return c.json({ success: false, error: result.error }, 502);
    }
    return c.json({ success: true, data: result.value });
  });

  app.get('/api/v1/catalog/collections/movies', async (c) => {
    const result = await store.readCollections();
    if (!result.ok) {
      return c.json({ success: false, error: result.error }, 502);
    }
    return c.json({
      success: true,
      data: {
        items: result.value.map((item) => ({
          ...item,
          title: item.titles.ru,
          likes: 0,
          dislikes: 0,
          views: 0,
          adult: false,
          maxAge: 0,
        })),
      },
    });
  });

  app.get('/api/v1/catalog/collections/movies/:key', async (c) => {
    const result = await store.readCollection(c.req.param('key'));
    if (!result.ok) {
      return c.json({ success: false, error: result.error }, 502);
    }
    if (result.value === null) {
      return c.json({ success: false, error: 'collection not found' }, 404);
    }
    return c.json({
      success: true,
      data: {
        collection: {
          ...result.value,
          title: result.value.titles.ru,
          likes: 0,
          dislikes: 0,
          views: 0,
          adult: false,
          maxAge: 0,
        },
        items: result.value.items,
        entries: result.value.items,
      },
    });
  });

  app.get('/api/v1/catalog/collections', async (c) => {
    if (options.collections === undefined) {
      return c.json({ success: false, error: 'collections unavailable' }, 503);
    }
    const query = z
      .object({
        limit: z.coerce.number().int().min(1).max(100).default(24),
        offset: z.coerce.number().int().min(0).default(0),
        safe: z.coerce.boolean().default(true),
      })
      .safeParse(c.req.query());
    if (!query.success) {
      const body: Failure = { success: false, error: 'invalid collections query' };
      return c.json(body, 400);
    }
    const { limit, offset, safe } = query.data;
    const result = await options.collections.list(limit * 4, offset);
    if (!result.ok) {
      const body: Failure = { success: false, error: result.error };
      return c.json(body, 502);
    }
    const items = safe
      ? result.value
          .filter(
            (item) => !item.adult && !CJK.test(item.title) && item.size >= 10 && item.likes >= 5,
          )
          .slice(0, limit)
      : result.value;
    return c.json({
      success: true,
      data: { items, nextOffset: items.length === limit ? offset + limit : null },
    });
  });

  app.get('/api/v1/catalog/collections/:id', async (c) => {
    const params = IdParams.safeParse(c.req.param());
    if (!params.success || options.collections === undefined) {
      const body: Failure = { success: false, error: 'invalid collection id' };
      return c.json(body, 400);
    }
    const detailResult = await options.collections.detail(params.data.id);
    if (!detailResult.ok) {
      const body: Failure = { success: false, error: detailResult.error };
      return c.json(body, 502);
    }
    const detail = detailResult.value;
    if (detail === null) {
      const body: Failure = { success: false, error: 'collection not found' };
      return c.json(body, 404);
    }
    const entries = detail.entries.filter((entry) => !CJK.test(entry.title));
    const resolved = await store.findMediaByExternalBatch(
      'yani',
      entries.map((entry) => entry.yaniId),
      entries.map((entry) => entry.title),
    );
    const byYani = new Map(
      (resolved.ok ? resolved.value : []).flatMap((card) => {
        const id = card.externalIds.yani;
        return id === null ? [] : [[id, card] as const];
      }),
    );
    const items = entries.flatMap((entry) => {
      const card = byYani.get(entry.yaniId);
      if (card === undefined) return [];
      return [card];
    });
    return c.json({
      success: true,
      data: { collection: { ...detail, entries }, items, entries },
    });
  });

  app.get('/api/v1/catalog/schedule', async (c) => {
    const query = z
      .object({
        days: z.coerce.number().int().min(1).max(31).default(14),
        site: z.enum(['all', ...SITES]).default('all'),
      })
      .safeParse(c.req.query());
    if (!query.success) {
      const body: Failure = { success: false, error: 'invalid schedule query' };
      return c.json(body, 400);
    }
    const now = Date.now();
    const result = await store.readSchedule(
      now,
      now + query.data.days * 24 * 60 * 60 * 1000,
      query.data.site,
    );
    if (!result.ok) {
      const body: Failure = { success: false, error: result.error };
      return c.json(body, 502);
    }
    return c.json({ success: true, data: { items: result.value } });
  });

  app.get('/api/v1/catalog/external/batch', async (c) => {
    const query = z
      .object({
        provider: z.string(),
        ids: z.string().default(''),
        titles: z.string().default(''),
      })
      .safeParse(c.req.query());
    if (!query.success) {
      const body: Failure = { success: false, error: 'invalid batch query' };
      return c.json(body, 400);
    }
    const ids = query.data.ids
      .split(',')
      .map((value) => Number(value))
      .filter((value) => Number.isInteger(value) && value > 0)
      .slice(0, 50);
    const titles = query.data.titles
      .split('|')
      .map((value) => value.trim())
      .filter(Boolean)
      .slice(0, 50);
    const result = await store.findMediaByExternalBatch(query.data.provider, ids, titles);
    if (!result.ok) {
      const body: Failure = { success: false, error: result.error };
      return c.json(body, 502);
    }
    return c.json({ success: true, data: { items: result.value } });
  });

  app.get('/api/v1/catalog/external/:provider/:id', async (c) => {
    const provider = c.req.param('provider');
    const id = c.req.param('id');
    if (!provider || !id) {
      const body: Failure = { success: false, error: 'invalid external id' };
      return c.json(body, 400);
    }
    const result = await store.findMediaByExternal(provider, id);
    if (!result.ok) {
      const body: Failure = { success: false, error: result.error };
      return c.json(body, 502);
    }
    if (result.value === null) {
      const body: Failure = { success: false, error: 'media not found' };
      return c.json(body, 404);
    }
    return c.json({ success: true, data: result.value });
  });

  app.get('/api/v1/catalog/similar/:id', async (c) => {
    const params = IdParams.safeParse(c.req.param());
    if (!params.success) {
      const body: Failure = { success: false, error: 'invalid media id' };
      return c.json(body, 400);
    }
    const [mediaResult, candidatesResult] = await Promise.all([
      store.readMedia(params.data.id),
      store.readSimilarCandidates(),
    ]);
    if (!mediaResult.ok || !candidatesResult.ok) {
      const error = !mediaResult.ok
        ? mediaResult.error
        : !candidatesResult.ok
          ? candidatesResult.error
          : 'store error';
      const body: Failure = { success: false, error };
      return c.json(body, 502);
    }
    const media = mediaResult.value;
    if (media === null) {
      const body: Failure = { success: false, error: 'media not found' };
      return c.json(body, 404);
    }
    const items = rankSimilar(media, candidatesResult.value).map((item) => ({
      id: item.id,
      kind: item.kind,
      format: item.format,
      title: item.title,
      year: item.year,
      poster: item.poster,
      rating: item.rating,
      votes: item.votes,
      genres: item.genres,
      site: siteForKind(item.kind) as Site,
    }));
    return c.json({ success: true, data: { items } });
  });

  return app;
}
