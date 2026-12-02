import type { Character, Media, MediaFormat, Player, ScheduleItem, Site } from '../../core/domain';
import { siteForKind } from '../../core/domain';
import { canonicalTranslation } from '../../core/players';
import { attempt, type Result } from '../../core/result';
import type { Sql } from './client';
import { externalIds, genreList, ratings } from './codec';
import { collect, num, status, text } from './rows';

export function readMedia(sql: Sql, id: number): Promise<Result<Media | null>> {
  return attempt(async () => {
    const found = await sql.execute({ sql: 'SELECT * FROM media WHERE public_id=?', args: [id] });
    const row = found.rows[0];
    if (row === undefined) return null;
    const internalId = num(row.id);
    if (internalId === null) return null;

    const players = await sql.execute({
      sql: `SELECT provider, translation, url, season, episode, added_at FROM media_source
            WHERE media_id=? ORDER BY season, episode, translation`,
      args: [internalId],
    });
    const characters = await sql.execute({
      sql: `SELECT character_id, name, russian, image, image_original, role, seiyuu, va_image, va_image_original FROM media_character
            WHERE media_id=? ORDER BY role DESC, character_id`,
      args: [internalId],
    });
    const images = await sql.execute({
      sql: 'SELECT episode, url, url_original FROM media_episode_image WHERE media_id=? ORDER BY episode',
      args: [internalId],
    });
    const key = text(row.franchise_key);
    const franchise = key === null ? null : await readFranchise(sql, key);

    const playerList = collect(players.rows, (entry): Player | null => {
      const url = text(entry.url);
      const addedAt = num(entry.added_at);
      if (url === null || addedAt === null) return null;
      return {
        provider: text(entry.provider) ?? 'YummyTV',
        translation: canonicalTranslation(text(entry.translation) ?? ''),
        url,
        season: num(entry.season),
        episode: num(entry.episode),
        addedAt,
      };
    });
    const characterList = collect(characters.rows, (entry): Character | null => {
      const characterId = num(entry.character_id);
      const name = text(entry.name);
      const image = text(entry.image);
      if (characterId === null || name === null || image === null) return null;
      return {
        id: characterId,
        name,
        russian: text(entry.russian),
        image,
        imageOriginal: text(entry.image_original),
        role: text(entry.role) === 'main' ? 'main' : 'support',
        seiyuu: text(entry.seiyuu),
        vaImage: text(entry.va_image),
        vaImageOriginal: text(entry.va_image_original),
      };
    });

    const episodeImages = collect(images.rows, (entry): Media['episodeImages'][number] | null => {
      const url = text(entry.url);
      const original = text(entry.url_original);
      if (url === null || original === null) return null;
      return { episode: num(entry.episode), url, original };
    });

    const kind = text(row.kind) ?? 'anime';
    return {
      id,
      key: text(row.key) ?? '',
      kind: kind as Media['kind'],
      format: text(row.format) as MediaFormat | null,
      title: text(row.title) ?? '',
      originalTitle: text(row.original_title),
      year: num(row.year),
      poster: text(row.poster),
      posterOriginal: text(row.poster_original),
      banner: text(row.banner),
      bannerOriginal: text(row.banner_original),
      description: text(row.description),
      ageRating: text(row.age_rating),
      status: status(row.status),
      genres: genreList(text(row.genres)),
      tags: genreList(text(row.tags)),
      countries: genreList(text(row.countries)),
      aliases: genreList(text(row.aliases)),
      rating: num(row.rating),
      votes: num(row.votes),
      releaseDate: text(row.release_date),
      runtime: num(row.runtime),
      nextEpisodeAt: num(row.next_episode_at),
      nextEpisode: num(row.next_episode),
      titleEn: text(row.title_en),
      titleUk: text(row.title_uk),
      episodeImages,
      externalIds: externalIds(text(row.external_ids)),
      ratings: ratings(text(row.ratings)),
      players: playerList,
      characters: characterList,
      franchise,
      visible: num(row.visible) === 1,
      createdAt: num(row.created_at) ?? 0,
      updatedAt: num(row.updated_at) ?? 0,
    };
  });
}

async function readFranchise(sql: Sql, key: string): Promise<Media['franchise']> {
  const title = await sql.execute({ sql: 'SELECT title FROM franchise WHERE key=?', args: [key] });
  const entries = await sql.execute({
    sql: `SELECT fe.position, fe.title, fe.year, fe.poster, fe.poster_original, fe.external_provider, fe.external_id, fe.relation
          FROM franchise_entry fe
          JOIN franchise fr ON fr.id=fe.franchise_id WHERE fr.key=? ORDER BY fe.position`,
    args: [key],
  });
  return {
    key,
    title: text(title.rows[0]?.title) ?? '',
    entries: collect(entries.rows, (entry) => {
      const position = num(entry.position);
      const entryTitle = text(entry.title);
      if (position === null || entryTitle === null) return null;
      const ids = externalIds(null);
      const provider = text(entry.external_provider);
      const value = Number(text(entry.external_id)) || null;
      if (provider === 'yani') ids.yani = value;
      else if (provider === 'mal') ids.mal = value;
      else if (provider === 'shikimori') ids.shikimori = value;
      return {
        title: entryTitle,
        year: num(entry.year),
        poster: text(entry.poster),
        posterOriginal: text(entry.poster_original),
        externalIds: ids,
        position,
        relation: text(entry.relation),
      };
    }),
  };
}

export function readSchedule(
  sql: Sql,
  from: number,
  to: number,
  site: Site | 'all',
): Promise<Result<ScheduleItem[]>> {
  const kindFilter =
    site === 'neoani'
      ? " AND m.kind='anime'"
      : site === 'neowatch'
        ? " AND m.kind IN ('movie','tv')"
        : '';
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT public_id, kind, format, title, poster, poster_original, next_episode_at, next_episode
            FROM media m WHERE m.visible=1 AND m.next_episode_at>=? AND m.next_episode_at<=?${kindFilter}
            ORDER BY next_episode_at LIMIT 200`,
      args: [from, to],
    });
    return collect(result.rows, (row): ScheduleItem | null => {
      const id = num(row.public_id);
      const title = text(row.title);
      const kind = text(row.kind);
      const at = num(row.next_episode_at);
      if (id === null || title === null || kind === null || at === null) return null;
      return {
        id,
        kind: kind as ScheduleItem['kind'],
        format: text(row.format) as MediaFormat | null,
        title,
        poster: text(row.poster),
        posterOriginal: text(row.poster_original),
        at,
        episode: num(row.next_episode),
        site: siteForKind(kind as ScheduleItem['kind']),
      };
    });
  });
}

export function readPendingKeys(
  sql: Sql,
  limit: number,
  prefixes: readonly string[],
): Promise<Result<string[]>> {
  return attempt(async () => {
    const filter =
      prefixes.length === 0 ? '' : ` AND (${prefixes.map(() => 'key LIKE ?').join(' OR ')})`;
    const result = await sql.execute({
      sql: `SELECT key FROM media WHERE detail_at IS NULL${filter} ORDER BY last_player_at DESC, created_at DESC LIMIT ?`,
      args: [...prefixes.map((prefix) => `${prefix}%`), limit],
    });
    return collect(result.rows, (row) => text(row.key));
  });
}

export function readStillsTargets(
  sql: Sql,
  limit: number,
): Promise<Result<import('../../core/ports').StillsTarget[]>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: `SELECT m.key, m.external_ids, m.title, m.original_title, m.year,
              (SELECT json_group_array(DISTINCT s.episode) FROM media_source s
               WHERE s.media_id=m.id AND s.provider LIKE '%Kodik%' AND s.episode>0) AS episodes,
              (SELECT COUNT(*) FROM media_episode_image e WHERE e.media_id=m.id) AS images
            FROM media m WHERE m.visible=1
              AND EXISTS (SELECT 1 FROM media_source s WHERE s.media_id=m.id AND s.provider LIKE '%Kodik%')
            ORDER BY m.id LIMIT ?`,
      args: [limit],
    });
    return collect(result.rows, (row) => {
      const key = text(row.key);
      const title = text(row.title);
      if (key === null || title === null) return null;
      const raw = text(row.episodes) ?? '[]';
      let parsed: unknown;
      try {
        parsed = JSON.parse(raw);
      } catch {
        return null;
      }
      const episodes = Array.isArray(parsed)
        ? parsed.flatMap((value) => {
            const episode = Number(value);
            return Number.isFinite(episode) && episode > 0 ? [episode] : [];
          })
        : [];
      return {
        key,
        externalIds: externalIds(text(row.external_ids)),
        title,
        originalTitle: text(row.original_title),
        year: num(row.year),
        episodes,
        images: num(row.images) ?? 0,
      };
    });
  });
}

export function readState(sql: Sql, key: string): Promise<Result<string | null>> {
  return attempt(async () => {
    const result = await sql.execute({
      sql: 'SELECT value FROM ingest_state WHERE key=?',
      args: [key],
    });
    return text(result.rows[0]?.value);
  });
}
