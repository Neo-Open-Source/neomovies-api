import type { Feed, FeedInput } from './domain';

const DAY = 86_400_000;
const SIGNAL_WEIGHT: Record<string, number> = {
  'yani-views': 1,
  'shikimori-popularity': 0.9,
  'yani-top': 0.25,
  'shikimori-score': 0.35,
  'yani-id': 0.4,
};
const BAYES_PRIOR = 25_000;
const MIN_TOP_VOTES = 1_000;

function positionScore(position: number): number {
  return 1 / Math.sqrt(Math.max(1, position));
}

function decay(capturedAt: number, now: number): number {
  return 2 ** (-(now - capturedAt) / DAY / 45);
}

function premiereBoost(input: FeedInput, now: number): number {
  if (input.releaseDate === null) return 1;
  const released = Date.parse(input.releaseDate);
  if (!Number.isFinite(released)) return 1;
  const ageDays = (now - released) / DAY;
  return ageDays >= -30 && ageDays <= 14 ? 1.8 : 1;
}

function signalWeight(source: string): number {
  const known = SIGNAL_WEIGHT[source];
  if (known !== undefined) return known;
  return source.startsWith('tmdb-') ? 0.8 : 0;
}

function popularScore(input: FeedInput, now: number): number {
  const signals = input.signals.reduce((total, signal) => {
    const weight = signalWeight(signal.source);
    return total + weight * positionScore(signal.position) * decay(signal.capturedAt, now);
  }, 0);
  return signals * premiereBoost(input, now);
}

function topScore(input: FeedInput, poolMean: number): number {
  const votes = input.votes ?? 0;
  const rating = input.rating ?? 0;
  return (
    (votes / (votes + BAYES_PRIOR)) * rating + (BAYES_PRIOR / (votes + BAYES_PRIOR)) * poolMean
  );
}

function orderedIds(
  inputs: readonly FeedInput[],
  score: (input: FeedInput) => number,
  limit: number,
): number[] {
  return inputs
    .map((input) => ({ id: input.id, value: score(input) }))
    .filter((item) => Number.isFinite(item.value) && item.value > 0)
    .sort((a, b) => b.value - a.value || b.id - a.id)
    .slice(0, limit)
    .map((item) => item.id);
}

function tmdbPosition(input: FeedInput, feed: Feed): number | null {
  let best: number | null = null;
  for (const signal of input.signals) {
    if (!signal.source.startsWith(`tmdb-${feed}-`)) continue;
    if (best === null || signal.position < best) best = signal.position;
  }
  return best;
}

function byTmdbPosition(inputs: readonly FeedInput[], feed: Feed, limit: number): number[] {
  return inputs
    .flatMap((input) => {
      const position = tmdbPosition(input, feed);
      return position === null ? [] : [{ id: input.id, position }];
    })
    .sort((a, b) => a.position - b.position || a.id - b.id)
    .slice(0, limit)
    .map((item) => item.id);
}

function isAnime(input: FeedInput): boolean {
  return input.kind === 'anime' || input.kind === 'dorama';
}

const ANIME_SHARE = 3;
const MOVIE_SHARE = 2;

function interleave(anime: readonly number[], movies: readonly number[], limit: number): number[] {
  const result: number[] = [];
  let animeIndex = 0;
  let movieIndex = 0;
  while (result.length < limit && (animeIndex < anime.length || movieIndex < movies.length)) {
    for (let step = 0; step < ANIME_SHARE && result.length < limit; step += 1) {
      const id = anime[animeIndex];
      animeIndex += 1;
      if (id !== undefined) result.push(id);
    }
    for (let step = 0; step < MOVIE_SHARE && result.length < limit; step += 1) {
      const id = movies[movieIndex];
      movieIndex += 1;
      if (id !== undefined) result.push(id);
    }
  }
  return result;
}

export function rankFeeds(inputs: readonly FeedInput[], now: number): Record<Feed, number[]> {
  const topPool = inputs.filter(
    (input) => (input.rating ?? 0) > 0 && (input.votes ?? 0) >= MIN_TOP_VOTES,
  );
  const poolMean =
    topPool.length === 0
      ? 0
      : topPool.reduce((total, input) => total + (input.rating ?? 0), 0) / topPool.length;
  const fresh = inputs.filter((input) => input.lastPlayerAt !== null);

  const popularAnime = orderedIds(
    inputs.filter(isAnime),
    (input) => popularScore(input, now),
    2_000,
  );
  const popularMovies = byTmdbPosition(
    inputs.filter((input) => !isAnime(input)),
    'popular',
    2_000,
  );

  const topAnime = orderedIds(topPool.filter(isAnime), (input) => topScore(input, poolMean), 250);
  const topMovies = byTmdbPosition(
    inputs.filter((input) => !isAnime(input)),
    'top250',
    250,
  );

  return {
    popular: interleave(popularAnime, popularMovies, 4_000),
    top250: interleave(topAnime, topMovies, 500),
    fresh: fresh
      .slice()
      .sort(
        (a, b) =>
          (b.lastPlayerAt ?? 0) - (a.lastPlayerAt ?? 0) ||
          (b.year ?? 0) - (a.year ?? 0) ||
          b.id - a.id,
      )
      .slice(0, 500)
      .map((input) => input.id),
  };
}
