import type { Hono } from 'hono';
import type { SearchHit } from '../../../core/domain';
import type { SearchEngine } from '../../../core/ports';
import { fail, ok, storeFail } from '../respond';
import { SearchQuery } from '../schemas';

type SearchResponse = {
  q: string;
  page: number;
  limit: number;
  total: number;
  items: SearchHit[];
};

const list = (value: string): string[] =>
  value
    .split(',')
    .map((item) => item.trim())
    .filter((item) => item !== '');

export function searchRoutes(app: Hono, searcher: SearchEngine | undefined): void {
  app.get('/api/v1/catalog/search', async (c) => {
    if (searcher === undefined) return fail(c, 'search is not configured', 503);

    const query = SearchQuery.safeParse(c.req.query());
    if (!query.success) return fail(c, 'invalid search query', 400);

    const data = query.data;
    const result = await searcher.search({
      q: data.q,
      page: data.page,
      limit: data.limit,
      yearFrom: data.yearFrom ?? null,
      yearTo: data.yearTo ?? null,
      genres: list(data.genres),
      kind: data.kind ?? null,
      site: data.site,
      tags: list(data.tags),
      countries: list(data.countries),
      ageRatings: data.ageRating.split(',').filter((item) => item !== ''),
      statuses: list(data.status),
      formats: list(data.format),
    });
    if (!result.ok) return storeFail(c, result.error);

    const body: SearchResponse = {
      q: data.q,
      page: data.page,
      limit: data.limit,
      total: result.value.total,
      items: result.value.items,
    };
    return ok(c, body);
  });
}
