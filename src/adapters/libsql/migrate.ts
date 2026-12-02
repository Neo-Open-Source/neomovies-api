import { publicId } from '../../core/public-id';
import { attempt, type Result } from '../../core/result';
import type { Sql } from './client';
import { num } from './rows';
import { SCHEMA } from './schema';

const COLUMNS = [
  { table: 'media', name: 'age_rating', type: 'TEXT' },
  { table: 'media', name: 'countries', type: "TEXT DEFAULT '[]'" },
  { table: 'media', name: 'tags', type: "TEXT DEFAULT '[]'" },
  { table: 'media', name: 'last_episode', type: 'INTEGER' },
  { table: 'media', name: 'first_episode', type: 'INTEGER' },
  { table: 'media', name: 'banner', type: 'TEXT' },
  { table: 'media', name: 'franchise_key', type: 'TEXT' },
  { table: 'media', name: 'next_episode_at', type: 'INTEGER' },
  { table: 'media', name: 'next_episode', type: 'INTEGER' },
  { table: 'media', name: 'title_en', type: 'TEXT' },
  { table: 'media', name: 'title_uk', type: 'TEXT' },
  { table: 'media', name: 'poster_original', type: 'TEXT' },
  { table: 'media', name: 'banner_original', type: 'TEXT' },
  { table: 'media', name: 'public_id', type: 'INTEGER' },
  { table: 'media_character', name: 'va_image', type: 'TEXT' },
  { table: 'media_character', name: 'image_original', type: 'TEXT' },
  { table: 'media_character', name: 'va_image_original', type: 'TEXT' },
  { table: 'franchise_entry', name: 'poster', type: 'TEXT' },
  { table: 'franchise_entry', name: 'poster_original', type: 'TEXT' },
  { table: 'franchise_entry', name: 'relation', type: 'TEXT' },
] as const;

export function migrate(sql: Sql): Promise<Result<void>> {
  return attempt(async () => {
    await sql.batch(SCHEMA.map((statement) => ({ sql: statement })));
    const imageColumns = await sql.execute({
      sql: 'PRAGMA table_info(media_episode_image)',
      args: [],
    });
    if (!imageColumns.rows.some((row) => row.name === 'season')) {
      await sql.batch([
        {
          sql: `CREATE TABLE media_episode_image_v2 (
            media_id INTEGER NOT NULL,
            season INTEGER NOT NULL DEFAULT 0,
            episode INTEGER NOT NULL,
            url TEXT NOT NULL,
            url_original TEXT NOT NULL,
            PRIMARY KEY (media_id, season, episode)
          )`,
        },
        {
          sql: `INSERT INTO media_episode_image_v2 (media_id, season, episode, url, url_original)
                SELECT media_id, 0, episode, url, url_original FROM media_episode_image`,
        },
        { sql: 'DROP TABLE media_episode_image' },
        { sql: 'ALTER TABLE media_episode_image_v2 RENAME TO media_episode_image' },
      ]);
    }
    for (const column of COLUMNS) {
      const info = await sql.execute({ sql: `PRAGMA table_info(${column.table})`, args: [] });
      if (info.rows.some((row) => row.name === column.name)) continue;
      await sql.execute({
        sql: `ALTER TABLE ${column.table} ADD COLUMN ${column.name} ${column.type}`,
        args: [],
      });
    }
    const existing = await sql.execute({
      sql: 'SELECT public_id FROM media WHERE public_id IS NOT NULL',
      args: [],
    });
    const taken = new Set(
      existing.rows.map((row) => num(row.public_id)).filter((id): id is number => id !== null),
    );
    const missing = await sql.execute({
      sql: 'SELECT id FROM media WHERE public_id IS NULL',
      args: [],
    });
    const statements = missing.rows.flatMap((row) => {
      const id = num(row.id);
      if (id === null) return [];
      return [{ sql: 'UPDATE media SET public_id=? WHERE id=?', args: [publicId(taken), id] }];
    });
    if (statements.length > 0) await sql.batch(statements);
    return undefined;
  });
}
