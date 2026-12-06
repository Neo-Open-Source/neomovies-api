import type { Feed, FeedCard, FeedInput, Signal } from '../../../core/domain';
import type { BrowseQuery, FeedFilter } from '../../../core/filters';
import { CARTOON_GENRES, NON_JAPANESE_GENRES } from '../../../core/filters';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import {
  BROWSE_COLUMNS,
  collect,
  FEED_COLUMNS,
  feedCardFromRow,
  mediaKind,
  num,
  status,
  text,
} from '../rows';

const NO_CARTOON = `NOT (m.library = 'neowatch' AND (${CARTOON_GENRES.map(
  (genre) => `m.genres LIKE '%${genre}%'`,
).join(' OR ')}))`;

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
export function readFeed(
  sql: Sql,
  feed: Feed,
  page: number,
  limit: number,
  site: FeedFilter = 'all',
): Promise<Result<{ items: FeedCard[]; total: number; generatedAt: number }>> {
  return attempt(async () => {
    const meta = await sql.execute({
      sql: 'SELECT total, generated_at FROM feed_meta WHERE feed=?',
      args: [feed],
    });
    const metaRow = meta.rows[0];
    const filter = site === 'all' ? " AND m.library <> 'neodrama'" : ' AND m.library = ?';
    const where = `f.feed = ?${filter} AND ${NO_CARTOON}`;
    const rows = await sql.execute({
      sql: `SELECT ${FEED_COLUMNS} FROM media_feed f JOIN media m ON m.id = f.media_id
            WHERE ${where} ORDER BY f.position LIMIT ? OFFSET ?`,
      args:
        site === 'all'
          ? [feed, limit, (page - 1) * limit]
          : [feed, site, limit, (page - 1) * limit],
    });
    const counted = (
      await sql.execute({
        sql: `SELECT COUNT(*) AS n FROM media_feed f JOIN media m ON m.id = f.media_id WHERE ${where}`,
        args: site === 'all' ? [feed] : [feed, site],
      })
    ).rows[0]?.n;
    return {
      items: collect(rows.rows, feedCardFromRow),
      total: num(counted) ?? 0,
      generatedAt: num(metaRow?.generated_at) ?? 0,
    };
  });
}

export function readBrowse(
  sql: Sql,
  query: BrowseQuery,
): Promise<Result<{ items: FeedCard[]; total: number }>> {
  return attempt(async () => {
    const where: string[] = ['m.visible=1', NO_CARTOON];
    const args: (string | number)[] = [];
    const ranked = query.sort === 'fresh' ? null : query.sort;
    if (query.site === 'all') {
      where.push("m.library<>'neodrama'");
    } else {
      where.push('m.library=?');
      args.push(query.site);
    }
    if (query.site === 'neoani') {
      for (const genre of NON_JAPANESE_GENRES) {
        where.push("COALESCE(m.genres,'') NOT LIKE ?");
        args.push(`%${genre}%`);
      }
    }
    if (query.kind !== undefined) {
      where.push('m.kind=?');
      args.push(query.kind);
    }
    if (query.yearFrom !== undefined) {
      where.push('m.year>=?');
      args.push(query.yearFrom);
    }
    if (query.yearTo !== undefined) {
      where.push('m.year<=?');
      args.push(query.yearTo);
    }
    if (query.format !== undefined) {
      where.push('m.format=?');
      args.push(query.format);
    }
    if (query.ageRating !== undefined) {
      where.push('m.age_rating=?');
      args.push(query.ageRating);
    }
    if (query.status !== undefined) {
      where.push('m.status=?');
      args.push(query.status);
    }
    if (query.sort === 'top250') {
      where.push("m.votes >= CASE m.library WHEN 'neoani' THEN 1000 ELSE 50 END");
    }
    if (query.genres !== undefined && query.genres.length > 0) {
      where.push(`(${query.genres.map(() => 'm.genres LIKE ?').join(' OR ')})`);
      for (const genre of query.genres) args.push(`%"${genre}"%`);
    }

    const order =
      query.sort === 'fresh'
        ? 'm.last_player_at DESC NULLS LAST, m.id DESC'
        : query.sort === 'top250'
          ? 'r.position ASC NULLS LAST, m.rating DESC NULLS LAST, m.votes DESC NULLS LAST, m.id DESC'
          : 'r.position ASC NULLS LAST, m.votes DESC NULLS LAST, m.rating DESC NULLS LAST, m.last_player_at DESC NULLS LAST, m.id DESC';
    const clause = where.join(' AND ');
    const join =
      ranked === null
        ? ''
        : ` LEFT JOIN (SELECT media_id, MIN(position) AS position FROM media_feed
             WHERE feed = ? GROUP BY media_id) r ON r.media_id = m.id`;

    const rows = await sql.execute({
      sql: `SELECT ${BROWSE_COLUMNS} FROM media m${join} WHERE ${clause}
            ORDER BY ${order} LIMIT ? OFFSET ?`,
      args:
        ranked === null
          ? [...args, query.limit, (query.page - 1) * query.limit]
          : [ranked, ...args, query.limit, (query.page - 1) * query.limit],
    });
    const counted = await sql.execute({
      sql: `SELECT COUNT(*) AS n FROM media m WHERE ${clause}`,
      args,
    });
    return {
      items: collect(rows.rows, feedCardFromRow),
      total: num(counted.rows[0]?.n) ?? 0,
    };
  });
}
