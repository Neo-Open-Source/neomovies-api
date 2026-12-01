import type { FeedCard, MediaKind, MediaStatus } from '../../core/domain';
import { MEDIA_KINDS, MEDIA_STATUSES, siteForKind } from '../../core/domain';
import { externalIds, genreList } from './codec';

export type Cell = string | number | bigint | Uint8Array | ArrayBuffer | null | undefined;

export function collect<T>(
  rows: readonly Record<string, Cell>[],
  map: (row: Record<string, Cell>) => T | null,
): T[] {
  const result: T[] = [];
  for (const row of rows) {
    const value = map(row);
    if (value !== null) result.push(value);
  }
  return result;
}

export function text(value: Cell): string | null {
  return typeof value === 'string' ? value : null;
}

export function num(value: Cell): number | null {
  return typeof value === 'number' ? value : null;
}

export function mediaKind(value: Cell): MediaKind {
  const raw = text(value);
  return MEDIA_KINDS.includes(raw as MediaKind) ? (raw as MediaKind) : 'movie';
}

export function status(value: Cell): MediaStatus {
  const raw = text(value) ?? 'released';
  return MEDIA_STATUSES.includes(raw as MediaStatus) ? (raw as MediaStatus) : 'released';
}

const NEWEST_DATED = `(SELECT MAX(a.added_at) FROM media_source a
  WHERE a.media_id=m.id AND a.episode>0 AND a.added_at>0)`;

export const FEED_COLUMNS = `m.public_id, m.kind, m.format, m.title, m.original_title, m.year,
  m.poster, m.poster_original, m.description, m.age_rating, m.rating, m.votes, m.status, m.genres,
  m.external_ids, m.last_player_at, m.last_episode, m.first_episode,
  (SELECT MIN(s.episode) FROM media_source s
    WHERE s.media_id=m.id AND s.episode>0 AND s.added_at=${NEWEST_DATED}) AS added_from,
  (SELECT MAX(s.episode) FROM media_source s
    WHERE s.media_id=m.id AND s.episode>0 AND s.added_at=${NEWEST_DATED}) AS added_to`;

export function feedCardFromRow(row: Record<string, Cell>): FeedCard | null {
  const id = num(row.public_id);
  const title = text(row.title);
  const kind = text(row.kind);
  if (id === null || title === null || kind === null) return null;
  return {
    id,
    kind: kind as FeedCard['kind'],
    format: text(row.format) as FeedCard['format'],
    title,
    originalTitle: text(row.original_title),
    year: num(row.year),
    poster: text(row.poster),
    posterOriginal: text(row.poster_original),
    description: text(row.description),
    ageRating: text(row.age_rating),
    rating: num(row.rating),
    votes: num(row.votes),
    status: status(row.status),
    genres: genreList(text(row.genres)),
    externalIds: externalIds(text(row.external_ids)),
    addedAt: num(row.last_player_at),
    lastEpisode: num(row.last_episode),
    firstEpisode: num(row.first_episode),
    addedFrom: num(row.added_from),
    addedTo: num(row.added_to),
    site: siteForKind(kind as FeedCard['kind']),
  };
}
