import type { Orama } from '@orama/orama';
import { create, insertMultiple, search } from '@orama/orama';
import { language, stemmer } from '@orama/stemmers/russian';
import { z } from 'zod';
import type { Library, MediaKind, SearchDocument, SearchPage } from '../../core/domain';
import { libraryFor, siteForLibrary } from '../../core/domain';
import { normalizeTitle } from '../../core/normalize';
import type { SearchEngine } from '../../core/ports';
import { errorMessage, fail, ok, type Result } from '../../core/result';

const SNAPSHOT_KEY = 'catalog.json';

const SCHEMA = {
  id: 'string',
  kind: 'string',
  library: 'string',
  format: 'string',
  title: 'string',
  year: 'number',
  poster: 'string',
  posterOriginal: 'string',
  rating: 'number',
  votes: 'number',
  genres: 'string',
  countries: 'string',
  tags: 'string',
  ageRating: 'string',
  status: 'string',
  text: 'string',
} as const;

const IndexedSchema = z.object({
  id: z.string(),
  kind: z.string(),
  library: z.string().default(''),
  format: z.string().default(''),
  title: z.string(),
  year: z.number(),
  poster: z.string(),
  posterOriginal: z.string().default(''),
  rating: z.number(),
  votes: z.number(),
  genres: z.string(),
  countries: z.string(),
  tags: z.string(),
  ageRating: z.string().default(''),
  status: z.string().default(''),
  text: z.string(),
});

type Indexed = z.infer<typeof IndexedSchema>;
type SearchDb = Orama<typeof SCHEMA>;

export type SnapshotStore = {
  get(key: string): Promise<{ text(): Promise<string> } | null>;
  put(
    key: string,
    value: string,
    options?: {
      httpMetadata?: { contentType?: string };
      customMetadata?: Record<string, string>;
    },
  ): Promise<unknown>;
};

function toIndexed(document: SearchDocument): Indexed {
  return {
    id: String(document.id),
    kind: document.kind,
    library: document.library,
    format: document.format ?? '',
    title: document.title,
    year: document.year ?? 0,
    poster: document.poster ?? '',
    posterOriginal: document.posterOriginal ?? '',
    rating: document.rating ?? 0,
    votes: document.votes ?? 0,
    genres: JSON.stringify(document.genres),
    countries: JSON.stringify(document.countries ?? []),
    tags: JSON.stringify(document.tags ?? []),
    ageRating: document.ageRating ?? '',
    status: document.status ?? '',
    text: normalizeTitle(
      [document.title, document.originalTitle ?? '', ...document.aliases, ...document.genres].join(
        ' ',
      ),
    ),
  };
}

function parseGenres(raw: string): string[] {
  try {
    const parsed: unknown = JSON.parse(raw);
    return Array.isArray(parsed)
      ? parsed.filter((item): item is string => typeof item === 'string')
      : [];
  } catch {
    return [];
  }
}

function documentLibrary(document: Indexed): Library {
  if (document.library !== '') return document.library as Library;
  return libraryFor(document.kind as MediaKind, parseGenres(document.countries));
}

function message(error: unknown): string {
  return errorMessage(error);
}

async function createDb(documents: readonly Indexed[]): Promise<SearchDb> {
  const db = create({
    schema: SCHEMA,
    components: { tokenizer: { stemming: true, language, stemmer } },
  });
  if (documents.length > 0) await insertMultiple(db, [...documents], 500);
  return db;
}

async function readDocuments(bucket: SnapshotStore): Promise<Indexed[]> {
  const object = await bucket.get(SNAPSHOT_KEY);
  if (object === null) return [];
  try {
    const parsed = IndexedSchema.array().safeParse(JSON.parse(await object.text()));
    return parsed.success ? parsed.data : [];
  } catch {
    return [];
  }
}

export function createOramaEngine(bucket: SnapshotStore): SearchEngine {
  let cached: SearchDb | null = null;

  async function load(): Promise<SearchDb> {
    if (cached !== null) return cached;
    cached = await createDb(await readDocuments(bucket));
    return cached;
  }

  return {
    async save(documents: readonly SearchDocument[], at: number): Promise<Result<void>> {
      try {
        await bucket.put(SNAPSHOT_KEY, JSON.stringify(documents.map(toIndexed)), {
          httpMetadata: { contentType: 'application/json' },
          customMetadata: { generatedAt: String(at) },
        });
        cached = null;
        return ok(undefined);
      } catch (error) {
        return fail(message(error));
      }
    },

    async search(query): Promise<Result<SearchPage>> {
      try {
        const db = await load();
        const wanted = (query.genres ?? []).map((genre) => normalizeTitle(genre));
        const result = await search(db, {
          term: normalizeTitle(query.q),
          properties: ['text'],
          tolerance: 1,
          limit: 1000,
          offset: 0,
        });
        const hits = result.hits.filter((hit) => {
          const year = hit.document.year;
          if (query.yearFrom != null && year < query.yearFrom) return false;
          if (query.yearTo != null && year > query.yearTo) return false;
          if (query.kind != null && hit.document.kind !== query.kind) return false;
          const library = documentLibrary(hit.document);
          if (library === 'neodrama') return false;
          if (query.site !== undefined && query.site !== 'all' && library !== query.site)
            return false;
          if (
            query.ageRatings !== undefined &&
            query.ageRatings.length > 0 &&
            !query.ageRatings.includes(hit.document.ageRating)
          )
            return false;
          if (
            query.statuses !== undefined &&
            query.statuses.length > 0 &&
            !query.statuses.includes(hit.document.status)
          )
            return false;
          if (
            query.formats !== undefined &&
            query.formats.length > 0 &&
            !query.formats.includes(hit.document.format)
          )
            return false;
          if (query.tags !== undefined && query.tags.length > 0) {
            const tags = parseGenres(hit.document.tags);
            if (!query.tags.some((tag) => tags.includes(tag))) return false;
          }
          if (query.countries !== undefined && query.countries.length > 0) {
            const countries = parseGenres(hit.document.countries);
            if (!query.countries.some((country) => countries.includes(country))) return false;
          }
          if (wanted.length === 0) return true;
          const genres = parseGenres(hit.document.genres).map((genre) => normalizeTitle(genre));
          return wanted.every((genre) => genres.includes(genre));
        });
        const start = (query.page - 1) * query.limit;
        return ok({
          items: hits.slice(start, start + query.limit).map((hit) => ({
            id: Number(hit.document.id),
            kind: hit.document.kind as SearchDocument['kind'],
            format: (hit.document.format || null) as SearchDocument['format'],
            title: hit.document.title,
            year: hit.document.year || null,
            poster: hit.document.poster === '' ? null : hit.document.poster,
            posterOriginal: hit.document.posterOriginal === '' ? null : hit.document.posterOriginal,
            rating: hit.document.rating || null,
            votes: hit.document.votes || null,
            genres: parseGenres(hit.document.genres),
            site: siteForLibrary(documentLibrary(hit.document)),
            score: hit.score,
          })),
          total: hits.length,
        });
      } catch (error) {
        return fail(message(error));
      }
    },
  };
}
