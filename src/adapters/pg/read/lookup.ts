import type { FeedCard, MediaFormat, Site, UpdateItem } from '../../../core/domain';
import { attempt, ok, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { collect, FEED_COLUMNS, feedCardFromRow, mediaKind, num, proxyPair, text } from '../rows';

export function readVisibleIds(sql: Sql, limit: number): Promise<Result<number[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: "SELECT public_id FROM media WHERE visible = 1 AND library <> 'neodrama' ORDER BY id LIMIT ?",
      args: [limit],
    });
    return collect(result.rows, (row) => num(row.public_id));
  });
}

export function readPlayableIds(sql: Sql, limit: number): Promise<Result<number[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT id FROM media
            WHERE visible = 1 AND EXISTS (SELECT 1 FROM media_source s WHERE s.media_id = media.id)
            ORDER BY id LIMIT ?`,
      args: [limit],
    });
    return collect(result.rows, (row) => num(row.id));
  });
}

export function readUpdates(
  sql: Sql,
  limit: number,
  site: Site | 'all',
): Promise<Result<UpdateItem[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT m.public_id, m.kind, m.library, m.format, m.title, m.poster, m.poster_original,
                   s.provider, s.season, s.episode, s.added_at
            FROM media_source s
            JOIN media m ON m.id = s.media_id
            WHERE s.added_at > 0 AND m.visible = 1
              AND ${site === 'all' ? "m.library <> 'neodrama'" : 'm.library = ?'}
            ORDER BY s.added_at DESC LIMIT ?`,
      args: site === 'all' ? [limit * 5] : [site, limit * 5],
    });
    const byId = new Map<number, UpdateItem>();
    const items: UpdateItem[] = [];
    for (const row of result.rows) {
      const id = num(row.public_id);
      const title = text(row.title);
      const addedAt = num(row.added_at);
      const kind = mediaKind(row.kind);
      if (id === null || title === null || addedAt === null) continue;
      const library = text(row.library);
      if (library === 'neodrama') continue;
      if (site !== 'all' && library !== site) continue;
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
        ...proxyPair(row.poster, row.poster_original),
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
            WHERE me.provider=? AND me.external_id=? AND m.library<>'neodrama' LIMIT 1`,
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
    const items: FeedCard[] = [];
    if (ids.length > 0) {
      const names = ids.map((_, index) => `@id${index}`).join(',');
      const args: Record<string, string> = {};
      ids.forEach((id, index) => {
        args[`id${index}`] = String(id);
      });
      const result = await sql.execute({
        sql: `SELECT ${FEED_COLUMNS} FROM media m JOIN media_external me ON me.media_id=m.id
              WHERE me.provider=@provider AND me.external_id IN (${names}) AND m.poster IS NOT NULL AND m.visible=1 AND m.library<>'neodrama'`,
        args: { provider, ...args },
      });
      items.push(
        ...collect(result.rows, feedCardFromRow).flatMap((item) => (item === null ? [] : [item])),
      );
    }
    const byTitle = new Map<string, ReturnType<typeof feedCardFromRow>>();
    if (titles.length > 0) {
      const titleNames = titles.map((_, index) => `@title${index}`).join(',');
      const titleArgs: Record<string, string> = {};
      titles.forEach((title, index) => {
        titleArgs[`title${index}`] = title.toLowerCase();
      });
      const byTitleResult = await sql.execute({
        sql: `SELECT ${FEED_COLUMNS} FROM media m
              WHERE LOWER(m.title) IN (${titleNames}) AND m.poster IS NOT NULL AND m.visible=1 AND m.library<>'neodrama'`,
        args: titleArgs,
      });
      for (const item of collect(byTitleResult.rows, feedCardFromRow)) {
        if (item !== null) byTitle.set(item.title.toLowerCase(), item);
      }
    }
    const seen = new Set(items.map((item) => item.id));
    for (const item of byTitle.values()) {
      if (item === null || seen.has(item.id)) continue;
      items.push(item);
      seen.add(item.id);
    }
    return items;
  });
}
