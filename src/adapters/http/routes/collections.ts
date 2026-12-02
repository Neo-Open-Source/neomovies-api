import type { Hono } from 'hono';
import type { Store } from '../../../core/ports';
import type { createYaniCollections } from '../../yani/collections';
import { fail, ok, storeFail } from '../respond';
import { CollectionsQuery, IdParams } from '../schemas';

type Collections = ReturnType<typeof createYaniCollections>;

const CJK = /[\u3400-\u9fff\u3040-\u30ff]/;

const withStats = {
  likes: 0,
  dislikes: 0,
  views: 0,
  adult: false,
  maxAge: 0,
};

export function collectionRoutes(
  app: Hono,
  store: Store,
  collections: Collections | undefined,
): void {
  app.get('/api/v1/catalog/collections/movies', async (c) => {
    const result = await store.readCollections();
    if (!result.ok) return storeFail(c, result.error);

    return ok(c, {
      items: result.value.map((item) => ({ ...item, title: item.titles.ru, ...withStats })),
    });
  });

  app.get('/api/v1/catalog/collections/movies/:key', async (c) => {
    const result = await store.readCollection(c.req.param('key'));
    if (!result.ok) return storeFail(c, result.error);
    if (result.value === null) return fail(c, 'collection not found', 404);

    const items = result.value.items;
    return ok(c, {
      collection: { ...result.value, title: result.value.titles.ru, ...withStats },
      items,
      entries: items,
    });
  });

  app.get('/api/v1/catalog/collections', async (c) => {
    if (collections === undefined) return fail(c, 'collections unavailable', 503);

    const query = CollectionsQuery.safeParse(c.req.query());
    if (!query.success) return fail(c, 'invalid collections query', 400);

    const { limit, offset, safe } = query.data;
    const result = await collections.list(limit * 4, offset);
    if (!result.ok) return storeFail(c, result.error);

    const items = safe
      ? result.value
          .filter(
            (item) => !item.adult && !CJK.test(item.title) && item.size >= 10 && item.likes >= 5,
          )
          .slice(0, limit)
      : result.value;

    return ok(c, { items, nextOffset: items.length === limit ? offset + limit : null });
  });

  app.get('/api/v1/catalog/collections/:id', async (c) => {
    const params = IdParams.safeParse(c.req.param());
    if (!params.success || collections === undefined) return fail(c, 'invalid collection id', 400);

    const detailResult = await collections.detail(params.data.id);
    if (!detailResult.ok) return storeFail(c, detailResult.error);

    const detail = detailResult.value;
    if (detail === null) return fail(c, 'collection not found', 404);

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
      return card === undefined ? [] : [card];
    });

    return ok(c, { collection: { ...detail, entries }, items, entries });
  });
}
