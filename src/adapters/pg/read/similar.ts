import { attempt, type Result } from '../../../core/result';
import type { SimilarCandidate, SimilarQuery } from '../../../core/similar';
import type { Sql } from '../client';
import { genreList } from '../codec';
import { collect, num, status, text } from '../rows';

const MIN_POOL = 60;
const YEAR_WINDOW = 8;

export function readSimilarCandidates(
  sql: Sql,
  query: SimilarQuery,
): Promise<Result<SimilarCandidate[]>> {
  return attempt(async () => {
    const hasGenres = query.genres.length > 0;
    const first = await readPool(sql, query, hasGenres, hasGenres ? YEAR_WINDOW : null);
    if (first.length >= MIN_POOL || !hasGenres) return first;
    const wide = await readPool(sql, query, true, null);
    const pool = wide.length > first.length ? wide : first;
    if (pool.length >= MIN_POOL) return pool;
    const byKind = await readPool(sql, query, false, null);
    return byKind.length > 0 ? byKind : pool;
  });
}

async function readPool(
  sql: Sql,
  query: SimilarQuery,
  byGenre: boolean,
  yearWindow: number | null,
): Promise<SimilarCandidate[]> {
  const currentYear = new Date().getFullYear();
  const upper =
    yearWindow !== null && query.year !== null
      ? Math.min(currentYear, query.year + yearWindow)
      : currentYear;
  const args: (string | number)[] = [];
  const clauses = [
    'visible = 1',
    "library <> 'neodrama'",
    'public_id <> ?',
    'kind = ?',
    'poster IS NOT NULL',
    "status <> 'anons'",
    'year IS NOT NULL',
    'year <= ?',
  ];
  args.push(query.id, query.kind, upper);

  if (query.format !== 'SPECIAL') {
    clauses.push("format NOT IN ('SPECIAL', 'SHORT_TV', 'SHORT_MOVIE')");
  }
  if (byGenre) {
    clauses.push(`(${query.genres.map(() => 'genres LIKE ?').join(' OR ')})`);
    for (const genre of query.genres) args.push(`%"${genre}"%`);
  }
  if (yearWindow !== null && query.year !== null) {
    clauses.push('year >= ?');
    args.push(query.year - yearWindow);
  }

  const orderYear = query.year ?? currentYear;
  args.push(orderYear, query.limit);
  const result = await sql.execute({
    sql: `SELECT public_id, kind, format, title, year, poster, poster_original, rating, votes, status, genres
          FROM media WHERE ${clauses.join(' AND ')}
          ORDER BY ABS(year - ?) ASC, rating DESC NULLS LAST LIMIT ?`,
    args,
  });
  return collect(result.rows, (row): SimilarCandidate | null => {
    const id = num(row.public_id);
    const title = text(row.title);
    const kind = text(row.kind);
    if (id === null || title === null || kind === null) return null;
    return {
      id,
      kind: kind as SimilarCandidate['kind'],
      format: text(row.format) as SimilarCandidate['format'],
      title,
      year: num(row.year),
      poster: text(row.poster),
      posterOriginal: text(row.poster_original),
      rating: num(row.rating),
      votes: num(row.votes),
      status: status(text(row.status)),
      genres: genreList(text(row.genres)),
    };
  });
}
