import type { Library, MediaFormat, ScheduleItem, Site } from '../../../core/domain';
import { siteForLibrary } from '../../../core/domain';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { collect, num, text } from '../rows';

export function readSchedule(
  sql: Sql,
  from: number,
  to: number,
  site: Site | 'all',
): Promise<Result<ScheduleItem[]>> {
  const kindFilter = site === 'all' ? " AND m.library<>'neodrama'" : ' AND m.library=?';
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT public_id, kind, library, format, title, poster, poster_original, next_episode_at, next_episode, next_episode_finale
            FROM media m WHERE m.visible=1 AND m.next_episode_at>=? AND m.next_episode_at<=?${kindFilter}
            ORDER BY next_episode_at LIMIT 200`,
      args: site === 'all' ? [from, to] : [from, to, site],
    });
    return collect(result.rows, (row): ScheduleItem | null => {
      const id = num(row.public_id);
      const title = text(row.title);
      const kind = text(row.kind);
      const library = (text(row.library) ?? 'neowatch') as Library;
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
        finale: num(row.next_episode_finale) === 1,
        site: siteForLibrary(library),
      };
    });
  });
}
