export type EpisodeRef = { episode: number | null; addedAt: number };
export type SeasonRef = { season: number | null; episode: number | null };
export type NewestEpisode = { addedAt: number | null; episode: number | null };

export function lastSeason(players: readonly SeasonRef[]): number | null {
  let value = 0;
  for (const player of players) {
    const season = player.season ?? 0;
    if (season <= 0) continue;
    if (player.episode !== null && player.episode <= 0) continue;
    if (season > value) value = season;
  }
  return value > 0 ? value : null;
}

export function lastSeasonEpisode(players: readonly SeasonRef[]): number | null {
  const season = lastSeason(players);
  if (season === null) return null;
  let value = 0;
  for (const player of players) {
    if ((player.season ?? 0) !== season) continue;
    const episode = player.episode ?? 0;
    if (episode > value) value = episode;
  }
  return value > 0 ? value : null;
}

export function latestEpisodeRange(players: readonly EpisodeRef[]): {
  from: number | null;
  to: number | null;
} {
  let latest = 0;
  for (const player of players) {
    if (player.addedAt <= 0 || player.episode === null || player.episode <= 0) continue;
    if (player.addedAt > latest) latest = player.addedAt;
  }
  if (latest === 0) return { from: null, to: null };
  return episodeRange(players.filter((player) => player.addedAt === latest));
}

export function episodeRange(players: readonly EpisodeRef[]): {
  from: number | null;
  to: number | null;
} {
  const numbers = players.flatMap((player) =>
    player.episode === null || player.episode <= 0 ? [] : [player.episode],
  );
  if (numbers.length === 0) return { from: null, to: null };
  return { from: Math.min(...numbers), to: Math.max(...numbers) };
}

export function newestEpisode(
  players: readonly EpisodeRef[],
  targetEpisode?: number | null,
): NewestEpisode {
  const firstSeen = new Map<number, number>();
  for (const player of players) {
    if (player.addedAt <= 0) continue;
    const episode = player.episode ?? 0;
    const seen = firstSeen.get(episode);
    if (seen === undefined || player.addedAt < seen) firstSeen.set(episode, player.addedAt);
  }

  if (targetEpisode !== undefined && targetEpisode !== null && targetEpisode > 0) {
    const exact = firstSeen.get(targetEpisode);
    if (exact !== undefined) return { addedAt: exact, episode: targetEpisode };
    let bestEpisode = 0;
    let bestDate = 0;
    for (const [number, date] of firstSeen) {
      if (number <= targetEpisode && number > bestEpisode) {
        bestEpisode = number;
        bestDate = date;
      }
    }
    if (bestEpisode > 0) return { addedAt: bestDate, episode: bestEpisode };
  }

  let addedAt = 0;
  let episode = 0;
  for (const [number, date] of firstSeen) {
    if (date > addedAt || (date === addedAt && number > episode)) {
      addedAt = date;
      episode = number;
    }
  }
  return {
    addedAt: addedAt > 0 ? addedAt : null,
    episode: addedAt > 0 ? episode || null : null,
  };
}
