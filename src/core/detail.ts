import type { FranchiseEntry, MediaDetail } from './domain';
import { mergeExternalIds } from './domain';
import { normalizeTitle } from './normalize';

function entryKey(entry: FranchiseEntry): string {
  return normalizeTitle(entry.title);
}

function mergeFranchise(base: MediaDetail['franchise'], incoming: MediaDetail['franchise']) {
  if (base === null) return incoming;
  if (incoming === null) return base;
  const primary = incoming.entries.length > 0 ? incoming : base;
  const relations = new Map(base.entries.map((entry) => [entryKey(entry), entry.relation]));
  return {
    ...primary,
    entries: primary.entries.map((entry) => ({
      ...entry,
      relation: entry.relation ?? relations.get(entryKey(entry)) ?? null,
    })),
  };
}

export function mergeDetails(base: MediaDetail, incoming: MediaDetail): MediaDetail {
  const nextEpisode = (incoming.nextEpisodeAt ?? 0) >= (base.nextEpisodeAt ?? 0) ? incoming : base;
  const next: MediaDetail = {
    externalIds: { ...base.externalIds },
    ratings: [...base.ratings],
    players: [...base.players],
    characters: [...base.characters],
    aliases: [...base.aliases],
    franchise: mergeFranchise(base.franchise, incoming.franchise),
    runtime: base.runtime ?? incoming.runtime,
    banner: base.banner ?? incoming.banner,
    status: base.status ?? incoming.status,
    totalSeasons: base.totalSeasons ?? incoming.totalSeasons,
    totalEpisodes: base.totalEpisodes ?? incoming.totalEpisodes,
    nextEpisodeAt: nextEpisode.nextEpisodeAt,
    nextEpisode: nextEpisode.nextEpisode,
    nextEpisodeFinale: nextEpisode.nextEpisodeFinale,
    airedEpisodes: base.airedEpisodes ?? incoming.airedEpisodes,
    episodeImages: base.episodeImages.length > 0 ? base.episodeImages : incoming.episodeImages,
    countries: base.countries.length > 0 ? base.countries : incoming.countries,
    titleEn: base.titleEn ?? incoming.titleEn,
    titleUk: base.titleUk ?? incoming.titleUk,
  };

  mergeExternalIds(next.externalIds, incoming.externalIds);

  for (const rating of incoming.ratings) {
    if (!next.ratings.some((item) => item.source === rating.source)) next.ratings.push(rating);
  }
  for (const player of incoming.players) {
    if (!next.players.some((item) => item.url === player.url)) next.players.push(player);
  }
  if (next.characters.length === 0) {
    for (const character of incoming.characters) {
      if (!next.characters.some((item) => item.id === character.id))
        next.characters.push(character);
    }
  }
  for (const alias of incoming.aliases) {
    if (alias !== '' && !next.aliases.includes(alias)) next.aliases.push(alias);
  }
  return next;
}
