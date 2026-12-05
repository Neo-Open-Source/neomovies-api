import type {
  Candidate,
  Character,
  EpisodeImage,
  Franchise,
  MediaDetail,
  Player,
} from '../../../core/domain';
import { libraryFor } from '../../../core/domain';
import {
  episodeRange,
  lastSeason,
  lastSeasonEpisode,
  latestEpisodeRange,
  newestEpisode,
} from '../../../core/episodes';
import { publicId } from '../../../core/public-id';
import { errorMessage, fail, ok, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { num } from '../rows';
import { type Arg, apply, chunks, idsForKeys, type Stmt } from './sql';
import {
  CHARACTER_INSERT,
  EPISODE_IMAGE_INSERT,
  EXTERNAL_UPSERT,
  externalPairs,
  FRANCHISE_ENTRY_INSERT,
  FRANCHISE_UPSERT,
  imagePair,
  MEDIA_DETAIL_UPDATE,
  MEDIA_UPSERT,
  PLAYER_INSERT,
  RATING_UPSERT,
  SIGNAL_UPSERT,
} from './statements';

export async function upsertCandidates(
  sql: Sql,
  candidates: readonly Candidate[],
  now: number,
): Promise<Result<number>> {
  const written = await writeCandidates(sql, candidates, now, null, null);
  return written.ok ? ok(written.value.size) : fail(written.error);
}

export async function seedCandidates(
  sql: Sql,
  candidates: readonly Candidate[],
  now: number,
  taken: Set<number>,
): Promise<Result<Map<string, number>>> {
  return writeCandidates(sql, candidates, now, taken, now);
}

async function writeCandidates(
  sql: Sql,
  candidates: readonly Candidate[],
  now: number,
  taken: Set<number> | null,
  seededAt: number | null,
): Promise<Result<Map<string, number>>> {
  const ids = new Map<string, number>();
  if (candidates.length === 0) return ok(ids);

  let pool = taken;
  if (pool === null) {
    const loaded = await readPublicIds(sql);
    if (!loaded.ok) return fail(loaded.error);
    pool = loaded.value;
  }

  for (const chunk of chunks(candidates, 300)) {
    try {
      const results = await sql.batch(
        chunk.map((candidate) => ({
          sql: MEDIA_UPSERT,
          args: mediaArgs(candidate, now, publicId(pool), seededAt),
        })),
      );
      for (const result of results) {
        const row = result.rows[0];
        if (row !== undefined) ids.set(String(row.key), Number(row.id));
      }
    } catch (error) {
      return fail(errorMessage(error));
    }
  }

  const statements: Stmt[] = [];
  for (const candidate of candidates) {
    const mediaId = ids.get(candidate.key);
    if (mediaId === undefined) continue;

    for (const [provider, externalId] of externalPairs(candidate.externalIds)) {
      statements.push({ sql: EXTERNAL_UPSERT, args: { mediaId, provider, externalId } });
    }
    if (candidate.rating !== null) {
      statements.push({
        sql: RATING_UPSERT,
        args: { mediaId, value: candidate.rating, votes: candidate.votes ?? 0 },
      });
    }
    for (const signal of candidate.signals) {
      statements.push({
        sql: SIGNAL_UPSERT,
        args: {
          mediaId,
          source: signal.source,
          position: signal.position,
          weight: signal.weight,
          capturedAt: signal.capturedAt,
        },
      });
    }
  }

  const applied = await apply(sql, statements, 400);
  return applied.ok ? ok(ids) : fail(applied.error);
}

export async function readPublicIds(sql: Sql): Promise<Result<Set<number>>> {
  try {
    const existing = await sql.execute({
      sql: 'SELECT public_id FROM media WHERE public_id IS NOT NULL',
      args: [],
    });
    return ok(
      new Set(
        existing.rows.map((row) => num(row.public_id)).filter((id): id is number => id !== null),
      ),
    );
  } catch (error) {
    return fail(errorMessage(error));
  }
}

function mediaArgs(
  candidate: Candidate,
  now: number,
  id: number,
  seededAt: number | null,
): Record<string, Arg> {
  const poster = imagePair(candidate.poster);
  return {
    key: candidate.key,
    publicId: id,
    kind: candidate.kind,
    format: candidate.format,
    library: libraryFor(candidate.kind, candidate.countries),
    title: candidate.title,
    originalTitle: candidate.originalTitle,
    year: candidate.year,
    poster: poster.url,
    posterOriginal: poster.original,
    description: candidate.description,
    ageRating: candidate.ageRating,
    status: candidate.status,
    rating: candidate.rating,
    votes: candidate.votes,
    releaseDate: candidate.releaseDate,
    genres: JSON.stringify(candidate.genres),
    countries: JSON.stringify(candidate.countries),
    tags: JSON.stringify(candidate.tags),
    runtime: null,
    externalIds: JSON.stringify(candidate.externalIds),
    detailAt: seededAt,
    createdAt: now,
    updatedAt: now,
  };
}

export async function upsertDetails(
  sql: Sql,
  items: readonly { key: string; detail: MediaDetail; visible: boolean }[],
  now: number,
): Promise<Result<number>> {
  if (items.length === 0) return ok(0);

  const resolved = await idsForKeys(
    sql,
    items.map((item) => item.key),
  );
  if (!resolved.ok) return fail(resolved.error);
  const ids = resolved.value;

  const statements: Stmt[] = [];
  for (const item of items) {
    const mediaId = ids.get(item.key);
    if (mediaId === undefined) continue;
    statements.push({ sql: MEDIA_DETAIL_UPDATE, args: detailArgs(item, mediaId, now) });
    statements.push(...playerStatements(mediaId, item.detail.players));
    statements.push(...characterStatements(mediaId, item.detail.characters));
    statements.push(...episodeImageStatements(mediaId, item.detail.episodeImages));
    statements.push(...franchiseStatements(item.detail.franchise));
  }

  const applied = await apply(sql, statements);
  return applied.ok ? ok(ids.size) : fail(applied.error);
}

function detailArgs(
  item: { key: string; detail: MediaDetail; visible: boolean },
  mediaId: number,
  now: number,
): Record<string, Arg> {
  const { detail } = item;
  const dated = detail.players.filter((player) => player.addedAt > 0);
  const known = dated.length > 0 ? dated : detail.players;
  const { addedAt: lastPlayerAt, episode: playerEpisode } = newestEpisode(
    known,
    detail.airedEpisodes,
  );
  const added = latestEpisodeRange(known);
  const banner = imagePair(detail.banner);
  const hasExternal = Object.values(detail.externalIds).some((value) => value !== null);

  return {
    mediaId,
    ratings: JSON.stringify(detail.ratings),
    aliases: JSON.stringify(detail.aliases),
    externalIds: hasExternal ? JSON.stringify(detail.externalIds) : null,
    runtime: detail.runtime,
    banner: banner.url,
    bannerOriginal: banner.original,
    visible: item.visible ? 1 : 0,
    detailAt: now,
    lastPlayerAt,
    lastEpisode: Math.max(playerEpisode ?? 0, detail.airedEpisodes ?? 0) || null,
    firstEpisode: episodeRange(known).from,
    addedFrom: added.from,
    addedTo: added.to,
    lastSeason: lastSeason(detail.players),
    lastSeasonEpisode: lastSeasonEpisode(detail.players),
    detailCountries: detail.countries.length > 0 ? JSON.stringify(detail.countries) : null,
    franchiseKey: detail.franchise?.key ?? null,
    nextEpisodeAt: detail.nextEpisodeAt,
    nextEpisode: detail.nextEpisode,
    nextEpisodeFinale: detail.nextEpisodeFinale ? 1 : 0,
    status: detail.status,
    totalSeasons: detail.totalSeasons,
    totalEpisodes: detail.totalEpisodes,
    titleEn: detail.titleEn,
    titleUk: detail.titleUk,
    updatedAt: now,
  };
}

function playerStatements(mediaId: number, players: readonly Player[]): Stmt[] {
  const statements: Stmt[] = [
    { sql: 'DELETE FROM media_source WHERE media_id=@mediaId', args: { mediaId } },
  ];
  for (const player of players) {
    statements.push({
      sql: PLAYER_INSERT,
      args: {
        mediaId,
        provider: player.provider,
        translation: player.translation,
        url: player.url,
        season: player.season,
        episode: player.episode,
        addedAt: player.addedAt,
      },
    });
  }
  return statements;
}

function characterStatements(mediaId: number, characters: readonly Character[]): Stmt[] {
  const statements: Stmt[] = [
    { sql: 'DELETE FROM media_character WHERE media_id=@mediaId', args: { mediaId } },
  ];
  for (const character of characters) {
    const image = imagePair(character.image);
    const vaImage = imagePair(character.vaImage);
    statements.push({
      sql: CHARACTER_INSERT,
      args: {
        mediaId,
        characterId: character.id,
        name: character.name,
        russian: character.russian,
        image: image.url,
        imageOriginal: image.original,
        role: character.role,
        seiyuu: character.seiyuu,
        vaImage: vaImage.url,
        vaImageOriginal: vaImage.original,
      },
    });
  }
  return statements;
}

function episodeImageStatements(mediaId: number, images: readonly EpisodeImage[]): Stmt[] {
  const statements: Stmt[] = [
    { sql: 'DELETE FROM media_episode_image WHERE media_id=@mediaId', args: { mediaId } },
  ];
  for (const image of images) {
    statements.push({
      sql: EPISODE_IMAGE_INSERT,
      args: {
        mediaId,
        season: image.season ?? 0,
        episode: image.episode ?? 0,
        url: image.url,
        urlOriginal: image.original,
      },
    });
  }
  return statements;
}

function franchiseStatements(franchise: Franchise | null): Stmt[] {
  if (franchise === null) return [];
  const statements: Stmt[] = [
    { sql: FRANCHISE_UPSERT, args: { key: franchise.key, title: franchise.title } },
    {
      sql: 'DELETE FROM franchise_entry WHERE franchise_id=(SELECT id FROM franchise WHERE key=@key)',
      args: { key: franchise.key },
    },
  ];
  for (const entry of franchise.entries) {
    const poster = imagePair(entry.poster);
    const external: [string, string] =
      entry.externalIds.yani !== null
        ? ['yani', String(entry.externalIds.yani)]
        : entry.externalIds.mal !== null
          ? ['mal', String(entry.externalIds.mal)]
          : ['shikimori', String(entry.externalIds.shikimori ?? '')];
    statements.push({
      sql: FRANCHISE_ENTRY_INSERT,
      args: {
        key: franchise.key,
        position: entry.position,
        title: entry.title,
        year: entry.year,
        poster: poster.url,
        posterOriginal: poster.original,
        provider: external[0],
        externalId: external[1],
        relation: entry.relation,
      },
    });
  }
  return statements;
}
