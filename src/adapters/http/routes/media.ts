import type { Hono } from 'hono';
import { type Media, siteForKind } from '../../../core/domain';
import type { Store } from '../../../core/ports';
import { rankSimilar, similarQuery } from '../../../core/similar';
import { fail, ok, storeFail } from '../respond';
import { BatchQuery, IdParams } from '../schemas';

type MediaResponse = Omit<Media, 'key'>;

const parseIds = (value: string): number[] =>
  value
    .split(',')
    .map(Number)
    .filter((id) => Number.isInteger(id) && id > 0)
    .slice(0, 50);

const parseTitles = (value: string): string[] =>
  value
    .split('|')
    .map((title) => title.trim())
    .filter(Boolean)
    .slice(0, 50);

export function mediaRoutes(app: Hono, store: Store): void {
  app.get('/api/v1/catalog/media/:id', async (c) => {
    const params = IdParams.safeParse(c.req.param());
    if (!params.success) return fail(c, 'invalid media id', 400);

    const seasonParam = Number.parseInt(c.req.query('season') ?? '', 10);
    const season = Number.isInteger(seasonParam) && seasonParam > 0 ? seasonParam : 'auto';
    const episodeParam = Number.parseInt(c.req.query('episode') ?? '', 10);
    const episode = Number.isInteger(episodeParam) && episodeParam > 0 ? episodeParam : undefined;
    const withPlayers = c.req.query('players') !== '0';
    const result = await store.readMedia(params.data.id, {
      season,
      players: withPlayers,
      ...(episode === undefined ? {} : { episode }),
    });
    if (!result.ok) return storeFail(c, result.error);
    if (result.value === null) return fail(c, 'media not found', 404);

    const { key: _key, ...media } = result.value;
    return ok(c, media satisfies MediaResponse);
  });

  app.get('/api/v1/catalog/media/:id/detail', async (c) => {
    const params = IdParams.safeParse(c.req.param());
    if (!params.success) return fail(c, 'invalid media id', 400);

    const result = await store.readDetail(params.data.id);
    if (!result.ok) return storeFail(c, result.error);
    if (result.value === null) return fail(c, 'media not found', 404);

    return ok(c, result.value);
  });

  app.get('/api/v1/catalog/media/:id/episodes', async (c) => {
    const params = IdParams.safeParse(c.req.param());
    if (!params.success) return fail(c, 'invalid media id', 400);

    const seasonParam = Number.parseInt(c.req.query('season') ?? '', 10);
    const fromParam = Number.parseInt(c.req.query('from') ?? '', 10);
    const limitParam = Number.parseInt(c.req.query('limit') ?? '', 10);
    const result = await store.readEpisodePage(params.data.id, {
      season: Number.isInteger(seasonParam) && seasonParam > 0 ? seasonParam : null,
      ...(Number.isInteger(fromParam) && fromParam > 0 ? { from: fromParam } : {}),
      ...(Number.isInteger(limitParam) && limitParam > 0
        ? { limit: Math.min(limitParam, 100) }
        : {}),
    });
    if (!result.ok) return storeFail(c, result.error);
    if (result.value === null) return fail(c, 'media not found', 404);

    return ok(c, result.value);
  });

  app.get('/api/v1/catalog/media/:id/stills', async (c) => {
    const params = IdParams.safeParse(c.req.param());
    if (!params.success) return fail(c, 'invalid media id', 400);

    const seasonParam = Number.parseInt(c.req.query('season') ?? '', 10);
    const fromParam = Number.parseInt(c.req.query('from') ?? '', 10);
    const toParam = Number.parseInt(c.req.query('to') ?? '', 10);
    const ranged = Number.isInteger(fromParam) && Number.isInteger(toParam) && fromParam <= toParam;
    const result = await store.readEpisodeImages(params.data.id, {
      season: Number.isInteger(seasonParam) && seasonParam > 0 ? seasonParam : null,
      ...(ranged ? { from: fromParam, to: toParam } : {}),
    });
    if (!result.ok) return storeFail(c, result.error);
    return ok(c, { items: result.value });
  });

  app.get('/api/v1/catalog/external/batch', async (c) => {
    const query = BatchQuery.safeParse(c.req.query());
    if (!query.success) return fail(c, 'invalid batch query', 400);

    const result = await store.findMediaByExternalBatch(
      query.data.provider,
      parseIds(query.data.ids),
      parseTitles(query.data.titles),
    );
    if (!result.ok) return storeFail(c, result.error);

    return ok(c, { items: result.value });
  });

  app.get('/api/v1/catalog/external/:provider/:id', async (c) => {
    const provider = c.req.param('provider');
    const id = c.req.param('id');
    if (!provider || !id) return fail(c, 'invalid external id', 400);

    const result = await store.findMediaByExternal(provider, id);
    if (!result.ok) return storeFail(c, result.error);
    if (result.value === null) return fail(c, 'media not found', 404);

    return ok(c, result.value);
  });

  app.get('/api/v1/catalog/similar/:id', async (c) => {
    const params = IdParams.safeParse(c.req.param());
    if (!params.success) return fail(c, 'invalid media id', 400);

    const mediaResult = await store.readMedia(params.data.id, { players: false });
    if (!mediaResult.ok) return storeFail(c, mediaResult.error);

    const media = mediaResult.value;
    if (media === null) return fail(c, 'media not found', 404);

    const candidatesResult = await store.readSimilarCandidates(similarQuery(media));
    if (!candidatesResult.ok) return storeFail(c, candidatesResult.error);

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
      site: siteForKind(item.kind),
    }));
    return ok(c, { items });
  });
}
