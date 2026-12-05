import type { ArtPatch } from '../../../core/ports';
import { errorMessage, fail, ok, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { chunks } from './sql';
import { imagePair } from './statements';

const UPDATE = `UPDATE media SET
  description=COALESCE(?, description),
  banner=COALESCE(?, banner),
  banner_original=COALESCE(?, banner_original),
  genres=CASE WHEN ? IS NOT NULL THEN ? ELSE genres END,
  rating=COALESCE(?, rating),
  votes=COALESCE(?, votes),
  year=COALESCE(?, year),
  runtime=COALESCE(?, runtime),
  updated_at=?
  WHERE id=?`;

export async function writeArt(
  sql: Sql,
  patches: readonly ArtPatch[],
  at: number,
): Promise<Result<number>> {
  if (patches.length === 0) return ok(0);
  try {
    for (const chunk of chunks(patches)) {
      await sql.batch(
        chunk.map((patch) => {
          const banner = imagePair(patch.banner);
          const genres = patch.genres === null ? null : JSON.stringify(patch.genres);
          return {
            sql: UPDATE,
            args: [
              patch.description,
              banner.url,
              banner.original,
              genres,
              genres,
              patch.rating,
              patch.votes,
              patch.year,
              patch.runtime,
              at,
              patch.id,
            ],
          };
        }),
      );
    }
    return ok(patches.length);
  } catch (error) {
    return fail(errorMessage(error));
  }
}
