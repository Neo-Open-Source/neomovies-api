import type { ArtTarget } from '../../../core/ports';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { collect, mediaKind, num, text } from '../rows';

const TMDB = "(m.external_ids::jsonb ->> 'tmdb')::int";

const PROVIDER_DESCRIPTION = `(SELECT p.description FROM provider_item p
  WHERE p.provider='Alloha' AND p.tmdb=${TMDB}
  ORDER BY length(p.description) DESC LIMIT 1)`;

export function readArtTargets(
  sql: Sql,
  limit: number,
  ids: readonly number[] = [],
): Promise<Result<ArtTarget[]>> {
  return attempt(async () => {
    const filter = ids.length === 0 ? '' : ` AND m.public_id IN (${ids.map(() => '?').join(',')})`;
    const result = await sql.execute({
      sql: `SELECT m.id, m.kind, ${TMDB} AS tmdb, m.description, m.banner,
              ${PROVIDER_DESCRIPTION} AS provider_description,
              jsonb_array_length(m.genres::jsonb) AS genres, m.rating, m.votes, m.year, m.runtime
            FROM media m
            WHERE m.library='neowatch' AND m.visible=1
              AND ${TMDB} IS NOT NULL${filter}
              AND (m.description IS NULL OR m.description=''
                OR m.banner IS NULL OR m.banner=''
                OR jsonb_array_length(m.genres::jsonb)=0
                OR m.rating IS NULL OR m.rating=0
                OR m.year IS NULL
                OR m.runtime IS NULL
                OR length(COALESCE(${PROVIDER_DESCRIPTION}, ''))
                  > length(COALESCE(m.description, '')) + 60)
            ORDER BY m.id LIMIT ?`,
      args: [...ids, limit],
    });
    return collect(result.rows, (row) => {
      const id = num(row.id);
      const tmdb = num(row.tmdb);
      if (id === null || tmdb === null) return null;
      return {
        id,
        kind: mediaKind(text(row.kind)),
        tmdb,
        description: text(row.description),
        banner: text(row.banner),
        providerDescription: text(row.provider_description),
        genres: num(row.genres) ?? 0,
        rating: num(row.rating),
        votes: num(row.votes),
        year: num(row.year),
        runtime: num(row.runtime),
      };
    });
  });
}
