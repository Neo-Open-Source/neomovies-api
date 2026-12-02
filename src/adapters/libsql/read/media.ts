import type { Character, Media, MediaFormat, Player } from '../../../core/domain';
import { canonicalTranslation } from '../../../core/players';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { externalIds, genreList, ratings } from '../codec';
import { collect, num, status, text } from '../rows';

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
      sql: 'SELECT season, episode, url, url_original FROM media_episode_image WHERE media_id=? ORDER BY season, episode',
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
      return { season: num(entry.season), episode: num(entry.episode), url, original };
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
