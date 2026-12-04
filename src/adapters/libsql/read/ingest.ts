import type { SeasonEpisodes, StillsTarget } from '../../../core/ports';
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

export function readStillsTargets(sql: Sql, limit: number): Promise<Result<StillsTarget[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT m.key, m.kind, m.external_ids, m.title, m.original_title, m.year,
              (SELECT json_group_array(DISTINCT s.episode) FROM media_source s
               WHERE s.media_id=m.id AND s.episode>0) AS episodes,
              (SELECT json_group_array(json_array(s.season, s.episode)) FROM media_source s
               WHERE s.media_id=m.id AND s.episode>0 AND s.season IS NOT NULL) AS pairs,
              (SELECT COUNT(*) FROM media_episode_image e WHERE e.media_id=m.id) AS images
            FROM media m WHERE m.visible=1
              AND EXISTS (SELECT 1 FROM media_source s WHERE s.media_id=m.id AND s.episode>0)
            ORDER BY m.id LIMIT ?`,
      args: [limit],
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
