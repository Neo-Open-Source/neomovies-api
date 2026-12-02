import type { FeedCard, MediaFormat, UpdateItem } from '../../../core/domain';
import { type Site, siteForKind } from '../../../core/domain';
import { attempt, ok, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { collect, FEED_COLUMNS, feedCardFromRow, mediaKind, num, text } from '../rows';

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
