import type { Feed, LocalizedText } from '../../../core/domain';
import { fail, ok, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { num } from '../rows';
import { apply, type Stmt } from './sql';

export async function replaceFeed(
  sql: Sql,
  feed: Feed,
  ids: readonly number[],
  at: number,
): Promise<Result<void>> {
  const statements: Stmt[] = [
    { sql: 'DELETE FROM media_feed WHERE feed=@feed', args: { feed } },
    { sql: 'DELETE FROM feed_meta WHERE feed=@feed', args: { feed } },
  ];
  ids.forEach((mediaId, index) => {
    statements.push({
      sql: 'INSERT INTO media_feed(feed, position, media_id, generated_at) VALUES(@feed, @position, @mediaId, @at)',
      args: { feed, position: index + 1, mediaId, at },
    });
  });
  statements.push({
    sql: 'INSERT INTO feed_meta(feed, total, generated_at) VALUES(@feed, @total, @at)',
    args: { feed, total: ids.length, at },
  });
  return apply(sql, statements);
}

export async function writeCollection(
  sql: Sql,
  key: string,
  titles: LocalizedText,
  descriptions: LocalizedText,
  mediaIds: readonly number[],
  at: number,
): Promise<Result<number>> {
  const upsert = await sql.execute({
    sql: `INSERT INTO collection
      (key, title_ru, title_uk, title_en, description_ru, description_uk, description_en, created_at, updated_at)
      VALUES(@key, @titleRu, @titleUk, @titleEn, @descriptionRu, @descriptionUk, @descriptionEn, @at, @at)
      ON CONFLICT(key) DO UPDATE SET
        title_ru=excluded.title_ru, title_uk=excluded.title_uk, title_en=excluded.title_en,
        description_ru=excluded.description_ru, description_uk=excluded.description_uk,
        description_en=excluded.description_en, updated_at=excluded.updated_at
      RETURNING id`,
    args: {
      key,
      titleRu: titles.ru,
      titleUk: titles.uk,
      titleEn: titles.en,
      descriptionRu: descriptions.ru,
      descriptionUk: descriptions.uk,
      descriptionEn: descriptions.en,
      at,
    },
  });
  const collectionId = num(upsert.rows[0]?.id);
  if (collectionId === null) return fail('collection upsert failed');

  const statements: Stmt[] = [
    {
      sql: 'DELETE FROM collection_entry WHERE collection_id=@collectionId',
      args: { collectionId },
    },
  ];
  mediaIds.forEach((mediaId, index) => {
    statements.push({
      sql: `INSERT INTO collection_entry(collection_id, media_id, position)
            SELECT @collectionId, @mediaId, @position
            WHERE EXISTS (SELECT 1 FROM media m WHERE m.public_id=@mediaId AND m.visible=1)`,
      args: { collectionId, mediaId, position: index + 1 },
    });
  });

  const saved = await apply(sql, statements);
  return saved.ok ? ok(collectionId) : fail(saved.error);
}

export async function writeState(
  sql: Sql,
  key: string,
  value: string,
  at: number,
): Promise<Result<void>> {
  return apply(sql, [
    {
      sql: `INSERT INTO ingest_state(key, value, updated_at) VALUES(@key, @value, @at)
        ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
      args: { key, value, at },
    },
  ]);
}
