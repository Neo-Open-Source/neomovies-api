import type { Candidate, Feed, LocalizedText, MediaDetail, Player } from '../../core/domain';
import { episodeRange, newestEpisode } from '../../core/episodes';
import { proxyImage } from '../../core/image-proxy';
import { publicId } from '../../core/public-id';
import { errorMessage, fail, ok, type Result } from '../../core/result';
import type { Sql } from './client';
import { num } from './rows';

type Arg = string | number | null;
type Stmt = { sql: string; args: Record<string, Arg> };

function imagePair(raw: string | null): { url: string | null; original: string | null } {
  if (raw === null) return { url: null, original: null };
  const proxied = proxyImage(raw);
  return { url: proxied?.url ?? raw, original: proxied?.original ?? null };
}

const MEDIA_UPSERT = `INSERT INTO media
  (key, kind, format, title, original_title, year, poster, poster_original, description, age_rating, status, rating, votes,
   release_date, genres, countries, tags, aliases, runtime, external_ids, visible, created_at, updated_at, public_id)
  VALUES (@key, @kind, @format, @title, @originalTitle, @year, @poster, @posterOriginal, @description, @ageRating, @status,
          @rating, @votes, @releaseDate, @genres, @countries, @tags, '[]', @runtime, @externalIds, 0, @createdAt, @updatedAt, @publicId)
  ON CONFLICT(key) DO UPDATE SET
    kind=excluded.kind, format=excluded.format, title=excluded.title,
    original_title=COALESCE(excluded.original_title, media.original_title),
    year=COALESCE(excluded.year, media.year), poster=COALESCE(excluded.poster, media.poster),
    poster_original=COALESCE(excluded.poster_original, media.poster_original),
    description=COALESCE(excluded.description, media.description),
    age_rating=COALESCE(excluded.age_rating, media.age_rating), status=excluded.status,
    rating=COALESCE(excluded.rating, media.rating), votes=COALESCE(excluded.votes, media.votes),
    release_date=COALESCE(excluded.release_date, media.release_date), genres=excluded.genres,
    tags=excluded.tags,
    countries=CASE WHEN excluded.countries<>'[]' THEN excluded.countries ELSE media.countries END,
    external_ids=excluded.external_ids, updated_at=excluded.updated_at
  RETURNING id, key`;

const EXTERNAL_UPSERT = `INSERT INTO media_external(media_id, provider, external_id)
  VALUES(@mediaId, @provider, @externalId)
  ON CONFLICT(media_id, provider) DO UPDATE SET external_id=excluded.external_id`;

const RATING_UPSERT = `INSERT INTO media_rating(media_id, source, value, votes)
  VALUES(@mediaId, 'catalog', @value, @votes)
  ON CONFLICT(media_id, source) DO UPDATE SET value=excluded.value, votes=excluded.votes`;

const SIGNAL_UPSERT = `INSERT INTO media_signal(media_id, source, position, weight, captured_at)
  VALUES(@mediaId, @source, @position, @weight, @capturedAt)
  ON CONFLICT(media_id, source) DO UPDATE SET
    position=excluded.position, weight=excluded.weight, captured_at=excluded.captured_at`;

const MEDIA_DETAIL_UPDATE = `UPDATE media SET
  ratings=@ratings, aliases=@aliases, runtime=@runtime, banner=@banner, banner_original=@bannerOriginal, visible=@visible,
  external_ids=COALESCE(@externalIds, media.external_ids),
  detail_at=@detailAt, last_player_at=@lastPlayerAt, last_episode=@lastEpisode, first_episode=@firstEpisode,
  countries=COALESCE(@detailCountries, media.countries),
  franchise_key=@franchiseKey, next_episode_at=@nextEpisodeAt, next_episode=@nextEpisode,
  title_en=@titleEn, title_uk=@titleUk, updated_at=@updatedAt
  WHERE id=@mediaId`;

const PLAYER_INSERT = `INSERT OR IGNORE INTO media_source
  (media_id, provider, translation, url, season, episode, added_at)
  VALUES(@mediaId, @provider, @translation, @url, @season, @episode, @addedAt)`;

const PLAYER_META_UPDATE = `UPDATE media SET
  last_player_at=COALESCE(@lastPlayerAt, media.last_player_at),
  last_episode=COALESCE(@lastEpisode, media.last_episode),
  first_episode=COALESCE(@firstEpisode, media.first_episode),
  updated_at=@updatedAt WHERE id=@mediaId`;

const CHARACTER_INSERT = `INSERT OR IGNORE INTO media_character
  (media_id, character_id, name, russian, image, image_original, role, seiyuu, va_image, va_image_original)
  VALUES(@mediaId, @characterId, @name, @russian, @image, @imageOriginal, @role, @seiyuu, @vaImage, @vaImageOriginal)`;

const EPISODE_IMAGE_INSERT = `INSERT OR REPLACE INTO media_episode_image
  (media_id, episode, url, url_original) VALUES(@mediaId, @episode, @url, @urlOriginal)`;

const FRANCHISE_UPSERT = `INSERT INTO franchise(key, title) VALUES(@key, @title)
  ON CONFLICT(key) DO UPDATE SET title=excluded.title`;

const FRANCHISE_ENTRY_INSERT = `INSERT INTO franchise_entry
  (franchise_id, position, title, year, poster, poster_original, external_provider, external_id, relation)
  VALUES((SELECT id FROM franchise WHERE key=@key), @position, @title, @year, @poster, @posterOriginal, @provider, @externalId, @relation)`;

function message(error: unknown): string {
  return errorMessage(error);
}

function chunks<T>(items: readonly T[], size: number): T[][] {
  const result: T[][] = [];
  for (let index = 0; index < items.length; index += size)
    result.push(items.slice(index, index + size));
  return result;
}

async function apply(sql: Sql, statements: readonly Stmt[]): Promise<Result<void>> {
  for (const chunk of chunks(statements, 80)) {
    try {
      await sql.batch(chunk);
    } catch (error) {
      return fail(message(error));
    }
  }
  return ok(undefined);
}

export async function upsertCandidates(
  sql: Sql,
  candidates: readonly Candidate[],
  now: number,
): Promise<Result<number>> {
  if (candidates.length === 0) return ok(0);
  const existing = await sql.execute({
    sql: 'SELECT public_id FROM media WHERE public_id IS NOT NULL',
    args: [],
  });
  const taken = new Set(existing.rows.map((row) => Number(row.public_id)).filter(Number.isFinite));
  const ids = new Map<string, number>();
  for (const chunk of chunks(candidates, 80)) {
    try {
      const results = await sql.batch(
        chunk.map((candidate) => {
          const poster = imagePair(candidate.poster);
          return {
            sql: MEDIA_UPSERT,
            args: {
              key: candidate.key,
              publicId: publicId(taken),
              kind: candidate.kind,
              format: candidate.format,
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
              createdAt: now,
              updatedAt: now,
            },
          };
        }),
      );
      for (const result of results) {
        const row = result.rows[0];
        if (row !== undefined) ids.set(String(row.key), Number(row.id));
      }
    } catch (error) {
      return fail(message(error));
    }
  }

  const statements: Stmt[] = [];
  for (const candidate of candidates) {
    const mediaId = ids.get(candidate.key);
    if (mediaId === undefined) continue;
    const external = [
      ['yani', candidate.externalIds.yani],
      ['shikimori', candidate.externalIds.shikimori],
      ['mal', candidate.externalIds.mal],
      ['kp', candidate.externalIds.kp],
      ['imdb', candidate.externalIds.imdb],
      ['tmdb', candidate.externalIds.tmdb],
    ] as const;
    for (const [provider, value] of external) {
      if (value === null) continue;
      statements.push({
        sql: EXTERNAL_UPSERT,
        args: { mediaId, provider, externalId: String(value) },
      });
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
  const applied = await apply(sql, statements);
  if (!applied.ok) return fail(applied.error);
  return ok(ids.size);
}

export async function upsertDetails(
  sql: Sql,
  items: readonly { key: string; detail: MediaDetail; visible: boolean }[],
  now: number,
): Promise<Result<number>> {
  if (items.length === 0) return ok(0);
  const ids = new Map<string, number>();
  for (const chunk of chunks(items, 80)) {
    const names = chunk.map((_, index) => `@k${index}`).join(',');
    const args: Record<string, Arg> = {};
    chunk.forEach((item, index) => {
      args[`k${index}`] = item.key;
    });
    try {
      const result = await sql.execute({
        sql: `SELECT id, key FROM media WHERE key IN (${names})`,
        args,
      });
      for (const row of result.rows) ids.set(String(row.key), Number(row.id));
    } catch (error) {
      return fail(message(error));
    }
  }

  const statements: Stmt[] = [];
  for (const item of items) {
    const mediaId = ids.get(item.key);
    if (mediaId === undefined) continue;
    const dated = item.detail.players.filter((player) => player.addedAt > 0);
    const known = dated.length > 0 ? dated : item.detail.players;
    const { addedAt: lastPlayerAt, episode: playerEpisode } = newestEpisode(
      known,
      item.detail.airedEpisodes,
    );
    const lastEpisode = Math.max(playerEpisode ?? 0, item.detail.airedEpisodes ?? 0) || null;
    const range = episodeRange(known);
    statements.push({
      sql: MEDIA_DETAIL_UPDATE,
      args: {
        ratings: JSON.stringify(item.detail.ratings),
        aliases: JSON.stringify(item.detail.aliases),
        externalIds: Object.values(item.detail.externalIds).some((value) => value !== null)
          ? JSON.stringify(item.detail.externalIds)
          : null,
        runtime: item.detail.runtime,
        banner: imagePair(item.detail.banner).url,
        bannerOriginal: imagePair(item.detail.banner).original,
        visible: item.visible ? 1 : 0,
        detailAt: now,
        lastPlayerAt,
        lastEpisode,
        firstEpisode: range.from,
        detailCountries:
          item.detail.countries.length > 0 ? JSON.stringify(item.detail.countries) : null,
        franchiseKey: item.detail.franchise?.key ?? null,
        nextEpisodeAt: item.detail.nextEpisodeAt,
        nextEpisode: item.detail.nextEpisode,
        titleEn: item.detail.titleEn,
        titleUk: item.detail.titleUk,
        updatedAt: now,
        mediaId,
      },
    });
    const external = [
      ['yani', item.detail.externalIds.yani],
      ['shikimori', item.detail.externalIds.shikimori],
      ['mal', item.detail.externalIds.mal],
      ['kp', item.detail.externalIds.kp],
      ['imdb', item.detail.externalIds.imdb],
      ['tmdb', item.detail.externalIds.tmdb],
    ] as const;
    for (const [provider, value] of external) {
      if (value === null) continue;
      statements.push({
        sql: EXTERNAL_UPSERT,
        args: { mediaId, provider, externalId: String(value) },
      });
    }
    statements.push({ sql: 'DELETE FROM media_source WHERE media_id=@mediaId', args: { mediaId } });
    for (const player of item.detail.players) {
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
    statements.push({
      sql: 'DELETE FROM media_character WHERE media_id=@mediaId',
      args: { mediaId },
    });
    for (const character of item.detail.characters) {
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
    statements.push({
      sql: 'DELETE FROM media_episode_image WHERE media_id=@mediaId',
      args: { mediaId },
    });
    for (const image of item.detail.episodeImages) {
      statements.push({
        sql: EPISODE_IMAGE_INSERT,
        args: {
          mediaId,
          episode: image.episode ?? 0,
          url: image.url,
          urlOriginal: image.original,
        },
      });
    }
    const franchise = item.detail.franchise;
    if (franchise !== null) {
      statements.push({
        sql: FRANCHISE_UPSERT,
        args: { key: franchise.key, title: franchise.title },
      });
      statements.push({
        sql: 'DELETE FROM franchise_entry WHERE franchise_id=(SELECT id FROM franchise WHERE key=@key)',
        args: { key: franchise.key },
      });
      for (const entry of franchise.entries) {
        const poster = imagePair(entry.poster);
        const external =
          entry.externalIds.yani !== null
            ? (['yani', entry.externalIds.yani] as const)
            : entry.externalIds.mal !== null
              ? (['mal', entry.externalIds.mal] as const)
              : (['shikimori', entry.externalIds.shikimori] as const);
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
            externalId: String(external[1] ?? ''),
            relation: entry.relation,
          },
        });
      }
    }
  }
  const applied = await apply(sql, statements);
  if (!applied.ok) return fail(applied.error);
  return ok(ids.size);
}

export async function writeEpisodeImages(
  sql: Sql,
  items: readonly { key: string; images: readonly import('../../core/domain').EpisodeImage[] }[],
): Promise<Result<number>> {
  const ids = new Map<string, number>();
  for (const chunk of chunks(items, 80)) {
    const names = chunk.map((_, index) => `@k${index}`).join(',');
    const args: Record<string, Arg> = {};
    chunk.forEach((item, index) => {
      args[`k${index}`] = item.key;
    });
    try {
      const result = await sql.execute({
        sql: `SELECT id, key FROM media WHERE key IN (${names})`,
        args,
      });
      for (const row of result.rows) ids.set(String(row.key), Number(row.id));
    } catch (error) {
      return fail(message(error));
    }
  }

  const statements: Stmt[] = [];
  let written = 0;
  for (const item of items) {
    const mediaId = ids.get(item.key);
    if (mediaId === undefined) continue;
    for (const image of item.images) {
      if (image.episode === null || image.episode <= 0) continue;
      statements.push({
        sql: EPISODE_IMAGE_INSERT,
        args: {
          mediaId,
          episode: image.episode,
          url: image.url,
          urlOriginal: image.original,
        },
      });
      written += 1;
    }
  }
  if (statements.length === 0) return ok(0);
  try {
    await sql.batch(statements);
  } catch (error) {
    return fail(message(error));
  }
  return ok(written);
}

export async function appendPlayers(
  sql: Sql,
  items: readonly { key: string; players: readonly Player[] }[],
  now: number,
): Promise<Result<number>> {
  if (items.length === 0) return ok(0);
  const ids = new Map<string, number>();
  for (const chunk of chunks(items, 80)) {
    const names = chunk.map((_, index) => `@k${index}`).join(',');
    const args: Record<string, Arg> = {};
    chunk.forEach((item, index) => {
      args[`k${index}`] = item.key;
    });
    try {
      const result = await sql.execute({
        sql: `SELECT id, key FROM media WHERE key IN (${names})`,
        args,
      });
      for (const row of result.rows) ids.set(String(row.key), Number(row.id));
    } catch (error) {
      return fail(message(error));
    }
  }

  const statements: Stmt[] = [];
  let added = 0;
  for (const item of items) {
    const mediaId = ids.get(item.key);
    if (mediaId === undefined) continue;
    for (const player of item.players) {
      if (player.url === '') continue;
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
      added += 1;
    }
  }

  for (const mediaId of new Set(ids.values())) {
    try {
      const result = await sql.execute({
        sql: 'SELECT season, episode, added_at FROM media_source WHERE media_id=?',
        args: [mediaId],
      });
      const all = result.rows.map((row) => ({
        provider: '',
        translation: '',
        url: '',
        season: num(row.season),
        episode: num(row.episode),
        addedAt: num(row.added_at) ?? 0,
      }));
      const dated = all.filter((player) => player.addedAt > 0);
      const known = dated.length > 0 ? dated : all;
      const range = episodeRange(known);
      const newest = newestEpisode(known);
      statements.push({
        sql: PLAYER_META_UPDATE,
        args: {
          mediaId,
          lastPlayerAt: newest.addedAt,
          lastEpisode: Math.max(newest.episode ?? 0, range.to ?? 0) || null,
          firstEpisode: range.from,
          updatedAt: now,
        },
      });
    } catch (error) {
      return fail(message(error));
    }
  }
  const applied = await apply(sql, statements);
  if (!applied.ok) return fail(applied.error);
  return ok(added);
}

export async function replaceFeed(
  sql: Sql,
  feed: Feed,
  ids: readonly number[],
  at: number,
): Promise<Result<void>> {
  const statements: Stmt[] = [
    { sql: 'DELETE FROM media_feed WHERE feed=@feed', args: { feed } },
    { sql: 'DELETE FROM feed_meta WHERE feed=@feed', args: { feed } },
  ];
  ids.forEach((mediaId, index) => {
    statements.push({
      sql: 'INSERT INTO media_feed(feed, position, media_id, generated_at) VALUES(@feed, @position, @mediaId, @at)',
      args: { feed, position: index + 1, mediaId, at },
    });
  });
  statements.push({
    sql: 'INSERT INTO feed_meta(feed, total, generated_at) VALUES(@feed, @total, @at)',
    args: { feed, total: ids.length, at },
  });
  return apply(sql, statements);
}

export async function writeCollection(
  sql: Sql,
  key: string,
  titles: LocalizedText,
  descriptions: LocalizedText,
  mediaIds: readonly number[],
  at: number,
): Promise<Result<number>> {
  const upsert = await sql.execute({
    sql: `INSERT INTO collection
      (key, title_ru, title_uk, title_en, description_ru, description_uk, description_en, created_at, updated_at)
      VALUES(@key, @titleRu, @titleUk, @titleEn, @descriptionRu, @descriptionUk, @descriptionEn, @at, @at)
      ON CONFLICT(key) DO UPDATE SET
        title_ru=excluded.title_ru, title_uk=excluded.title_uk, title_en=excluded.title_en,
        description_ru=excluded.description_ru, description_uk=excluded.description_uk,
        description_en=excluded.description_en, updated_at=excluded.updated_at
      RETURNING id`,
    args: {
      key,
      titleRu: titles.ru,
      titleUk: titles.uk,
      titleEn: titles.en,
      descriptionRu: descriptions.ru,
      descriptionUk: descriptions.uk,
      descriptionEn: descriptions.en,
      at,
    },
  });
  const collectionId = num(upsert.rows[0]?.id);
  if (collectionId === null) return fail('collection upsert failed');
  const statements: Stmt[] = [
    {
      sql: 'DELETE FROM collection_entry WHERE collection_id=@collectionId',
      args: { collectionId },
    },
  ];
  mediaIds.forEach((mediaId, index) => {
    statements.push({
      sql: 'INSERT INTO collection_entry(collection_id, media_id, position) VALUES(@collectionId, @mediaId, @position)',
      args: { collectionId, mediaId, position: index + 1 },
    });
  });
  const saved = await apply(sql, statements);
  if (!saved.ok) return fail(saved.error);
  return ok(collectionId);
}

export async function writeState(
  sql: Sql,
  key: string,
  value: string,
  at: number,
): Promise<Result<void>> {
  return apply(sql, [
    {
      sql: `INSERT INTO ingest_state(key, value, updated_at) VALUES(@key, @value, @at)
        ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
      args: { key, value, at },
    },
  ]);
}
