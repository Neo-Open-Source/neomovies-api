import type { Character, EpisodeImage, Media, MediaFormat, Player } from '../../../core/domain';
import { canonicalTranslation, coverageIncomplete, revealedPlayerUi } from '../../../core/players';
import type { MediaReadOptions, StillsQuery } from '../../../core/ports';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { externalIds, genreList, ratings } from '../codec';
import { type Cell, collect, num, status, text } from '../rows';

export function readMedia(
  sql: Sql,
  id: number,
  options: MediaReadOptions = {},
): Promise<Result<Media | null>> {
  return attempt(async () => {
    const found = await sql.execute({
      sql: "SELECT * FROM media WHERE public_id=? AND library <> 'neodrama'",
      args: [id],
    });
    const row = found.rows[0];
    if (row === undefined) return null;
    const internalId = num(row.id);
    if (internalId === null) return null;

    const statRows = await sql.execute({
      sql: `SELECT season, COUNT(DISTINCT episode) AS episodes, MIN(episode) AS first_episode
            FROM media_source WHERE media_id=? AND season > 0 AND episode > 0
            GROUP BY season ORDER BY season`,
      args: [internalId],
    });
    const seasonStats = collect(statRows.rows, (entry) => {
      const season = num(entry.season);
      const episodes = num(entry.episodes);
      const firstEpisode = num(entry.first_episode);
      if (season === null || season <= 0 || episodes === null || firstEpisode === null) return null;
      return { season, episodes, firstEpisode };
    });
    const coverage = {
      seasons: seasonStats.length,
      episodes: seasonStats.reduce((total, stat) => total + stat.episodes, 0),
    };

    let activeSeason: number | null | undefined;
    if (options.season === 'auto') {
      activeSeason = seasonStats[0]?.season ?? null;
      if (options.episode !== undefined) {
        const hit = await sql.execute({
          sql: `SELECT MIN(season) AS season FROM media_source
                WHERE media_id=? AND episode=? AND season > 0`,
          args: [internalId, options.episode],
        });
        activeSeason = num(hit.rows[0]?.season) ?? activeSeason;
      }
    } else {
      activeSeason = options.season;
    }

    const withPlayers = options.players ?? true;
    const activeStat = seasonStats.find((stat) => stat.season === activeSeason);
    const servedEpisode =
      activeSeason === null || activeSeason === undefined
        ? undefined
        : (options.episode ?? activeStat?.firstEpisode);
    const episodeList =
      withPlayers && activeSeason !== null && activeSeason !== undefined
        ? await sql.execute({
            sql: `SELECT DISTINCT episode FROM media_source
                  WHERE media_id=? AND season=? AND episode > 0 ORDER BY episode`,
            args: [internalId, activeSeason],
          })
        : { rows: [] };
    const episodes = collect(episodeList.rows, (entry) => {
      const episode = num(entry.episode);
      return episode !== null && episode > 0 ? episode : null;
    });

    const selectPlayers = (episode: number | undefined) =>
      sql.execute(
        activeSeason === undefined
          ? {
              sql: `SELECT provider, translation, url, season, episode, added_at FROM media_source
                    WHERE media_id=? ORDER BY season, episode, translation`,
              args: [internalId],
            }
          : activeSeason === null
            ? {
                sql: `SELECT provider, translation, url, season, episode, added_at FROM media_source
                      WHERE media_id=? AND season IS NULL ORDER BY episode, translation`,
                args: [internalId],
              }
            : episode === undefined
              ? {
                  sql: `SELECT provider, translation, url, season, episode, added_at FROM media_source
                        WHERE media_id=? AND (season=? OR season IS NULL) ORDER BY episode, translation`,
                  args: [internalId, activeSeason],
                }
              : {
                  sql: `SELECT provider, translation, url, season, episode, added_at FROM media_source
                        WHERE media_id=? AND (season IS NULL OR (season=? AND episode=?))
                        ORDER BY translation`,
                  args: [internalId, activeSeason, episode],
                },
      );

    let players = withPlayers ? await selectPlayers(servedEpisode) : { rows: [] };
    if (
      withPlayers &&
      activeStat !== undefined &&
      options.episode !== undefined &&
      !players.rows.some((entry) => num(entry.episode) === options.episode)
    ) {
      players = await selectPlayers(activeStat.firstEpisode);
    }
    const characters = await sql.execute({
      sql: `SELECT character_id, name, russian, image, image_original, role, seiyuu, va_image, va_image_original FROM media_character
            WHERE media_id=? ORDER BY role DESC, character_id`,
      args: [internalId],
    });
    const key = text(row.franchise_key);
    const franchise = key === null ? null : await readFranchise(sql, key);

    const playerList = withPlayers
      ? collect(players.rows, (entry): Player | null => {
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
        })
      : [];
    // The Alloha list endpoint caps a title at 300 players, so a 29-season show
    // arrives with three seasons. Its own player knows every season and episode,
    // so an incomplete title keeps the provider's selectors visible.
    const totalSeasons = num(row.total_seasons);
    const totalEpisodes = num(row.total_episodes);
    const reveal = coverageIncomplete(coverage, totalSeasons, totalEpisodes);
    const servedPlayers = reveal
      ? playerList.map((player) => ({ ...player, url: revealedPlayerUi(player.url) }))
      : playerList;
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
      totalSeasons,
      totalEpisodes,
      titleEn: text(row.title_en),
      titleUk: text(row.title_uk),
      externalIds: externalIds(text(row.external_ids)),
      ratings: ratings(text(row.ratings)),
      seasonStats,
      episodes,
      players: servedPlayers,
      characters: characterList,
      franchise,
      visible: num(row.visible) === 1,
      createdAt: num(row.created_at) ?? 0,
      updatedAt: num(row.updated_at) ?? 0,
    };
  });
}

function imageList(rows: readonly Record<string, Cell>[]): EpisodeImage[] {
  return collect(rows, (entry) => {
    const url = text(entry.url);
    const original = text(entry.url_original);
    if (url === null || original === null) return null;
    return { season: num(entry.season), episode: num(entry.episode), url, original };
  });
}

export function readEpisodeImages(
  sql: Sql,
  id: number,
  query: StillsQuery,
): Promise<Result<EpisodeImage[]>> {
  return attempt(async () => {
    const found = await sql.execute({
      sql: "SELECT id FROM media WHERE public_id=? AND library <> 'neodrama'",
      args: [id],
    });
    const internalId = num(found.rows[0]?.id);
    if (internalId === null) return [];
    const { from, to } = query;
    const ranged = from !== undefined && to !== undefined;
    const result =
      query.season === null
        ? await sql.execute({
            sql: `SELECT season, episode, url, url_original FROM media_episode_image
                  WHERE media_id=? AND season = 0 ORDER BY episode`,
            args: [internalId],
          })
        : ranged
          ? await sql.execute({
              sql: `SELECT season, episode, url, url_original FROM media_episode_image
                    WHERE media_id=? AND (season = 0 OR (season = ? AND episode BETWEEN ? AND ?))
                    ORDER BY season, episode`,
              args: [internalId, query.season, from, to],
            })
          : await sql.execute({
              sql: `SELECT season, episode, url, url_original FROM media_episode_image
                    WHERE media_id=? AND (season = 0 OR season = ?) ORDER BY season, episode`,
              args: [internalId, query.season],
            });
    return imageList(result.rows);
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
