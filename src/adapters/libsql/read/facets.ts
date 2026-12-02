import type { Facets, MediaFormat, MediaStatus, Site } from '../../../core/domain';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { genreList } from '../codec';
import { status, text } from '../rows';

export function readFacets(sql: Sql, site: Site | 'all'): Promise<Result<Facets>> {
  return attempt(async () => {
    const where =
      site === 'neowatch'
        ? "kind IN ('movie','tv')"
        : site === 'neoani'
          ? "kind NOT IN ('movie','tv')"
          : '1=1';
    const result = await sql.execute({
      sql: `SELECT age_rating, format, kind, status, genres, tags, countries FROM media WHERE visible=1 AND ${where}`,
      args: [],
    });
    const ageRatings = new Set<string>();
    const formats = new Set<MediaFormat>();
    const kinds = new Set<MediaStatus | string>();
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
      for (const country of genreList(text(row.countries))) countries.add(country);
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
  });
}
