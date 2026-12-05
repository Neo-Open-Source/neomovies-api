import type { Facets, MediaFormat, MediaStatus, Site } from '../../../core/domain';
import { splitCountries } from '../../../core/normalize';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { genreList } from '../codec';
import { status, text } from '../rows';

export async function computeFacets(sql: Sql, site: Site | 'all'): Promise<Facets> {
  const where = site === 'all' ? "library <> 'neodrama'" : 'library=?';
  const result = await sql.execute({
    sql: `SELECT age_rating, format, kind, status, genres, tags, countries FROM media WHERE visible=1 AND ${where}`,
    args: site === 'all' ? [] : [site],
  });
  const ageRatings = new Set<string>();
  const formats = new Set<MediaFormat>();
  const kinds = new Set<string>();
  const statuses = new Set<MediaStatus>();
  const genres = new Set<string>();
  const countries = new Set<string>();
  const tags = new Set<string>();
  for (const row of result.rows) {
    const age = text(row.age_rating);
    if (age !== null && age !== '') ageRatings.add(age);
    const format = text(row.format);
    if (format !== null) formats.add(format as MediaFormat);
    const kind = text(row.kind);
    if (kind !== null) kinds.add(kind);
    statuses.add(status(row.status));
    for (const genre of genreList(text(row.genres))) genres.add(genre);
    for (const country of genreList(text(row.countries)))
      for (const part of splitCountries(country)) countries.add(part);
    for (const tag of genreList(text(row.tags))) tags.add(tag);
  }
  return {
    ageRatings: [...ageRatings].sort(),
    formats: [...formats].sort(),
    kinds: [...kinds].sort() as Facets['kinds'],
    statuses: [...statuses].sort() as Facets['statuses'],
    genres: [...genres].sort(),
    tags: [...tags].sort(),
    countries: [...countries].sort(),
  };
}

export function readFacets(sql: Sql, site: Site | 'all'): Promise<Result<Facets>> {
  return attempt(async () => {
    const cached = await sql.execute({
      sql: 'SELECT payload FROM facet WHERE site=?',
      args: [site],
    });
    const payload = text(cached.rows[0]?.payload);
    if (payload !== null) return JSON.parse(payload) as Facets;
    return computeFacets(sql, site);
  });
}
