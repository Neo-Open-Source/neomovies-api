import type { Hono } from 'hono';
import type { Feed, FeedCard } from '../../../core/domain';
import { type FeedFilter, filterFeed } from '../../../core/filters';
import type { Store } from '../../../core/ports';
import { fail, ok, storeFail } from '../respond';
import {
  BrowseQuery as BrowseQuerySchema,
  FacetsQuery,
  FEED_ALIASES,
  FeedParams,
  ListQuery,
  UpdatesQuery,
} from '../schemas';

type FeedResponse = {
  feed: Feed;
  page: number;
  limit: number;
  total: number;
  generatedAt: number;
  items: FeedCard[];
};

export function feedRoutes(app: Hono, store: Store): void {
  app.get('/api/v1/catalog/lists/:feed', async (c) => {
    const params = FeedParams.safeParse(c.req.param());
    const query = ListQuery.safeParse(c.req.query());
    if (!params.success || !query.success) {
      return fail(c, 'invalid feed, page or limit', 400);
    }
    const feed = FEED_ALIASES[params.data.feed];
    if (feed === undefined) return fail(c, 'unknown feed', 400);

    const site: FeedFilter = query.data.site;
    const source = await store.readFeed(feed, query.data.page, query.data.limit, site);
    if (!source.ok) return storeFail(c, source.error);

    const body: FeedResponse = {
      feed,
      page: query.data.page,
      limit: query.data.limit,
      total: source.value.total,
      generatedAt: source.value.generatedAt,
      items: filterFeed(source.value.items, site),
    };
    return ok(c, body);
  });

  app.get('/api/v1/catalog/browse', async (c) => {
    const query = BrowseQuerySchema.safeParse(c.req.query());
    if (!query.success) return fail(c, 'invalid browse query', 400);

    const data = query.data;
    const genres = data.genre
      .split(',')
      .map((value) => value.trim())
      .filter((value) => value !== '');
    const site: FeedFilter = data.site;
    const source = await store.readBrowse({
      sort: data.sort,
      page: data.page,
      limit: data.limit,
      site,
      kind: data.kind ?? undefined,
      yearFrom: data.yearFrom ?? undefined,
      yearTo: data.yearTo ?? undefined,
      genres: genres.length === 0 ? undefined : genres,
      format: data.format === '' ? undefined : data.format,
      ageRating: data.ageRating === '' ? undefined : data.ageRating,
      status: data.status === '' ? undefined : data.status,
    });
    if (!source.ok) return storeFail(c, source.error);

    const items = filterFeed(source.value.items, site);
    return ok(c, {
      page: data.page,
      limit: data.limit,
      total: source.value.total,
      hasMore: data.page * data.limit < source.value.total,
      items,
    });
  });

  app.get('/api/v1/catalog/updates', async (c) => {
    const query = UpdatesQuery.safeParse(c.req.query());
    if (!query.success) return fail(c, 'invalid updates query', 400);

    const result = await store.readUpdates(query.data.limit, query.data.site);
    if (!result.ok) return storeFail(c, result.error);

    return ok(c, { items: result.value, generatedAt: Date.now() });
  });

  app.get('/api/v1/catalog/facets', async (c) => {
    const query = FacetsQuery.safeParse(c.req.query());
    if (!query.success) return fail(c, 'invalid facets query', 400);

    const result = await store.readFacets(query.data.site);
    if (!result.ok) return storeFail(c, result.error);

    return ok(c, result.value);
  });
}
