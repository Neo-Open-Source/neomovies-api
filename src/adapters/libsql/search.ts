import type { SearchDocument } from '../../core/domain';
import { attempt, type Result } from '../../core/result';
import type { SimilarCandidate } from '../../core/similar';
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

export function readSimilarCandidates(sql: Sql): Promise<Result<SimilarCandidate[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT public_id, kind, format, title, year, poster, poster_original, rating, votes, status, genres
            FROM media WHERE visible = 1 AND library <> 'neodrama'`,
      args: [],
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
  });
}
