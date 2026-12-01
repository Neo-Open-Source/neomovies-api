import type { Candidate, ExternalIds, Signal } from './domain';
import { mergeExternalIds } from './domain';
import { canonicalKey, keyPriority, normalizeTitle } from './normalize';

type MutableCandidate = Candidate;
type Index = {
  byKey: Map<string, MutableCandidate>;
  byId: Map<string, MutableCandidate>;
  byTitle: Map<string, MutableCandidate>;
};

function idKeys(ids: ExternalIds): string[] {
  return [
    ['yani', ids.yani],
    ['shikimori', ids.shikimori],
    ['mal', ids.mal],
    ['kp', ids.kp],
    ['imdb', ids.imdb],
    ['tmdb', ids.tmdb],
  ].flatMap(([provider, value]) =>
    value === null ? [] : [`${String(provider)}:${String(value)}`],
  );
}

function titleKey(candidate: Candidate): string {
  return `${normalizeTitle(candidate.title)}|${candidate.year ?? 'unknown'}`;
}

function add(index: Index, candidate: MutableCandidate): void {
  index.byKey.set(candidate.key, candidate);
  index.byKey.set(canonicalKey(candidate.externalIds, candidate.title, candidate.year), candidate);
  for (const id of idKeys(candidate.externalIds)) index.byId.set(id, candidate);
  index.byTitle.set(titleKey(candidate), candidate);
}

function find(index: Index, candidate: Candidate): MutableCandidate | undefined {
  const byKey = index.byKey.get(
    canonicalKey(candidate.externalIds, candidate.title, candidate.year),
  );
  if (byKey !== undefined) return byKey;
  for (const id of idKeys(candidate.externalIds)) {
    const match = index.byId.get(id);
    if (match !== undefined) return match;
  }
  return index.byTitle.get(titleKey(candidate));
}

function mergeSignals(target: Signal[], source: Signal[]): void {
  for (const signal of source) {
    const position = target.findIndex((item) => item.source === signal.source);
    const current = position === -1 ? undefined : target[position];
    if (current === undefined) {
      target.push({ ...signal });
      continue;
    }
    if (
      signal.position < current.position ||
      (signal.position === current.position && signal.capturedAt > current.capturedAt)
    ) {
      target[position] = { ...signal };
    }
  }
}

function absorb(target: MutableCandidate, source: Candidate): void {
  mergeExternalIds(target.externalIds, source.externalIds);
  mergeSignals(target.signals, source.signals);
  if (target.poster === null) target.poster = source.poster;
  if (target.originalTitle === null) target.originalTitle = source.originalTitle;
  if (target.description === null) target.description = source.description;
  if (target.year === null) target.year = source.year;
  if (target.releaseDate === null) target.releaseDate = source.releaseDate;
  if (
    source.rating !== null &&
    (target.rating === null || (source.votes ?? 0) > (target.votes ?? 0))
  ) {
    target.rating = source.rating;
    target.votes = source.votes;
  }
  for (const genre of source.genres) {
    if (!target.genres.includes(genre)) target.genres.push(genre);
  }
  if (keyPriority(source.key) < keyPriority(target.key)) target.key = source.key;
  if (source.status === 'anons') target.status = 'anons';
  else if (source.status === 'ongoing' && target.status === 'released') target.status = 'ongoing';
}

export function mergeCandidates(candidates: readonly Candidate[]): Candidate[] {
  const merged: MutableCandidate[] = [];
  const index: Index = { byKey: new Map(), byId: new Map(), byTitle: new Map() };
  for (const candidate of candidates) {
    const match = find(index, candidate);
    if (match === undefined) {
      const copy: MutableCandidate = {
        ...candidate,
        externalIds: { ...candidate.externalIds },
        signals: [...candidate.signals],
        genres: [...candidate.genres],
        tags: [...candidate.tags],
        countries: [...candidate.countries],
      };
      merged.push(copy);
      add(index, copy);
      continue;
    }
    absorb(match, candidate);
    add(index, match);
  }
  return merged;
}
