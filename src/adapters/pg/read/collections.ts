import type { CollectionDetailRecord, CollectionRecord } from '../../../core/domain';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { collect, FEED_COLUMNS, feedCardFromRow, num, proxyUrl, text } from '../rows';

export function readCollections(sql: Sql): Promise<Result<CollectionRecord[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT c.id, c.key, c.title_ru, c.title_uk, c.title_en,
                   c.description_ru, c.description_uk, c.description_en,
                   c.created_at, c.updated_at,
                   (SELECT COUNT(*) FROM collection_entry e
                      JOIN media m ON m.public_id=e.media_id AND m.visible=1
                      WHERE e.collection_id=c.id) AS size,
                   (SELECT string_agg(poster, ',') FROM (
                      SELECT m.poster AS poster FROM media m
                      JOIN collection_entry e ON e.media_id=m.public_id
                      WHERE e.collection_id=c.id AND m.visible=1 ORDER BY e.position LIMIT 4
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
          .filter((poster) => poster !== '')
          .map((poster) => proxyUrl(poster) ?? poster),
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
            WHERE e.collection_id=? AND m.visible=1 ORDER BY e.position`,
      args: [record.id],
    });
    return { ...record, items: collect(rows.rows, feedCardFromRow) };
  });
}
