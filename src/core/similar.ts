import type { MediaFormat, MediaKind, MediaStatus } from './domain';

export type SimilarTarget = {
  id: number;
  kind: MediaKind;
  format: MediaFormat | null;
  genres: string[];
  year: number | null;
  rating: number | null;
  votes: number | null;
};

export type SimilarCandidate = SimilarTarget & {
  title: string;
  poster: string | null;
  posterOriginal?: string | null;
  status: MediaStatus;
};

const SPECIAL_TITLE = /спешл|special/i;

export type SimilarQuery = {
  id: number;
  kind: MediaKind;
  format: MediaFormat | null;
  genres: string[];
  year: number | null;
  limit: number;
};

export const SIMILAR_POOL = 600;

export function similarQuery(target: SimilarTarget, limit = SIMILAR_POOL): SimilarQuery {
  return {
    id: target.id,
    kind: target.kind,
    format: target.format,
    genres: target.genres,
    year: target.year,
    limit,
  };
}

export function rankSimilar(
  target: SimilarTarget,
  candidates: readonly SimilarCandidate[],
  limit = 12,
): SimilarCandidate[] {
  const pool = candidates.filter(
    (item) =>
      item.id !== target.id &&
      item.poster !== null &&
      item.status !== 'anons' &&
      item.year !== null &&
      item.year <= new Date().getFullYear() &&
      !(
        target.format !== 'SPECIAL' &&
        (item.format === 'SPECIAL' ||
          item.format === 'SHORT_TV' ||
          item.format === 'SHORT_MOVIE' ||
          SPECIAL_TITLE.test(item.title))
      ),
  );
  const documentFrequency = new Map<string, number>();
  for (const item of pool) {
    for (const genre of new Set(item.genres)) {
      documentFrequency.set(genre, (documentFrequency.get(genre) ?? 0) + 1);
    }
  }
  const idf = (genre: string): number =>
    Math.log((pool.length + 1) / ((documentFrequency.get(genre) ?? 0) + 1)) + 1;

  const targetWeight = target.genres.reduce((sum, genre) => sum + idf(genre), 0);
  const scored = pool
    .map((item) => {
      const shared = item.genres.filter((genre) => target.genres.includes(genre));
      const candidateWeight = item.genres.reduce((sum, genre) => sum + idf(genre), 0);
      const genreScore =
        targetWeight > 0 && candidateWeight > 0
          ? shared.reduce((sum, genre) => sum + idf(genre), 0) /
            Math.sqrt(targetWeight * candidateWeight)
          : 0;
      const votes = item.votes ?? 0;
      const quality = ((votes / (votes + 25_000)) * (item.rating ?? 0)) / 10;
      const yearGap =
        target.year !== null && item.year !== null ? Math.abs(item.year - target.year) : 0;
      const score =
        genreScore * 2 +
        (item.kind === target.kind ? 0.5 : 0) +
        (item.format !== null && item.format === target.format ? 0.3 : 0) +
        Math.exp(-yearGap / 8) * 0.3 +
        quality * 0.4;
      return { item, score, shared: shared.length };
    })
    .sort((a, b) => b.score - a.score || (b.item.rating ?? 0) - (a.item.rating ?? 0));
  // Titles seeded from the player catalog can have no genres at all; without
  // this fallback their detail page never shows similar titles.
  const matching = scored.filter((entry) => entry.shared > 0);
  return (matching.length > 0 ? matching : scored).slice(0, limit).map((entry) => entry.item);
}
