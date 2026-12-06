import type { Character, Media, MediaFormat, MediaKind, MediaStatus } from './domain';

export type DetailCard = {
  id: number | null;
  kind: MediaKind;
  format: MediaFormat | null;
  title: string;
  year: number | null;
  poster: string | null;
  posterOriginal: string | null;
  rating: number;
  genres: string[];
  badge: string | null;
  rank: number | null;
};

export type DetailNames = {
  en: string;
  uk: string;
  original: string;
  alternatives: string[];
};

export type DetailPayload = {
  id: number;
  kind: MediaKind;
  format: MediaFormat | null;
  title: string;
  originalTitle: string | null;
  poster: string | null;
  posterOriginal: string | null;
  banner: string | null;
  bannerOriginal: string | null;
  description: string | null;
  ageRating: string | null;
  rating: number | null;
  votes: number | null;
  year: number | null;
  status: MediaStatus;
  genres: string[];
  seasons: number | null;
  episodes: number | null;
  minutes: number | null;
  names: DetailNames;
  characters: { main: Character[]; support: Character[] };
  franchise: DetailCard[];
  similar: DetailCard[];
};

const UKRAINIAN = /[іїєґІЇЄҐ]/;
const CYRILLIC = /[\u0400-\u04FF]/;
const LATIN = /[A-Za-z]/;

export function originalTitleOf(media: Media): string | null {
  return (
    media.originalTitle ??
    media.aliases.find((alias) => /[\u0080-\u{10FFFF}]/u.test(alias) && !/[а-яё]/i.test(alias)) ??
    null
  );
}

export function detailNames(media: Media, originalTitle: string | null): DetailNames {
  const aliases = media.aliases.map((alias) => alias.trim()).filter((alias) => alias !== '');
  const ukrainian = [media.titleUk, ...aliases].find(
    (name): name is string =>
      typeof name === 'string' && name !== media.title && UKRAINIAN.test(name),
  );
  const english = [media.titleEn, ...aliases].find(
    (name): name is string =>
      typeof name === 'string' &&
      name !== media.title &&
      name !== originalTitle &&
      name !== ukrainian &&
      !CYRILLIC.test(name) &&
      LATIN.test(name),
  );
  const original = originalTitle ?? '';
  const used = new Set([media.title, original, ukrainian, english]);
  return {
    en: english ?? '',
    uk: ukrainian ?? '',
    original,
    alternatives: aliases.filter((alias) => !used.has(alias)),
  };
}

export function detailFacts(media: Media): {
  seasons: number | null;
  episodes: number | null;
  minutes: number | null;
} {
  const stats = media.seasonStats;
  const providerEpisodes =
    stats.length === 0
      ? (media.episodes.at(-1) ?? 0)
      : media.kind === 'anime'
        ? (stats[0]?.episodes ?? 0)
        : stats.reduce((total, stat) => total + stat.episodes, 0);
  const episodes = media.totalEpisodes ?? providerEpisodes;
  const minutes =
    media.runtime !== null && providerEpisodes > 0
      ? Math.round(media.runtime / providerEpisodes / 60)
      : null;
  return { seasons: media.totalSeasons ?? stats.length, episodes, minutes };
}
