import type { DetailCard, DetailPayload } from '../../../core/detail-page';
import { detailFacts, detailNames, originalTitleOf } from '../../../core/detail-page';
import type { Media } from '../../../core/domain';
import { ok, type Result } from '../../../core/result';
import { rankSimilar, similarQuery } from '../../../core/similar';
import type { Sql } from '../client';
import { readSimilarCandidates } from '../search';
import { findMediaByExternalBatch } from './lookup';
import { readMedia } from './media';

const CARD_LIMIT = 12;

export async function readDetail(
  sql: Sql,
  id: number,
): Promise<Result<DetailPayload | null>> {
  const mediaResult = await readMedia(sql, id, { players: false });
  if (!mediaResult.ok) return mediaResult;
  const media = mediaResult.value;
  if (media === null) return ok(null);

  const [franchise, similar] = await Promise.all([
    readFranchiseCards(sql, media),
    readSimilarCards(sql, media),
  ]);
  if (!franchise.ok) return franchise;
  if (!similar.ok) return similar;

  const originalTitle = originalTitleOf(media);
  const facts = detailFacts(media);
  return ok({
    id: media.id,
    kind: media.kind,
    format: media.format,
    title: media.title,
    originalTitle,
    poster: media.poster,
    posterOriginal: media.posterOriginal ?? null,
    banner: media.banner,
    bannerOriginal: media.bannerOriginal ?? null,
    description: media.description,
    ageRating: media.ageRating,
    rating: media.rating,
    votes: media.votes,
    year: media.year,
    status: media.status,
    genres: media.genres,
    seasons: facts.seasons,
    episodes: facts.episodes,
    minutes: facts.minutes,
    names: detailNames(media, originalTitle),
    characters: {
      main: media.characters.filter((character) => character.role === 'main'),
      support: media.characters.filter((character) => character.role === 'support'),
    },
    franchise: franchise.value,
    similar: similar.value,
  });
}

async function readFranchiseCards(sql: Sql, media: Media): Promise<Result<DetailCard[]>> {
  const entries = media.franchise?.entries.slice(0, CARD_LIMIT) ?? [];
  if (entries.length === 0) return ok([]);

  const found = await findMediaByExternalBatch(
    sql,
    'yani',
    entries.flatMap((entry) => (entry.externalIds.yani === null ? [] : [entry.externalIds.yani])),
    entries.map((entry) => entry.title),
  );
  if (!found.ok) return found;

  const byYani = new Map(found.value.map((item) => [item.externalIds.yani, item]));
  const byTitle = new Map(found.value.map((item) => [item.title.toLowerCase(), item]));
  const currentYear = new Date().getFullYear();

  return ok(
    entries.flatMap((entry) => {
      const match =
        (entry.externalIds.yani === null ? undefined : byYani.get(entry.externalIds.yani)) ??
        byTitle.get(entry.title.toLowerCase());
      const year = match?.year ?? entry.year;
      const poster = match?.poster ?? entry.poster;
      if (poster === null || (year !== null && year > currentYear)) return [];
      return [
        {
          id: match?.id ?? null,
          kind: match?.kind ?? 'anime',
          format: match?.format ?? null,
          title: entry.title,
          year,
          poster,
          posterOriginal: match?.posterOriginal ?? entry.posterOriginal ?? null,
          rating: match?.rating ?? 0,
          genres: match?.genres ?? [],
          badge: entry.relation,
          rank: entry.position,
        },
      ];
    }),
  );
}

async function readSimilarCards(sql: Sql, media: Media): Promise<Result<DetailCard[]>> {
  const candidates = await readSimilarCandidates(sql, similarQuery(media));
  if (!candidates.ok) return candidates;
  return ok(
    rankSimilar(media, candidates.value, CARD_LIMIT).map((item) => ({
      id: item.id,
      kind: item.kind,
      format: item.format,
      title: item.title,
      year: item.year,
      poster: item.poster,
      posterOriginal: item.posterOriginal ?? null,
      rating: item.rating ?? 0,
      genres: item.genres,
      badge: null,
      rank: null,
    })),
  );
}
