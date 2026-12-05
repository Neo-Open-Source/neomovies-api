import type { Player, PosterTarget, ProviderItem } from '../../../core/domain';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { genreList } from '../codec';
import { type Cell, num, text } from '../rows';
import { parsePlayers } from '../write/provider';
import { chunks } from '../write/sql';

type Row = Record<string, Cell>;

function itemFromRow(row: Row): ProviderItem | null {
  const providerId = text(row.provider_id);
  const title = text(row.title);
  if (providerId === null || title === null) return null;
  return {
    providerId,
    kp: num(row.kp),
    imdb: text(row.imdb),
    tmdb: num(row.tmdb),
    title,
    originalTitle: text(row.original_title),
    year: num(row.year),
    country: text(row.country) ?? '',
    isSeries: num(row.is_series) === 1,
    poster: text(row.poster),
    description: text(row.description),
    genres: genreList(text(row.genres)),
    rating: num(row.rating),
    ageRating: text(row.age_rating),
    runtime: num(row.runtime),
    releaseDate: text(row.release_date),
    players: parsePlayers(text(row.players)),
    addedAt: num(row.added_at) ?? 0,
  };
}

export function readMediaKeysByExternal(
  sql: Sql,
  provider: string,
  ids: readonly string[],
): Promise<Result<Map<string, string>>> {
  return attempt(async () => {
    const found = new Map<string, string>();
    for (const chunk of chunks(ids, 400)) {
      if (chunk.length === 0) continue;
      const result = await sql.execute({
        sql: `SELECT m.key, me.external_id FROM media_external me JOIN media m ON m.id=me.media_id
              WHERE me.provider=? AND me.external_id IN (${chunk.map(() => '?').join(',')})`,
        args: [provider, ...chunk],
      });
      for (const row of result.rows) {
        const key = text(row.key);
        const externalId = text(row.external_id);
        if (key === null || externalId === null) continue;
        if (!found.has(externalId)) found.set(externalId, key);
      }
    }
    return found;
  });
}

export function readProviderTargets(
  sql: Sql,
  provider: string,
  limit: number,
  now: number,
): Promise<Result<ProviderItem[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT provider_id, kp, imdb, tmdb, title, original_title, year, country, is_series,
              poster, description, genres, rating, age_rating, runtime, release_date,
              players, added_at
            FROM provider_item
            WHERE provider=? AND matched_at IS NULL AND attempts<4
              AND (retry_at IS NULL OR retry_at<=?)
            ORDER BY added_at DESC LIMIT ?`,
      args: [provider, now, limit],
    });
    return result.rows.flatMap((row) => {
      const item = itemFromRow(row);
      return item === null ? [] : [item];
    });
  });
}

function idKeys(item: { tmdb: number | null; imdb: string | null; kp: number | null }): string[] {
  return [
    ...(item.tmdb === null ? [] : [`tmdb:${item.tmdb}`]),
    ...(item.imdb === null ? [] : [`imdb:${item.imdb}`]),
    ...(item.kp === null ? [] : [`kp:${item.kp}`]),
  ];
}

export function readProviderPlayers(
  sql: Sql,
  ids: { tmdb: readonly number[]; imdb: readonly string[]; kp: readonly number[] },
): Promise<Result<Map<string, Player[]>>> {
  return attempt(async () => {
    const found = new Map<string, Player[]>();
    const queries: { clause: string; args: (string | number)[] }[] = [];
    for (const chunk of chunks(ids.tmdb, 200)) {
      if (chunk.length > 0) {
        queries.push({
          clause: `tmdb IN (${chunk.map(() => '?').join(',')})`,
          args: chunk,
        });
      }
    }
    for (const chunk of chunks(ids.imdb, 200)) {
      if (chunk.length > 0) {
        queries.push({
          clause: `imdb IN (${chunk.map(() => '?').join(',')})`,
          args: chunk,
        });
      }
    }
    for (const chunk of chunks(ids.kp, 200)) {
      if (chunk.length > 0) {
        queries.push({
          clause: `kp IN (${chunk.map(() => '?').join(',')})`,
          args: chunk,
        });
      }
    }
    for (const query of queries) {
      const result = await sql.execute({
        sql: `SELECT tmdb, imdb, kp, players FROM provider_item
              WHERE provider='Alloha' AND ${query.clause}`,
        args: query.args,
      });
      for (const row of result.rows) {
        const players = parsePlayers(text(row.players));
        if (players.length === 0) continue;
        const keys = idKeys({
          tmdb: num(row.tmdb),
          imdb: text(row.imdb),
          kp: num(row.kp),
        });
        for (const key of keys) {
          if (!found.has(key)) found.set(key, players);
        }
      }
    }
    return found;
  });
}

export function readPosterTargets(sql: Sql, limit: number): Promise<Result<PosterTarget[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT provider_id, kp, tmdb, is_series FROM provider_item
            WHERE provider='Alloha' AND poster IS NULL AND poster_checked_at IS NULL
              AND (kp IS NOT NULL OR tmdb IS NOT NULL)
            ORDER BY added_at DESC LIMIT ?`,
      args: [limit],
    });
    return result.rows.flatMap((row) => {
      const kp = num(row.kp);
      const tmdb = num(row.tmdb);
      const providerId = typeof row.provider_id === 'string' ? row.provider_id : '';
      if (providerId === '' || (kp === null && tmdb === null)) return [];
      return [
        {
          providerId,
          kp: kp !== null && kp > 0 ? kp : null,
          tmdb: tmdb !== null && tmdb > 0 ? tmdb : null,
          isSeries: num(row.is_series) === 1,
        },
      ];
    });
  });
}
