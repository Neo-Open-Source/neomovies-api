import type {
  Library,
  MediaFormat,
  MediaKind,
  SearchHit,
  SearchPage,
  SearchQuery,
  Site,
} from '../../../core/domain';
import { LIBRARIES, libraryFor, siteForLibrary } from '../../../core/domain';
import { normalizeTitle } from '../../../core/normalize';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { genreList } from '../codec';
import { collect, mediaKind, num, text } from '../rows';

const TOKEN_SPLIT = /\s+/;

function wildcard(term: string): string {
  let out = '';
  for (const char of term) {
    const lower = char.toLowerCase();
    const upper = char.toUpperCase();
    out +=
      lower !== upper && lower.length === 1 && upper.length === 1
        ? `[${lower}${upper}]`
        : char === '*' || char === '?' || char === '[' || char === ']'
          ? `[${char}]`
          : char;
  }
  return out;
}

function patterns(query: string): { exact: string; prefix: string; word: string } {
  const body = wildcard(query);
  return { exact: body, prefix: `${body}*`, word: `* ${body}*` };
}

type Clause = { sql: string; args: (string | number)[] };

function inClause(column: string, values: readonly string[]): Clause {
  return {
    sql: `${column} IN (${values.map(() => '?').join(', ')})`,
    args: [...values],
  };
}

function filters(query: SearchQuery): Clause[] {
  const clauses: Clause[] = [
    { sql: 'm.visible = 1', args: [] },
    { sql: "m.library <> 'neodrama'", args: [] },
  ];
  if (query.site !== undefined && query.site !== 'all') {
    clauses.push({ sql: 'm.library = ?', args: [query.site] });
  }
  if (query.kind != null && query.kind !== '') {
    clauses.push({ sql: 'm.kind = ?', args: [query.kind] });
  }
  if (query.yearFrom != null) clauses.push({ sql: 'm.year >= ?', args: [query.yearFrom] });
  if (query.yearTo != null) clauses.push({ sql: 'm.year <= ?', args: [query.yearTo] });

  for (const genre of query.genres ?? []) {
    clauses.push({ sql: 'm.genres LIKE ?', args: [`%"${genre}"%`] });
  }
  for (const tag of query.tags ?? []) {
    clauses.push({ sql: 'm.tags LIKE ?', args: [`%"${tag}"%`] });
  }
  for (const country of query.countries ?? []) {
    clauses.push({ sql: 'm.countries LIKE ?', args: [`%"${country}"%`] });
  }
  if (query.ageRatings !== undefined && query.ageRatings.length > 0) {
    clauses.push(inClause('m.age_rating', query.ageRatings));
  }
  if (query.statuses !== undefined && query.statuses.length > 0) {
    clauses.push(inClause('m.status', query.statuses));
  }
  if (query.formats !== undefined && query.formats.length > 0) {
    clauses.push(inClause('m.format', query.formats));
  }
  return clauses;
}

function tokenClauses(tokens: readonly string[]): Clause[] {
  return tokens.map((token) => {
    const pattern = `*${wildcard(token)}*`;
    return {
      sql: '(m.title GLOB ? OR m.original_title GLOB ? OR m.aliases GLOB ? OR m.genres GLOB ?)',
      args: [pattern, pattern, pattern, pattern],
    };
  });
}

function libraryOf(raw: string | null, countries: readonly string[], kind: MediaKind): Library {
  return LIBRARIES.includes(raw as Library) ? (raw as Library) : libraryFor(kind, countries);
}

export function readSearch(sql: Sql, query: SearchQuery): Promise<Result<SearchPage>> {
  return attempt(async () => {
    const normalized = normalizeTitle(query.q);
    const tokens = normalized === '' ? [] : normalized.split(TOKEN_SPLIT).filter((t) => t !== '');
    const where = [...filters(query), ...tokenClauses(tokens)];
    const order: Clause =
      tokens.length === 0
        ? { sql: '1', args: [] }
        : (() => {
            const rank = patterns(normalized);
            return {
              sql: `CASE WHEN m.title GLOB ? THEN 4 WHEN m.title GLOB ? THEN 3 WHEN m.title GLOB ? THEN 2 ELSE 1 END`,
              args: [rank.exact, rank.prefix, rank.word],
            };
          })();

    const args = [...where.flatMap((clause) => clause.args), ...order.args];
    const offset = (query.page - 1) * query.limit;
    const result = await sql.execute({
      sql: `SELECT m.public_id, m.kind, m.library, m.countries, m.format, m.title, m.year,
                   m.poster, m.poster_original, m.rating, m.votes, m.genres, COUNT(*) OVER () AS total
            FROM media m
            WHERE ${where.map((clause) => clause.sql).join(' AND ')}
            ORDER BY ${order.sql} DESC, COALESCE(m.rating, 0) DESC, COALESCE(m.year, 0) DESC, m.id DESC
            LIMIT ? OFFSET ?`,
      args: [...args, query.limit, offset],
    });

    const items = collect(result.rows, (row): SearchHit | null => {
      const id = num(row.public_id);
      const title = text(row.title);
      if (id === null || title === null) return null;
      const kind = mediaKind(row.kind);
      const library = libraryOf(text(row.library), genreList(text(row.countries)), kind);
      const site: Site = siteForLibrary(library);
      return {
        id,
        kind,
        format: text(row.format) as MediaFormat | null,
        title,
        year: num(row.year),
        poster: text(row.poster),
        posterOriginal: text(row.poster_original),
        rating: num(row.rating),
        votes: num(row.votes),
        genres: genreList(text(row.genres)),
        site,
        score: 1,
      };
    });
    const total = num(result.rows[0]?.total);
    return { items, total: total ?? items.length };
  });
}
