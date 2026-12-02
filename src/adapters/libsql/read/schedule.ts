import type { MediaFormat, ScheduleItem, Site } from '../../../core/domain';
import { siteForKind } from '../../../core/domain';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { collect, num, text } from '../rows';

export function readSchedule(
  sql: Sql,
  from: number,
  to: number,
  site: Site | 'all',
): Promise<Result<ScheduleItem[]>> {
  const kindFilter =
    site === 'neoani'
      ? " AND m.kind='anime'"
      : site === 'neowatch'
        ? " AND m.kind IN ('movie','tv')"
        : '';
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT public_id, kind, format, title, poster, poster_original, next_episode_at, next_episode
            FROM media m WHERE m.visible=1 AND m.next_episode_at>=? AND m.next_episode_at<=?${kindFilter}
            ORDER BY next_episode_at LIMIT 200`,
      args: [from, to],
    });
    return collect(result.rows, (row): ScheduleItem | null => {
      const id = num(row.public_id);
      const title = text(row.title);
      const kind = text(row.kind);
      const at = num(row.next_episode_at);
      if (id === null || title === null || kind === null || at === null) return null;
      return {
        id,
        kind: kind as ScheduleItem['kind'],
        format: text(row.format) as MediaFormat | null,
        title,
        poster: text(row.poster),
        posterOriginal: text(row.poster_original),
        at,
        episode: num(row.next_episode),
        site: siteForKind(kind as ScheduleItem['kind']),
      };
    });
  });
}
