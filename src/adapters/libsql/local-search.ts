import type { Library, MediaKind, SearchDocument, SearchHit, SearchPage } from '../../core/domain';
import { libraryFor, siteForLibrary } from '../../core/domain';
import { normalizeTitle } from '../../core/normalize';
import type { SearchEngine, Store } from '../../core/ports';
import { errorMessage, fail, ok, type Result } from '../../core/result';

// Local dev searcher: the production API reads an Orama snapshot from R2, which
// the node server has no binding for. Instead of returning 503, load the same
// documents the index is built from and match them in memory. Ranking is
// simpler than Orama's but the filters and the result shape are identical.

type Prepared = {
  document: SearchDocument;
  library: Library;
  title: string;
  words: string[];
  haystack: string;
};

function prepare(document: SearchDocument): Prepared {
  const title = normalizeTitle(document.title);
  const haystack = normalizeTitle(
    [
      document.title,
      document.originalTitle ?? '',
      ...document.aliases,
      ...document.genres,
      ...(document.tags ?? []),
      ...(document.countries ?? []),
    ].join(' '),
  );
  return {
    document,
    library:
      (document.library as string) === '' || document.library === undefined
        ? libraryFor(document.kind as MediaKind, document.countries ?? [])
        : document.library,
    title,
    words: title.split(' ').filter((word) => word !== ''),
    haystack,
  };
}

function score(prepared: Prepared, query: string, tokens: readonly string[]): number {
  const { title, words, haystack } = prepared;
  if (title === query) return 1;
  if (title.startsWith(query)) return 0.95;
  if (words.some((word) => word.startsWith(query))) return 0.9;
  if (title.includes(query)) return 0.85;
  if (tokens.every((token) => words.some((word) => word.startsWith(token)))) return 0.8;
  if (haystack.includes(query)) return 0.6;
  if (tokens.every((token) => haystack.includes(token))) return 0.5;
  return 0;
}

function matchesFilters(
  prepared: Prepared,
  query: Parameters<SearchEngine['search']>[0],
  wantedGenres: readonly string[],
): boolean {
  const document = prepared.document;
  const year = document.year ?? 0;
  if (query.yearFrom != null && year < query.yearFrom) return false;
  if (query.yearTo != null && year > query.yearTo) return false;
  if (query.kind != null && document.kind !== query.kind) return false;
  if (prepared.library === 'neodrama') return false;
  if (query.site !== undefined && query.site !== 'all' && prepared.library !== query.site) {
    return false;
  }
  if (
    query.ageRatings !== undefined &&
    query.ageRatings.length > 0 &&
    !query.ageRatings.includes(document.ageRating ?? '')
  ) {
    return false;
  }
  if (
    query.statuses !== undefined &&
    query.statuses.length > 0 &&
    !query.statuses.includes(document.status ?? '')
  ) {
    return false;
  }
  if (
    query.formats !== undefined &&
    query.formats.length > 0 &&
    !query.formats.includes(document.format ?? '')
  ) {
    return false;
  }
  if (query.tags !== undefined && query.tags.length > 0) {
    const tags = document.tags ?? [];
    if (!query.tags.some((tag) => tags.includes(tag))) return false;
  }
  if (query.countries !== undefined && query.countries.length > 0) {
    const countries = document.countries ?? [];
    if (!query.countries.some((country) => countries.includes(country))) return false;
  }
  if (wantedGenres.length === 0) return true;
  const genres = document.genres.map((genre) => normalizeTitle(genre));
  return wantedGenres.every((genre) => genres.includes(genre));
}

function toHit(prepared: Prepared, scoreValue: number): SearchHit {
  const document = prepared.document;
  return {
    id: document.id,
    kind: document.kind,
    format: document.format,
    title: document.title,
    year: document.year,
    poster: document.poster,
    posterOriginal: document.posterOriginal ?? null,
    rating: document.rating,
    votes: document.votes,
    genres: document.genres,
    site: siteForLibrary(prepared.library),
    score: scoreValue,
  };
}

export function createLocalSearch(store: Store): SearchEngine {
  let cached: readonly Prepared[] | null = null;

  async function load(): Promise<readonly Prepared[]> {
    if (cached !== null) return cached;
    const documents = await store.readSearchDocuments();
    if (!documents.ok) throw new Error(documents.error);
    cached = documents.value.map(prepare);
    return cached;
  }

  return {
    async save(): Promise<Result<void>> {
      cached = null;
      return ok(undefined);
    },

    async search(query): Promise<Result<SearchPage>> {
      try {
        const prepared = await load();
        const queryText = normalizeTitle(query.q);
        const tokens = queryText.split(' ').filter((token) => token !== '');
        const wantedGenres = (query.genres ?? []).map((genre) => normalizeTitle(genre));

        const hits: { prepared: Prepared; score: number }[] = [];
        for (const item of prepared) {
          if (!matchesFilters(item, query, wantedGenres)) continue;
          const value = queryText === '' ? 1 : score(item, queryText, tokens);
          if (value > 0) hits.push({ prepared: item, score: value });
        }

        hits.sort((left, right) => {
          if (left.score !== right.score) return right.score - left.score;
          const ratingLeft = left.prepared.document.rating ?? 0;
          const ratingRight = right.prepared.document.rating ?? 0;
          if (ratingLeft !== ratingRight) return ratingRight - ratingLeft;
          return (right.prepared.document.year ?? 0) - (left.prepared.document.year ?? 0);
        });

        const start = (query.page - 1) * query.limit;
        const page: SearchPage = {
          items: hits.slice(start, start + query.limit).map((hit) => toHit(hit.prepared, hit.score)),
          total: hits.length,
        };
        return ok(page);
      } catch (error) {
        return fail(errorMessage(error));
      }
    },
  };
}
