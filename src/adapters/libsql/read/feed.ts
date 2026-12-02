import type { Feed, FeedCard, FeedInput, Signal } from '../../../core/domain';
import type { FeedFilter } from '../../../core/filters';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { collect, FEED_COLUMNS, feedCardFromRow, mediaKind, num, status, text } from '../rows';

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
    const filter =
      site === 'neoani'
        ? " AND m.kind IN ('anime','dorama')"
        : site === 'neowatch'
          ? " AND m.kind IN ('movie','tv')"
          : '';
    const where = `f.feed = ?${filter}`;
    const rows = await sql.execute({
      sql: `SELECT ${FEED_COLUMNS} FROM media_feed f JOIN media m ON m.id = f.media_id
            WHERE ${where} ORDER BY f.position LIMIT ? OFFSET ?`,
      args: [feed, limit, (page - 1) * limit],
    });
    const counted =
      filter === ''
        ? metaRow?.total
        : (
            await sql.execute({
              sql: `SELECT COUNT(*) AS n FROM media_feed f JOIN media m ON m.id = f.media_id WHERE ${where}`,
              args: [feed],
            })
          ).rows[0]?.n;
    return {
      items: collect(rows.rows, feedCardFromRow),
      total: num(counted) ?? 0,
      generatedAt: num(metaRow?.generated_at) ?? 0,
    };
  });
}
