import type { SeasonEpisodes, SeasonTarget, StillsTarget } from '../../../core/ports';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { externalIds } from '../codec';
import { collect, mediaKind, num, text } from '../rows';

export function readPendingKeys(
  sql: Sql,
  limit: number,
  prefixes: readonly string[],
  now: number,
): Promise<Result<string[]>> {
  return attempt(async () => {
    const filter =
      prefixes.length === 0 ? '' : ` AND (${prefixes.map(() => 'key LIKE ?').join(' OR ')})`;
    const result = await sql.execute({
      sql: `SELECT key FROM media
            WHERE dead=0 AND (detail_at IS NULL OR (retry_at IS NOT NULL AND retry_at<=?))${filter}
            ORDER BY last_player_at DESC, created_at DESC LIMIT ?`,
      args: [now, ...prefixes.map((prefix) => `${prefix}%`), limit],
    });
    return collect(result.rows, (row) => text(row.key));
  });
}

export function readStillsTargets(
  sql: Sql,
  limit: number,
  ids: readonly number[] = [],
): Promise<Result<StillsTarget[]>> {
  return attempt(async () => {
    const filter = ids.length === 0 ? '' : ` AND m.id IN (${ids.map(() => '?').join(',')})`;
    const result = await sql.execute({
      sql: `SELECT m.key, m.kind, m.external_ids, m.title, m.original_title, m.year,
              (SELECT jsonb_agg(DISTINCT s.episode) FROM media_source s
               WHERE s.media_id=m.id AND s.episode>0) AS episodes,
              (SELECT jsonb_agg(jsonb_build_array(s.season, s.episode)) FROM media_source s
               WHERE s.media_id=m.id AND s.episode>0 AND s.season IS NOT NULL) AS pairs,
              (SELECT COUNT(*) FROM media_episode_image e WHERE e.media_id=m.id) AS images
            FROM media m WHERE m.visible=1
              AND EXISTS (SELECT 1 FROM media_source s WHERE s.media_id=m.id AND s.episode>0)
              ${filter}
            ORDER BY images, m.id LIMIT ?`,
      args: [...ids, limit],
    });
    return collect(result.rows, (row) => {
      const key = text(row.key);
      const title = text(row.title);
      const kind = mediaKind(text(row.kind));
      if (key === null || title === null) return null;
      const raw = text(row.episodes) ?? '[]';
      let parsed: unknown;
      try {
        parsed = JSON.parse(raw);
      } catch {
        return null;
      }
      const episodes = Array.isArray(parsed)
        ? parsed.flatMap((value) => {
            const episode = Number(value);
            return Number.isFinite(episode) && episode > 0 ? [episode] : [];
          })
        : [];
      const seasons = seasonEpisodes(text(row.pairs));
      return {
        key,
        kind,
        externalIds: externalIds(text(row.external_ids)),
        title,
        originalTitle: text(row.original_title),
        year: num(row.year),
        episodes,
        seasons,
        images: num(row.images) ?? 0,
      };
    });
  });
}

export function readSeasonTargets(sql: Sql, limit: number): Promise<Result<SeasonTarget[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT s.media_id AS id, m.key, MIN(s.url) AS url, MAX(s.added_at) AS added,
              COUNT(DISTINCT s.season) AS seasons,
              COUNT(DISTINCT s.season || ':' || s.episode) AS episodes
            FROM media_source s JOIN media m ON m.id=s.media_id
            WHERE s.provider='Alloha' AND m.visible=1 AND s.season>0
            GROUP BY s.media_id, m.key, m.total_seasons, m.total_episodes
            HAVING (m.total_seasons IS NOT NULL AND COUNT(DISTINCT s.season) < m.total_seasons)
                OR (m.total_episodes IS NOT NULL
                    AND COUNT(DISTINCT s.season || ':' || s.episode) < m.total_episodes)
            ORDER BY s.media_id LIMIT ?`,
      args: [limit],
    });
    return collect(result.rows, (row) => {
      const id = num(row.id);
      const key = text(row.key);
      const url = text(row.url);
      if (id === null || key === null || url === null) return null;
      return {
        id,
        key,
        url,
        seasons: num(row.seasons) ?? 0,
        episodes: num(row.episodes) ?? 0,
        addedAt: num(row.added) ?? 0,
      };
    });
  });
}

function seasonEpisodes(raw: string | null): SeasonEpisodes[] {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw ?? '[]');
  } catch {
    return [];
  }
  if (!Array.isArray(parsed)) return [];
  const bySeason = new Map<number, Set<number>>();
  for (const value of parsed) {
    if (!Array.isArray(value)) continue;
    const season = Number(value[0]);
    const episode = Number(value[1]);
    if (!Number.isFinite(season) || season <= 0) continue;
    if (!Number.isFinite(episode) || episode <= 0) continue;
    const set = bySeason.get(season) ?? new Set<number>();
    set.add(episode);
    bySeason.set(season, set);
  }
  return [...bySeason]
    .sort((a, b) => a[0] - b[0])
    .map(([season, episodes]) => ({ season, episodes: [...episodes].sort((a, b) => a - b) }));
}

export function readState(sql: Sql, key: string): Promise<Result<string | null>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: 'SELECT value FROM ingest_state WHERE key=?',
      args: [key],
    });
    return text(result.rows[0]?.value);
  });
}
