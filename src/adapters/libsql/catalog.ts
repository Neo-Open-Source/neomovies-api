import type {
  CollectionDetailRecord,
  CollectionRecord,
  Facets,
  Feed,
  FeedCard,
  FeedInput,
  MediaFormat,
  MediaStatus,
  Signal,
  UpdateItem,
} from '../../core/domain';
import { type Site, siteForKind } from '../../core/domain';
import { attempt, ok, type Result } from '../../core/result';
import type { Sql } from './client';
import { genreList } from './codec';
import { collect, FEED_COLUMNS, feedCardFromRow, mediaKind, num, status, text } from './rows';

export function readFeedInputs(sql: Sql): Promise<Result<FeedInput[]>> {
  return attempt(async () => {
    const media = await sql.execute(
      `SELECT id, key, kind, year, release_date, rating, votes, status, created_at, last_player_at
       FROM media WHERE visible = 1`,
    );
    const signals = await sql.execute(
      'SELECT media_id, source, position, weight, captured_at FROM media_signal',
    );
    const byMedia = new Map<number, Signal[]>();
    for (const row of signals.rows) {
      const mediaId = num(row.media_id);
      const source = text(row.source);
      const position = num(row.position);
      const capturedAt = num(row.captured_at);
      if (mediaId === null || source === null || position === null || capturedAt === null) continue;
      const list = byMedia.get(mediaId) ?? [];
      list.push({ source, position, weight: num(row.weight) ?? 1, capturedAt });
      byMedia.set(mediaId, list);
    }
    return collect(media.rows, (row): FeedInput | null => {
      const id = num(row.id);
      const key = text(row.key);
      const createdAt = num(row.created_at);
      if (id === null || key === null || createdAt === null) return null;
      return {
        id,
        key,
        kind: mediaKind(row.kind),
        year: num(row.year),
        releaseDate: text(row.release_date),
        rating: num(row.rating),
        votes: num(row.votes),
        status: status(row.status),
        createdAt,
        lastPlayerAt: num(row.last_player_at),
        signals: byMedia.get(id) ?? [],
      };
    });
  });
}

export function readCollections(sql: Sql): Promise<Result<CollectionRecord[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT c.id, c.key, c.title_ru, c.title_uk, c.title_en,
                   c.description_ru, c.description_uk, c.description_en,
                   c.created_at, c.updated_at,
                   (SELECT COUNT(*) FROM collection_entry e WHERE e.collection_id=c.id) AS size,
                   (SELECT GROUP_CONCAT(poster) FROM (
                      SELECT m.poster AS poster FROM media m
                      JOIN collection_entry e ON e.media_id=m.public_id
                      WHERE e.collection_id=c.id ORDER BY e.position LIMIT 4
                   )) AS covers
            FROM collection c ORDER BY c.id`,
      args: [],
    });
    return collect(result.rows, (row): CollectionRecord | null => {
      const id = num(row.id);
      const key = text(row.key);
      const createdAt = num(row.created_at);
      if (id === null || key === null || createdAt === null) return null;
      return {
        id,
        key,
        titles: {
          ru: text(row.title_ru) ?? '',
          uk: text(row.title_uk) ?? '',
          en: text(row.title_en) ?? '',
        },
        descriptions: {
          ru: text(row.description_ru) ?? '',
          uk: text(row.description_uk) ?? '',
          en: text(row.description_en) ?? '',
        },
        covers: String(row.covers ?? '')
          .split(',')
          .filter((poster) => poster !== ''),
        size: num(row.size) ?? 0,
        createdAt,
        updatedAt: num(row.updated_at) ?? createdAt,
      };
    });
  });
}

export function readCollection(
  sql: Sql,
  key: string,
): Promise<Result<CollectionDetailRecord | null>> {
  return attempt(async () => {
    const list = await readCollections(sql);
    if (!list.ok) throw new Error(list.error);
    const record = list.value.find((item) => item.key === key);
    if (record === undefined) return null;
    const rows = await sql.execute({
      sql: `SELECT ${FEED_COLUMNS} FROM collection_entry e
            JOIN media m ON m.public_id=e.media_id
            WHERE e.collection_id=? ORDER BY e.position`,
      args: [record.id],
    });
    return { ...record, items: collect(rows.rows, feedCardFromRow) };
  });
}

export function readFacets(sql: Sql, site: Site | 'all'): Promise<Result<Facets>> {
  return attempt(async () => {
    const where =
      site === 'neowatch'
        ? "kind IN ('movie','tv')"
        : site === 'neoani'
          ? "kind NOT IN ('movie','tv')"
          : '1=1';
    const result = await sql.execute({
      sql: `SELECT age_rating, format, kind, status, genres, tags, countries FROM media WHERE visible=1 AND ${where}`,
      args: [],
    });
    const ageRatings = new Set<string>();
    const formats = new Set<MediaFormat>();
    const kinds = new Set<MediaStatus | string>();
    const statuses = new Set<MediaStatus>();
    const genres = new Set<string>();
    const countries = new Set<string>();
    const tags = new Set<string>();
    for (const row of result.rows) {
      const age = text(row.age_rating);
      if (age !== null && age !== '') ageRatings.add(age);
      const format = text(row.format);
      if (format !== null) formats.add(format as MediaFormat);
      const kind = text(row.kind);
      if (kind !== null) kinds.add(kind);
      statuses.add(status(row.status));
      for (const genre of genreList(text(row.genres))) genres.add(genre);
      for (const country of genreList(text(row.countries))) countries.add(country);
      for (const tag of genreList(text(row.tags))) tags.add(tag);
    }
    return {
      ageRatings: [...ageRatings].sort(),
      formats: [...formats].sort(),
      kinds: [...kinds].sort() as Facets['kinds'],
      statuses: [...statuses].sort() as Facets['statuses'],
      genres: [...genres].sort(),
      tags: [...tags].sort(),
      countries: [...countries].sort(),
    };
  });
}

export function readUpdates(
  sql: Sql,
  limit: number,
  site: Site | 'all',
): Promise<Result<UpdateItem[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT m.public_id, m.kind, m.format, m.title, m.poster, m.poster_original,
                   s.provider, s.season, s.episode, s.added_at
            FROM media_source s JOIN media m ON m.id = s.media_id
            WHERE m.visible = 1 AND s.added_at > 0
            ORDER BY s.added_at DESC LIMIT ?`,
      args: [limit * 5],
    });
    const byId = new Map<number, UpdateItem>();
    const items: UpdateItem[] = [];
    for (const row of result.rows) {
      const id = num(row.public_id);
      const title = text(row.title);
      const addedAt = num(row.added_at);
      const kind = mediaKind(row.kind);
      if (id === null || title === null || addedAt === null) continue;
      if (site !== 'all' && siteForKind(kind) !== site) continue;
      const existing = byId.get(id);
      if (existing !== undefined) {
        if (existing.episode === null && num(row.episode) !== null) {
          existing.season = num(row.season);
          existing.episode = num(row.episode);
        }
        continue;
      }
      const item: UpdateItem = {
        id,
        kind,
        format: text(row.format) as MediaFormat | null,
        title,
        poster: text(row.poster),
        posterOriginal: text(row.poster_original),
        season: num(row.season),
        episode: num(row.episode),
        provider: text(row.provider) ?? '',
        addedAt,
      };
      byId.set(id, item);
      items.push(item);
      if (items.length >= limit) break;
    }
    return items;
  });
}

export function findMediaByExternal(
  sql: Sql,
  provider: string,
  id: string,
): Promise<Result<FeedCard | null>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT ${FEED_COLUMNS} FROM media m JOIN media_external me ON me.media_id=m.id
            WHERE me.provider=? AND me.external_id=? LIMIT 1`,
      args: [provider, id],
    });
    const row = result.rows[0];
    return row === undefined ? null : feedCardFromRow(row);
  });
}

export function findMediaByExternalBatch(
  sql: Sql,
  provider: string,
  ids: readonly number[],
  titles: readonly string[],
): Promise<Result<FeedCard[]>> {
  if (ids.length === 0 && titles.length === 0) return Promise.resolve(ok([]));
  return attempt(async () => {
    const names = ids.map((_, index) => `@id${index}`).join(',');
    const args: Record<string, number> = {};
    ids.forEach((id, index) => {
      args[`id${index}`] = id;
    });
    const result = await sql.execute({
      sql: `SELECT ${FEED_COLUMNS} FROM media m JOIN media_external me ON me.media_id=m.id
            WHERE me.provider=@provider AND CAST(me.external_id AS INTEGER) IN (${names}) AND m.poster IS NOT NULL`,
      args: { provider, ...args },
    });
    const byTitle = new Map<string, ReturnType<typeof feedCardFromRow>>();
    if (titles.length > 0) {
      const titleNames = titles.map((_, index) => `@title${index}`).join(',');
      const titleArgs: Record<string, string> = {};
      titles.forEach((title, index) => {
        titleArgs[`title${index}`] = title.toLowerCase();
      });
      const byTitleResult = await sql.execute({
        sql: `SELECT ${FEED_COLUMNS} FROM media m
              WHERE LOWER(m.title) IN (${titleNames}) AND m.poster IS NOT NULL`,
        args: titleArgs,
      });
      for (const item of collect(byTitleResult.rows, feedCardFromRow)) {
        if (item !== null) byTitle.set(item.title.toLowerCase(), item);
      }
    }
    const items = collect(result.rows, feedCardFromRow);
    const seen = new Set(items.map((item) => item.id));
    for (const item of byTitle.values()) {
      if (item === null || seen.has(item.id)) continue;
      items.push(item);
      seen.add(item.id);
    }
    return items;
  });
}

export function readFeed(
  sql: Sql,
  feed: Feed,
  page: number,
  limit: number,
): Promise<Result<{ items: FeedCard[]; total: number; generatedAt: number }>> {
  return attempt(async () => {
    const meta = await sql.execute({
      sql: 'SELECT total, generated_at FROM feed_meta WHERE feed=?',
      args: [feed],
    });
    const metaRow = meta.rows[0];
    const rows = await sql.execute({
      sql: `SELECT ${FEED_COLUMNS} FROM media_feed f JOIN media m ON m.id = f.media_id
            WHERE f.feed = ? ORDER BY f.position LIMIT ? OFFSET ?`,
      args: [feed, limit, (page - 1) * limit],
    });
    return {
      items: collect(rows.rows, feedCardFromRow),
      total: num(metaRow?.total) ?? 0,
      generatedAt: num(metaRow?.generated_at) ?? 0,
    };
  });
}
