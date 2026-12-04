import type { SearchDocument } from '../../core/domain';
import { attempt, type Result } from '../../core/result';
import type { SimilarCandidate, SimilarQuery } from '../../core/similar';
import type { Sql } from './client';
import { genreList } from './codec';
import { collect, num, status, text } from './rows';

export function readSearchDocuments(sql: Sql): Promise<Result<SearchDocument[]>> {
  return attempt(async () => {
    const result = await sql.execute(
      `SELECT public_id, kind, library, format, title, original_title, aliases, year, poster, poster_original, rating, votes, genres, tags, countries, age_rating, status
       FROM media WHERE visible = 1`,
    );
    return collect(result.rows, (row): SearchDocument | null => {
      const id = num(row.public_id);
      const title = text(row.title);
      const kind = text(row.kind);
      const library = text(row.library);
      if (id === null || title === null || kind === null || library === null) return null;
      return {
        id,
        kind: kind as SearchDocument['kind'],
        library: library as SearchDocument['library'],
        format: text(row.format) as SearchDocument['format'],
        title,
        originalTitle: text(row.original_title),
        aliases: genreList(text(row.aliases)),
        year: num(row.year),
        poster: text(row.poster),
        posterOriginal: text(row.poster_original),
        rating: num(row.rating),
        votes: num(row.votes),
        genres: genreList(text(row.genres)),
        tags: genreList(text(row.tags)),
        countries: genreList(text(row.countries)),
        ageRating: text(row.age_rating),
        status: text(row.status),
      };
    });
  });
}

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

const MIN_POOL = 60;
const YEAR_WINDOW = 8;

async function readPool(
  sql: Sql,
  query: SimilarQuery,
  byGenre: boolean,
  yearWindow: number | null,
): Promise<SimilarCandidate[]> {
  const currentYear = new Date().getFullYear();
  const upper = yearWindow !== null && query.year !== null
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

  const orderYear = query.year ?? new Date().getFullYear();
  args.push(orderYear, query.limit);
  const result = await sql.execute({
    sql: `SELECT public_id, kind, format, title, year, poster, poster_original, rating, votes, status, genres
          FROM media WHERE ${clauses.join(' AND ')}
          ORDER BY ABS(year - ?) ASC, rating DESC LIMIT ?`,
    args,
  });
  return collect(result.rows, (row): SimilarCandidate | null => {
    const id = num(row.public_id);
    const title = text(row.title);
    const kind = text(row.kind);
    const mediaStatus = status(text(row.status));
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
      status: mediaStatus,
      genres: genreList(text(row.genres)),
    };
  });
}
