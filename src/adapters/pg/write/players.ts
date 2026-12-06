import type { EpisodeImage, Player } from '../../../core/domain';
import {
  episodeRange,
  lastSeason,
  lastSeasonEpisode,
  latestEpisodeRange,
  newestEpisode,
} from '../../../core/episodes';
import { canonicalTranslation } from '../../../core/players';
import { errorMessage, fail, ok, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { num } from '../rows';
import { type Arg, apply, chunks, idsForKeys, type Stmt } from './sql';
import { EPISODE_IMAGE_INSERT, PLAYER_INSERT, PLAYER_META_UPDATE } from './statements';

type StoredPlayer = Pick<Player, 'season' | 'episode' | 'addedAt'>;

export async function writeEpisodeImages(
  sql: Sql,
  items: readonly { key: string; images: readonly EpisodeImage[] }[],
): Promise<Result<number>> {
  const resolved = await idsForKeys(
    sql,
    items.map((item) => item.key),
  );
  if (!resolved.ok) return fail(resolved.error);
  const ids = resolved.value;

  const statements: Stmt[] = [];
  let written = 0;
  for (const item of items) {
    const mediaId = ids.get(item.key);
    if (mediaId === undefined) continue;
    for (const image of item.images) {
      if (image.episode === null || image.episode <= 0) continue;
      statements.push({
        sql: EPISODE_IMAGE_INSERT,
        args: {
          mediaId,
          season: image.season ?? 0,
          episode: image.episode,
          url: image.url,
          urlOriginal: image.original,
        },
      });
      written += 1;
    }
  }
  if (statements.length === 0) return ok(0);

  const applied = await apply(sql, statements);
  return applied.ok ? ok(written) : fail(applied.error);
}

export async function replaceSeasonPlayers(
  sql: Sql,
  mediaId: number,
  players: readonly Player[],
): Promise<Result<number>> {
  if (players.length === 0) return ok(0);
  const seasons = [
    ...new Set(players.flatMap((player) => (player.season === null ? [] : [player.season]))),
  ];
  const args: Record<string, Arg> = { mediaId };
  const placeholders = seasons.map((season, index) => {
    args[`s${index}`] = season;
    return `@s${index}`;
  });
  const statements: Stmt[] = [
    {
      sql: `DELETE FROM media_source WHERE media_id=@mediaId AND provider='Alloha'
            AND (season IS NULL${placeholders.length === 0 ? '' : ` OR season IN (${placeholders.join(',')})`})`,
      args,
    },
  ];
  for (const player of players) {
    statements.push({
      sql: PLAYER_INSERT,
      args: {
        mediaId,
        provider: player.provider,
        translation: canonicalTranslation(player.translation),
        url: player.url,
        season: player.season,
        episode: player.episode,
        addedAt: player.addedAt,
      },
    });
  }
  const applied = await apply(sql, statements);
  if (!applied.ok) return fail(applied.error);
  const refreshed = await refreshMediaMeta(sql, [mediaId], Date.now());
  return refreshed.ok ? ok(players.length) : fail(refreshed.error);
}

export async function appendPlayers(
  sql: Sql,
  items: readonly { key: string; players: readonly Player[] }[],
  now: number,
  known: ReadonlyMap<string, number> = new Map(),
): Promise<Result<number>> {
  if (items.length === 0) return ok(0);

  const missing = items.map((item) => item.key).filter((key) => !known.has(key));
  const resolved = await idsForKeys(sql, missing);
  if (!resolved.ok) return fail(resolved.error);
  const ids = new Map([...known, ...resolved.value]);

  const statements: Stmt[] = [];
  let added = 0;
  for (const item of items) {
    const mediaId = ids.get(item.key);
    if (mediaId === undefined) continue;
    for (const player of item.players) {
      if (player.url === '') continue;
      statements.push({
        sql: PLAYER_INSERT,
        args: {
          mediaId,
          provider: player.provider,
          translation: canonicalTranslation(player.translation),
          url: player.url,
          season: player.season,
          episode: player.episode,
          addedAt: player.addedAt,
        },
      });
      added += 1;
    }
  }

  const applied = await apply(sql, statements, 400);
  if (!applied.ok) return fail(applied.error);
  const refreshed = await refreshMediaMeta(sql, [...new Set(ids.values())], now);
  return refreshed.ok ? ok(added) : fail(refreshed.error);
}

export async function refreshPlayerMeta(
  sql: Sql,
  mediaIds: readonly number[],
  now: number,
): Promise<Result<void>> {
  return refreshMediaMeta(sql, mediaIds, now);
}

async function refreshMediaMeta(
  sql: Sql,
  mediaIds: readonly number[],
  now: number,
): Promise<Result<void>> {
  const stored = await readStoredPlayers(sql, mediaIds);
  if (!stored.ok) return fail(stored.error);
  const statements: Stmt[] = [];
  for (const [mediaId, players] of stored.value) {
    const dated = players.filter((player) => player.addedAt > 0);
    const known = dated.length > 0 ? dated : players;
    const newest = newestEpisode(known);
    const latest = latestEpisodeRange(players);
    statements.push({
      sql: PLAYER_META_UPDATE,
      args: {
        mediaId,
        lastPlayerAt: newest.addedAt,
        lastEpisode: Math.max(newest.episode ?? 0, episodeRange(known).to ?? 0) || null,
        firstEpisode: episodeRange(known).from,
        lastSeason: lastSeason(players),
        lastSeasonEpisode: lastSeasonEpisode(players),
        addedFrom: latest.from,
        addedTo: latest.to,
        updatedAt: now,
      },
    });
  }
  if (statements.length === 0) return ok(undefined);
  return apply(sql, statements, 400);
}

async function readStoredPlayers(
  sql: Sql,
  mediaIds: readonly number[],
): Promise<Result<Map<number, StoredPlayer[]>>> {
  const byMedia = new Map<number, StoredPlayer[]>();
  for (const chunk of chunks(mediaIds, 400)) {
    const args: Record<string, Arg> = {};
    const names = chunk
      .map((mediaId, index) => {
        args[`m${index}`] = mediaId;
        return `@m${index}`;
      })
      .join(',');
    try {
      const result = await sql.execute({
        sql: `SELECT media_id, season, episode, added_at FROM media_source WHERE media_id IN (${names})`,
        args,
      });
      for (const row of result.rows) {
        const mediaId = num(row.media_id);
        if (mediaId === null) continue;
        const list = byMedia.get(mediaId) ?? [];
        list.push({
          season: num(row.season),
          episode: num(row.episode),
          addedAt: num(row.added_at) ?? 0,
        });
        byMedia.set(mediaId, list);
      }
    } catch (error) {
      return fail(errorMessage(error));
    }
  }
  return ok(byMedia);
}
