import type { Player, PosterTarget, ProviderItem } from '../../../core/domain';
import { errorMessage, fail, ok, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { apply, chunks, type Stmt } from './sql';
import { imagePair } from './statements';

const UPSERT = `INSERT INTO provider_item
  (provider, provider_id, kp, imdb, tmdb, title, original_title, year, country, is_series,
   poster, description, genres, rating, age_rating, runtime, release_date, players, added_at, updated_at)
  VALUES (@provider, @providerId, @kp, @imdb, @tmdb, @title, @originalTitle, @year, @country, @isSeries,
          @poster, @description, @genres, @rating, @ageRating, @runtime, @releaseDate, @players, @addedAt, @updatedAt)
  ON CONFLICT(provider, provider_id) DO UPDATE SET
    kp=excluded.kp, imdb=excluded.imdb, tmdb=excluded.tmdb, title=excluded.title,
    original_title=excluded.original_title, year=excluded.year, country=excluded.country,
    is_series=excluded.is_series, poster=COALESCE(excluded.poster, provider_item.poster),
    description=COALESCE(excluded.description, provider_item.description),
    genres=CASE WHEN excluded.genres<>'[]' THEN excluded.genres ELSE provider_item.genres END,
    rating=COALESCE(excluded.rating, provider_item.rating),
    age_rating=COALESCE(excluded.age_rating, provider_item.age_rating),
    runtime=COALESCE(excluded.runtime, provider_item.runtime),
    release_date=COALESCE(excluded.release_date, provider_item.release_date),
    players=excluded.players, added_at=excluded.added_at, updated_at=excluded.updated_at`;

export async function upsertProviderItems(
  sql: Sql,
  provider: string,
  items: readonly ProviderItem[],
  now: number,
): Promise<Result<number>> {
  if (items.length === 0) return ok(0);
  try {
    for (const chunk of chunks(items, 200)) {
      await sql.batch(
        chunk.map((item) => ({
          sql: UPSERT,
          args: {
            provider,
            providerId: item.providerId,
            kp: item.kp,
            imdb: item.imdb,
            tmdb: item.tmdb,
            title: item.title,
            originalTitle: item.originalTitle,
            year: item.year,
            country: item.country,
            isSeries: item.isSeries ? 1 : 0,
            poster: item.poster,
            description: item.description,
            genres: JSON.stringify(item.genres),
            rating: item.rating,
            ageRating: item.ageRating,
            runtime: item.runtime,
            releaseDate: item.releaseDate,
            players: JSON.stringify(item.players),
            addedAt: item.addedAt,
            updatedAt: now,
          },
        })),
      );
    }
    return ok(items.length);
  } catch (error) {
    return fail(errorMessage(error));
  }
}

export async function markProviderMatched(
  sql: Sql,
  provider: string,
  ids: readonly string[],
  at: number,
): Promise<Result<void>> {
  try {
    for (const chunk of chunks(ids, 400)) {
      await sql.execute({
        sql: `UPDATE provider_item SET matched_at=?, attempts=attempts+1, retry_at=NULL
              WHERE provider=? AND provider_id IN (${chunk.map(() => '?').join(',')})`,
        args: [at, provider, ...chunk],
      });
    }
    return ok(undefined);
  } catch (error) {
    return fail(errorMessage(error));
  }
}

export async function markProviderMissed(
  sql: Sql,
  provider: string,
  ids: readonly string[],
  at: number,
): Promise<Result<void>> {
  try {
    for (const chunk of chunks(ids, 400)) {
      await sql.execute({
        sql: `UPDATE provider_item SET
                attempts=attempts+1,
                retry_at=? + CASE attempts WHEN 0 THEN 86400000 WHEN 1 THEN 259200000 ELSE 2592000000 END
              WHERE provider=? AND provider_id IN (${chunk.map(() => '?').join(',')})`,
        args: [at, provider, ...chunk],
      });
    }
    return ok(undefined);
  } catch (error) {
    return fail(errorMessage(error));
  }
}

export async function markVisible(sql: Sql, keys: readonly string[]): Promise<Result<number>> {
  let changed = 0;
  try {
    for (const chunk of chunks(keys, 400)) {
      const result = await sql.execute({
        sql: `UPDATE media SET visible=1, dead=0, misses=0, retry_at=NULL
              WHERE key IN (${chunk.map(() => '?').join(',')})
                AND poster IS NOT NULL
                AND EXISTS (SELECT 1 FROM media_source s WHERE s.media_id=media.id)`,
        args: [...chunk],
      });
      changed += result.rowsAffected;
    }
    return ok(changed);
  } catch (error) {
    return fail(errorMessage(error));
  }
}

export async function pruneDead(sql: Sql, before: number): Promise<Result<number>> {
  try {
    const counted = await sql.execute({
      sql: 'SELECT COUNT(*) AS n FROM media WHERE dead=1 AND updated_at<?',
      args: [before],
    });
    const count = Number(counted.rows[0]?.n ?? 0);
    const ids = 'SELECT id FROM media WHERE dead=1 AND updated_at<?';
    await sql.batch([
      { sql: `DELETE FROM media_source WHERE media_id IN (${ids})`, args: [before] },
      { sql: `DELETE FROM media_character WHERE media_id IN (${ids})`, args: [before] },
      { sql: `DELETE FROM media_episode_image WHERE media_id IN (${ids})`, args: [before] },
      { sql: `DELETE FROM media_rating WHERE media_id IN (${ids})`, args: [before] },
      { sql: `DELETE FROM media_signal WHERE media_id IN (${ids})`, args: [before] },
      { sql: `DELETE FROM media_feed WHERE media_id IN (${ids})`, args: [before] },
      { sql: `DELETE FROM media_external WHERE media_id IN (${ids})`, args: [before] },
      { sql: `DELETE FROM collection_entry WHERE media_id IN (${ids})`, args: [before] },
      { sql: `DELETE FROM franchise_entry WHERE media_id IN (${ids})`, args: [before] },
      { sql: `DELETE FROM media WHERE id IN (${ids})`, args: [before] },
    ]);
    return ok(count);
  } catch (error) {
    return fail(errorMessage(error));
  }
}

export function parsePlayers(raw: string | null): Player[] {
  if (raw === null || raw === '') return [];
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(
      (item): item is Player =>
        typeof item === 'object' &&
        item !== null &&
        typeof (item as Player).url === 'string' &&
        typeof (item as Player).translation === 'string',
    );
  } catch {
    return [];
  }
}

const POSTER_ITEM = `UPDATE provider_item SET
    poster=CASE WHEN poster IS NULL THEN @poster ELSE poster END,
    poster_checked_at=CASE WHEN @checked=1 THEN @now ELSE poster_checked_at END,
    updated_at=@now
  WHERE provider='Alloha' AND provider_id=@providerId AND poster_checked_at IS NULL`;

const POSTER_MEDIA_KP = `UPDATE media SET poster=@poster, poster_original=@posterOriginal, updated_at=@now
  WHERE poster IS NULL AND id IN (
    SELECT media_id FROM media_external WHERE provider='kp' AND external_id=@externalId
  )`;

const POSTER_MEDIA_TMDB = `UPDATE media SET poster=@poster, poster_original=@posterOriginal, updated_at=@now
  WHERE poster IS NULL AND id IN (
    SELECT media_id FROM media_external WHERE provider='tmdb' AND external_id=@externalId
  )`;

export async function writePosters(
  sql: Sql,
  items: readonly { target: PosterTarget; poster: string | null; checked: boolean }[],
  now: number,
): Promise<Result<number>> {
  const statements: Stmt[] = [];
  for (const { target, poster, checked } of items) {
    const pair = imagePair(poster);
    statements.push({
      sql: POSTER_ITEM,
      args: {
        providerId: target.providerId,
        poster: pair.url,
        checked: checked ? 1 : 0,
        now,
      },
    });
    if (pair.url === null) continue;
    const args = { poster: pair.url, posterOriginal: pair.original, now };
    if (target.kp !== null) {
      statements.push({ sql: POSTER_MEDIA_KP, args: { ...args, externalId: String(target.kp) } });
    }
    if (target.tmdb !== null) {
      statements.push({
        sql: POSTER_MEDIA_TMDB,
        args: { ...args, externalId: String(target.tmdb) },
      });
    }
  }
  const applied = await apply(sql, statements, 400);
  return applied.ok ? ok(items.length) : fail(applied.error);
}

export async function markFilled(sql: Sql, now: number): Promise<Result<number>> {
  try {
    const result = await sql.execute({
      sql: `UPDATE media SET visible=1, updated_at=?
            WHERE visible=0 AND dead=0 AND poster IS NOT NULL
              AND EXISTS (SELECT 1 FROM media_source s WHERE s.media_id=media.id)`,
      args: [now],
    });
    return ok(result.rowsAffected);
  } catch (error) {
    return fail(errorMessage(error));
  }
}
