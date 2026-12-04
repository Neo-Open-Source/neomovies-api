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
  { table: 'media', name: 'last_season', type: 'INTEGER' },
  { table: 'media', name: 'last_season_episode', type: 'INTEGER' },
  { table: 'media', name: 'added_from', type: 'INTEGER' },
  { table: 'media', name: 'added_to', type: 'INTEGER' },
  { table: 'media', name: 'banner', type: 'TEXT' },
  { table: 'media', name: 'franchise_key', type: 'TEXT' },
  { table: 'media', name: 'next_episode_at', type: 'INTEGER' },
  { table: 'media', name: 'next_episode', type: 'INTEGER' },
  { table: 'media', name: 'next_episode_finale', type: 'INTEGER NOT NULL DEFAULT 0' },
  { table: 'media', name: 'total_seasons', type: 'INTEGER' },
  { table: 'media', name: 'total_episodes', type: 'INTEGER' },
  { table: 'media', name: 'title_en', type: 'TEXT' },
  { table: 'media', name: 'title_uk', type: 'TEXT' },
  { table: 'media', name: 'poster_original', type: 'TEXT' },
  { table: 'media', name: 'banner_original', type: 'TEXT' },
  { table: 'media', name: 'public_id', type: 'INTEGER' },
  { table: 'media', name: 'library', type: "TEXT NOT NULL DEFAULT 'neowatch'" },
  { table: 'media', name: 'misses', type: 'INTEGER NOT NULL DEFAULT 0' },
  { table: 'media', name: 'retry_at', type: 'INTEGER' },
  { table: 'media', name: 'dead', type: 'INTEGER NOT NULL DEFAULT 0' },
  { table: 'media_character', name: 'va_image', type: 'TEXT' },
  { table: 'media_character', name: 'image_original', type: 'TEXT' },
  { table: 'media_character', name: 'va_image_original', type: 'TEXT' },
  { table: 'franchise_entry', name: 'poster', type: 'TEXT' },
  { table: 'franchise_entry', name: 'poster_original', type: 'TEXT' },
  { table: 'franchise_entry', name: 'relation', type: 'TEXT' },
  { table: 'provider_item', name: 'attempts', type: 'INTEGER NOT NULL DEFAULT 0' },
  { table: 'provider_item', name: 'retry_at', type: 'INTEGER' },
  { table: 'provider_item', name: 'poster', type: 'TEXT' },
  { table: 'provider_item', name: 'poster_checked_at', type: 'INTEGER' },
  { table: 'provider_item', name: 'description', type: 'TEXT' },
  { table: 'provider_item', name: 'genres', type: "TEXT NOT NULL DEFAULT '[]'" },
  { table: 'provider_item', name: 'rating', type: 'REAL' },
  { table: 'provider_item', name: 'age_rating', type: 'TEXT' },
  { table: 'provider_item', name: 'runtime', type: 'INTEGER' },
  { table: 'provider_item', name: 'release_date', type: 'TEXT' },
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
    const added: string[] = [];
    for (const column of COLUMNS) {
      const info = await sql.execute({ sql: `PRAGMA table_info(${column.table})`, args: [] });
      if (info.rows.some((row) => row.name === column.name)) continue;
      await sql.execute({
        sql: `ALTER TABLE ${column.table} ADD COLUMN ${column.name} ${column.type}`,
        args: [],
      });
      added.push(column.name);
    }
    if (added.includes('added_from')) {
      const latest = `(SELECT MAX(a.added_at) FROM media_source a
        WHERE a.media_id=media.id AND a.episode>0 AND a.added_at>0)`;
      await sql.execute({
        sql: `UPDATE media SET
          added_from=(SELECT MIN(s.episode) FROM media_source s
            WHERE s.media_id=media.id AND s.episode>0 AND s.added_at=${latest}),
          added_to=(SELECT MAX(s.episode) FROM media_source s
            WHERE s.media_id=media.id AND s.episode>0 AND s.added_at=${latest})`,
        args: [],
      });
    }
    if (added.includes('last_season')) {
      await sql.execute({
        sql: `UPDATE media SET last_season=(SELECT MAX(s.season) FROM media_source s
          WHERE s.media_id=media.id AND s.season>0 AND s.episode>0)`,
        args: [],
      });
    }
    if (added.includes('last_season_episode')) {
      await sql.execute({
        sql: `UPDATE media SET last_season_episode=(SELECT MAX(s.episode) FROM media_source s
          WHERE s.media_id=media.id AND s.season=media.last_season AND s.episode>0)
          WHERE media.last_season IS NOT NULL`,
        args: [],
      });
    }
    await sql.batch([
      {
        sql: "UPDATE media SET library='neoani' WHERE kind='anime' AND library<>'neoani'",
        args: [],
      },
      {
        sql: "UPDATE media SET library='neodrama' WHERE kind='dorama' AND library<>'neodrama'",
        args: [],
      },
      {
        sql: `UPDATE media SET library='neodrama' WHERE kind='tv' AND library='neowatch'
              AND (countries LIKE '%Корея%' OR countries LIKE '%Китай%' OR countries LIKE '%Тайвань%'
                OR countries LIKE '%Гонконг%' OR countries LIKE '%Япония%' OR countries LIKE '%Таиланд%'
                OR countries LIKE '%Турция%' OR countries LIKE '%Индия%' OR countries LIKE '%Индонезия%'
                OR countries LIKE '%Вьетнам%')`,
        args: [],
      },
    ]);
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
