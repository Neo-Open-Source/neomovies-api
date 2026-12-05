import type { ExternalIds } from '../../../core/domain';
import { proxyImage } from '../../../core/image-proxy';

export const MEDIA_UPSERT = `INSERT INTO media
  (key, kind, format, library, title, original_title, year, poster, poster_original, description, age_rating, status, rating, votes,
   release_date, genres, countries, tags, aliases, runtime, external_ids, visible, detail_at, created_at, updated_at, public_id)
  VALUES (@key, @kind, @format, @library, @title, @originalTitle, @year, @poster, @posterOriginal, @description, @ageRating, @status,
          @rating, @votes, @releaseDate, @genres, @countries, @tags, '[]', @runtime, @externalIds, 0, @detailAt, @createdAt, @updatedAt, @publicId)
  ON CONFLICT(key) DO UPDATE SET
    kind=excluded.kind, format=excluded.format, library=excluded.library, title=excluded.title,
    original_title=COALESCE(excluded.original_title, media.original_title),
    year=COALESCE(excluded.year, media.year), poster=COALESCE(excluded.poster, media.poster),
    poster_original=COALESCE(excluded.poster_original, media.poster_original),
    description=COALESCE(excluded.description, media.description),
    age_rating=COALESCE(excluded.age_rating, media.age_rating), status=excluded.status,
    rating=COALESCE(excluded.rating, media.rating), votes=COALESCE(excluded.votes, media.votes),
    release_date=COALESCE(excluded.release_date, media.release_date),
    genres=CASE WHEN media.genres='[]' THEN excluded.genres ELSE media.genres END,
    tags=excluded.tags,
    runtime=COALESCE(excluded.runtime, media.runtime),
    detail_at=COALESCE(media.detail_at, excluded.detail_at),
    countries=CASE WHEN excluded.countries<>'[]' THEN excluded.countries ELSE media.countries END,
    external_ids=excluded.external_ids, updated_at=excluded.updated_at
  RETURNING id, key`;

export const EXTERNAL_UPSERT = `INSERT INTO media_external(media_id, provider, external_id)
  VALUES(@mediaId, @provider, @externalId)
  ON CONFLICT(media_id, provider) DO UPDATE SET external_id=excluded.external_id`;

export const RATING_UPSERT = `INSERT INTO media_rating(media_id, source, value, votes)
  VALUES(@mediaId, 'catalog', @value, @votes)
  ON CONFLICT(media_id, source) DO UPDATE SET value=excluded.value, votes=excluded.votes`;

export const SIGNAL_UPSERT = `INSERT INTO media_signal(media_id, source, position, weight, captured_at)
  VALUES(@mediaId, @source, @position, @weight, @capturedAt)
  ON CONFLICT(media_id, source) DO UPDATE SET
    position=excluded.position, weight=excluded.weight, captured_at=excluded.captured_at`;

export const MEDIA_DETAIL_UPDATE = `UPDATE media SET
  ratings=@ratings, aliases=@aliases, runtime=@runtime, banner=@banner, banner_original=@bannerOriginal, visible=@visible,
  external_ids=COALESCE(@externalIds, media.external_ids),
  detail_at=@detailAt, last_player_at=@lastPlayerAt, last_episode=@lastEpisode, first_episode=@firstEpisode,
  last_season=COALESCE(@lastSeason, media.last_season),
  last_season_episode=COALESCE(@lastSeasonEpisode, media.last_season_episode),
  added_from=COALESCE(@addedFrom, media.added_from), added_to=COALESCE(@addedTo, media.added_to),
  misses=CASE WHEN @visible=1 THEN 0 ELSE media.misses+1 END,
  retry_at=CASE WHEN @visible=1 THEN NULL
    ELSE @detailAt + CASE media.misses WHEN 0 THEN 604800000 WHEN 1 THEN 2592000000 ELSE 7776000000 END END,
  dead=CASE WHEN @visible=1 THEN 0 WHEN media.misses+1>=6 THEN 1 ELSE media.dead END,
  countries=COALESCE(@detailCountries, media.countries),
  franchise_key=@franchiseKey, next_episode_at=@nextEpisodeAt, next_episode=@nextEpisode,
  next_episode_finale=@nextEpisodeFinale,
  status=COALESCE(@status, media.status),
  total_seasons=COALESCE(@totalSeasons, media.total_seasons),
  total_episodes=COALESCE(@totalEpisodes, media.total_episodes),
  title_en=@titleEn, title_uk=@titleUk, updated_at=@updatedAt
  WHERE id=@mediaId`;

export const PLAYER_INSERT = `INSERT INTO media_source
  (media_id, provider, translation, url, season, episode, added_at)
  VALUES(@mediaId, @provider, @translation, @url, @season, @episode, @addedAt)
  ON CONFLICT DO NOTHING`;

export const PLAYER_META_UPDATE = `UPDATE media SET
  last_player_at=COALESCE(@lastPlayerAt, media.last_player_at),
  last_episode=COALESCE(@lastEpisode, media.last_episode),
  first_episode=COALESCE(@firstEpisode, media.first_episode),
  last_season=COALESCE(@lastSeason, media.last_season),
  last_season_episode=COALESCE(@lastSeasonEpisode, media.last_season_episode),
  added_from=COALESCE(@addedFrom, media.added_from),
  added_to=COALESCE(@addedTo, media.added_to),
  updated_at=@updatedAt WHERE id=@mediaId`;

export const CHARACTER_INSERT = `INSERT INTO media_character
  (media_id, character_id, name, russian, image, image_original, role, seiyuu, va_image, va_image_original)
  VALUES(@mediaId, @characterId, @name, @russian, @image, @imageOriginal, @role, @seiyuu, @vaImage, @vaImageOriginal)
  ON CONFLICT DO NOTHING`;

export const EPISODE_IMAGE_INSERT = `INSERT INTO media_episode_image
  (media_id, season, episode, url, url_original) VALUES(@mediaId, @season, @episode, @url, @urlOriginal)
  ON CONFLICT (media_id, season, episode) DO UPDATE SET
    url=excluded.url, url_original=excluded.url_original`;

export const FRANCHISE_UPSERT = `INSERT INTO franchise(key, title) VALUES(@key, @title)
  ON CONFLICT(key) DO UPDATE SET title=excluded.title`;

export const FRANCHISE_ENTRY_INSERT = `INSERT INTO franchise_entry
  (franchise_id, position, title, year, poster, poster_original, external_provider, external_id, relation)
  VALUES((SELECT id FROM franchise WHERE key=@key), @position, @title, @year, @poster, @posterOriginal, @provider, @externalId, @relation)`;

export function imagePair(raw: string | null): { url: string | null; original: string | null } {
  if (raw === null) return { url: null, original: null };
  const proxied = proxyImage(raw);
  return { url: proxied?.url ?? raw, original: proxied?.original ?? null };
}

const PROVIDERS = ['yani', 'shikimori', 'mal', 'kp', 'imdb', 'tmdb'] as const;

export function externalPairs(ids: ExternalIds): [string, string][] {
  return PROVIDERS.flatMap((provider) => {
    const value = ids[provider];
    return value === null ? [] : [[provider, String(value)] as [string, string]];
  });
}
